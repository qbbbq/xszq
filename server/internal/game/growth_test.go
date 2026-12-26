package game

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func growthAction(t *testing.T, body string) Action {
	t.Helper()
	var a Action
	check(t, json.Unmarshal([]byte(body), &a))
	return a
}

func TestGrowthFragments(t *testing.T) {
	s, id, x := demoAccount(t)
	var version uint64
	for _, v := range x.Versions {
		if v.Quality == 8 {
			version = v.ID
			break
		}
	}
	if version == 0 {
		t.Fatal("missing supreme fixture")
	}
	random := Action{Kind: "redeem_random", Item: 109}
	pick := growthAction(t, fmt.Sprintf(`{"kind":"redeem_choice","item":109,"version_id":%d}`, version))
	for i, a := range []Action{random, pick} {
		check(t, changeItem(s.db, id, 109, int64(99+i*100)))
		if _, err := s.Apply(id, "short", a); err == nil {
			t.Fatal("short balance accepted")
		}
		check(t, changeItem(s.db, id, 109, 1))
		if i == 1 {
			check(t, s.db.Model(&gameVersion{}).Where("id = ?", version).Update("tombstoned", true).Error)
			if _, err := s.Apply(id, "stale", a); err == nil {
				t.Fatal("stale version")
			}
			check(t, s.db.Model(&gameVersion{}).Where("id = ?", version).Update("tombstoned", false).Error)
		}
		var wg sync.WaitGroup
		var results [4]Result
		var errs [4]error
		for j := range results {
			wg.Add(1)
			go func() { defer wg.Done(); results[j], errs[j] = s.Apply(id, a.Kind, a) }()
		}
		wg.Wait()
		for j, r := range results {
			check(t, errs[j])
			if !reflect.DeepEqual(r, results[0]) || r.CardID == 0 {
				t.Fatal(results)
			}
		}
		after := snapshot(t, s, id)
		c := after.Cards[len(after.Cards)-1]
		if len(after.Cards) != len(x.Cards)+i+1 || c.ID != results[0].CardID || c.Level != 1 || i == 1 && c.VersionID != version || after.Items[8].Available != 0 {
			t.Fatal(c)
		}
		var v gameVersion
		check(t, s.db.Take(&v, c.VersionID).Error)
		if v.Quality != 8 {
			t.Fatal(v)
		}
	}
	_, err := s.Apply(id, random.Kind, pick)
	wantError(t, err, ErrConflict)
}

func TestGrowthPacks(t *testing.T) {
	s, id, x := demoAccount(t)
	for _, item := range []int{107, 108, 109} {
		check(t, changeItem(s.db, id, item, 3))
	}
	_, err := s.CreateListing(id, "freeze", ListingInput{Asset: Asset{Kind: "item", Item: 107}, Quantity: 1, UnitPrice: 10})
	check(t, err)
	a := growthAction(t, `{"kind":"open_all","nice_count":2,"legend_count":3}`)
	check(t, s.db.Model(&gameVersion{}).Where("quality = 5").Update("tombstoned", true).Error)
	if _, err := s.Apply(id, "all", a); err == nil {
		t.Fatal("empty pool")
	}
	check(t, s.db.Model(&gameVersion{}).Where("quality = 5").Update("tombstoned", false).Error)
	before := snapshot(t, s, id)
	if before.Items[6].Available != 2 || before.Items[7].Available != 3 || len(before.Cards) != len(x.Cards) {
		t.Fatal("partial batch")
	}
	apply(t, s, id, "one", Action{Kind: "open_pack", Item: 108})
	if _, err := s.Apply(id, "all", a); err == nil {
		t.Fatal("stale counts")
	}
	apply(t, s, id, "lock", Action{Kind: "lock", Item: 108})
	a = growthAction(t, `{"kind":"open_all","nice_count":2,"legend_count":0}`)
	first := apply(t, s, id, "all", a)
	if !reflect.DeepEqual(first, apply(t, s, id, "all", a)) {
		t.Fatal("rerolled")
	}
	after := snapshot(t, s, id)
	if len(after.Cards) != len(x.Cards)+3 || after.Items[6].Frozen != 1 || after.Items[6].Available != 0 || after.Items[7].Available != 2 || after.Items[8].Available != 3 {
		t.Fatal(after.Items)
	}
	for i, c := range after.Cards[len(x.Cards):] {
		var v gameVersion
		check(t, s.db.Take(&v, c.VersionID).Error)
		if c.Level != 1 || i == 0 && v.Quality != 5 || i > 0 && v.Quality != 7 {
			t.Fatal(c, v)
		}
	}
}

func TestGrowthGearTransfer(t *testing.T) {
	s, id, x := demoAccount(t)
	buyer := marketBuyer(t, s, "buyer")
	g := x.Equipment[0]
	check(t, changeItem(s.db, id, 105, 3))
	a := Action{Kind: "enhance_gear", Item: 105, GearID: g.ID}
	r := apply(t, s, id, "first", a)
	if !r.Success || r.Chance != 10000 || r.Level != 1 {
		t.Fatal(r)
	}
	_, err := s.Apply(id, "stale", a)
	wantError(t, err, ErrConflict)
	a.ExpectedLevel = 1
	s.roll = func() (int, error) { return 9000, nil }
	r = apply(t, s, id, "fail", a)
	if r.Success || r.Level != 1 || !r.MaterialConsumed {
		t.Fatal(r)
	}
	l, err := s.CreateListing(id, "list", ListingInput{Asset: Asset{Kind: "gear", InstanceID: g.ID}, Quantity: 1, UnitPrice: 100})
	check(t, err)
	if _, err = s.Apply(id, "frozen", a); err == nil {
		t.Fatal("listed gear")
	}
	tr, err := s.BuyListing(buyer, "buy", Purchase{ListingID: l.ID, Quantity: 1, UnitPrice: 100})
	check(t, err)
	var owned gameGear
	check(t, s.db.Take(&owned, g.ID).Error)
	if tr.Level != 1 || tr.Stats != [5]int{9, 0, 3, 4, 0} || owned.OwnerID != buyer || snapshot(t, s, id).Items[4].Available != 1 {
		t.Fatal(tr, owned)
	}
	b := snapshot(t, s, buyer)
	apply(t, s, buyer, "wear", Action{Kind: "wear_gear", GearID: g.ID, PlayerID: b.Players[1].ID})
	if snapshot(t, s, buyer).Players[1].GearBonus != tr.Stats {
		t.Fatal("lost bonus")
	}
	check(t, changeItem(s.db, buyer, 105, 1))
	if _, err = s.Apply(buyer, "worn", a); err == nil {
		t.Fatal("worn gear")
	}
}

func TestGrowthExperience(t *testing.T) {
	s, id, x := demoAccount(t)
	p := x.Players[0]
	other := register(t, s, "other")
	bench := apply(t, s, id, "recruit", Action{Kind: "use", CardID: x.Cards[0].ID}).PlayerID
	_, err := s.Practice(id)
	check(t, err)
	preview, err := s.PreviewContest(id, "challenge", other)
	check(t, err)
	for range 2 {
		_, err = s.StartContest(id, preview.ID)
		check(t, err)
	}
	var n int64
	check(t, s.db.Model(&gamePlayer{}).Where("experience = 100 AND id <> ?", bench).Count(&n).Error)
	if n != 14 {
		t.Fatal(n)
	}
	check(t, changeItem(s.db, id, 103, 2))
	check(t, changeItem(s.db, id, 104, 1))
	a := Action{Kind: "use_exp", Item: 103, PlayerID: p.ID, ExpectedLevel: 1}
	if r := apply(t, s, id, "xp", a); r.Level != 2 {
		t.Fatal(r)
	}
	_, err = s.Apply(id, "stale", a)
	wantError(t, err, ErrConflict)
	a.Item = 104
	a.ExpectedLevel = 2
	apply(t, s, id, "max", a)
	a.Item = 103
	a.ExpectedLevel = 30
	if _, err = s.Apply(id, "cap", a); err == nil {
		t.Fatal("max level")
	}
	after := snapshot(t, s, id)
	if after.Items[2].Available != 1 || after.Players[0].Experience != 29000 || after.Players[7].Experience != 0 {
		t.Fatal(after.Items)
	}
	if after.Players[0].Attributes != p.BaseAttributes.Growth(30, 0, p.GrowthFactor) || after.Players[0].Stats != after.Players[0].Attributes.Summary() {
		t.Fatal(after.Players[0])
	}
	for i, b := range p.BaseStats {
		if after.Players[0].Stats[i] != b+(b*29*p.GrowthFactor+5000)/10000+after.Players[0].RoundingDelta[i] {
			t.Fatal(after.Players[0])
		}
	}
}

func TestGrowthStackAndMatchCap(t *testing.T) {
	s, id, x := demoAccount(t)
	p, g := x.Players[0], x.Equipment[1]
	check(t, changeItem(s.db, id, StoneItem, 10))
	s.roll = func() (int, error) { return 0, nil }
	for level := 0; level <= 9; level++ {
		r, err := s.Apply(id, fmt.Sprint(level), Action{Kind: "enhance_gear", GearID: g.ID, Item: StoneItem, ExpectedLevel: level})
		if level == 9 {
			wantError(t, err, ErrInvalid)
		} else if err != nil || r.Level != level+1 || r.Chance != 10000-level*1000 {
			t.Fatal(level, r, err)
		}
	}
	apply(t, s, id, "wear", Action{Kind: "wear_gear", GearID: g.ID, PlayerID: p.ID})
	card := gameCard{OwnerID: id, VersionID: p.VersionID, Level: 9, PlayerID: &p.ID}
	check(t, s.db.Create(&card).Error)
	check(t, s.db.Model(&p).Update("experience", 28900).Error)
	other := register(t, s, "opponent")
	for range 2 {
		preview, err := s.PreviewContest(id, "challenge", other)
		check(t, err)
		_, err = s.StartContest(id, preview.ID)
		check(t, err)
	}
	after := snapshot(t, s, id)
	got := after.Players[0]
	if got.GrowthLevel != 30 || got.Experience != 29000 || after.Items[4].Available != 1 {
		t.Fatal(got.Experience, after.Items[4])
	}
	if got.Attributes != p.BaseAttributes.Growth(30, 9, p.GrowthFactor).Add(g.BaseAttributes.Equipment(9)) || got.Stats != got.Attributes.Summary() {
		t.Fatal(got)
	}
	for i, base := range p.BaseStats {
		want := base + (base*29*p.GrowthFactor+5000)/10000 + (base*18+50)/100 + (g.Bonus[i]*190+50)/100
		if got.Stats[i] != want+got.RoundingDelta[i] {
			t.Fatal(i, got.Stats[i], want)
		}
	}
	team, _, err := competitionTeam(s.db, id)
	check(t, err)
	if team.Starters[0].Player.Stats != got.Stats {
		t.Fatal("fixture differs from team")
	}
}

func TestGrowthMigrationAndRollback(t *testing.T) {
	s, id, x := demoAccount(t)
	check(t, s.db.Exec("ALTER TABLE game_players DROP COLUMN experience").Error)
	check(t, s.db.Exec("ALTER TABLE game_gears DROP COLUMN gear_level").Error)
	check(t, Migrate(s.db))
	if !reflect.DeepEqual(snapshot(t, s, id), x) {
		t.Fatal("migration changed existing assets")
	}
	check(t, changeItem(s.db, id, 107, 1))
	check(t, s.db.Exec(`CREATE TRIGGER no_log BEFORE INSERT ON game_logs BEGIN SELECT RAISE(ABORT,'rollback'); END`).Error)
	a := Action{Kind: "open_pack", Item: 107}
	if _, err := s.Apply(id, "pack", a); err == nil {
		t.Fatal("receipt failure ignored")
	}
	after := snapshot(t, s, id)
	if after.Items[6].Available != 1 || len(after.Cards) != len(x.Cards) {
		t.Fatal("awarded card without receipt")
	}
	check(t, s.db.Exec("DROP TRIGGER no_log").Error)
	first := apply(t, s, id, "pack", a)
	check(t, Migrate(s.db))
	if !reflect.DeepEqual(first, apply(t, New(s.db, true), id, "pack", a)) {
		t.Fatal("receipt lost on restart")
	}
}

func TestGrowthLockedAndForeign(t *testing.T) {
	s, _, x := demoAccount(t)
	other := register(t, s, "visitor")
	for _, item := range []int{103, 105, 109} {
		check(t, changeItem(s.db, other, item, 200))
	}
	for _, a := range []Action{{Kind: "enhance_gear", GearID: x.Equipment[0].ID, Item: 105}, {Kind: "use_exp", PlayerID: x.Players[0].ID, Item: 103, ExpectedLevel: 1}, {Kind: "redeem_choice", Item: 109, VersionID: 1}} {
		if _, err := s.Apply(other, "bad", a); err == nil {
			t.Fatal(a)
		}
	}
	apply(t, s, other, "lock", Action{Kind: "lock", Item: 109})
	if _, err := s.Apply(other, "locked", Action{Kind: "redeem_random", Item: 109}); err != ErrItemUnavailable {
		t.Fatal(err)
	}
	apply(t, s, other, "unlock", Action{Kind: "unlock", Item: 109})
	_, err := s.CreateListing(other, "listing", ListingInput{Asset: Asset{Kind: "item", Item: 109}, Quantity: 101, UnitPrice: 1})
	check(t, err)
	_, err = s.Apply(other, "frozen", Action{Kind: "redeem_random", Item: 109})
	wantError(t, err, ErrItemUnavailable)
	after := snapshot(t, s, other)
	if after.Items[2].Available != 200 || after.Items[4].Available != 200 || after.Items[8].Available != 99 {
		t.Fatal(after.Items)
	}
}
