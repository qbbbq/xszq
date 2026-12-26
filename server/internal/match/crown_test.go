package match

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

func crownRule(t *testing.T) SkillRule {
	t.Helper()
	var rule SkillRule
	const raw = `{"id":"blue_white_crown","trigger":"shot","bonus":0,"on_target_bonus":15,"goal_bonus":13,"cooldown":300,"effect":"shot","dedicated":true,"effects":[{"scope":"allies","kind":"stat","stat":0,"percent":4,"seconds":900}]}`
	if err := json.Unmarshal([]byte(raw), &rule); err != nil {
		t.Fatal(err)
	}
	return rule
}

func crownContest(t *testing.T, seed uint64, team int) game {
	t.Helper()
	g := effectGame(seed)
	g.owner = team*7 + 6
	g.Players[g.owner].Active = true
	g.Players[g.owner].SkillRule = crownRule(t)
	g.positions[g.owner] = [2]int{attackX(team, 750), 260}
	g.positions[(1-team)*7] = [2]int{attackX(team, 948), 290}
	return g
}

// Find exact PCG rolls, not a sample-based estimate of either probability.
func crownSeed(t *testing.T, first, second int) uint64 {
	t.Helper()
	for seed := range uint64(200000) {
		rng := rand.New(rand.NewPCG(seed, 7))
		if rng.IntN(100) == first && (second < 0 || rng.IntN(100) == second) {
			return seed
		}
	}
	t.Fatalf("no seed for rolls %d, %d", first, second)
	return 0
}

func TestCrownRuleJSON(t *testing.T) {
	b, err := json.Marshal(crownRule(t))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]float64{"bonus": 0, "on_target_bonus": 15, "goal_bonus": 13, "cooldown": 300} {
		if fields[key] != want {
			t.Errorf("%s = %v, want %v", key, fields[key], want)
		}
	}
	var zero SkillRule
	b, err = json.Marshal(zero)
	if err != nil {
		t.Fatal(err)
	}
	var empty map[string]any
	if err := json.Unmarshal(b, &empty); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"on_target_bonus", "goal_bonus"} {
		if _, ok := empty[key]; ok {
			t.Errorf("zero %s must be omitted", key)
		}
	}
}

func TestCrownShotThresholds(t *testing.T) {
	for _, tc := range []struct {
		name               string
		first, second      int
		active             bool
		attack, keeping, x int
		goalBonus          int
		want               string
	}{
		{"active-on-target-94", 94, 44, true, 80, 80, 750, 13, "goal"},
		{"active-miss-95", 95, -1, true, 80, 80, 750, 13, "miss"},
		{"inactive-on-target-79", 79, 31, false, 80, 80, 750, 13, "goal"},
		{"inactive-miss-80", 80, -1, false, 80, 80, 750, 13, "miss"},
		{"active-goal-44", 0, 44, true, 80, 80, 750, 13, "goal"},
		{"active-save-45", 0, 45, true, 80, 80, 750, 13, "save"},
		{"inactive-goal-31", 0, 31, false, 80, 80, 750, 13, "goal"},
		{"inactive-save-32", 0, 32, false, 80, 80, 750, 13, "save"},
		{"floor-goal-17", 0, 17, true, 0, 200, 750, 13, "goal"},
		{"floor-save-18", 0, 18, true, 0, 200, 750, 13, "save"},
		{"ceiling-goal-97", 0, 97, true, 300, 0, 750, 13, "goal"},
		{"ceiling-save-98", 0, 98, true, 300, 0, 750, 13, "save"},
		{"cap-at-100", 0, 99, true, 300, 0, 750, 20, "goal"},
		{"stats-and-distance-goal", 0, 64, true, 100, 80, 850, 13, "goal"},
		{"stats-and-distance-save", 0, 65, true, 100, 80, 850, 13, "save"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seed := crownSeed(t, tc.first, tc.second)
			for team := range 2 {
				g := crownContest(t, seed, team)
				a, keeper := g.owner, (1-team)*7
				g.Players[a].Active = tc.active
				g.Players[a].Stats[0], g.Players[keeper].Stats[4] = tc.attack, tc.keeping
				g.positions[a][0] = attackX(team, tc.x)
				if err := json.Unmarshal([]byte(fmt.Sprintf(`{"goal_bonus":%d}`, tc.goalBonus)), &g.Players[a].SkillRule); err != nil {
					t.Fatal(err)
				}
				goal := g.shoot()
				if len(g.Events) < 2 || g.Events[0].Kind != "shot" || g.Events[1].Kind != tc.want || goal != (tc.want == "goal") {
					t.Fatalf("team %d seed %d: goal=%t events=%+v, want %s", team, seed, goal, g.Events, tc.want)
				}
				wantRNG := rand.New(rand.NewPCG(seed, 7))
				wantRNG.IntN(100)
				if tc.want != "miss" {
					wantRNG.IntN(100)
				}
				if g.rng.Uint64() != wantRNG.Uint64() {
					t.Fatal("expected one on-target roll and a conditional goal roll only")
				}
			}
		})
	}
}

func TestCrownEligibility(t *testing.T) {
	for _, mode := range []string{"ready", "inactive", "cooldown", "stun", "down", "no-skill", "wrong-trigger"} {
		for _, first := range []int{79, 80} {
			t.Run(fmt.Sprintf("%s/%d", mode, first), func(t *testing.T) {
				second := 32
				if first == 80 {
					second = 44
				}
				g := crownContest(t, crownSeed(t, first, second), 0)
				switch mode {
				case "ready":
					g.ready[6] = g.second
				case "inactive":
					g.Players[6].Active = false
				case "cooldown":
					g.ready[6] = g.second + 1
				case "stun", "down":
					g.startEffect(8, 6, Effect{Scope: "opponent", Kind: mode, Seconds: 30})
				case "no-skill":
					g.Players[6].Skill = ""
				case "wrong-trigger":
					g.Players[6].SkillRule.Trigger = "pass"
				}
				before, ready := len(g.Statuses), g.ready
				g.shoot()
				want := "save"
				if mode == "ready" {
					want = "goal"
				} else if first == 80 {
					want = "miss"
				}
				if len(g.Events) < 2 || g.Events[1].Kind != want {
					t.Fatalf("events=%+v, want %s", g.Events, want)
				}
				if mode == "ready" {
					if g.Events[0].Skill != g.Players[6].Skill || g.ready[6] != 400 || len(g.Statuses) != before+7 {
						t.Fatal("ready skill must record cooldown and all seven timed effects")
					}
				} else if g.Events[0].Skill != "" || g.ready != ready || len(g.Statuses) != before {
					t.Fatal("ineligible skill changed cooldown, effects or skill label")
				}
			})
		}
	}
}

func TestCrownMissRestart(t *testing.T) {
	seed := crownSeed(t, 95, -1)
	for team := range 2 {
		g := crownContest(t, seed, team)
		a, keeper := g.owner, (1-team)*7
		g.Players[keeper].Active = true
		g.Players[keeper].SkillRule = SkillRule{Trigger: "save", Bonus: 60, Cooldown: 300,
			Effects: &EffectSet{{Scope: "opponent", Kind: "down", Seconds: 30}}}
		g.startEffect(a-3, a, Effect{Scope: "self", Kind: "stat", Stat: 1, Percent: 10})
		g.startEffect(keeper+1, a, Effect{Scope: "self", Kind: "stat", Stat: 2, Percent: 10})
		from, destination := g.positions[a], [2]int{attackX(team, 1000), 460}
		if g.shoot() || len(g.Events) != 3 {
			t.Fatalf("team %d: expected shot, miss, goal_kick: %+v", team, g.Events)
		}
		shot, miss, restart := g.Events[0], g.Events[1], g.Events[2]
		midpoint := [2]int{(from[0] + destination[0]) / 2, (from[1] + destination[1]) / 2}
		if shot.Kind != "shot" || shot.Second != 100 || shot.Actor != a || shot.Target != keeper || shot.Ball != midpoint || shot.Skill != g.Players[a].Skill {
			t.Fatalf("wrong shot: %+v", shot)
		}
		if miss.Kind != "miss" || miss.Second != 104 || miss.Actor != a || miss.Target != keeper || miss.Ball != destination || miss.Skill != "" {
			t.Fatalf("wrong miss: %+v", miss)
		}
		if restart.Kind != "goal_kick" || restart.Second != 106 || restart.Actor != keeper || restart.Target != keeper || restart.Ball != restart.Positions[keeper] || restart.Skill != "" || g.owner != keeper {
			t.Fatalf("wrong restart or owner: %+v owner=%d", restart, g.owner)
		}
		if g.Shots[team] != 1 || g.Score != [2]int{} || g.Saves != [2]int{} || g.ready[keeper] != 0 || g.ready[a] != 400 {
			t.Fatal("miss counted as a goal/save or spent keeper cooldown")
		}
		if len(g.Statuses) != 9 || g.Statuses[0].End != 104 || g.Statuses[1].End != 104 {
			t.Fatalf("miss must end possession effects: %+v", g.Statuses)
		}
		for _, s := range g.Statuses[2:] {
			if s.Source != a || s.Start != 100 || s.End != 1000 || s.Target/7 != team {
				t.Fatalf("timed crown effect changed on miss: %+v", s)
			}
		}
		g.second++
		g.advance()
		pass := g.Events[3]
		if pass.Kind != "pass" || pass.Actor != keeper || pass.Target/7 != keeper/7 || pass.Target%7 < 1 || pass.Target%7 > 2 || pass.Ball != pass.Positions[pass.Target] || pass.Skill != "" {
			t.Fatalf("keeper must pass normally after goal kick: %+v", pass)
		}
	}
}

func TestCrownEffectsDoNotChangeCurrentShot(t *testing.T) {
	// A fresh +4% turns 100 into 104, changing 55% to 57% if applied too early.
	for _, second := range []int{54, 55, 56, 57} {
		g := crownContest(t, crownSeed(t, 0, second), 0)
		g.Players[6].Stats[0] = 100
		if goal := g.shoot(); goal != (second < 55) {
			t.Fatalf("goal roll %d inherited the freshly recorded +4%% effect", second)
		}
		if g.stateAt(6, 104).stats[0] != 104 || g.Players[6].Stats[0] != 100 {
			t.Fatal("effect must apply after the contest without mutating base stats")
		}
	}
	// Neither the keeper's impact-time state nor its eligibility can inherit new shot effects.
	for _, duration := range []int{4, 5} {
		for _, second := range []int{24, 25, 34, 35, 58, 59, 64, 65} {
			g := crownContest(t, crownSeed(t, 0, second), 0)
			g.Players[7].Active = true
			g.ready[7] = 104
			g.startEffect(3, 7, Effect{Scope: "opponent", Kind: "stun", Seconds: duration})
			g.startEffect(3, 7, Effect{Scope: "opponent", Kind: "stat", Stat: 4, Percent: -50, Seconds: duration})
			*g.Players[6].SkillRule.Effects = append(*g.Players[6].SkillRule.Effects,
				Effect{Scope: "opponent", Kind: "down", Seconds: 30},
				Effect{Scope: "opponent", Kind: "stat", Stat: 4, Percent: -100, Seconds: 30})
			chance := 35 // Existing keeper skill is ready at impact: 32 - 20/2 + 13.
			if duration == 5 {
				chance = 65 // Existing stun disables the save bonus; keeping is 40.
			}
			goal := g.shoot()
			if goal != (second < chance) {
				t.Fatalf("duration %d roll %d: new effects leaked into impact-time contest", duration, second)
			}
			if !goal && (g.Events[1].Skill != g.Players[7].Skill || g.ready[7] != 404) && duration == 4 {
				t.Fatal("ready keeper skill must record only on an actual save")
			}
			if goal && g.ready[7] != 104 || duration == 5 && g.Events[1].Skill != "" {
				t.Fatal("failed or disabled keeper skill spent cooldown or recorded a label")
			}
		}
	}
}

func TestCrownEffectRefreshAndExpiry(t *testing.T) {
	seed := crownSeed(t, 95, -1)
	g := crownContest(t, seed, 0)
	g.shoot()
	for _, second := range []int{399, 400} {
		g.owner, g.second, g.rng = 6, second, rand.New(rand.NewPCG(seed, 7))
		g.shoot()
		if got := len(g.Statuses); got != map[int]int{399: 7, 400: 14}[second] {
			t.Fatalf("at %d: unexpected status count %d", second, got)
		}
	}
	if g.ready[6] != 700 {
		t.Fatalf("refreshed cooldown = %d, want 700", g.ready[6])
	}
	for i := range 7 {
		old, fresh := g.Statuses[i], g.Statuses[i+7]
		if old != (Status{Source: 6, Target: i, Start: 100, End: 400, Kind: "stat", Stat: 0, Percent: 4}) ||
			fresh != (Status{Source: 6, Target: i, Start: 400, End: 1300, Kind: "stat", Stat: 0, Percent: 4}) {
			t.Fatalf("bad refresh intervals: %+v %+v", old, fresh)
		}
		for _, second := range []int{400, 1000, 1299, 1300} {
			want := 83
			if second == 1300 {
				want = 80
			}
			if g.stateAt(i, second).stats[0] != want || g.Players[i].Stats[0] != 80 {
				t.Fatalf("player %d at %d: effect stacked, expired incorrectly, or mutated stats", i, second)
			}
		}
	}
	g.second = 2700
	g.record("halftime", 7, 7, g.positions[7], "")
	if g.Statuses[7].End != 1300 {
		t.Fatal("halftime changed an expired timed buff")
	}
}

func TestCrownOnlyIDChangesShotPath(t *testing.T) {
	for seed := range uint64(128) {
		g := crownContest(t, seed, 0)
		g.Players[6].SkillRule.ID = "another-shot-skill"
		plain := g
		plain.Players[6].SkillRule = SkillRule{ID: "another-shot-skill", Trigger: "shot", Cooldown: 300,
			Effect: "shot", Dedicated: true, Effects: g.Players[6].SkillRule.Effects}
		plain.rng = rand.New(rand.NewPCG(seed, 7))
		goal, wantGoal := g.shoot(), plain.shoot()
		// The input rules intentionally differ only in unused probability fields.
		g.Players = plain.Players
		if goal != wantGoal || !reflect.DeepEqual(g.Report, plain.Report) {
			t.Fatalf("seed %d: non-crown fields changed legacy play", seed)
		}
		if g.rng.Uint64() != plain.rng.Uint64() {
			t.Fatalf("seed %d: non-crown roll sequence changed", seed)
		}
	}
}

func TestCrownReplayInvariants(t *testing.T) {
	var outcomes = map[string]int{}
	for _, active := range []bool{false, true} {
		p := lineup()
		for _, i := range []int{6, 13} {
			p[i].Active, p[i].SkillRule = active, crownRule(t)
		}
		for seed := range uint32(128) {
			r := Simulate(clubs, p, seed)
			if !reflect.DeepEqual(r.Players, p) || !reflect.DeepEqual(r, Simulate(clubs, p, seed)) {
				t.Fatalf("seed %d: inputs changed or nondeterministic replay", seed)
			}
			var shots, goals, saves, misses [2]int
			prev := Event{Second: -1}
			for j, e := range r.Events {
				if e.Second <= prev.Second || e.Second > 5400 || e.Actor < 0 || e.Actor >= 14 || e.Target < 0 || e.Target >= 14 {
					t.Fatalf("seed %d: invalid clock or player index: %+v", seed, e)
				}
				points := append([][2]int{e.Ball}, e.Positions[:]...)
				for _, point := range points {
					if point[0] < 0 || point[0] > 1000 || point[1] < 0 || point[1] > 600 {
						t.Fatalf("seed %d: invalid coordinate: %+v", seed, e)
					}
				}
				team := e.Actor / 7
				if (prev.Kind == "shot") != (e.Kind == "goal" || e.Kind == "save" || e.Kind == "miss") ||
					(prev.Kind == "miss") != (e.Kind == "goal_kick") {
					t.Fatalf("seed %d: disconnected shot outcome/restart: %s -> %s", seed, prev.Kind, e.Kind)
				}
				if prev.Kind == "shot" && e.Second != prev.Second+4 || prev.Kind == "miss" && e.Second != prev.Second+2 {
					t.Fatalf("seed %d: wrong flight/restart delay", seed)
				}
				if prev.Kind == "goal_kick" && (e.Kind != "pass" || e.Actor != prev.Actor || e.Target/7 != team || e.Skill != "") {
					t.Fatalf("seed %d: keeper failed to pass after restart: %+v", seed, e)
				}
				switch e.Kind {
				case "shot":
					shots[team]++
				case "goal":
					goals[team]++
				case "save":
					saves[team]++
				case "miss":
					misses[team]++
					if e.Actor != prev.Actor || e.Target != prev.Target || e.Ball != [2]int{attackX(team, 1000), 460} || e.Skill != "" {
						t.Fatalf("seed %d: wrong miss payload: %+v", seed, e)
					}
				case "goal_kick":
					if e.Actor != prev.Target || e.Actor%7 != 0 || e.Target != e.Actor || e.Ball != e.Positions[e.Actor] || e.Skill != "" {
						t.Fatalf("seed %d: wrong goal_kick payload: %+v", seed, e)
					}
				}
				outcomes[e.Kind]++
				if e.Kind == "end" && j != len(r.Events)-1 {
					t.Fatal("end is not last")
				}
				prev = e
			}
			if prev.Kind != "end" || prev.Second != 5400 || r.Shots != shots || r.Score != goals || r.Saves != saves {
				t.Fatalf("seed %d: incorrect report totals/boundaries", seed)
			}
			for team := range 2 {
				if shots[team] != goals[team]+saves[1-team]+misses[team] {
					t.Fatalf("seed %d team %d: shots do not reconcile", seed, team)
				}
			}
		}
	}
	for _, kind := range []string{"goal", "save", "miss", "goal_kick"} {
		if outcomes[kind] == 0 {
			t.Errorf("no %s outcome exercised", kind)
		}
	}
}
