package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func demoAccount(t *testing.T) (*Service, uint64, Snapshot) {
	t.Helper()
	s := New(database(t), true)
	owner := register(t, s, "alice")
	return s, owner, snapshot(t, s, owner)
}

func apply(t *testing.T, s *Service, owner uint64, key string, a Action) Result {
	t.Helper()
	r, err := s.Apply(owner, key, a)
	check(t, err)
	if r.Kind != a.Kind {
		t.Fatalf("unexpected result: %+v", r)
	}
	return r
}

func TestPlayerAndCardLifecycle(t *testing.T) {
	s, owner, x := demoAccount(t)
	c := x.Cards
	use := Action{Kind: "use", CardID: c[0].ID}
	r := apply(t, s, owner, "create", use)
	if r.PlayerID == 0 || !r.Success || apply(t, New(s.db, false), owner, "create", use) != r {
		t.Fatal("use replay", r)
	}
	y := snapshot(t, s, owner)
	p := y.Players[len(y.Players)-1]
	if len(y.Players) != 8 || p.ID != r.PlayerID || p.VersionID != c[0].VersionID || p.Starter || len(y.Cards) != len(c)-1 || y.Cards[0].ID == c[0].ID {
		t.Fatal("use did not convert one card")
	}
	_, err := s.Apply(owner, "create", Action{Kind: "use", CardID: c[1].ID})
	wantError(t, err, ErrConflict)
	_, err = s.Apply(owner, "wrong", Action{Kind: "equip", CardID: c[len(c)-1].ID, PlayerID: p.ID})
	wantError(t, err, ErrInvalid)
	equip := Action{Kind: "equip", CardID: c[1].ID, PlayerID: p.ID}
	apply(t, s, owner, "wear", equip)
	y = snapshot(t, s, owner)
	if y.Cards[0].PlayerID == nil || *y.Cards[0].PlayerID != p.ID {
		t.Fatal("missing equipment link")
	}
	for i, bad := range []Action{equip, {Kind: "equip", PlayerID: p.ID, CardID: c[2].ID}, {Kind: "dismantle", CardID: c[1].ID}, {Kind: "use", CardID: c[1].ID}, {Kind: "enhance", CardID: c[2].ID, MaterialID: c[1].ID, ExpectedLevel: 1}, {Kind: "unequip", CardID: c[2].ID, PlayerID: p.ID}} {
		_, err := s.Apply(owner, fmt.Sprint(i), bad)
		wantError(t, err, ErrInvalid)
	}
	if !reflect.DeepEqual(y, snapshot(t, s, owner)) {
		t.Fatal("rejected action changed assets")
	}
	apply(t, s, owner, "remove", Action{Kind: "unequip", PlayerID: p.ID})
	if snapshot(t, s, owner).Cards[0].PlayerID != nil {
		t.Fatal("still equipped")
	}
	d := Action{Kind: "dismantle", CardID: c[1].ID, ExpectedLevel: 1}
	gain := apply(t, s, owner, "sell", d)
	if gain.CoinsGained <= 0 || apply(t, s, owner, "sell", d) != gain {
		t.Fatal("invalid dismantle replay")
	}
	y = snapshot(t, s, owner)
	if y.Wallet.Coins != gain.CoinsGained || len(y.Cards) != len(c)-2 || len(y.Players) != 8 {
		t.Fatal("dismantle altered player or credited twice")
	}
}

func TestUnifiedVersionCardLifecycle(t *testing.T) {
	s, owner, x := demoAccount(t)
	const id = 1000001
	for _, c := range x.Cards {
		if c.VersionID >= 1000001 {
			t.Fatal("automatic catalog grant")
		}
	}
	cards := []gameCard{{OwnerID: owner, VersionID: id, Level: 1}, {OwnerID: owner, VersionID: id, Level: 1}, {OwnerID: owner, VersionID: id, Level: 1}, {OwnerID: owner, VersionID: id + 1, Level: 1}}
	check(t, s.db.Create(&cards).Error)
	p := apply(t, s, owner, "new", Action{Kind: "use", CardID: cards[0].ID})
	for _, bad := range []Action{{Kind: "equip", CardID: cards[3].ID, PlayerID: p.PlayerID}, {Kind: "enhance", CardID: cards[1].ID, MaterialID: cards[3].ID, ExpectedLevel: 1}} {
		_, err := s.Apply(owner, "wrong", bad)
		wantError(t, err, ErrInvalid)
	}
	r := apply(t, s, owner, "enhance", Action{Kind: "enhance", CardID: cards[1].ID, MaterialID: cards[2].ID, ExpectedLevel: 1})
	if !r.Success || r.Level != 2 {
		t.Fatal(r)
	}
	apply(t, s, owner, "wear", Action{Kind: "equip", CardID: cards[1].ID, PlayerID: p.PlayerID})
	got := snapshot(t, s, owner).Players[len(x.Players)]
	if got.ID != p.PlayerID || got.VersionID != id || got.CardBonus == [5]int{} || got.SkillActive {
		t.Fatal(got)
	}
}

func TestOwnershipAndInvalidIDs(t *testing.T) {
	s, owner, x := demoAccount(t)
	other := register(t, s, "bob")
	y := snapshot(t, s, other)
	foreign := apply(t, s, other, "shared", Action{Kind: "use", CardID: y.Cards[0].ID})
	y = snapshot(t, s, other)
	local, remote := x.Cards[0].ID, y.Cards[0].ID
	for _, bad := range []Action{
		{}, {Kind: "use"}, {Kind: "equip", CardID: local}, {Kind: "unequip"}, {Kind: "enhance", CardID: local, ExpectedLevel: 1}, {Kind: "dismantle"},
		{Kind: "use", CardID: remote}, {Kind: "dismantle", CardID: remote}, {Kind: "equip", CardID: local, PlayerID: foreign.PlayerID},
		{Kind: "enhance", CardID: local, MaterialID: remote, ExpectedLevel: 1}, {Kind: "enhance", CardID: remote, MaterialID: local, ExpectedLevel: 1},
		{Kind: "enhance", CardID: local, MaterialID: local, ExpectedLevel: 1}, {Kind: "enhance", CardID: local, MaterialID: x.Cards[len(x.Cards)-1].ID, ExpectedLevel: 1},
		{Kind: "use", CardID: local, Film: true}, {Kind: "use", CardID: local, PlayerID: foreign.PlayerID},
	} {
		_, err := s.Apply(owner, "bad", bad)
		wantError(t, err, ErrInvalid)
	}
	a := Action{Kind: "use", CardID: local}
	for _, id := range []uint64{0, other + 1} {
		_, err := s.Apply(id, "key", a)
		wantError(t, err, ErrUnauthorized)
	}
	_, err := s.Apply(owner, " ", a)
	wantError(t, err, ErrInvalid)
	if !reflect.DeepEqual(x, snapshot(t, s, owner)) || !reflect.DeepEqual(y, snapshot(t, s, other)) {
		t.Fatal("invalid operations leaked across accounts")
	}
	apply(t, s, owner, "shared", a)
	check(t, s.db.Model(&gameCard{}).Where("id = ?", x.Cards[1].ID).Update("locked", true).Error)
	_, err = s.Apply(owner, "locked", Action{Kind: "dismantle", CardID: x.Cards[1].ID})
	wantError(t, err, ErrInvalid)
}

func TestSwapPlayers(t *testing.T) {
	s, owner, x := demoAccount(t)
	other := register(t, s, "bob")
	y := snapshot(t, s, other)
	bench := apply(t, s, owner, "use", Action{Kind: "use", CardID: x.Cards[0].ID}).PlayerID
	second := apply(t, s, owner, "second", Action{Kind: "use", CardID: x.Cards[1].ID}).PlayerID
	foreign := apply(t, s, other, "use", Action{Kind: "use", CardID: y.Cards[0].ID}).PlayerID
	x, y = snapshot(t, s, owner), snapshot(t, s, other)
	fw, gk := x.Players[6].ID, x.Players[0].ID
	card := x.Cards[0].ID
	for i, bad := range []Action{
		{Kind: "swap", PlayerID: bench}, {Kind: "swap", StarterID: fw},
		{Kind: "swap", PlayerID: fw, StarterID: fw},
		{Kind: "swap", PlayerID: bench, StarterID: gk},
		{Kind: "swap", PlayerID: fw, StarterID: bench},
		{Kind: "swap", PlayerID: bench, StarterID: second},
		{Kind: "swap", PlayerID: x.Players[1].ID, StarterID: x.Players[2].ID},
		{Kind: "swap", PlayerID: foreign, StarterID: fw},
		{Kind: "swap", PlayerID: bench, StarterID: y.Players[6].ID},
		{Kind: "swap", PlayerID: bench, StarterID: fw, CardID: card},
		{Kind: "swap", PlayerID: bench, StarterID: fw, MaterialID: card},
		{Kind: "swap", PlayerID: bench, StarterID: fw, Film: true},
		{Kind: "use", CardID: card, StarterID: fw},
		{Kind: "equip", CardID: card, PlayerID: bench, StarterID: fw},
		{Kind: "enhance", CardID: card, MaterialID: x.Cards[1].ID, StarterID: fw, ExpectedLevel: 1},
		{Kind: "dismantle", CardID: card, StarterID: fw},
	} {
		_, err := s.Apply(owner, fmt.Sprint(i), bad)
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: got %v, want ErrInvalid", bad, err)
		}
	}
	if !reflect.DeepEqual(x, snapshot(t, s, owner)) || !reflect.DeepEqual(y, snapshot(t, s, other)) {
		t.Fatal("invalid swap changed a team")
	}
	a := Action{Kind: "swap", PlayerID: bench, StarterID: fw}
	r := apply(t, s, owner, "swap", a)
	if !r.Success || r.PlayerID != bench || apply(t, New(s.db, false), owner, "swap", a) != r {
		t.Fatal("invalid swap replay", r)
	}
	apply(t, s, owner, "back", Action{Kind: "swap", PlayerID: fw, StarterID: bench})
	if !reflect.DeepEqual(x, snapshot(t, s, owner)) {
		t.Fatal("reverse swap did not restore the team")
	}
}

func TestEnhanceRequiresConfirmedLevel(t *testing.T) {
	s, owner, x := demoAccount(t)
	check(t, changeItem(s.db, owner, NormalItem, 2))
	main := x.Cards[0].ID
	apply(t, s, owner, "upgrade", Action{Kind: "enhance", CardID: main, Item: NormalItem, ExpectedLevel: 1})
	before := snapshot(t, s, owner)
	rolls := 0
	s.roll = func() (int, error) { rolls++; return 0, nil }
	for _, a := range []Action{
		{Kind: "enhance", CardID: main, Item: NormalItem, Film: true},
		{Kind: "enhance", CardID: main, MaterialID: x.Cards[1].ID, Film: true},
	} {
		for _, tc := range []struct {
			level int
			want  error
		}{{1, ErrConflict}, {9, ErrInvalid}, {0, ErrInvalid}} {
			a.ExpectedLevel = tc.level
			_, err := s.Apply(owner, fmt.Sprintf("reject-%d-%d", a.Item, tc.level), a)
			if err != tc.want {
				t.Errorf("%+v: got %v, want %v", a, err, tc.want)
			}
		}
	}
	if rolls != 0 || !reflect.DeepEqual(before, snapshot(t, s, owner)) {
		t.Fatal("rejected enhancement rolled or changed assets")
	}
}

func TestEnhancementAndFailureReplay(t *testing.T) {
	s, owner, x := demoAccount(t)
	rolls := 0
	s.roll = func() (int, error) { rolls++; return 9999, nil }
	a := Action{Kind: "enhance", CardID: x.Cards[0].ID, MaterialID: x.Cards[1].ID, Film: true, ExpectedLevel: 1}
	r := apply(t, s, owner, "first", a)
	y := snapshot(t, s, owner)
	if !r.Success || r.Level != 2 || !r.MaterialConsumed || r.FilmConsumed || y.Wallet != x.Wallet || y.Cards[0].Level != 2 || len(y.Cards) != len(x.Cards)-1 {
		t.Fatal("guaranteed upgrade", r)
	}
	_, err := s.Apply(owner, "use", Action{Kind: "use", CardID: a.CardID})
	wantError(t, err, ErrInvalid)
	a.MaterialID = x.Cards[2].ID
	a.ExpectedLevel = r.Level
	r = apply(t, s, owner, "protected", a)
	if r.Success || r.Level != 2 || r.MaterialConsumed || !r.FilmConsumed || apply(t, s, owner, "protected", a) != r || rolls != 2 {
		t.Fatal("protected replay", r, rolls)
	}
	y.Wallet.Films--
	y.Items[5].Available--
	if !reflect.DeepEqual(y, snapshot(t, s, owner)) {
		t.Fatal("protected failure must only consume one film")
	}
	a.Film = false
	_, err = s.Apply(owner, "protected", a)
	wantError(t, err, ErrConflict)
	r = apply(t, s, owner, "unprotected", a)
	z := snapshot(t, s, owner)
	if r.Success || r.Level != 2 || !r.MaterialConsumed || r.FilmConsumed || z.Wallet != y.Wallet || len(z.Cards) != len(y.Cards)-1 || z.Cards[1].ID == a.MaterialID {
		t.Fatal("unprotected failure", r)
	}
	var logs []gameLog
	check(t, s.db.Order("id").Find(&logs).Error)
	if len(logs) != 3 || logs[2].Result != r || logs[2].Action != a {
		t.Fatalf("wrong history: %+v", logs)
	}
}

func TestEnhancementLimits(t *testing.T) {
	s, owner, x := demoAccount(t)
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", owner).Update("films", 0).Error)
	a := Action{Kind: "enhance", CardID: x.Cards[0].ID, MaterialID: x.Cards[1].ID, Film: true, ExpectedLevel: 1}
	_, err := s.Apply(owner, "empty", a)
	wantError(t, err, ErrInvalid)
	s.roll = func() (int, error) { return 0, nil }
	a.Film = false
	prior := 10001
	for level := 1; level <= 8; level++ {
		a.MaterialID = x.Cards[level].ID
		a.ExpectedLevel = level
		r := apply(t, s, owner, fmt.Sprint(level), a)
		if !r.Success || r.Level != level+1 || r.Chance != x.EnhancementChances[level-1] || r.Chance <= 0 || r.Chance >= prior || (level == 1 && r.Chance != 10000) {
			t.Fatalf("+%d: %+v", level, r)
		}
		prior = r.Chance
	}
	a.MaterialID = x.Cards[9].ID
	_, err = s.Apply(owner, "stale-cap", a)
	wantError(t, err, ErrConflict)
	a.ExpectedLevel = 9
	_, err = s.Apply(owner, "cap", a)
	wantError(t, err, ErrInvalid)
	if snapshot(t, s, owner).Cards[0].Level != 9 {
		t.Fatal("incorrect cap")
	}
	if gain := apply(t, s, owner, "sell", Action{Kind: "dismantle", CardID: a.CardID, ExpectedLevel: 9}); gain.CoinsGained != 9*x.DismantlePerLevel {
		t.Fatal("dismantle preview mismatch", gain)
	}
}

func TestLogFailureRollsBack(t *testing.T) {
	s, owner, x := demoAccount(t)
	a := Action{Kind: "dismantle", CardID: x.Cards[0].ID, ExpectedLevel: 1}
	for _, mode := range []string{"ABORT,'private SQL failure'", "IGNORE"} {
		check(t, s.db.Exec(`CREATE TRIGGER reject_log BEFORE INSERT ON game_logs BEGIN SELECT RAISE(`+mode+`); END`).Error)
		r, err := s.Apply(owner, "retry", a)
		if err == nil || strings.Contains(err.Error(), "private SQL") || r != (Result{}) || !reflect.DeepEqual(x, snapshot(t, s, owner)) {
			t.Fatal("not rolled back", mode, r, err)
		}
		check(t, s.db.Exec("DROP TRIGGER reject_log").Error)
	}
	apply(t, s, owner, "retry", a)
}

func TestConcurrentConsumption(t *testing.T) {
	s, owner, x := demoAccount(t)
	for i, keys := range [][2]string{{"same", "same"}, {"one", "two"}} {
		a := Action{Kind: "enhance", CardID: x.Cards[2*i].ID, MaterialID: x.Cards[2*i+1].ID, ExpectedLevel: 1}
		results := make(chan error, 2)
		for _, key := range keys {
			go func() { _, err := s.Apply(owner, key, a); results <- err }()
		}
		failures := 0
		for range keys {
			if err := <-results; errors.Is(err, ErrConflict) {
				failures++
			} else {
				check(t, err)
			}
		}
		if failures != i {
			t.Fatalf("%v: %d failures", keys, failures)
		}
	}
	var n int64
	check(t, s.db.Model(&gameLog{}).Count(&n).Error)
	if n != 2 || len(snapshot(t, s, owner).Cards) != len(x.Cards)-2 {
		t.Fatal("double spend")
	}
}

func TestActionJSON(t *testing.T) {
	var a Action
	check(t, json.Unmarshal([]byte(`{"kind":"enhance","card_id":1,"material_id":2,"player_id":3,"film":true}`), &a))
	if a != (Action{Kind: "enhance", CardID: 1, MaterialID: 2, PlayerID: 3, Film: true}) {
		t.Fatal(a)
	}
}
