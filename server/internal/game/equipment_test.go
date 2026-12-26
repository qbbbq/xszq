package game

import (
	"fmt"
	"reflect"
	"testing"
)

func TestGearSlotsAndOwnership(t *testing.T) {
	s, owner, x := demoAccount(t)
	other := register(t, s, "bob")
	y := snapshot(t, s, other)
	if len(x.Equipment) != 3 || len(y.Equipment) != 3 {
		t.Fatal("expected one set per account")
	}
	for _, g := range x.Equipment {
		if g.PlayerID != nil {
			t.Fatal("unexpected auto-equip")
		}
	}
	gk, df := x.Players[0], x.Players[1]
	boots, gloves, medal := x.Equipment[0], x.Equipment[1], x.Equipment[2]
	extra := gameGear{OwnerID: owner, Kind: "boots"}
	check(t, s.db.Create(&extra).Error)
	wear := Action{Kind: "wear_gear", PlayerID: df.ID, GearID: boots.ID}
	r := apply(t, s, owner, "wear", wear)
	if !r.Success || r.GearID != boots.ID || r.PlayerID != df.ID {
		t.Fatal(r)
	}
	before := snapshot(t, s, owner)
	for _, bad := range []Action{
		wear,
		{Kind: "wear_gear", PlayerID: df.ID, GearID: extra.ID},
		{Kind: "wear_gear", PlayerID: x.Players[2].ID, GearID: boots.ID},
		{Kind: "wear_gear", PlayerID: gk.ID, GearID: extra.ID},
		{Kind: "wear_gear", PlayerID: df.ID, GearID: gloves.ID},
		{Kind: "wear_gear", PlayerID: x.Players[2].ID, GearID: y.Equipment[0].ID},
		{Kind: "wear_gear", PlayerID: y.Players[1].ID, GearID: medal.ID},
		{Kind: "remove_gear", PlayerID: x.Players[2].ID, GearID: boots.ID},
		{Kind: "remove_gear", PlayerID: df.ID, GearID: medal.ID},
		{Kind: "remove_gear", GearID: boots.ID},
		{Kind: "remove_gear", PlayerID: df.ID},
		{Kind: "wear_gear", PlayerID: gk.ID, GearID: gloves.ID, CardID: x.Cards[0].ID},
		{Kind: "use", CardID: x.Cards[0].ID, GearID: medal.ID},
	} {
		if _, err := s.Apply(owner, "bad", bad); err != ErrInvalid {
			t.Fatalf("%+v: got %v", bad, err)
		}
	}
	_, err := s.Apply(other, "remove", Action{Kind: "remove_gear", PlayerID: df.ID, GearID: boots.ID})
	wantError(t, err, ErrInvalid)
	if !reflect.DeepEqual(before, snapshot(t, s, owner)) || !reflect.DeepEqual(y, snapshot(t, s, other)) {
		t.Fatal("rejected action changed inventory")
	}
	apply(t, s, owner, "gloves", Action{Kind: "wear_gear", PlayerID: gk.ID, GearID: gloves.ID})
	_, err = s.Apply(owner, "medal", Action{Kind: "wear_gear", PlayerID: gk.ID, GearID: medal.ID})
	wantError(t, err, ErrInvalid)
	// A medal worn before the feature was paused remains removable, without a bonus.
	check(t, s.db.Model(&gameGear{}).Where("id=?", medal.ID).Update("player_id", gk.ID).Error)
	after := snapshot(t, s, owner)
	for i, base := range gk.BaseStats {
		if after.Players[0].Stats[i] != base+gloves.Bonus[i] || after.Players[1].Stats[i] != df.BaseStats[i]+boots.Bonus[i] {
			t.Fatal("incorrect bonus by slot")
		}
	}
	apply(t, s, owner, "remove-medal", Action{Kind: "remove_gear", PlayerID: gk.ID, GearID: medal.ID})
	apply(t, s, owner, "remove", Action{Kind: "remove_gear", PlayerID: df.ID, GearID: boots.ID})
	if apply(t, New(s.db, true), owner, "wear", wear) != r || !reflect.DeepEqual(snapshot(t, s, owner).Players[1], df) {
		t.Fatal("replay re-equipped boots")
	}
}

func TestShearerUnequipAndRestart(t *testing.T) {
	s := New(database(t), true)
	check(t, s.RegisterWithLineup("coach", "password", "manager", "club", true))
	token, err := s.Login("coach", "password")
	check(t, err)
	owner, err := s.Authenticate(token)
	check(t, err)
	x := snapshot(t, s, owner)
	p := x.Players[0]
	card := x.Cards[13]
	apply(t, s, owner, "off", Action{Kind: "unequip", PlayerID: p.ID, CardID: card.ID})
	bare := snapshot(t, s, owner).Players[0]
	if bare.SkillActive || bare.CardBonus != [5]int{} || bare.GearBonus != p.GearBonus || bare.Rating != p.Rating {
		t.Fatal("card removal changed static data or left skill active", bare)
	}
	for _, g := range x.Equipment {
		if g.PlayerID != nil {
			apply(t, s, owner, g.Kind, Action{Kind: "remove_gear", PlayerID: p.ID, GearID: g.ID})
		}
	}
	check(t, Migrate(s.db))
	after := snapshot(t, New(s.db, true), owner)
	if len(after.Equipment) != 3 || after.Players[0].Stats != p.BaseStats || after.Cards[13].PlayerID != nil {
		t.Fatal("restart restored removed assets")
	}
	apply(t, s, owner, "on", Action{Kind: "equip", PlayerID: p.ID, CardID: card.ID})
	if got := snapshot(t, s, owner).Players[0]; got.SkillActive || got.Skill != "纽卡之子" || got.SkillLevel == nil || *got.SkillLevel != 9 || got.CardBonus != p.CardBonus {
		t.Fatal("card bonus depends on gear", got)
	}
	for _, g := range x.Equipment {
		if g.PlayerID != nil {
			apply(t, s, owner, "wear-"+g.Kind, Action{Kind: "wear_gear", PlayerID: p.ID, GearID: g.ID})
		}
	}
	if !reflect.DeepEqual(x, snapshot(t, s, owner)) {
		t.Fatal("wear order changed stats")
	}
}

func TestVersionSpecificProfilesAndCard(t *testing.T) {
	id := uint64(1)
	x := Snapshot{
		Players: []gamePlayer{{ID: id, VersionID: demoVersion}},
		Cards:   []gameCard{{VersionID: alternateVersion, PlayerID: &id, Level: 8}},
	}
	for _, version := range []uint64{102, 103, 104, 1, 2, 3, 4, 5, 6, 7} {
		x.Players = append(x.Players, gamePlayer{ID: uint64(len(x.Players) + 1), VersionID: version})
	}
	x.Versions = []gameVersion{}
	for _, p := range x.Players {
		x.Versions = append(x.Versions, sourceTestVersion(t, p.VersionID))
	}
	profiles := sourceTestProfiles(t)
	profile := profiles[demoVersion]
	profile.Club = ""
	profiles[demoVersion] = profile
	x.populateStats(profiles)
	for _, p := range x.Players {
		if p.Rating <= 0 || p.Level != nil || p.Country == "" || p.Club != profiles[p.VersionID].Club || p.BaseStats == [5]int{} {
			t.Fatalf("missing profile or invented base level: %+v", p)
		}
		if p.SkillActive || p.CardBonus != [5]int{} || p.Stats != p.BaseStats {
			t.Fatalf("mismatched card affected player: %+v", p)
		}
	}
}

func TestOrdinaryDemoCardBonus(t *testing.T) {
	s, owner, x := demoAccount(t)
	s.roll = func() (int, error) { return 0, nil }
	player := apply(t, s, owner, "use", Action{Kind: "use", CardID: x.Cards[0].ID}).PlayerID
	main := x.Cards[1].ID
	for level := 1; level <= 9; level++ {
		if level > 1 {
			apply(t, s, owner, fmt.Sprint("upgrade", level), Action{Kind: "enhance", CardID: main, MaterialID: x.Cards[level].ID, ExpectedLevel: level - 1})
		}
		apply(t, s, owner, fmt.Sprint("equip", level), Action{Kind: "equip", PlayerID: player, CardID: main})
		p := snapshot(t, s, owner).Players[7]
		if p.SkillActive != (level == 9) || p.SkillStatus != "implemented" || p.CardBonus[0] == 0 || p.SkillRule.Special.Flying != 16 || p.SkillRule.Transfer.Percent != 11 {
			t.Fatalf("+%d: %+v", level, p)
		}
		if p.Attributes != p.BaseAttributes.Growth(1, level, p.GrowthFactor) || p.Stats != p.Attributes.Summary() {
			t.Fatal(p)
		}
		for i, base := range p.BaseStats {
			if p.CardBonus[i] != (base*level*2+50)/100 || p.Stats[i] != base+p.CardBonus[i]+p.RoundingDelta[i] {
				t.Fatalf("+%d: %+v", level, p)
			}
		}
		apply(t, s, owner, fmt.Sprint("off", level), Action{Kind: "unequip", PlayerID: player})
	}
}
