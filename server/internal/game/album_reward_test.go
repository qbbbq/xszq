package game

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"football/internal/cards"
)

func TestAlbumCollectCrossings(t *testing.T) {
	s, owner := collectFixture(t, AlbumConfig{})
	var orange []uint64
	check(t, grantableVersions(s.db).Select("v.id").Where("v.quality=?", cards.Orange).Order("v.id").Limit(2).Find(&orange).Error)
	a, b, v := orange[0], orange[1], labVersion(t, s, cards.Veteran)
	vouchers := func(n int64) []AlbumReward { return []AlbumReward{{Kind: "vouchers", Amount: n}} }
	cfg := AlbumConfig{Revision: 2, Rules: []AlbumRule{
		{Key: "orange", Enabled: true, Kind: "first", Quality: 3, Count: 1, Rewards: vouchers(10)},
		{Key: "veteran", Enabled: true, Kind: "first", Quality: 4, Count: 1, Rewards: vouchers(15)},
		{Key: "two", Enabled: true, Kind: "star", Count: 2, Rewards: vouchers(2)},
		{Key: "four", Enabled: true, Kind: "star", Count: 4, Rewards: vouchers(4)},
		{Key: "pair", Enabled: true, Kind: "milestone", Quality: 3, Count: 2, Rewards: vouchers(5)},
		{Key: "missing", Enabled: true, Kind: "milestone", Quality: 4, Count: 2, Rewards: vouchers(100)},
		{Key: "collector", Enabled: true, Kind: "title", Count: 3},
		{Key: "draft", Kind: "title", Count: 1, Rewards: vouchers(100)},
	}, Bonds: []AlbumBond{
		{Key: "duo", Enabled: true, Members: []uint64{a, b}, Tiers: []AlbumTier{{Count: 1, Rewards: vouchers(1)}, {Count: 3, Rewards: vouchers(3)}, {Count: 4, Rewards: vouchers(100)}}},
		{Key: "mixed", Enabled: true, Members: []uint64{a, v}, Tiers: []AlbumTier{{Count: 1, Rewards: vouchers(7)}}},
		{Key: "off", Members: []uint64{a, b}, Tiers: []AlbumTier{{Count: 1, Rewards: vouchers(100)}}},
	}}
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: cfg.Revision, Data: cfg}).Error)
	collect := func(seq uint64, versions ...uint64) AlbumReceipt {
		t.Helper()
		in := AlbumInput{Sequence: seq, Revision: cfg.Revision}
		for _, id := range versions {
			in.Cards = append(in.Cards, collectCard(t, s, owner, id))
		}
		r, err := s.CollectAlbum(owner, fmt.Sprint(seq), in)
		check(t, err)
		if !reflect.DeepEqual(r.Cards, in.Cards) || r.Sequence != seq+1 {
			t.Fatalf("receipt %+v", r)
		}
		return r
	}
	collect(0, a)
	r := collect(1, a, a, a, b, b, b, v)
	p, err := loadAlbumProgress(s.db, owner)
	check(t, err)
	if p.Sequence != 2 || !reflect.DeepEqual(p.Counts, map[uint64]int{a: 4, b: 3, v: 1}) || !slices.Equal(p.Titles, []string{"collector"}) || p.Title != "" {
		t.Fatalf("progress: %+v", p)
	}
	keys := []string{fmt.Sprint("rule:orange:", a), fmt.Sprint("rule:orange:", b), fmt.Sprint("rule:veteran:", v),
		fmt.Sprint("rule:two:", a), fmt.Sprint("rule:two:", b), fmt.Sprint("rule:four:", a),
		"rule:pair", "rule:collector", "bond:duo:1", "bond:duo:3", "bond:mixed:1"}
	for _, key := range keys {
		if !p.Claimed[key] {
			t.Errorf("missing claim %s", key)
		}
	}
	if len(p.Claimed) != len(keys) || len(r.Unlocked) == 0 || len(r.Rewards) != 1 || r.Rewards[0].Amount != 49 {
		t.Fatalf("claims %+v receipt %+v", p.Claimed, r)
	}
	entries := walletEntries(t, s.db, owner)
	if len(entries) != 2 || entries[1].Source != "album" || entries[1].Currency != "vouchers" || entries[1].Delta != 49 || entries[1].BalanceAfter != 59 || entries[1].CreatedAt/1000 != r.CreatedAt {
		t.Fatalf("wallet: %+v", entries)
	}
	cfg.Revision++
	cfg.Rules[0].Rewards = vouchers(90)
	cfg.Rules[3].Count = 5 // Already claimed at four under the same key.
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: cfg.Revision, Data: cfg}).Error)
	r = collect(2, a)
	if r.Rewards == nil || r.Unlocked == nil || len(r.Rewards)+len(r.Unlocked) != 0 || len(walletEntries(t, s.db, owner)) != 2 {
		t.Fatalf("duplicate grant: %+v", r)
	}
}

func TestAlbumCollectDefaultBatchReplay(t *testing.T) {
	cfg := defaultAlbumConfig()
	s, owner := collectFixture(t, cfg)
	batch := make([]gameCard, 100)
	for i := range batch {
		batch[i] = gameCard{OwnerID: owner, VersionID: 103, Level: 1}
	}
	check(t, s.db.Create(&batch).Error)
	in := AlbumInput{Revision: cfg.Revision}
	for _, c := range batch {
		in.Cards = append(in.Cards, AlbumCard{CardID: c.ID, VersionID: c.VersionID, Level: c.Level})
	}
	first, err := s.CollectAlbum(owner, "hundred", in)
	check(t, err)
	p, err := loadAlbumProgress(s.db, owner)
	check(t, err)
	if p.Counts[103] != 100 || len(p.Claimed) != 7 || !p.Claimed["rule:first_orange:103"] || !p.Claimed["rule:star_5:103"] || !p.Claimed["rule:milestone_orange_1"] {
		t.Fatalf("default progress: %+v", p)
	}
	entries := walletEntries(t, s.db, owner)
	if len(entries) != 1 || entries[0].Delta != 20 {
		t.Fatalf("default ledger: %+v", entries)
	}
	cfg.Revision++
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: cfg.Revision, Data: cfg}).Error)
	slices.Reverse(in.Cards)
	replay, err := s.CollectAlbum(owner, "hundred", in)
	check(t, err)
	if !reflect.DeepEqual(first, replay) || in.Cards[0].CardID != batch[99].ID {
		t.Fatal("replay changed receipt or reordered caller's selection")
	}
	in.Cards[0].Experience++
	_, err = s.CollectAlbum(owner, "hundred", in)
	wantError(t, err, ErrConflict)
}

func TestAlbumCollectActualRewards(t *testing.T) {
	s, owner := collectFixture(t, AlbumConfig{Rules: []AlbumRule{{Key: "gift", Kind: "first", Count: 1, Enabled: true, Rewards: []AlbumReward{
		{Kind: "random_item", ItemIDs: []uint64{NormalItem, SupremeItem}, Amount: 3},
		{Kind: "item", ID: FilmItem, Amount: 2},
		{Kind: "card", ID: 103, Level: 5, Amount: 2},
		{Kind: "random_card", Quality: 4, Level: 2, Amount: 4},
	}}}})
	before := snapshot(t, s, owner)
	in := AlbumInput{Revision: 1, Cards: []AlbumCard{collectCard(t, s, owner, 103)}}
	r, err := s.CollectAlbum(owner, "draw", in)
	check(t, err)
	again, err := New(s.db, false).CollectAlbum(owner, "draw", in)
	check(t, err)
	if !reflect.DeepEqual(r, again) {
		t.Fatalf("rerolled %+v vs %+v", r, again)
	}
	after := snapshot(t, s, owner)
	stock := map[uint64]int64{}
	for i, item := range after.Items {
		stock[uint64(item.Item)] = item.Available - before.Items[i].Available
	}
	if stock[FilmItem] != 2 || stock[NormalItem]+stock[SupremeItem] != 3 {
		t.Fatalf("items: %v", stock)
	}
	var fixed, random int64
	for _, reward := range r.Rewards {
		if reward.ItemIDs == nil || reward.ID == 0 || reward.Amount < 1 {
			t.Fatalf("unresolved reward: %+v", reward)
		}
		switch reward.Kind {
		case "item":
			stock[reward.ID] -= reward.Amount
		case "card":
			var version gameVersion
			check(t, s.db.First(&version, reward.ID).Error)
			switch {
			case reward.Level == 2 && version.Quality == cards.Veteran:
				random += reward.Amount
			case reward.Level == 5 && reward.ID == 103:
				fixed += reward.Amount
			default:
				t.Fatalf("unexpected card: %+v", reward)
			}
			var n int64
			check(t, s.db.Model(&gameCard{}).Where("owner_id=? AND version_id=? AND card_level=? AND id>?", owner, reward.ID, reward.Level, in.Cards[0].CardID).Count(&n).Error)
			if n != reward.Amount {
				t.Fatalf("got %d for %+v", n, reward)
			}
		default:
			t.Fatalf("unresolved kind: %+v", reward)
		}
	}
	for id, n := range stock {
		if n != 0 {
			t.Errorf("item %d off by %d", id, n)
		}
	}
	p, err := loadAlbumProgress(s.db, owner)
	check(t, err)
	if fixed != 2 || random != 4 || len(after.Cards) != len(before.Cards)+6 || len(p.Counts) != 1 || p.Counts[103] != 1 {
		t.Fatalf("cards: %+v progress: %+v", r, p)
	}
}
