package game

import (
	"encoding/json"
	"testing"
)

func TestVisitMissingOpponentKeepsSession(t *testing.T) {
	s, owner, _ := demoAccount(t)
	_, err := s.VisitTeam(owner, 9999999)
	wantError(t, err, ErrNotFound)
	_, err = s.PreviewContest(owner, "challenge", 9999999)
	wantError(t, err, ErrNotFound)
}

func TestVisitTeamPublicStarters(t *testing.T) {
	s, owner, x := demoAccount(t)
	visitor := register(t, s, "visitor")
	keeper, back := x.Players[0], x.Players[1]
	forward := apply(t, s, owner, "recruit", Action{Kind: "use", CardID: x.Cards[0].ID}).PlayerID
	check(t, s.db.Model(&back).Update("experience", 3200).Error)
	check(t, s.db.Model(&x.Cards[1]).Update("card_level", 9).Error)
	apply(t, s, owner, "equip", Action{Kind: "equip", PlayerID: forward, CardID: x.Cards[1].ID})
	apply(t, s, owner, "boots", Action{Kind: "wear_gear", PlayerID: back.ID, GearID: x.Equipment[0].ID})
	apply(t, s, owner, "gloves", Action{Kind: "wear_gear", PlayerID: keeper.ID, GearID: x.Equipment[1].ID})
	check(t, s.db.Model(&x.Equipment[2]).Update("player_id", keeper.ID).Error) // Legacy medal.
	line, err := s.Lineup(owner)
	check(t, err)
	line.Slots = [7]uint64{keeper.ID, x.Players[3].ID, x.Players[2].ID, back.ID, x.Players[4].ID, x.Players[5].ID, forward}
	_, err = s.SaveLineup(owner, LineupInput{FormationID: line.FormationID, Slots: line.Slots[:], Fingerprint: line.Fingerprint})
	check(t, err)

	view, err := s.VisitTeam(visitor, owner)
	check(t, err)
	data, err := json.Marshal(view)
	check(t, err)
	var wire struct{ Players []map[string]any }
	check(t, json.Unmarshal(data, &wire))
	if len(wire.Players) != 7 {
		t.Fatalf("got %d starters", len(wire.Players))
	}
	versions := [7]uint64{1, 4, 3, 2, 5, 6, demoVersion}
	for i, member := range wire.Players {
		slot := view.Players[i].Slot.SlotID
		if got := view.Players[i].Version.ID; got != versions[slot-1] {
			t.Fatalf("slot %d: version %d, want %d", slot, got, versions[slot-1])
		}
		want := map[string]any{
			"growth_level": 1.0, "card_level": 0.0, "skill_active": false, "fit_percent": 100.0,
			"gear_name": "", "gear_icon": "",
		}
		switch slot {
		case 1:
			want["gear_name"], want["gear_icon"] = x.Equipment[1].Name, "gloves"
		case 2:
			want["fit_percent"] = 85.0
		case 4:
			want["growth_level"], want["fit_percent"] = 4.0, 85.0
			want["gear_name"], want["gear_icon"] = x.Equipment[0].Name, "boots"
		case 7:
			want["card_level"], want["skill_active"] = 9.0, true
		}
		for key, value := range want {
			if member[key] != value {
				t.Errorf("slot %d: %s = %v, want %v", slot, key, member[key], value)
			}
			delete(member, key)
		}
		for _, key := range []string{"attributes", "version", "profile", "stats", "slot"} {
			if member[key] == nil {
				t.Errorf("slot %d missing %s", slot, key)
			}
			delete(member, key)
		}
		if len(member) != 0 {
			t.Errorf("slot %d: unexpected public fields %v", slot, member)
		}
	}
}
