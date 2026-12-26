package game

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestPositionScores(t *testing.T) {
	for _, tc := range []struct {
		positions     []string
		zone, allowed string
		want          int
	}{
		{[]string{"CF"}, "front", "LW", 112},
		{[]string{"CF"}, "midfield", "CM", 95},
		{[]string{"CF"}, "back", "CB", 78},
		{[]string{"CF", "WM"}, "back", "CB", 95},
		{[]string{"CF", "WM"}, "back", "WM", 112},
		{[]string{"CWP"}, "back", "LB", 112},
		{[]string{"GK"}, "back", "CB", 0},
		{[]string{"CB"}, "goalkeeper", "GK", 0},
	} {
		f := Formation{FormationInput: FormationInput{Slots: []FormationSlot{{1, tc.zone, "mid_center", []string{tc.allowed}}}}}
		got := bestLineup(f, []LineupPlayer{{ID: 1, Identity: 1, Rating: 112, Positions: tc.positions}}, false)
		if got.Score != tc.want {
			t.Errorf("%+v: got %d", tc, got.Score)
		}
	}
}

func TestWornCardLineupRating(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "wornrating")
	before := snapshot(t, s, owner)
	front := before.Players[before.Lineup.Slots[6]-1]
	card := gameCard{OwnerID: owner, VersionID: front.VersionID, Level: 8, PlayerID: &front.ID}
	check(t, db.Create(&card).Error)
	want := (front.Rating*116 + 50) / 100
	score := before.Lineup.Score + want - front.Rating
	x := snapshot(t, s, owner)
	editor, err := s.Lineup(owner)
	check(t, err)
	detail, err := s.TeamDetail(owner)
	check(t, err)
	page, err := s.ListTeams(TeamQuery{Page: 1, Low: score, High: score})
	check(t, err)
	_, view, _, err := contestState(db, &gameContest{OwnerID: owner, Kind: "friendly"}, false)
	check(t, err)
	if x.VersionProfiles[front.VersionID].Rating != front.Rating || x.Players[front.ID-1].EffectiveRating != want || x.Lineup.Score != score || editor.Score != score || detail.Score != score || page.Total != 1 || view.Ratings[0] != score {
		t.Fatal(want, score, x.Players[front.ID-1].EffectiveRating, x.Lineup.Score, editor.Score, detail.Score, page.Total, view.Ratings[0])
	}
	check(t, db.Model(&card).Update("player_id", nil).Error)
	if snapshot(t, s, owner).Lineup.Score != before.Lineup.Score {
		t.Fatal("卸下后评分未恢复")
	}
}

func TestPositionMatchFlow(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "positionflow")
	state, err := s.Lineup(owner)
	check(t, err)
	if state.Formations[0].Name != "2-3-1A" {
		t.Fatal(state.Formations[0].Name)
	}
	before := snapshot(t, s, owner)
	back, front := before.Players[state.Slots[1]-1], before.Players[state.Slots[6]-1]
	want := state.Score - back.Rating - front.Rating + (back.Rating*70+50)/100 + (front.Rating*70+50)/100
	state.Slots[1], state.Slots[6] = state.Slots[6], state.Slots[1]
	score, err := s.SaveLineup(owner, LineupInput{FormationID: state.FormationID, Slots: state.Slots[:], Fingerprint: state.Fingerprint})
	check(t, err)
	x := snapshot(t, s, owner)
	if len(x.Lineup.SlotAttributes) != 7 || x.Lineup.SlotAttributes[1].BaseAttributes != front.Attributes.Percent(70) {
		t.Fatal(x.Lineup)
	}
	detail, err := s.TeamDetail(owner)
	check(t, err)
	page, err := s.ListTeams(TeamQuery{Page: 1, Low: want, High: want})
	check(t, err)
	if score != want || x.Lineup.Score != want || detail.Score != want || page.Total != 1 || page.Items[0].Score != want || x.Players[6].Stats != front.Stats || x.Players[6].Rating != front.Rating {
		t.Fatal(score, want, x.Lineup, detail.Score, page)
	}
	values := front.Attributes.Percent(70)
	base := values.Summary()
	values.BallControl = values.BallControl * 105 / 100
	values.Passing = values.Passing * 105 / 100
	values.Awareness = values.Awareness * 105 / 100
	final := values.Summary()
	practice, err := s.Practice(owner)
	check(t, err)
	if practice.Players[1].ID != front.ID || practice.Players[1].Stats != final || practice.Players[1].Attributes != values {
		t.Fatal(practice.Players[1], final)
	}
	teams, view, _, err := contestState(db, &gameContest{OwnerID: owner, Kind: "friendly"}, false)
	check(t, err)
	if view.Ratings[0] != want || view.Rules.Left.Slots[1].BaseStats != base {
		t.Fatal(view.Ratings, view.Rules.Left.Slots[1])
	}
	for _, kind := range []string{"friendly", "challenge", "league"} {
		raw, err := freezeFixture(kind, 123, 42, teams)
		check(t, err)
		var frozen fixtureSnapshot
		check(t, json.Unmarshal(raw, &frozen))
		r, err := playFixture(raw)
		check(t, err)
		if frozen.Ratings[0] != want || frozen.Rules.Left.Slots[1].BaseStats != base || frozen.Teams[0].Starters[1].Player.Stats != front.Stats || r.Players[1].Stats != final {
			t.Fatal(kind, frozen.Ratings, r.Players[1], final)
		}
	}
}

func TestLineupGlobalOptimum(t *testing.T) {
	f := Formation{ID: 1, FormationInput: formationPresets()[0]}
	var players []LineupPlayer
	for i, pos := range []string{"GK", "CB", "CB", "CM", "CM", "CM", "CF"} {
		id := uint64(i + 1)
		players = append(players, LineupPlayer{ID: id, Identity: id, Positions: []string{pos}, Rating: 70, Starter: true})
	}
	players[1].Positions = []string{"CB", "CM"}
	players[1].Rating = 95
	players[3].Rating = 30
	players = append(players, LineupPlayer{ID: 8, Identity: 8, Positions: []string{"CB"}, Rating: 80}, LineupPlayer{ID: 9, Identity: 8, Positions: []string{"CM"}, Rating: 75})
	best := bestLineup(f, players, false)
	if best.Score != 525 || !slices.Contains(best.Slots[3:6], uint64(2)) || !slices.Contains(best.Slots[1:3], uint64(8)) || len(best.Missing) != 0 {
		t.Fatal(best)
	}
	old := bestLineup(f, players, true)
	if old.Score != 475 || !slices.Contains(old.Slots[1:3], uint64(2)) {
		t.Fatal(old)
	}
	gap := bestLineup(f, players[1:], false)
	if len(gap.Missing) != 1 || gap.Missing[0] != 1 {
		t.Fatal(gap)
	}
}
