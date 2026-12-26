package game

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"football/internal/cards"
)

func labVersion(t *testing.T, s *Service, q cards.Quality) uint64 {
	t.Helper()
	var v gameVersion
	check(t, activeCatalogVersions(s.db).Where("v.quality=? AND p.version_id IS NOT NULL AND (b.version_id IS NULL OR b.tombstoned=false)", q).Take(&v).Error)
	return v.ID
}

func labMaterials(t *testing.T, s *Service, id uint64, q cards.Quality) (Action, []gameCard) {
	t.Helper()
	version := labVersion(t, s, q)
	batch := make([]gameCard, 5)
	for i := range batch {
		batch[i] = gameCard{OwnerID: id, VersionID: version, Level: 9 - i, Experience: 29000 - i*1000}
	}
	check(t, s.db.Create(&batch).Error)
	return growthAction(t, fmt.Sprintf(`{"kind":"fuse","card_ids":[%d,%d,%d,%d,%d],"card_states":[250005,260006,270007,280008,290009]}`, batch[4].ID, batch[3].ID, batch[2].ID, batch[1].ID, batch[0].ID)), batch
}

func TestLabStaleFusion(t *testing.T) {
	s, id, _ := demoAccount(t)
	other := New(s.db, false)
	other.roll = func() (int, error) { return 0, nil }
	check(t, s.db.Model(&gameAccount{}).Where("id=?", id).Update("coins", 1000).Error)
	for _, kind := range []string{"card_max", "enhance"} {
		a, batch := labMaterials(t, s, id, cards.Green)
		c := batch[4]
		if kind == "card_max" {
			apply(t, other, id, kind, Action{Kind: kind, CardID: c.ID, ExpectedLevel: 26, ExpectedCost: 1000})
		} else {
			material := gameCard{OwnerID: id, VersionID: c.VersionID, Level: 1}
			check(t, s.db.Create(&material).Error)
			apply(t, other, id, kind, Action{Kind: kind, CardID: c.ID, MaterialID: material.ID, ExpectedLevel: c.Level})
		}
		_, err := s.Apply(id, "old-"+kind, a)
		wantError(t, err, ErrConflict)
		var n int64
		check(t, s.db.Model(&gameCard{}).Where("id IN ?", a.CardIDs[:]).Count(&n).Error)
		if n != 5 {
			t.Fatal("stale confirmation consumed materials")
		}
		check(t, s.db.Take(&c).Error)
		fresh := a
		fresh.CardStates[0] = c.Experience*10 + c.Level
		apply(t, s, id, "fresh-"+kind, fresh)
		_, err = s.Apply(id, "fresh-"+kind, a)
		wantError(t, err, ErrConflict)
	}
}

func TestLabMaxPrices(t *testing.T) {
	s, id, x := demoAccount(t)
	for quality, cost := range map[cards.Quality]int64{1: 1000, 7: 2000, 2: 5000, 3: 10000, 4: 20000, 5: 30000, 6: 50000, 8: 80000} {
		c := gameCard{OwnerID: id, VersionID: labVersion(t, s, quality), Level: 9, Experience: 28999}
		twin := c
		check(t, s.db.Create(&c).Error)
		check(t, s.db.Create(&twin).Error)
		check(t, s.db.Model(&gameAccount{}).Where("id=?", id).Update("coins", cost).Error)
		a := growthAction(t, fmt.Sprintf(`{"kind":"card_max","card_id":%d,"expected_level":29,"expected_cost":%d}`, c.ID, cost))
		key := fmt.Sprint(quality)
		r := apply(t, s, id, key, a)
		if !r.Success || r.CardID != c.ID || r.Level != 30 || apply(t, New(s.db, false), id, key, a) != r {
			t.Fatal(r)
		}
		if _, err := s.Apply(id, "again", a); err == nil {
			t.Fatal("max card charged")
		}
		check(t, s.db.Take(&c).Error)
		check(t, s.db.Take(&twin).Error)
		w, err := s.Wallet(id, "coins", "expense", 1, 1)
		check(t, err)
		if c.Experience != 29000 || c.Level != 9 || twin.Experience != 28999 || w.Balances.Coins != 0 || len(w.Items) != 1 || w.Items[0].Source != "card_max" || w.Items[0].Delta != -cost || w.Items[0].BalanceAfter != 0 {
			t.Fatal(c, twin, w)
		}
	}
	y := snapshot(t, s, id)
	for i, p := range x.Players {
		if y.Players[i].Experience != p.Experience {
			t.Fatal("player changed")
		}
	}
}

func TestLabFusion(t *testing.T) {
	s, id, x := demoAccount(t)
	for from, to := range map[cards.Quality]cards.Quality{1: 7, 7: 2, 2: 3} {
		a, batch := labMaterials(t, s, id, from)
		key := fmt.Sprint(from)
		r := apply(t, s, id, key, a)
		if !r.Success || r.Level != 1 || r.CardID == 0 || apply(t, New(s.db, false), id, key, a) != r {
			t.Fatal(r)
		}
		var c gameCard
		check(t, s.db.Take(&c, r.CardID).Error)
		var v gameVersion
		check(t, s.db.Take(&v, c.VersionID).Error)
		if c.OwnerID != id || c.Experience != 0 || c.Level != 1 || v.Quality != to || v.Tombstoned {
			t.Fatal(c, v)
		}
		var n int64
		check(t, s.db.Model(&gameCard{}).Where("id BETWEEN ? AND ?", batch[0].ID, batch[4].ID).Count(&n).Error)
		if n != 0 {
			t.Fatal("materials remain")
		}
	}
	y := snapshot(t, s, id)
	if len(y.Cards) != len(x.Cards)+3 || y.Wallet.Coins != x.Wallet.Coins {
		t.Fatal("incorrect inventory")
	}
}

func TestLabRejectionsAndRollback(t *testing.T) {
	s, id, _ := demoAccount(t)
	fuse, batch := labMaterials(t, s, id, cards.Green)
	c := batch[4]
	maxCard := growthAction(t, fmt.Sprintf(`{"kind":"card_max","card_id":%d,"expected_level":26,"expected_cost":1000}`, c.ID))
	reject := func(a Action, want error) { t.Helper(); _, err := s.Apply(id, "retry", a); wantError(t, err, want) }
	reject(maxCard, ErrInsufficientBalance)
	reject(Action{Kind: "use", CardID: c.ID, ExpectedCost: 1}, ErrInvalid)
	reject(Action{Kind: "use", CardID: c.ID, CardIDs: fuse.CardIDs}, ErrInvalid)
	reject(Action{Kind: "use", CardID: c.ID, CardStates: fuse.CardStates}, ErrInvalid)
	reject(Action{Kind: "fuse", CardIDs: fuse.CardIDs}, ErrInvalid)
	badState := fuse
	badState.CardStates[0] = 10
	reject(badState, ErrInvalid)
	swapped := fuse
	swapped.CardStates[0], swapped.CardStates[1] = swapped.CardStates[1], swapped.CardStates[0]
	reject(swapped, ErrConflict)
	duplicate := fuse
	duplicate.CardIDs[4] = duplicate.CardIDs[0]
	reject(duplicate, ErrInvalid)
	extra := fuse
	extra.CardID = c.ID
	reject(extra, ErrInvalid)
	extra = maxCard
	extra.Item = 1
	reject(extra, ErrInvalid)
	check(t, s.db.Model(&gameAccount{}).Where("id=?", id).Update("coins", 1000).Error)
	stale := maxCard
	stale.ExpectedLevel--
	reject(stale, ErrConflict)
	for field, value := range map[string]any{"locked": true, "player_id": 1, "owner_id": id + 1} {
		check(t, s.db.Model(&gameCard{}).Where("id=?", c.ID).Update(field, value).Error)
		reject(fuse, ErrInvalid)
		reject(maxCard, ErrInvalid)
		check(t, s.db.Save(&c).Error)
	}
	l := Listing{SellerID: id, Product: Product{Asset: Asset{Kind: "card", InstanceID: c.ID}}, Status: "active", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}
	check(t, s.db.Create(&l).Error)
	reject(fuse, ErrInvalid)
	reject(maxCard, ErrInvalid)
	check(t, s.db.Delete(&l).Error)
	check(t, s.db.Model(&gameCard{}).Where("id=?", c.ID).Update("version_id", labVersion(t, s, cards.Blue)).Error)
	reject(fuse, ErrInvalid)
	reject(maxCard, ErrConflict)
	check(t, s.db.Save(&c).Error)
	orange, _ := labMaterials(t, s, id, cards.Orange)
	reject(orange, ErrInvalid)
	check(t, s.db.Exec(`CREATE TRIGGER fail_log BEFORE INSERT ON game_logs BEGIN SELECT RAISE(ABORT,'log'); END`).Error)
	reject(fuse, errInternal)
	reject(maxCard, errInternal)
	check(t, s.db.Exec(`DROP TRIGGER fail_log`).Error)
	check(t, s.db.Model(&gameVersion{}).Where("quality=?", cards.Blue).Update("tombstoned", true).Error)
	reject(fuse, ErrPoolUnavailable)
	var n int64
	check(t, s.db.Model(&gameCard{}).Where("id>=?", batch[0].ID).Count(&n).Error)
	w, err := s.Wallet(id, "coins", "expense", 1, 10)
	check(t, err)
	if n != 10 || w.Total != 0 || w.Balances.Coins != 1000 {
		t.Fatal(n, w)
	}
	apply(t, s, id, "retry", maxCard)
}

func TestLabConcurrentApply(t *testing.T) {
	s, id, x := demoAccount(t)
	check(t, s.db.Model(&gameAccount{}).Where("id=?", id).Update("coins", 2000).Error)
	c := gameCard{OwnerID: id, VersionID: labVersion(t, s, cards.Green), Level: 1}
	check(t, s.db.Create(&c).Error)
	fuse, _ := labMaterials(t, s, id, cards.Green)
	maxCard := Action{Kind: "card_max", CardID: c.ID, ExpectedCost: 1000, ExpectedLevel: 1}
	for _, a := range []Action{maxCard, fuse} {
		var wg sync.WaitGroup
		var results [4]Result
		var errs [4]error
		keys := [4]string{a.Kind, a.Kind, a.Kind + "2", a.Kind + "2"}
		for i, key := range keys {
			wg.Go(func() { results[i], errs[i] = s.Apply(id, key, a) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[2] == nil) {
			t.Fatal(a.Kind, errs)
		}
		for _, i := range []int{0, 2} {
			if errs[i] != nil {
				wantError(t, errs[i], ErrInvalid)
				wantError(t, errs[i+1], ErrInvalid)
				continue
			}
			check(t, errs[i+1])
			if results[i] != results[i+1] || !results[i].Success {
				t.Fatal(results)
			}
			_, err := s.Apply(id, keys[i], Action{Kind: "use", CardID: c.ID})
			wantError(t, err, ErrConflict)
		}
	}
	w, err := s.Wallet(id, "coins", "expense", 1, 10)
	check(t, err)
	if w.Total != 1 || w.Balances.Coins != 1000 || len(snapshot(t, s, id).Cards) != len(x.Cards)+2 {
		t.Fatal(w)
	}
	r := apply(t, s, id, "recruit", Action{Kind: "use", CardID: c.ID})
	var p gamePlayer
	check(t, s.db.Take(&p, r.PlayerID).Error)
	if p.Experience != 29000 {
		t.Fatal("recruit lost growth")
	}
}

func TestLabLegacyLog(t *testing.T) {
	s, id, _ := demoAccount(t)
	const old = `{"kind":"use","card_id":999,"player_id":0}`
	check(t, s.db.Exec(`INSERT INTO game_logs(owner_id,request_hash,action_data,result_data) VALUES(?,?,?,?)`, id, digest("legacy"), old, `{"kind":"use","success":true,"player_id":42}`).Error)
	a := Action{Kind: "use", CardID: 999}
	data, err := json.Marshal(a)
	check(t, err)
	if string(data) != old || apply(t, s, id, "legacy", a).PlayerID != 42 {
		t.Fatal(string(data))
	}
	const oldFuse = `{"kind":"fuse","card_ids":[1,2,3,4,5],"player_id":0}`
	check(t, s.db.Exec(`INSERT INTO game_logs(owner_id,request_hash,action_data,result_data) VALUES(?,?,?,?)`, id, digest("legacy-fuse"), oldFuse, `{"kind":"fuse","success":true,"card_id":99,"level":1}`).Error)
	if apply(t, s, id, "legacy-fuse", growthAction(t, oldFuse)).CardID != 99 {
		t.Fatal("legacy fusion replay")
	}
}
