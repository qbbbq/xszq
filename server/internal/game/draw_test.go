package game

import (
	"fmt"
	"reflect"
	"testing"
)

func drawFixture(t *testing.T, balance int64) (*Service, uint64) {
	t.Helper()
	s := New(database(t), false)
	id := register(t, s, "drawone")
	check(t, s.db.Model(&gameAccount{}).Where("id=?", id).Update("vouchers", balance).Error)
	return s, id
}

func TestDrawSingle(t *testing.T) {
	s, id := drawFixture(t, 3000)
	db := s.db
	before := snapshot(t, s, id)
	in := DrawInput{Op: "single", Pool: "orange", Revision: 1}
	r, err := s.Draw(id, "pay", in)
	check(t, err)
	again, err := s.Draw(id, "pay", in)
	check(t, err)
	mid := snapshot(t, s, id)
	if !reflect.DeepEqual(r, again) || r.Backs != 5 || len(r.Cards) != 0 || mid.Wallet.Vouchers != 2900 || len(mid.Cards) != len(before.Cards) {
		t.Fatal(r)
	}
	var rows []gameDrawCandidate
	check(t, db.Order("slot").Find(&rows).Error)
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	for _, bad := range []DrawInput{{Op: "single", Pool: "veteran", Revision: 1}, {Op: "ten", Pool: "orange", Revision: 1}, {Op: "single", Pool: "orange", Revision: 2}} {
		for _, key := range []string{"pay", "other"} {
			_, err := s.Draw(id, key, bad)
			wantError(t, err, ErrConflict)
		}
	}
	c, err := s.DrawConfig("orange")
	check(t, err)
	c.Enabled = false
	c.SinglePrice = 130
	_, err = s.PublishDraw("ops", c)
	check(t, err)
	check(t, Migrate(db))
	s = New(db, false)
	state, err := s.DrawState(id)
	check(t, err)
	if state.Pending == nil || state.Pending.RoundID != r.RoundID || state.Pending.Revision != 1 || state.Pending.Pool != "orange" || state.Pending.Backs != 5 || state.Result != nil {
		t.Fatal(state)
	}
	slot := 2
	in.Op = "choose"
	in.RoundID = r.RoundID
	in.Slot = &slot
	other := register(t, s, "drawother")
	_, err = s.Draw(other, "pick", in)
	wantError(t, err, ErrConflict)
	target := rows[slot].VersionID
	// The random pick may also have a shop offer. Test only the pending reference here.
	check(t, db.Model(&ShopProduct{}).Where("version_id=?", target).Update("enabled", false).Error)
	v, err := s.CatalogPlayer(target)
	check(t, err)
	_, err = s.UpdateCatalogPlayer(target, v.PlayerFields)
	wantError(t, err, ErrProtected)
	out, err := s.Draw(id, "pick", in)
	check(t, err)
	after := snapshot(t, s, id)
	if len(out.Cards) != 1 || out.Cards[0].Slot != 2 || out.Cards[0].VersionID != target || len(after.Cards) != len(before.Cards)+1 || after.Wallet.Vouchers != 2900 {
		t.Fatal(out)
	}
	_, err = s.UpdateCatalogPlayer(target, v.PlayerFields)
	check(t, err)
	again, err = s.Draw(id, "pick", in)
	check(t, err)
	if !reflect.DeepEqual(again, out) {
		t.Fatal(again)
	}
	slot = 3
	_, err = s.Draw(id, "pick", in)
	wantError(t, err, ErrConflict)
	state, err = s.DrawState(id)
	check(t, err)
	if state.Pending != nil || state.Result == nil || !reflect.DeepEqual(state.Result.Cards, out.Cards) {
		t.Fatal(state)
	}
	in.Op = "shown"
	in.Slot = nil
	ack, err := s.Draw(id, "ack", in)
	check(t, err)
	if !ack.Shown {
		t.Fatal(ack)
	}
	state, err = s.DrawState(id)
	check(t, err)
	if state.Result != nil {
		t.Fatal(state)
	}
}

func TestDrawPaymentFence(t *testing.T) {
	s, id := drawFixture(t, 10000)
	before := snapshot(t, s, id)
	start := make(chan struct{})
	errs := make(chan error, 2)
	in := DrawInput{Op: "ten", Pool: "orange", Revision: 1}
	for _, k := range []string{"phone", "desktop"} {
		go func() {
			<-start
			_, err := New(s.db, false).Draw(id, k, in)
			errs <- err
		}()
	}
	close(start)
	a, b := <-errs, <-errs
	if a != nil {
		a, b = b, a
	}
	check(t, a)
	wantError(t, b, ErrConflict)
	state, err := s.DrawState(id)
	check(t, err)
	if state.Result == nil || state.Vouchers != 9000 || len(snapshot(t, s, id).Cards) != len(before.Cards)+10 {
		t.Fatal("concurrent charges", state)
	}
	_, err = s.Draw(id, "shown", DrawInput{Op: "shown", Pool: "orange", Revision: 1, RoundID: state.Result.RoundID})
	check(t, err)
	in.Pool = "veteran"
	_, err = s.Draw(id, "late", in)
	wantError(t, err, ErrConflict)
}

func TestDrawRace(t *testing.T) {
	s, id := drawFixture(t, 1100)
	in := DrawInput{Op: "single", Pool: "orange", Revision: 1}
	race := func(a, b DrawInput, k1, k2 string, want error) {
		t.Helper()
		start := make(chan struct{})
		errs := make(chan error, 2)
		run := func(k string, i DrawInput) { <-start; _, err := New(s.db, false).Draw(id, k, i); errs <- err }
		go run(k1, a)
		go run(k2, b)
		close(start)
		e, f := <-errs, <-errs
		if e != nil {
			e, f = f, e
		}
		check(t, e)
		wantError(t, f, want)
	}
	race(in, in, "same", "same", nil)
	state, err := s.DrawState(id)
	check(t, err)
	if state.Pending == nil {
		t.Fatal(state)
	}
	a, b := 0, 4
	in.Op = "choose"
	in.RoundID = state.Pending.RoundID
	in.Slot = &a
	second := in
	second.Slot = &b
	race(in, second, "a", "b", ErrConflict)
	ten := DrawInput{Op: "ten", Pool: "orange", Revision: 1, LastRoundID: state.Pending.RoundID}
	race(ten, ten, "ten1", "ten2", ErrConflict)
	state, err = s.DrawState(id)
	check(t, err)
	ten.LastRoundID = state.LastRoundID
	_, err = s.Draw(id, "empty", ten)
	wantError(t, err, ErrInsufficientBalance)
	var n int64
	check(t, s.db.Model(&gameDrawAward{}).Count(&n).Error)
	if n != 11 || snapshot(t, s, id).Wallet.Vouchers != 0 {
		t.Fatal(n)
	}
}

func TestDrawCrossPoolRace(t *testing.T) {
	s, id := drawFixture(t, 3000)
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, pool := range []string{"orange", "veteran"} {
		go func() {
			<-start
			_, err := s.Draw(id, pool, DrawInput{Op: "single", Pool: pool, Revision: 1})
			errs <- err
		}()
	}
	close(start)
	a, b := <-errs, <-errs
	if a != nil {
		a, b = b, a
	}
	check(t, a)
	wantError(t, b, ErrConflict)
	state, err := s.DrawState(id)
	check(t, err)
	if state.Pending == nil {
		t.Fatal(state)
	}
	pool := state.Pending.Pool
	cost := int64(100)
	if pool == "veteran" {
		cost = 200
	}
	if state.Vouchers != 3000-cost {
		t.Fatal(state)
	}
	other := register(t, s, "otherdraw")
	check(t, s.db.Model(&gameAccount{}).Where("id=?", other).Update("vouchers", 3000).Error)
	second, err := s.Draw(other, pool, DrawInput{Op: "single", Pool: pool, Revision: 1})
	check(t, err)
	if second.RoundID == state.Pending.RoundID {
		t.Fatal("cross-account replay")
	}
}

func TestDrawStars(t *testing.T) {
	s, id := drawFixture(t, 3000)
	for _, key := range []string{"orange", "veteran"} {
		c, err := s.DrawConfig(key)
		check(t, err)
		for i := range c.Bands {
			c.Bands[i].BP = 0
		}
		if key == "orange" {
			c.Specials[0].BP = 10000
			c.Specials[1].BP = 0
		} else {
			c.Bands[3].BP = 10000
		}
		c, err = s.PublishDraw("ops", c)
		check(t, err)
		state, err := s.DrawState(id)
		check(t, err)
		out, err := s.Draw(id, key, DrawInput{Op: "ten", Pool: key, Revision: c.Revision, LastRoundID: state.LastRoundID})
		check(t, err)
		for _, v := range out.Cards {
			if key == "orange" && (!v.Star || v.VersionID != 103) || key == "veteran" && (v.Star || v.Rating < 95) {
				t.Fatal(v)
			}
		}
	}
}

func TestDrawRollback(t *testing.T) {
	s, id := drawFixture(t, 5000)
	db := s.db
	fail := func(in DrawInput, table, when string) {
		t.Helper()
		x := snapshot(t, s, id)
		w := walletEntries(t, db, id)
		counts := func() []int64 {
			var out []int64
			for _, m := range []any{&gameMessage{}, &gameDrawRound{}, &gameDrawReceipt{}, &gameDrawAward{}, &gameDrawCandidate{}} {
				var n int64
				check(t, db.Model(m).Count(&n).Error)
				out = append(out, n)
			}
			return out
		}
		before := counts()
		check(t, db.Exec("CREATE TRIGGER fail_draw BEFORE INSERT ON "+table+" "+when+" BEGIN SELECT RAISE(ABORT,'stop'); END").Error)
		if _, err := s.Draw(id, in.Op, in); err == nil {
			t.Fatal("did not abort")
		}
		check(t, db.Exec("DROP TRIGGER fail_draw").Error)
		if !reflect.DeepEqual(before, counts()) || !reflect.DeepEqual(x, snapshot(t, s, id)) || !reflect.DeepEqual(w, walletEntries(t, db, id)) {
			t.Fatal("partial write", in)
		}
	}
	in := DrawInput{Op: "ten", Pool: "veteran", Revision: 1}
	fail(in, "game_cards", fmt.Sprintf("WHEN (SELECT COUNT(*) FROM game_cards WHERE owner_id=%d)=%d", id, len(snapshot(t, s, id).Cards)+5))
	r, err := s.Draw(id, "ten", in)
	check(t, err)
	if len(r.Cards) != 10 {
		t.Fatal(r)
	}
	in.Op = "single"
	in.LastRoundID = r.RoundID
	fail(in, "game_draw_candidates", "")
	r, err = s.Draw(id, "single", in)
	check(t, err)
	slot := 0
	in.Op = "choose"
	in.LastRoundID = 0
	in.Slot = &slot
	in.RoundID = r.RoundID
	fail(in, "game_cards", "")
	_, err = s.Draw(id, "choose", in)
	check(t, err)
	if snapshot(t, s, id).Wallet.Vouchers != 2800 {
		t.Fatal("wrong charge")
	}
}

func TestDrawTen(t *testing.T) {
	s, id := drawFixture(t, 1000)
	c, err := s.DrawConfig("orange")
	check(t, err)
	for i := range c.Bands {
		c.Bands[i].BP = 0
	}
	c.Specials[0].BP = 0
	c.Specials[1].BP = 10000
	c, err = s.PublishDraw("ops", c)
	check(t, err)
	in := DrawInput{Op: "ten", Pool: "orange", Revision: 1}
	_, err = s.Draw(id, "ten", in)
	wantError(t, err, ErrConflict)
	in.Revision = c.Revision
	out, err := s.Draw(id, "ten", in)
	check(t, err)
	again, err := s.Draw(id, "ten", in)
	check(t, err)
	if !reflect.DeepEqual(again, out) || len(out.Cards) != 10 {
		t.Fatal(out)
	}
	seen := map[uint64]bool{}
	for i, c := range out.Cards {
		if c.Slot != i || !c.Star || c.VersionID != drawCR || c.Level != 1 || c.GrowthLevel != 1 || c.Experience != 0 || c.CardID == 0 || seen[c.CardID] {
			t.Fatal(c)
		}
		seen[c.CardID] = true
	}
	x := snapshot(t, s, id)
	for _, card := range x.Cards {
		if seen[card.ID] {
			if card.VersionID != drawCR || card.Level != 1 || card.Experience != 0 || card.GrowthLevel != 1 {
				t.Fatal(card)
			}
			delete(seen, card.ID)
		}
	}
	if len(seen) != 0 || x.Wallet.Vouchers != 0 {
		t.Fatal(seen)
	}
}

func TestDrawUnavailable(t *testing.T) {
	s, id := drawFixture(t, 2000)
	before := walletEntries(t, s.db, id)
	check(t, s.db.Model(&gameVersionProfile{}).Where("version_id=?", 103).Update("rating", 93).Error)
	state, err := s.DrawState(id)
	check(t, err)
	if state.Pools[0].Enabled || !state.Pools[1].Enabled {
		t.Fatal(state.Pools)
	}
	in := DrawInput{Op: "single", Pool: "orange", Revision: 1}
	_, err = s.Draw(id, "bad", in)
	wantError(t, err, ErrPoolUnavailable)
	c, err := s.DrawConfig("orange")
	check(t, err)
	c.Enabled = false
	c, err = s.PublishDraw("ops", c)
	check(t, err)
	in.Revision = c.Revision
	_, err = s.Draw(id, "off", in)
	wantError(t, err, ErrConflict)
	if !reflect.DeepEqual(before, walletEntries(t, s.db, id)) || snapshot(t, s, id).Wallet.Vouchers != 2000 {
		t.Fatal("invalid pool debited")
	}
}
