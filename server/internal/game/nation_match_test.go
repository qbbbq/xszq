package game

import (
	"errors"
	"reflect"
	"testing"

	"football/internal/cards"
	"football/internal/match"
	"gorm.io/gorm"
)

func nationMatchSeason(t *testing.T, db *gorm.DB) NationSeason {
	t.Helper()
	_, ids, err := installJapan(db)
	check(t, err)
	input := formationPresets()[1]
	input.Slots[0].SlotID, input.Slots[6].SlotID = 7, 1
	f, err := New(db, true).SaveFormation(0, input)
	check(t, err)
	s := NationSeason{Country: "Japan", Formation: f.Name, Players: ids}
	for i, percent := range []int{0, 10, 20, 35, 50} {
		s.Levels = append(s.Levels, NationLevel{Enhance: 1 + 2*i, Skill: 9 - 2*i, Percent: percent, Fixed: 10 * i})
	}
	return s
}

func TestNationMatchReport(t *testing.T) {
	db := database(t)
	s := nationMatchSeason(t, db)
	owner := register(t, New(db, true), "nationmatch")
	before, err := matchRoster(db, owner)
	check(t, err)
	profiles, err := loadCatalogProfiles(db, s.Players...)
	check(t, err)
	var catalog Snapshot
	check(t, catalog.loadPlayerStats(db, s.Players))
	for i, level := range s.Levels {
		team, err := buildNation(db, s, i+1)
		check(t, err)
		r, err := simulateNation(db, owner, team, 42)
		check(t, err)
		if r.Seed != 42 || len(r.Events) == 0 || r.Clubs != [2]string{before.Club, s.Country} || team.Formation != s.Formation || len(team.Players) != 7 || team.Rating <= 0 {
			t.Fatal(i, r.Clubs, team.Rating)
		}
		for j, id := range s.Players {
			p := profiles[id]
			factor := map[cards.Quality]int{cards.Purple: 110, cards.Orange: 120}[japanRoster[j].quality]
			want := p.BaseAttributes.Growth(30, level.Enhance, factor).Summary()
			for k, stat := range want {
				want[k] = stat*(100+level.Percent)/100 + level.Fixed
			}
			got, preview := r.Players[7+j], team.Players[j]
			public := team.Squad[j]
			public.Resistance = 0
			if got.Stats != want || got.Attributes.Summary() != want || preview.Stats != want || preview.ID != id || got.ID != id ||
				got.Position != []string{"GK", "DF", "DF", "MF", "MF", "MF", "FW"}[j] || got.Position != preview.Position ||
				!got.Active || got.SkillRule.Live == nil || got.SkillRule.Live.Chance != (catalog.live[id].Live.Chance*level.Skill+8)/9 ||
				got.SkillRule.ID != catalog.live[id].ID || got.Skill != preview.Skill || !reflect.DeepEqual(got, public) {
				t.Fatalf("difficulty %d slot %d: want %v, preview %+v, report %+v", i+1, j, want, preview, got)
			}
		}
		again, err := simulateNation(db, owner, team, 42)
		check(t, err)
		if !reflect.DeepEqual(r, again) {
			t.Fatal("replay drift")
		}
	}
	after, err := matchRoster(db, owner)
	check(t, err)
	if !reflect.DeepEqual(before.Players, after.Players) {
		t.Fatal("player stats changed")
	}
}

func TestNationBaseOnlyLineup(t *testing.T) {
	db := database(t)
	svc := New(db, true)
	owner := register(t, svc, "nationbase")
	seasons, err := svc.Nations()
	check(t, err)
	s := seasons[0]
	// A bare defender and a forward whose skill only exists in the catalog.
	forward := catalogInput()
	forward.Country, forward.Quality = s.Country, int(cards.Purple)
	defender := forward
	defender.ID, defender.PlayerID, defender.Code = 9002, 902, "nation-base-cb"
	defender.Name, defender.Positions = "无技能后卫", []string{"CB"}
	defender.Skill, defender.SkillLevel = "", nil
	for _, input := range []CreatePlayerInput{forward, defender} {
		_, err := svc.CreateCatalogPlayer(input)
		check(t, err)
	}
	s.Players[1], s.Players[6] = defender.ID, forward.ID
	other := defender
	other.ID, other.Code = 9003, "nation-base-cb-alt"
	_, err = svc.CreateCatalogPlayer(other)
	check(t, err)
	misplaced := append([]uint64(nil), s.Players...)
	misplaced[1], misplaced[6] = misplaced[6], misplaced[1]
	duplicate := append([]uint64(nil), s.Players...)
	duplicate[2] = other.ID // Different version, same identity, both eligible at CB.
	for _, players := range [][]uint64{misplaced, duplicate, s.Players[:6]} {
		bad := s
		bad.Players = players
		for _, action := range []string{"save", "publish"} {
			_, err = svc.SaveNation(action, bad)
			wantError(t, err, ErrInvalid)
		}
	}
	draft, err := svc.SaveNation("save", s)
	check(t, err)
	published, err := svc.SaveNation("publish", draft)
	check(t, err)
	state, err := svc.Nation(owner)
	check(t, err)
	if state.Season == nil || state.Season.ID != published.ID || len(state.Teams) != 5 {
		t.Fatal("missing published national team previews")
	}
	profiles, err := loadCatalogProfiles(db, defender.ID, forward.ID)
	check(t, err)
	for i, team := range state.Teams {
		level := s.Levels[i]
		if len(team.Players) != 7 || !team.Squad[0].Active || team.Players[0].Skill == "" {
			t.Fatalf("difficulty %d: incomplete lineup or lost goalkeeper skill", i+1)
		}
		for _, j := range []int{1, 6} {
			id := s.Players[j]
			want := profiles[id].BaseAttributes.Growth(30, level.Enhance, 110).Summary()
			for k, stat := range want {
				want[k] = stat*(100+level.Percent)/100 + level.Fixed
			}
			p, preview := team.Squad[j], team.Players[j]
			if preview.ID != id || preview.Skill != "" || preview.Stats != want || p.ID != id || p.Stats != want || p.Active || p.Skill != "" || !reflect.DeepEqual(p.SkillRule, match.SkillRule{}) {
				t.Fatalf("difficulty %d slot %d: invalid base-only preview %+v, player %+v", i+1, j, preview, p)
			}
		}
	}
	result, err := svc.NationAction(owner, "base-only", "play", published.ID, 1)
	check(t, err)
	if result.Report == nil || len(result.Report.Events) == 0 {
		t.Fatal("missing national match report")
	}
	for _, j := range []int{1, 6} {
		p := result.Report.Players[7+j]
		if p.ID != s.Players[j] || p.Active || p.Skill != "" || !reflect.DeepEqual(p.SkillRule, match.SkillRule{}) || p.Stats != state.Teams[0].Players[j].Stats {
			t.Fatalf("slot %d did not play with previewed base abilities: %+v", j, p)
		}
		for _, e := range result.Report.Events {
			if e.Actor == 7+j && e.Skill != "" {
				t.Fatalf("slot %d cast %q without an enabled skill", j, e.Skill)
			}
		}
	}
	stored, err := svc.CatalogPlayer(forward.ID)
	check(t, err)
	if stored.Skill != forward.Skill || stored.SkillStatus == "implemented" {
		t.Fatal("national match changed the original catalog skill")
	}
}

func TestNationMatchInvalid(t *testing.T) {
	db := database(t)
	s := nationMatchSeason(t, db)
	reject := func(s NationSeason, difficulty int) {
		t.Helper()
		if _, err := buildNation(db, s, difficulty); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected invalid season, got %v", err)
		}
	}
	reject(s, 0)
	reject(s, 6)
	bad := s
	bad.Formation = "1"
	reject(bad, 1)
	bad = s
	bad.Players = append([]uint64(nil), s.Players...)
	bad.Players[1], bad.Players[6] = bad.Players[6], bad.Players[1]
	reject(bad, 1)
	bad.Players[1], bad.Players[6] = s.Players[2], s.Players[6]
	reject(bad, 1)
	bad = s
	bad.Players = append([]uint64(nil), s.Players...)
	bad.Players[3], bad.Players[4] = bad.Players[4], bad.Players[3]
	reject(bad, 1)
	for _, q := range []cards.Quality{cards.Blue, cards.Green} {
		check(t, db.Model(&gameVersion{}).Where("id = ?", s.Players[0]).Update("quality", q).Error)
		reject(s, 1)
	}
}
