package match

import (
	"strings"
	"testing"
)

func TestDirectReplayRules(t *testing.T) {
	players := lineup()
	legacy := Simulate(clubs, players, 7)
	players[9].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 35}
	for _, active := range []bool{false, true} {
		players[9].Active = active
		r := Simulate(clubs, players, 7)
		if r.Rules == legacy.Rules || strings.Contains(r.Rules, "只为指定动作的本次判定加成") ||
			!strings.Contains(r.Rules, "直接断球") || !strings.Contains(r.Rules, "普通拦截") {
			t.Errorf("active=%t: incorrect direct interception rules: %s", active, r.Rules)
		}
	}
}

func directContest(seed uint64) game {
	g := effectGame(seed)
	g.owner = 1
	g.Events = []Event{{Kind: "pass"}}
	// Only defender 8 is near the midfield pass or carry destination.
	for i := 8; i < 14; i++ {
		g.positions[i] = [2]int{950, 300}
	}
	g.positions[8] = [2]int{400, 300}
	p := &g.Players[8]
	p.Active = true
	p.SkillRule = SkillRule{Trigger: "intercept", DirectChance: 35, Cooldown: 900}
	p.SkillRule.Effects = &EffectSet{
		{Scope: "allies", Kind: "stat", Stat: 1, Percent: 6, Seconds: 900},
		{Scope: "allies", Kind: "stat", Stat: 3, Percent: 6, Seconds: 900},
		{Scope: "enemies", Kind: "shot_chance", Percent: -8, Seconds: 300},
	}
	return g
}

func TestDirectIntercept(t *testing.T) {
	for _, tc := range []struct {
		seed   uint64
		owner  int
		kind   string
		direct bool
	}{
		{100, 1, "intercept", true},  // 34: direct, ordinary 20% would miss
		{534, 1, "intercept", false}, // 35: miss, then 3 wins normally
		{3, 1, "pass", false},        // 44, then 23: no generic +20
		{4, 4, "intercept", true},    // carry, 34
		{1, 4, "dribble", false},     // carry, 86 then 69
	} {
		g := directContest(tc.seed)
		g.owner = tc.owner
		g.advance()
		if len(g.Events) != 2 {
			t.Fatalf("seed %d: expected exactly one new event", tc.seed)
		}
		e := g.Events[1]
		if e.Kind != tc.kind || (e.Kind == "intercept" && (g.owner != 8 || e.Actor != 8 || e.Target != tc.owner)) {
			t.Errorf("seed %d: owner=%d event=%+v", tc.seed, g.owner, e)
		}
		if tc.direct {
			if e.Skill != g.Players[8].Skill || g.ready[8] != 1000 || len(g.Statuses) != 21 {
				t.Errorf("seed %d: skill=%q ready=%d statuses=%d", tc.seed, e.Skill, g.ready[8], len(g.Statuses))
			}
		} else if e.Skill != "" || g.ready[8] != 0 || len(g.Statuses) != 0 {
			t.Errorf("seed %d: failed direct roll triggered effects", tc.seed)
		}
	}
}

func TestDirectEligibility(t *testing.T) {
	for _, mode := range []string{"inactive", "stun", "down", "far", "other-marker", "cooldown", "ready"} {
		t.Run(mode, func(t *testing.T) {
			seed := uint64(100) // 34 wins only when eligible.
			if mode == "cooldown" {
				seed = 5 // 17 wins even as an ordinary interception.
			}
			g := directContest(seed)
			switch mode {
			case "inactive":
				g.Players[8].Active = false
			case "stun", "down":
				g.startEffect(1, 8, Effect{Scope: "opponent", Kind: mode, Seconds: 1})
			case "far":
				g.positions[8] = g.positions[9]
			case "other-marker":
				g.positions[9], g.positions[8] = g.positions[8], [2]int{280, 300}
			case "cooldown":
				g.ready[8] = g.second + 1
			case "ready":
				g.ready[8] = g.second
			}
			plain := g
			plain.Players[8].Active = false
			plain.rng = effectGame(seed).rng
			plain.advance()
			g.advance()
			if g.rng.Uint64() != plain.rng.Uint64() {
				t.Fatal("unexpected extra roll")
			}
			if mode == "ready" {
				if g.Events[1].Skill == "" || g.ready[8] != 1000 {
					t.Fatal("skill unavailable at cooldown boundary")
				}
			} else if g.Events[1] != plain.Events[1] || g.ready != plain.ready || len(g.Statuses) != len(plain.Statuses) {
				t.Fatal("ineligible skill changed normal play")
			}
			if mode == "cooldown" && g.owner != 8 {
				t.Fatal("cooldown blocked ordinary interception")
			}
		})
	}
}

func TestDirectTimedEffects(t *testing.T) {
	g := directContest(100)
	g.second = 2600
	g.advance()
	g.second = 2650
	g.record("intercept", 4, 8, g.positions[4], "")
	g.second = 2700
	g.record("halftime", 4, 4, g.positions[4], "")
	base := [5]int{80, 80, 80, 80, 80}
	boosted := [5]int{80, 84, 80, 84, 80}
	for i := range g.Players {
		if i >= 7 {
			if g.stateAt(i, 2600).stats != boosted || g.stateAt(i, 3499).stats != boosted ||
				g.stateAt(i, 3500).stats != base || g.Players[i].Stats != base {
				t.Fatalf("incorrect timed stats for %d", i)
			}
		} else if g.stateAt(i, 2899) != (playerState{stats: base, shotChance: -8}) {
			t.Fatalf("suppression altered stats or movement for %d", i)
		}
	}
	g.owner, g.positions[6][0] = 6, 750
	for _, second := range []int{2599, 2600, 2899, 2900} {
		g.second, g.rng = second, effectGame(210).rng // roll 7
		if g.canShoot() != (second < 2600 || second >= 2900) {
			t.Errorf("incorrect shot availability at %d", second)
		}
	}
}

func TestShotChanceAfterEligibility(t *testing.T) {
	for _, tc := range []struct {
		seed            uint64
		owner, x, rolls int
		shoot           bool
	}{
		{210, 6, 690, 1, false}, // 7
		{15, 6, 750, 1, true},   // 8
		{210, 6, 689, 0, false},
		{0, 4, 750, 1, false},  // ordinary midfield roll 85
		{29, 4, 750, 2, false}, // ordinary 63, then 0
	} {
		g := effectGame(tc.seed)
		g.owner, g.positions[tc.owner][0] = tc.owner, tc.x
		g.startEffect(8, tc.owner, Effect{Scope: "enemies", Kind: "shot_chance", Percent: -8, Seconds: 300})
		want := effectGame(tc.seed)
		for range tc.rolls {
			want.rng.IntN(100)
		}
		if g.canShoot() != tc.shoot || g.rng.Uint64() != want.rng.Uint64() {
			t.Errorf("seed %d x=%d: wrong availability or roll order", tc.seed, tc.x)
		}
	}
}
