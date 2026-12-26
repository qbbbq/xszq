package game

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"football/internal/cards"
	"gorm.io/gorm"
)

func collectFixture(t *testing.T, cfg AlbumConfig) (*Service, uint64) {
	t.Helper()
	s, owner, _ := demoAccount(t)
	check(t, s.db.AutoMigrate(&gameAlbumConfig{}, &gameAlbumProgress{}, &gameAlbumReceipt{}))
	cfg.Revision = 1
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: cfg.Revision, Data: cfg}).Error)
	return s, owner
}

func collectCard(t *testing.T, s *Service, owner, version uint64) AlbumCard {
	t.Helper()
	c := gameCard{OwnerID: owner, VersionID: version, Level: 3, Experience: 1200}
	check(t, s.db.Create(&c).Error)
	return AlbumCard{CardID: c.ID, VersionID: version, Level: c.Level, Experience: c.Experience}
}

func TestAlbumCollectRejectsInvalidBatch(t *testing.T) {
	s, owner := collectFixture(t, AlbumConfig{})
	v := labVersion(t, s, cards.Orange)
	makeCard := func() AlbumCard { return collectCard(t, s, owner, v) }
	good, second, locked, worn, frozen := makeCard(), makeCard(), makeCard(), makeCard(), makeCard()
	check(t, s.db.Model(&gameCard{ID: locked.CardID}).Update("locked", true).Error)
	check(t, s.db.Model(&gameCard{ID: worn.CardID}).Update("player_id", snapshot(t, s, owner).Players[0].ID).Error)
	_, err := s.CreateListing(owner, "album-listing", ListingInput{Asset: Asset{Kind: "card", InstanceID: frozen.CardID}, Quantity: 1, UnitPrice: 10})
	check(t, err)
	foreign := collectCard(t, s, register(t, s, "album-other"), v)
	green := collectCard(t, s, owner, labVersion(t, s, cards.Green))
	version, level, experience := second, second, second
	version.VersionID++
	level.Level++
	experience.Experience++
	in := AlbumInput{Revision: 1, Cards: []AlbumCard{good}}
	_, err = s.CollectAlbum(0, "bad", in)
	wantError(t, err, ErrUnauthorized)
	for _, key := range []string{" ", strings.Repeat("a", 129)} {
		_, err = s.CollectAlbum(owner, key, in)
		wantError(t, err, ErrInvalid)
	}
	for _, bad := range []AlbumInput{{Revision: 1}, {Revision: 1, Cards: make([]AlbumCard, 101)}} {
		_, err = s.CollectAlbum(owner, "bad", bad)
		wantError(t, err, ErrInvalid)
	}
	for _, bad := range []AlbumInput{{Revision: 2, Cards: in.Cards}, {Revision: 1, Sequence: 1, Cards: in.Cards}} {
		_, err = s.CollectAlbum(owner, "bad", bad)
		wantError(t, err, ErrConflict)
	}
	for _, tc := range []struct {
		card AlbumCard
		want error
	}{
		{good, ErrInvalid}, {locked, ErrInvalid}, {worn, ErrInvalid}, {frozen, ErrInvalid},
		{foreign, ErrInvalid}, {green, ErrInvalid}, {version, ErrConflict}, {level, ErrConflict}, {experience, ErrConflict},
	} {
		_, err = s.CollectAlbum(owner, "bad", AlbumInput{Revision: 1, Cards: []AlbumCard{good, tc.card}})
		if err != tc.want {
			t.Fatalf("material %+v: got %v, want %v", tc.card, err, tc.want)
		}
	}
	_, err = s.CollectAlbum(owner, "bad", in)
	check(t, err)
}

func TestAlbumCollectConcurrentReplay(t *testing.T) {
	s, owner := collectFixture(t, AlbumConfig{Rules: []AlbumRule{{Key: "first", Kind: "first", Enabled: true, Count: 1,
		Rewards: []AlbumReward{{Kind: "vouchers", Amount: 10}, {Kind: "random_item", Amount: 2, ItemIDs: []uint64{NormalItem, SupremeItem}}}}}})
	v := labVersion(t, s, cards.Orange)
	in := AlbumInput{Revision: 1, Cards: []AlbumCard{collectCard(t, s, owner, v)}}
	type result struct {
		receipt AlbumReceipt
		err     error
	}
	start, results := make(chan struct{}), make(chan result, 2)
	for range 2 {
		go func() {
			<-start
			r, err := New(s.db, false).CollectAlbum(owner, "same", in)
			results <- result{r, err}
		}()
	}
	close(start)
	a, b := <-results, <-results
	check(t, a.err)
	check(t, b.err)
	if a.receipt.Sequence != 1 || !reflect.DeepEqual(a.receipt, b.receipt) || len(walletEntries(t, s.db, owner)) != 1 {
		t.Fatalf("concurrent receipts: %+v, %+v", a, b)
	}
	_, err := s.CollectAlbum(owner, "other", in)
	wantError(t, err, ErrConflict)
	in.Sequence++
	_, err = s.CollectAlbum(owner, "same", in)
	wantError(t, err, ErrConflict)
	other := register(t, s, "album-owner")
	_, err = s.CollectAlbum(other, "same", AlbumInput{Revision: 1, Cards: []AlbumCard{collectCard(t, s, other, v)}})
	check(t, err)
}

func TestAlbumCollectAtomicRewards(t *testing.T) {
	cfg := AlbumConfig{Rules: []AlbumRule{{Key: "first", Kind: "first", Count: 1, Enabled: true,
		Rewards: []AlbumReward{{Kind: "vouchers", Amount: 10}, {Kind: "item", ID: FilmItem, Amount: 1}, {Kind: "card", ID: 103, Level: 2, Amount: 1}}}}}
	s, owner := collectFixture(t, cfg)
	in := AlbumInput{Revision: 1, Cards: []AlbumCard{collectCard(t, s, owner, labVersion(t, s, cards.Orange))}}
	fail := func(want error) {
		t.Helper()
		before := snapshot(t, s, owner)
		r, err := s.CollectAlbum(owner, "retry", in)
		wantError(t, err, want)
		if !reflect.DeepEqual(r, AlbumReceipt{}) || !reflect.DeepEqual(before, snapshot(t, s, owner)) || len(walletEntries(t, s.db, owner)) != 0 || len(batchMessages(t, s, owner)) != 0 {
			t.Fatal("failed collection changed assets, messages or ledger")
		}
		for _, model := range []any{&gameAlbumProgress{}, &gameAlbumReceipt{}} {
			var n int64
			check(t, s.db.Model(model).Where("owner_id=?", owner).Count(&n).Error)
			if n != 0 {
				t.Fatalf("failed collection wrote %T", model)
			}
		}
	}
	check(t, s.db.Model(&gameAccount{ID: owner}).Update("vouchers", walletMaxBalance-9).Error)
	fail(ErrWalletFull)
	check(t, s.db.Model(&gameAccount{ID: owner}).Update("vouchers", 0).Error)
	check(t, s.db.Exec("CREATE TRIGGER reject_receipt BEFORE INSERT ON game_album_receipts BEGIN SELECT RAISE(ABORT, 'receipt'); END").Error)
	fail(errInternal)
	check(t, s.db.Exec("DROP TRIGGER reject_receipt").Error)
	cfg.Revision = 1
	cfg.Rules[0].Rewards[2] = AlbumReward{Kind: "random_item", Amount: 1}
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: 1, Data: cfg}).Error)
	fail(ErrPoolUnavailable)
	cfg.Rules[0].Rewards[2] = AlbumReward{Kind: "random_card", Amount: 1, Quality: int(cards.Veteran), Level: 1}
	check(t, s.db.Save(&gameAlbumConfig{ID: 1, Revision: 1, Data: cfg}).Error)
	check(t, s.db.Model(&gameVersion{}).Where("quality=?", cards.Veteran).Update("tombstoned", true).Error)
	fail(ErrPoolUnavailable)
}

func TestAlbumCollectEventWindows(t *testing.T) {
	const start = 1800000000
	event := AlbumRule{Kind: "event", Key: "week1", Enabled: true, Start: start, End: start + 10, Quality: 3, Count: 2, Rewards: []AlbumReward{{Kind: "vouchers", Amount: 1}}}
	next := event
	next.Key, next.Start, next.End, next.Count = "week2", event.End, event.End+10, 1
	s, owner := collectFixture(t, AlbumConfig{Rules: []AlbumRule{event, next}})
	orange, veteran := labVersion(t, s, cards.Orange), labVersion(t, s, cards.Veteran)
	for i, tc := range []struct{ offset, week1, week2, payouts int }{
		{-1, 0, 0, 0}, {0, 1, 0, 0}, {9, 2, 0, 1}, {10, 2, 1, 1}, {11, 2, 2, 0}, {20, 2, 2, 0},
	} {
		now := time.Unix(start+int64(tc.offset), 0)
		service := New(s.db.Session(&gorm.Session{NowFunc: func() time.Time { return now }}), false)
		in := AlbumInput{Revision: 1, Sequence: uint64(i), Cards: []AlbumCard{collectCard(t, s, owner, orange), collectCard(t, s, owner, veteran)}}
		r, err := service.CollectAlbum(owner, fmt.Sprint(i), in)
		check(t, err)
		p, err := loadAlbumProgress(s.db, owner)
		check(t, err)
		if r.CreatedAt != now.Unix() || p.Events[event.Key] != tc.week1 || p.Events[next.Key] != tc.week2 || len(r.Rewards) != tc.payouts || p.Counts[orange] != i+1 || p.Counts[veteran] != i+1 {
			t.Fatalf("offset %d: %+v, %+v", tc.offset, r, p)
		}
	}
}
