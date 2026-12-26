package game

import (
	"reflect"
	"slices"
	"testing"

	"football/internal/match"
)

func TestRedBlackCatalog(t *testing.T) {
	s := New(database(t), true)
	x := snapshot(t, s, register(t, s, "catalog"))
	want := sourceTestVersion(t, 301)
	if len(x.Versions) != 934 || !slices.Contains(x.Versions, want) {
		t.Fatalf("missing legend 301 in %d versions", len(x.Versions))
	}
	owned := map[uint64]bool{}
	for _, p := range x.Players {
		owned[p.VersionID] = true
	}
	for _, c := range x.Cards {
		owned[c.VersionID] = true
	}
	if owned[301] || len(owned) != 9 {
		t.Fatalf("unexpected starting collection: %v", owned)
	}
}

func TestCrownPracticeThreshold(t *testing.T) {
	for _, tc := range []struct {
		name         string
		level        int
		worn, active bool
	}{
		{"unworn", 9, false, false}, {"+8", 8, true, false}, {"+9", 9, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := Snapshot{Versions: slices.Clone(starters[:])}
			x.Versions[6] = sourceTestVersion(t, 105)
			for i, v := range x.Versions {
				x.Players = append(x.Players, gamePlayer{ID: uint64(i + 1), VersionID: v.ID, Starter: true})
			}
			x.Cards = []gameCard{{VersionID: 105, Level: tc.level}}
			if tc.worn {
				x.Cards[0].PlayerID = &x.Players[6].ID
			}
			x.populateStats(sourceTestProfiles(t))
			var players [14]match.Player
			check(t, practiceRoster(x, &players))
			p := players[6]
			if p.Active != tc.active || p.Skill != "蓝白加冕" || p.SkillRule.ID != "blue_white_crown" || p.SkillRule.Bonus != 0 || x.Players[6].SkillLevel == nil || *x.Players[6].SkillLevel != 9 {
				t.Fatalf("wrong crown threshold: %+v", p)
			}
			r := match.Simulate([2]string{}, players, 1)
			fired := slices.ContainsFunc(r.Events, func(e match.Event) bool { return e.Actor == 6 && e.Kind == "shot" && e.Skill == p.Skill })
			if fired != tc.active || (len(r.Statuses) != 0) != tc.active {
				t.Fatalf("skill fired=%v statuses=%d active=%v", fired, len(r.Statuses), tc.active)
			}
		})
	}
}

func TestDrillsRequireActiveBinding(t *testing.T) {
	s := New(database(t), true)
	check(t, s.db.Model(&gameVersionProfile{}).Where("version_id = ?", 105).Update("skill_level", nil).Error)
	_, err := s.CrownDrill()
	wantError(t, err, ErrNotFound)
	check(t, s.db.Model(&gameVersion{}).Where("id = ?", 301).Update("tombstoned", true).Error)
	_, err = s.RedBlackDrill()
	wantError(t, err, ErrNotFound)
}

func TestCrownDrillReplay(t *testing.T) {
	s := New(database(t), true)
	r, err := s.CrownDrill()
	check(t, err)
	replay, err := s.CrownDrill()
	check(t, err)
	if r.Seed != 2 || !reflect.DeepEqual(r, replay) {
		t.Fatal("crown drill must use fixed seed 2")
	}
	sim := match.Simulate(r.Clubs, r.Players, r.Seed)
	sim.Rules = r.Rules
	if !reflect.DeepEqual(r, sim) || r.Events[len(r.Events)-1].Score != r.Score {
		t.Fatal("crown drill does not match the fixed simulation")
	}
	first := slices.IndexFunc(r.Events, func(e match.Event) bool { return e.Skill != "" })
	if first < 0 || r.Events[first].Actor != 6 || r.Events[first].Kind != "shot" || r.Events[first].Skill != "蓝白加冕" {
		t.Fatal("missing crown shot")
	}
	for seed := uint32(1); seed <= 12; seed++ {
		events := match.Simulate(r.Clubs, r.Players, seed).Events
		for i, e := range events {
			if e.Kind != "miss" {
				continue
			}
			if i == 0 || i+1 >= len(events) || events[i-1].Kind != "shot" || events[i-1].Actor != e.Actor || events[i-1].MS >= e.MS || events[i+1].MS < e.MS {
				t.Fatal("invalid miss sequence", e)
			}
			if events[i+1].Kind == "goal_kick" {
				return
			}
		}
	}
	t.Fatal("no miss followed by a goal kick")
}

func TestRedBlackPractice(t *testing.T) {
	for _, tc := range []struct {
		name         string
		level        int
		worn, active bool
	}{
		{"unworn", 9, false, false}, {"+8", 8, true, false}, {"+9", 9, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := Snapshot{Versions: slices.Clone(starters[:])}
			x.Versions[1] = sourceTestVersion(t, 301)
			for i, v := range x.Versions {
				x.Players = append(x.Players, gamePlayer{ID: uint64(i + 1), VersionID: v.ID, Starter: true})
			}
			x.Cards = []gameCard{{VersionID: 301, Level: tc.level}}
			if tc.worn {
				x.Cards[0].PlayerID = &x.Players[1].ID
			}
			x.populateStats(sourceTestProfiles(t))
			var players [14]match.Player
			check(t, practiceRoster(x, &players))
			p := players[1]
			rule := p.SkillRule
			if p.Active != tc.active || p.Skill != "红黑之魂" || rule.ID != "red_black_soul" || rule.DirectChance != 35 || rule.Bonus != 0 || rule.Cooldown != 900 {
				t.Fatalf("wrong practice player: %+v", p)
			}
			r := match.Simulate([2]string{}, players, 1)
			fired := slices.ContainsFunc(r.Events, func(e match.Event) bool {
				return e.Actor == 1 && e.Kind == "intercept" && e.Skill == p.Skill
			})
			if fired != tc.active || (len(r.Statuses) != 0) != tc.active {
				t.Fatalf("skill fired=%v statuses=%d", fired, len(r.Statuses))
			}
		})
	}
}

func TestRedBlackSuppressedShotAdvances(t *testing.T) {
	r, err := New(database(t), true).RedBlackDrill()
	check(t, err)
	var shots [2]int
	for _, e := range r.Events {
		if e.Kind == "shot" {
			shots[e.Actor/7]++
		}
	}
	if shots != r.Shots {
		t.Fatalf("recorded shots %v, counted %v", shots, r.Shots)
	}
	players := r.Players
	if players[1].SkillRule.Effects == nil {
		t.Fatal("missing defender effects")
	}
	var stats match.EffectSet
	for _, effect := range *players[1].SkillRule.Effects {
		if effect.Kind != "shot_chance" {
			stats = append(stats, effect)
		}
	}
	players[1].SkillRule.Effects = &stats
	plain := match.Simulate(r.Clubs, players, r.Seed)
	suppression := func(s match.Status) bool {
		return s.Source == 1 && s.Kind == "shot_chance" && s.Percent == -8 && s.Target >= 7 && s.End > s.Start && s.End <= s.Start+300
	}
	if !slices.ContainsFunc(r.Statuses, suppression) || slices.ContainsFunc(plain.Statuses, suppression) {
		t.Fatal("suppression interval not tied to the defender effect")
	}
}

func TestSkillRuleByVersion(t *testing.T) {
	x := Snapshot{Versions: slices.Clone(lineupA[:])}
	for i, v := range x.Versions {
		x.Versions[i] = sourceTestVersion(t, v.ID)
	}
	// Another version of the same forward must not inherit the dedicated rule.
	x.Versions[10].Name, x.Versions[10].PlayerID = x.Versions[0].Name, x.Versions[0].PlayerID
	for i, v := range x.Versions {
		x.Players = append(x.Players, gamePlayer{ID: uint64(i + 1), VersionID: v.ID, Starter: i < 7})
		x.Cards = append(x.Cards, gameCard{VersionID: v.ID, Level: 9, PlayerID: &x.Players[i].ID})
	}
	x.populateStats(sourceTestProfiles(t))
	for _, p := range x.Players {
		if p.SkillRule.ID != "" || p.SkillActive || p.SkillStatus != "described" || p.PreviewKey != "" {
			t.Fatalf("described source skill acquired executable capability: %+v", p)
		}
	}
	var players [14]match.Player
	check(t, practiceRoster(x, &players))
	r := match.Simulate([2]string{}, players, 1)
	fw := r.Players[6]
	if fw.Active || fw.Skill != "纽卡之子" || fw.SkillRule.ID != "" {
		t.Fatalf("expected described, unimplemented forward: %+v", fw)
	}
	players[6].Skill = ""
	if !slices.Equal(r.Events, match.Simulate(r.Clubs, players, r.Seed).Events) {
		t.Fatal("inactive skill changed play")
	}
	shot := false
	for _, e := range r.Events {
		shot = shot || e.Actor == 6 && e.Kind == "shot"
		if e.Skill != "" {
			t.Fatalf("inactive skill fired: %q", e.Skill)
		}
	}
	if !shot {
		t.Fatal("sample must include a shot by the inactive forward")
	}

}

func TestPracticeRoster(t *testing.T) {
	s := New(database(t), true)
	id := register(t, s, "friendly")
	x := snapshot(t, s, id)
	var players [14]match.Player
	check(t, practiceRoster(x, &players))
	for i, p := range x.Players {
		if players[i].ID != p.ID || players[i].Stats != p.Stats || players[i+7].Position != players[i].Position {
			t.Fatalf("slot %d", i)
		}
	}
	x.Players[0].Starter = false
	wantError(t, practiceRoster(x, &players), ErrInvalid)
	x.Players[0].Starter = true
	x.Players[0].VersionID = 7
	wantError(t, practiceRoster(x, &players), ErrInvalid)
	x.Players[0].VersionID = 1
	x.Players[0].ID = x.Players[1].ID
	wantError(t, practiceRoster(x, &players), ErrInvalid)
}
