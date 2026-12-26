package game

import (
	"errors"
	"reflect"
	"testing"

	"football/internal/cards"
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
