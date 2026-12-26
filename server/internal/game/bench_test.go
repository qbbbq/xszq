package game

import "testing"

func TestBenchLegacyAndConcurrency(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-old")
	check(t, db.Delete(&gameBenchSeat{}, owner).Error)
	for range 12 {
		check(t, db.Create(&gamePlayer{OwnerID: owner, VersionID: 105}).Error)
	}
	check(t, Migrate(db))
	before := snapshot(t, s, owner)
	if before.BenchCapacity.Used != 12 || before.BenchCapacity.Capacity != 12 {
		t.Fatal(before.BenchCapacity)
	}
	_, err := s.Apply(owner, "full", Action{Kind: "use", CardID: before.Cards[0].ID})
	wantError(t, err, ErrBenchFull)
	_, err = s.AdjustWallet(owner, "admin", "credit-old", WalletAdjustment{"vouchers", "grant", 600, "credit"})
	check(t, err)
	done := make(chan error, 2)
	for _, key := range []string{"one", "two"} {
		go func() {
			_, e := s.Apply(owner, key, Action{Kind: "expand_bench", Revision: 1, Capacity: 12})
			done <- e
		}()
	}
	a, b := <-done, <-done
	if !(a == nil && b == ErrConflict || b == nil && a == ErrConflict) {
		t.Fatal(a, b)
	}
	after := snapshot(t, s, owner)
	if after.Wallet.Vouchers != 400 || after.BenchCapacity.Capacity != 13 || len(before.Cards) != len(after.Cards) {
		t.Fatal(after.BenchCapacity, after.Wallet)
	}
	var entries []gameWalletEntry
	check(t, db.Where("owner_id=? AND source=?", owner, "bench_expand").Find(&entries).Error)
	if len(entries) != 1 || entries[0].Delta != -200 || entries[0].BalanceAfter != 400 {
		t.Fatal(entries)
	}
}

func TestBenchPurchase(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-buy")
	state := snapshot(t, s, owner).BenchCapacity
	if state.Capacity != 10 || state.Used != 0 || state.Price != 200 || state.Maximum != 50 || state.Step != 1 {
		t.Fatal(state)
	}
	action := Action{Kind: "expand_bench", Revision: state.Revision, Capacity: 10}
	_, err := s.Apply(owner, "poor", action)
	wantError(t, err, ErrInsufficientBalance)
	_, err = s.AdjustWallet(owner, "admin", "bench-credit", WalletAdjustment{"vouchers", "grant", 600, "credit"})
	check(t, err)
	for range 2 {
		_, err = s.Apply(owner, "buy", action)
		check(t, err)
	}
	_, err = s.Apply(owner, "stale", action)
	wantError(t, err, ErrConflict)
	x := snapshot(t, s, owner)
	if x.Wallet.Vouchers != 400 || x.BenchCapacity.Capacity != 11 {
		t.Fatal(x.BenchCapacity, x.Wallet)
	}
	rules, err := s.BenchRules()
	check(t, err)
	rules.Initial = 15
	rules.Price = 300
	updated, err := s.SaveBenchRules(rules)
	check(t, err)
	_, err = s.SaveBenchRules(rules)
	wantError(t, err, ErrConflict)
	updated.Initial = 5
	updated.Maximum = 12
	_, err = s.SaveBenchRules(updated)
	check(t, err)
	check(t, Migrate(db))
	if got := snapshot(t, s, owner).BenchCapacity.Capacity; got != 16 {
		t.Fatal(got)
	}
}

func TestBenchReturnUse(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-use")
	p := gamePlayer{OwnerID: owner, VersionID: 105, Experience: 19600}
	check(t, db.Create(&p).Error)
	a := Action{Kind: "return_player", PlayerID: p.ID}
	r, err := s.Apply(owner, "back", a)
	check(t, err)
	again, err := s.Apply(owner, "back", a)
	check(t, err)
	if again.CardID != r.CardID {
		t.Fatal(again)
	}
	x := snapshot(t, s, owner)
	c := x.Cards[len(x.Cards)-1]
	if c.ID != r.CardID || c.GrowthLevel != 20 || c.Experience != 19600 {
		t.Fatal(c)
	}
	r, err = s.Apply(owner, "use", Action{Kind: "use", CardID: c.ID})
	check(t, err)
	var got gamePlayer
	check(t, db.First(&got, r.PlayerID).Error)
	if got.Experience != 19600 {
		t.Fatal(got)
	}
}
