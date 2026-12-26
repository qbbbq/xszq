package match

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func TestLegacyReplayDigest(t *testing.T) {
	p := lineup()
	for i := range p {
		p[i].Active = true
	}
	h := sha256.New()
	for _, seed := range []uint32{0, 7, 42, ^uint32(0)} {
		r := Simulate(clubs, p, seed)
		if !reflect.DeepEqual(r.Players, p) {
			t.Fatal("simulation changed training inputs")
		}
		// Legacy reports omitted the now-explicit training rules. Hash all other fields unchanged.
		for i := range r.Players {
			r.Players[i].SkillRule = SkillRule{}
		}
		if err := json.NewEncoder(h).Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	const want = "76a56e5ee05303034566678c76baf80f0af43baeadde7260fed7c20469ebed78"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Fatalf("legacy replay changed: %s", got)
	}
}

func effectGame(seed uint64) game {
	g := game{Report: Report{Players: lineup()}, owner: 6, second: 100, rng: rand.New(rand.NewPCG(seed, 7))}
	for i := range g.positions {
		g.positions[i] = [2]int{500, 300}
	}
	return g
}

func applyEffects(g *game, source, target int, effects ...Effect) {
	set := EffectSet(effects)
	g.Players[source].SkillRule = SkillRule{Effects: &set}
	g.record("dribble", source, target, g.positions[source], g.Players[source].Skill)
}

func TestEffectScopeMirror(t *testing.T) {
	for team := range 2 {
		a, b := team*7, (1-team)*7
		for _, tc := range []struct {
			scope   string
			exclude bool
			target  int
			want    []int
		}{
			{"self", false, b + 4, []int{a + 6}},
			{"opponent", false, b, []int{b}},
			{"opponent", false, a + 3, nil},
			{"allies", true, b + 4, []int{a + 1, a + 2, a + 3, a + 4, a + 5, a + 6}},
			{"enemies", false, b + 4, []int{b, b + 1, b + 2, b + 3, b + 4, b + 5, b + 6}},
			{"enemies", true, b + 4, []int{b + 1, b + 2, b + 3, b + 4, b + 5, b + 6}},
		} {
			g := effectGame(0)
			g.owner = a + 6
			g.Players[g.owner].SkillRule.Effects = &EffectSet{{Scope: tc.scope, ExcludeKeeper: tc.exclude, Kind: "stun", Seconds: 10}}
			if tc.target/7 == team {
				g.pass(tc.target, "relay")
			} else {
				g.record("dribble", g.owner, tc.target, g.positions[g.owner], "skill")
			}
			var got []int
			for _, s := range g.Statuses {
				got = append(got, s.Target)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("team %d %s: got %v, want %v", team, tc.scope, got, tc.want)
			}
		}
	}
}

func TestExcludeKeeperSingleTargets(t *testing.T) {
	for team := range 2 {
		keeper, opponent := team*7, (1-team)*7
		for _, scope := range []string{"self", "opponent"} {
			g := effectGame(0)
			e := Effect{Scope: scope, ExcludeKeeper: true, Kind: "stun", Seconds: 10}
			applyEffects(&g, keeper, opponent, e)
			if len(g.Statuses) != 0 {
				t.Errorf("team %d %s: keeper not excluded: %+v", team, scope, g.Statuses)
			}
			applyEffects(&g, keeper+1, opponent+1, e)
			if len(g.Statuses) != 1 || g.Statuses[0].Target%7 != 1 {
				t.Errorf("team %d %s: expected only the outfielder: %+v", team, scope, g.Statuses)
			}
		}
	}
}

func TestEffectPossessionAndClock(t *testing.T) {
	for _, kind := range []string{"intercept", "save", "goal", "halftime", "end"} {
		t.Run(kind, func(t *testing.T) {
			g := effectGame(0)
			at := map[string]int{"intercept": 200, "save": 204, "goal": 204, "halftime": 2700, "end": 5400}[kind]
			g.second = at - 15
			applyEffects(&g, 6, 9, Effect{Scope: "opponent", Kind: "stun"}, Effect{Scope: "self", Kind: "down", Seconds: 60})
			g.second += 5
			g.pass(3, "")
			g.second = at
			if kind == "intercept" || kind == "save" {
				g.owner = 8
				if kind == "save" {
					g.owner = 7
				}
				g.Players[g.owner].SkillRule.Effects = &EffectSet{{Scope: "opponent", Kind: "stun"}}
				g.record(kind, g.owner, 3, g.positions[g.owner], "counter")
				g.second += 40
				g.record("intercept", 4, g.owner, g.positions[4], "")
				if len(g.Statuses) != 3 || g.Statuses[2].End != at+40 {
					t.Fatalf("new possession effect: %+v", g.Statuses)
				}
			} else {
				g.record(kind, 3, 7, g.positions[3], "")
			}
			if len(g.Statuses) < 2 || g.Statuses[0].End != at || g.Statuses[1].End != min(5400, at+45) {
				t.Fatalf("expected possession until %d and timed effect until %d: %+v", at, min(5400, at+45), g.Statuses)
			}
			if kind == "halftime" {
				g.Players[6].Active = true
				g.Players[6].SkillRule.Trigger = "shot"
				for _, second := range []int{2730, 2744, 2745} {
					if _, name := g.bonusAt(6, "shot", second); (name == "") != (second < 2745) {
						t.Errorf("at %d: skill %q", second, name)
					}
				}
			}
		})
	}
}

func TestEffectRefresh(t *testing.T) {
	g := effectGame(0)
	first := Effect{Scope: "opponent", Kind: "stat", Stat: 1, Percent: 40, Seconds: 50}
	applyEffects(&g, 6, 8, first, Effect{Scope: "opponent", Kind: "stat", Stat: 3, Percent: 30, Seconds: 40}, Effect{Scope: "opponent", Kind: "stun", Seconds: 15})
	g.second = 110
	applyEffects(&g, 5, 8, first)
	g.second = 120
	first.Percent = -20
	applyEffects(&g, 6, 8, first, Effect{Scope: "opponent", Kind: "stun", Seconds: 10})
	want := []Status{{6, 8, 100, 120, "stat", 1, 40}, {6, 8, 100, 140, "stat", 3, 30}, {6, 8, 100, 115, "stun", 0, 0},
		{5, 8, 110, 160, "stat", 1, 40}, {6, 8, 120, 170, "stat", 1, -20}, {6, 8, 120, 130, "stun", 0, 0}}
	if !slices.Equal(g.Statuses, want) {
		t.Fatalf("refresh must preserve other sources, attributes and expired intervals: %+v", g.Statuses)
	}
}

func TestDuplicateEffectsLastWins(t *testing.T) {
	g := effectGame(0)
	applyEffects(&g, 6, 8,
		Effect{Scope: "opponent", Kind: "stat", Stat: 1, Percent: 50, Seconds: 30},
		Effect{Scope: "opponent", Kind: "stun"},
		Effect{Scope: "opponent", Kind: "stat", Stat: 1, Percent: -25},
		Effect{Scope: "opponent", Kind: "stun", Seconds: 20},
	)
	if state := g.stateAt(8, 100); state.stats[1] != 60 || !state.stun {
		t.Fatalf("expected only the last effects to apply: %+v", state)
	}
	g.second = 110
	g.record("goal", 6, 7, [2]int{1000, 300}, "")
	want := []Status{
		{Source: 6, Target: 8, Start: 100, End: 110, Kind: "stat", Stat: 1, Percent: -25},
		{Source: 6, Target: 8, Start: 100, End: 120, Kind: "stun"},
	}
	if !slices.Equal(g.Statuses, want) {
		t.Fatalf("expected only the two replacement intervals: %+v", g.Statuses)
	}
}

func TestEffectControlsExpireIndependently(t *testing.T) {
	g := effectGame(0)
	g.positions[6][0] = 750
	g.Players[6].Active = true
	applyEffects(&g, 8, 6,
		Effect{Scope: "opponent", Kind: "down", Seconds: 5},
		Effect{Scope: "opponent", Kind: "stun", Seconds: 10},
		Effect{Scope: "opponent", Kind: "confuse", Seconds: 15},
	)
	g.second = 102
	applyEffects(&g, 8, 6, Effect{Scope: "opponent", Kind: "stun", Seconds: 6})
	if len(g.Statuses) != 4 || g.Statuses[1].End != 102 {
		t.Fatalf("stun did not refresh: %+v", g.Statuses)
	}
	for _, second := range []int{102, 105, 108, 115} {
		g.second = second
		_, skill := g.bonus(6, "shot")
		playmaking := g.stateAt(6, second).stats[2]
		if g.canShoot() != (second >= 105) || (skill != "") != (second >= 108) || (playmaking == 40) != (second < 115) {
			t.Fatalf("at %d: shot=%v skill=%q playmaking=%d", second, g.canShoot(), skill, playmaking)
		}
	}
}

func TestEffectsRequireSuccessfulSave(t *testing.T) {
	var goals, saves int
	for seed := range uint64(64) {
		g := effectGame(seed)
		g.positions[6][0] = 750
		g.Players[7].Active = true
		g.Players[7].SkillRule = SkillRule{Trigger: "save", Effects: &EffectSet{{Scope: "self", Kind: "stun", Seconds: 10}}}
		if g.shoot() {
			goals++
			if len(g.Statuses) != 0 {
				t.Fatalf("failed save started effect: %+v", g.Statuses)
			}
		} else {
			saves++
			if len(g.Statuses) != 1 || g.Statuses[0].Start != 104 || g.Statuses[0].End != 114 {
				t.Fatalf("save effect should start at impact: %+v", g.Statuses)
			}
		}
	}
	if goals == 0 || saves == 0 {
		t.Fatal("expected both failed and successful saves")
	}
}

func TestInvalidEffectsIgnored(t *testing.T) {
	g := effectGame(0)
	applyEffects(&g, 6, 8,
		Effect{Scope: "self", Kind: "stat", Stat: -1},
		Effect{Scope: "self", Kind: "stat", Stat: 6},
		Effect{Scope: "self", Kind: "stun", Seconds: -1},
		Effect{Scope: "self", Kind: "unknown"},
		Effect{Scope: "unknown", Kind: "stun"},
	)
	g.second = 5400
	applyEffects(&g, 6, 8, Effect{Scope: "self", Kind: "stun", Seconds: 1})
	if len(g.Statuses) != 0 {
		t.Fatalf("unexpected statuses: %+v", g.Statuses)
	}
}

func TestAllStatEffectExpands(t *testing.T) {
	base := effectGame(0)
	before := base.stateAt(6, 100).stats
	g := effectGame(0)
	applyEffects(&g, 6, 6, Effect{Scope: "self", Kind: "stat", Stat: 5, Percent: 10, Seconds: 30})
	if len(g.Statuses) != 5 {
		t.Fatalf("全属性应展开为五项状态: %+v", g.Statuses)
	}
	for i, s := range g.Statuses {
		if s.Kind != "stat" || s.Stat != i || s.Percent != 10 || s.Start != 100 || s.End != 130 {
			t.Fatalf("第 %d 项全属性状态异常: %+v", i, s)
		}
	}
	after := g.stateAt(6, 100).stats
	for i := range before {
		if after[i] != before[i]*110/100 {
			t.Fatalf("属性 %d: got %d, want %d", i, after[i], before[i]*110/100)
		}
	}
}

func TestEffectContest(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		stat, delta, other, want int
		defending, shot          bool
		kind                     string
	}{
		{"shot-stacking", 0, 100, -25, 140, false, true, "stat"},
		{"defense", 1, 75, 0, 140, true, false, "stat"},
		{"playmaking", 2, -75, 0, 20, false, false, "stat"},
		{"physical", 3, -100, -50, 0, false, false, "stat"},
		{"keeping", 4, -75, 0, 20, true, true, "stat"},
		{"confuse", 2, 0, 0, 40, false, false, "confuse"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := false
			for seed := range uint64(256) {
				base, got, want := effectGame(seed), effectGame(seed), effectGame(seed)
				scope, side := "allies", 0
				if tc.defending {
					scope, side = "enemies", 1
				}
				e := Effect{Scope: scope, Kind: tc.kind, Stat: tc.stat, Percent: tc.delta, Seconds: 10}
				applyEffects(&got, 3, 8, e)
				if tc.other != 0 {
					e.Percent = tc.other
					applyEffects(&got, 4, 8, e)
				}
				for i := side * 7; i < side*7+7; i++ {
					want.Players[i].Stats[tc.stat] = tc.want
				}
				play := func(g *game) Event {
					g.Events = []Event{{Kind: "pass"}}
					if tc.shot {
						g.positions[6][0] = 750
						g.shoot()
					} else {
						g.advance()
					}
					return g.Events[len(g.Events)-1]
				}
				b, actual, expected := play(&base), play(&got), play(&want)
				if actual != expected {
					t.Fatalf("seed %d: got %s, expected %s with stat %d", seed, actual.Kind, expected.Kind, tc.want)
				}
				for i := range got.Players {
					if got.Players[i].Stats != base.Players[i].Stats {
						t.Fatalf("seed %d: player %d base stats changed", seed, i)
					}
				}
				changed = changed || actual.Kind != b.Kind
			}
			if !changed {
				t.Fatal("no contest changed")
			}
		})
	}
}

func TestSaveUsesExistingEffectsAtImpact(t *testing.T) {
	for _, duration := range []int{4, 5} {
		saved := false
		for seed := range uint64(64) {
			g, want := effectGame(seed), effectGame(seed)
			g.positions[6][0], want.positions[6][0] = 750, 750
			g.Players[7].Active = true
			applyEffects(&g, 3, 7, Effect{Scope: "opponent", Kind: "stun", Seconds: duration}, Effect{Scope: "opponent", Kind: "stat", Stat: 4, Percent: -50, Seconds: duration})
			g.Players[6].Active = true
			g.Players[6].SkillRule = SkillRule{Trigger: "shot", Effects: &EffectSet{{Scope: "opponent", Kind: "down", Seconds: 30}}}
			if duration == 4 {
				want.Players[7].Active = true
			} else {
				want.Players[7].Stats[4] = 40
			}
			goal, wantGoal := g.shoot(), want.shoot()
			if goal != wantGoal || g.Events[len(g.Events)-1] != want.Events[1] {
				t.Fatalf("duration %d seed %d: got %+v, want %+v", duration, seed, g.Events[len(g.Events)-1], want.Events[1])
			}
			saved = saved || !goal
		}
		if !saved {
			t.Fatal("no save")
		}
	}
}

func TestControlDifferences(t *testing.T) {
	for _, kind := range []string{"stun", "confuse", "down"} {
		t.Run(kind, func(t *testing.T) {
			var intercepted, carried bool
			for seed := range uint64(128) {
				g := effectGame(seed)
				g.Players[6].Active = true
				g.positions[6][0] = 750
				applyEffects(&g, 3, 8, Effect{Scope: "allies", Kind: kind, Seconds: 20}, Effect{Scope: "enemies", Kind: kind, Seconds: 20})
				if _, skill := g.bonus(6, "shot"); (skill != "") != (kind == "confuse") || g.canShoot() != (kind != "down") {
					t.Fatalf("incorrect skill or shot availability: %s", skill)
				}
				g.positions[6][0] = 500
				before := g.positions
				g.advance()
				e := g.Events[len(g.Events)-1]
				if (before == g.positions) != (kind == "down") || kind == "down" && e.Kind != "pass" {
					t.Fatalf("unexpected movement or action %s", e.Kind)
				}
				intercepted = intercepted || e.Kind == "intercept"
				carried = carried || e.Kind == "dribble"
				if e.Kind == "dribble" && kind == "stun" && e.Target != e.Actor {
					t.Fatal("no eligible marker: expected solo dribble")
				}
			}
			if intercepted != (kind == "confuse") || carried != (kind != "down") {
				t.Fatalf("interception=%v dribble=%v", intercepted, carried)
			}
		})
	}
}

func TestAllControlledReplay(t *testing.T) {
	p := lineup()
	for i := range p {
		p[i].Active = true
		p[i].SkillRule = SkillRule{Trigger: "pass", Effects: &EffectSet{{Scope: "allies", Kind: "down", Seconds: 5400}, {Scope: "enemies", Kind: "down", Seconds: 5400}}}
	}
	for seed := range uint32(32) {
		r := Simulate(clubs, p, seed)
		if len(r.Statuses) != 14 || !reflect.DeepEqual(r.Players, p) || !reflect.DeepEqual(r, Simulate(clubs, p, seed)) {
			t.Fatalf("seed %d: expected deterministic replay with 14 statuses, got %d", seed, len(r.Statuses))
		}
		first := r.Statuses[0]
		prev := -1
		for _, e := range r.Events {
			if e.Actor < 0 || e.Actor >= 14 || e.Target < 0 || e.Target >= 14 || e.Second <= prev || e.Second > 5400 {
				t.Fatalf("invalid event %+v", e)
			}
			prev = e.Second
			if e.Second > first.Start && (e.Skill != "" || e.Kind != "pass" && e.Kind != "kickoff" && e.Kind != "halftime" && e.Kind != "end") {
				t.Fatalf("unexpected action %+v", e)
			}
			for _, pos := range e.Positions {
				if pos[0] < 0 || pos[0] > 1000 || pos[1] < 0 || pos[1] > 600 {
					t.Fatalf("out of bounds: %v", pos)
				}
			}
		}
		if prev != 5400 || first.End != 5400 {
			t.Fatal("invalid end")
		}
	}
}

func TestEffectReplayJSON(t *testing.T) {
	const effects = `[{"scope":"allies","exclude_keeper":true,"kind":"stat","stat":0,"percent":-20,"seconds":10}]`
	var rule SkillRule
	if err := json.Unmarshal([]byte(`{"trigger":"pass","effects":`+effects+`}`), &rule); err != nil {
		t.Fatal(err)
	}
	g := game{Report: Report{Players: lineup()}}
	g.Players[3].SkillRule = rule
	g.record("pass", 3, 6, [2]int{}, "")
	g.record("pass", 3, 6, [2]int{}, "relay")
	b, err := json.Marshal(g.Report)
	if err != nil {
		t.Fatal(err)
	}
	var replay struct {
		Statuses []map[string]any `json:"statuses"`
	}
	if err := json.Unmarshal(b, &replay); err != nil {
		t.Fatal(err)
	}
	if len(replay.Statuses) != 6 {
		t.Fatalf("one recorded skill must affect six outfielders, got %d statuses", len(replay.Statuses))
	}
	if got, err := json.Marshal(rule.Effects); err != nil || string(got) != effects {
		t.Fatalf("effects JSON: %s", got)
	}
	for i, status := range replay.Statuses {
		for key, want := range map[string]string{"source": "3", "target": fmt.Sprint(i + 1), "start": "0", "end": "10", "kind": "stat", "stat": "0", "percent": "-20"} {
			if fmt.Sprint(status[key]) != want {
				t.Fatalf("wrong or missing %s: %v", key, status)
			}
		}
	}
}
