package game

import (
	"bytes"
	"encoding/json"
	"football/internal/attributes"
	"football/internal/match"
	"reflect"
	"strings"
	"testing"
)

func TestAttributeContestFreeze(t *testing.T) {
	db := database(t)
	s := New(db, true)
	check(t, s.RegisterWithLineup("a", "test", "a", "a", true))
	other := register(t, s, "b")
	preview, err := s.PreviewContest(1, "challenge", other)
	check(t, err)
	plan := match.SetPieces{Penalty: [2]uint64{8, 1}, Direct: [2]uint64{8, 2}, CornerPlan: "edge", ThrowIn: 4}
	check(t, s.SaveTactics(1, plan))
	check(t, s.SetResistance(201, 1234, false))
	check(t, s.SaveTactics(other, match.SetPieces{LeftCorner: 12, CornerPlan: "short"}))
	r, err := s.StartContest(1, preview.ID)
	check(t, err)
	var row gameContest
	check(t, db.First(&row, preview.ID).Error)
	var frozen fixtureSnapshot
	check(t, json.Unmarshal(row.Snapshot, &frozen))
	if frozen.RuleVersion != "attributes-v1" || frozen.Seed != r.Seed || frozen.Teams[0].SetPieces != plan || frozen.Teams[1].SetPieces.LeftCorner != 12 || !strings.HasPrefix(r.Rules, frozen.RuleVersion) {
		t.Fatal("not frozen")
	}
	found := false
	for i, p := range r.Players {
		starter := frozen.Teams[i/7].Starters[frozen.Order[i]-1]
		if p.ID == 1 {
			found = starter.Resistance == 1234 && starter.Player.SkillRule.ID != ""
		}
		side := []FormationSidePreview{preview.Rules.Left, preview.Rules.Right}[i/7]
		if p.Resistance != 0 || p.Attributes.Summary() != p.Stats || p.Attributes != side.Slots[frozen.Order[i]-1].FinalAttributes {
			t.Fatal(i, p)
		}
	}
	if !found {
		t.Fatal("lost private inputs")
	}
	check(t, s.SaveTactics(1, match.SetPieces{}))
	check(t, s.SetResistance(201, 0, true))
	replay, err := s.ContestReplay(other, row.ID)
	check(t, err)
	again, err := playFixture(row.Snapshot)
	check(t, err)
	if !reflect.DeepEqual(r, replay) || !reflect.DeepEqual(r, again) {
		t.Fatal("replay drift")
	}
	data, err := json.Marshal([]any{preview, r, replay})
	check(t, err)
	if bytes.Contains(data, []byte("corner_plan")) || bytes.Contains(data, []byte("resistance")) {
		t.Fatal("leak")
	}
	t.Logf("snapshot=%d report=%d events=%d", len(row.Snapshot), len(row.Report), len(r.Events))
}

func TestFrozenLegacyAndMissingKicker(t *testing.T) {
	db := database(t)
	s := New(db, true)
	var teams [2]fixtureTeam
	for i, name := range []string{"x", "y"} {
		id := register(t, s, name)
		team, _, err := competitionTeam(db, id)
		check(t, err)
		teams[i] = team
		teamID := team.Starters[3].Player.ID
		teams[i].SetPieces = match.SetPieces{Penalty: [2]uint64{999, teamID}, Direct: [2]uint64{999, teamID}, CornerPlan: "near"}
	}
	raw, err := freezeFixture("league", 1, 42, teams)
	check(t, err)
	var snap fixtureSnapshot
	check(t, json.Unmarshal(raw, &snap))
	var players [14]match.Player
	for i, slotID := range snap.Order {
		p := snap.Teams[i/7].Starters[slotID-1].Player
		p.Attributes = attributes.Values{}
		side := []*FormationSidePreview{&snap.Rules.Left, &snap.Rules.Right}[i/7]
		side.Slots[slotID-1].FormationAttributes = nil
		p.Stats = side.Slots[slotID-1].FinalStats
		players[i] = p
	}
	snap.RuleVersion = ""
	snap.DefenseModel = 0
	legacy, err := json.Marshal(snap)
	check(t, err)
	old, err := playFixture(legacy)
	check(t, err)
	expected := match.SimulateWithPolicy(old.Clubs, players, 42, &snap.Shape, snap.Policy)
	if !reflect.DeepEqual(old, expected) || strings.HasPrefix(old.Rules, "attributes-") {
		t.Fatal("legacy engine drift")
	}
	snap.RuleVersion = "unknown"
	bad, err := json.Marshal(snap)
	check(t, err)
	_, err = playFixture(bad)
	wantError(t, err, ErrInvalid)
	seen := false
	for seed := uint32(1); seed <= 24 && !seen; seed++ {
		raw, err = freezeFixture("league", 1, seed, teams)
		check(t, err)
		r, err := playFixture(raw)
		check(t, err)
		for _, e := range r.Events {
			if e.Kind == "direct_free_kick" || e.Kind == "penalty" {
				if r.Players[e.Actor].ID == teams[e.Actor/7].SetPieces.Direct[1] {
					seen = true
				}
			}
		}
	}
	if !seen {
		t.Fatal("second taker never selected")
	}
}

func TestTacticsRosterAndDefaults(t *testing.T) {
	s, owner, x := demoAccount(t)
	valid := match.SetPieces{Direct: [2]uint64{0, x.Players[0].ID}, ThrowIn: x.Players[0].ID}
	for _, plan := range []string{"", "auto", "near", "far", "center", "short", "edge"} {
		valid.CornerPlan = plan
		check(t, s.SaveTactics(owner, valid))
		got, err := New(s.db, true).Tactics(owner)
		check(t, err)
		if got != valid {
			t.Fatal(got)
		}
	}
	check(t, s.db.Delete(&gamePlayer{}, x.Players[0].ID).Error)
	got, err := s.Tactics(owner)
	check(t, err)
	if got != (match.SetPieces{CornerPlan: "edge"}) {
		t.Fatal(got)
	}
}

func TestLegacyContestReplay(t *testing.T) {
	db := database(t)
	s := New(db, true)
	old := []byte(`{"rules":"legacy","seed":123,"events":[{"kind":"historical","second":42}]}`)
	row := gameContest{OwnerID: 1, Opponent: 2, Kind: "challenge", StartedAt: 1, Snapshot: []byte(`{}`), Report: old}
	check(t, db.Create(&row).Error)
	for _, read := range []func(uint64, uint64) (match.Report, error){s.StartContest, s.ContestReplay} {
		r, err := read(1, row.ID)
		check(t, err)
		if len(r.Events) != 1 || r.Events[0].Kind != "historical" {
			t.Fatal(r.Rules)
		}
	}
	var stored gameContest
	check(t, db.First(&stored, row.ID).Error)
	if !bytes.Equal(stored.Report, old) {
		t.Fatal("history rewritten")
	}
}
