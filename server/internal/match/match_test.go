package match

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var clubs = [2]string{"Red", "Blue"}

func lineup() (p [14]Player) {
	roles := [7]string{"GK", "DF", "DF", "MF", "MF", "MF", "FW"}
	for i := range p {
		p[i] = Player{ID: uint64(i + 1), Name: fmt.Sprint(i), Position: roles[i%7],
			Stats: [5]int{80, 80, 80, 80, 80}, Skill: fmt.Sprintf("skill%d", i), SkillRule: PositionRule("training", roles[i%7])}
	}
	return p
}

func TestReplay(t *testing.T) {
	p := lineup()
	r := Simulate(clubs, p, 0)
	if r.Clubs != clubs || !reflect.DeepEqual(r.Players, p) || r.Seed != 0 || r.Rules == "" || len(r.Events) == 0 {
		t.Fatal("missing replay input or rules")
	}
	other := Simulate(clubs, p, ^uint32(0))
	if other.Seed != ^uint32(0) || reflect.DeepEqual(r.Events, other.Events) || !reflect.DeepEqual(r, Simulate(clubs, p, 0)) {
		t.Fatal("replay must be deterministic and seed-dependent")
	}
	for _, check := range []struct {
		value any
		keys  string
	}{
		{r, "clubs players seed rules score shots saves events"},
		{p[0], "id name position stats active skill skill_rule"},
		{p[0].SkillRule, "id trigger bonus cooldown effect dedicated"},
		{r.Events[0], "second kind actor target ball positions score skill"},
	} {
		b, err := json.Marshal(check.value)
		var obj map[string]any
		if err != nil || json.Unmarshal(b, &obj) != nil {
			t.Fatal("invalid JSON")
		}
		keys := strings.Fields(check.keys)
		if len(obj) != len(keys) {
			t.Fatalf("expected keys %v", keys)
		}
		for _, key := range keys {
			if _, ok := obj[key]; !ok {
				t.Fatalf("missing %s", key)
			}
		}
	}
}

func TestEmptyRuleNeverBoosts(t *testing.T) {
	p := lineup()
	for i := range p {
		p[i].SkillRule = SkillRule{}
	}
	plain := Simulate(clubs, p, 42)
	for i := range p {
		p[i].Active = true
	}
	got := Simulate(clubs, p, 42)
	if !slices.Equal(plain.Events, got.Events) || len(got.Statuses) != 0 {
		t.Fatal("empty rules changed play")
	}
}

func TestActionSkillChangesContest(t *testing.T) {
	for _, tc := range []struct {
		action, position  string
		first, last, stat int
	}{
		{"shot", "MF", 6, 6, 0},
		{"save", "DF", 7, 7, 4},
		{"pass", "FW", 6, 6, 2},
		{"intercept", "MF", 8, 13, 1},
		{"dribble", "MF", 6, 6, 0},
	} {
		t.Run(tc.action, func(t *testing.T) {
			p := lineup()
			shot := tc.action == "shot" || tc.action == "save"
			rule := SkillRule{ID: "custom", Trigger: tc.action, Bonus: 60, Cooldown: 37, Effect: "spark", Dedicated: true}
			boosted, equivalent := p, p
			for i := tc.first; i <= tc.last; i++ {
				boosted[i].Position = tc.position
				boosted[i].Active, boosted[i].SkillRule = true, rule
				equivalent[i].Stats[tc.stat] += rule.Bonus
			}
			// Compare one contest at a time: later plays must not mask a wrong roll.
			play := func(players [14]Player, seed uint64) game {
				g := game{Report: Report{Players: players}, rng: rand.New(rand.NewPCG(seed, 7)), owner: 6, second: 100}
				for i := range g.positions {
					g.positions[i] = [2]int{500, 300}
				}
				if shot {
					g.positions[6][0] = 750
					g.ready[7] = 104
					g.shoot()
				} else {
					g.Events = []Event{{Kind: "pass"}}
					g.advance()
				}
				return g
			}
			changed, triggered := false, false
			for seed := range uint64(256) {
				base, got, want := play(p, seed), play(boosted, seed), play(equivalent, seed)
				if got.Events[1].Kind != want.Events[1].Kind {
					t.Fatalf("seed %d: got %s, +60 should yield %s", seed, got.Events[1].Kind, want.Events[1].Kind)
				}
				changed = changed || got.Events[1].Kind != base.Events[1].Kind
				var ready [14]int
				if shot {
					ready[7] = 104
				}
				for _, e := range got.Events {
					name := ""
					if e.Kind == tc.action && e.Actor >= tc.first && e.Actor <= tc.last {
						name, ready[e.Actor], triggered = p[e.Actor].Skill, e.Second+rule.Cooldown, true
					}
					if e.Skill != name {
						t.Fatalf("seed %d: %s skill %q, want %q", seed, e.Kind, e.Skill, name)
					}
				}
				if got.ready != ready {
					t.Fatalf("seed %d: ready %v, want %v", seed, got.ready, ready)
				}
			}
			if !changed || !triggered {
				t.Fatal("skill must both change the outcome and appear in the replay")
			}
		})
	}
}

func TestUncontestedKeeperPassKeepsSkillReady(t *testing.T) {
	for _, keeper := range []int{0, 7} {
		g := game{Report: Report{Players: lineup()}, rng: rand.New(rand.NewPCG(1, 7)), owner: keeper, second: 100}
		g.Players[keeper].Active = true
		g.Players[keeper].SkillRule = SkillRule{ID: "relay", Trigger: "pass", Bonus: 35, Cooldown: 137, Effect: "pass"}
		g.ready[keeper] = g.second
		g.advance()
		if len(g.Events) != 1 || g.Events[0].Kind != "pass" || g.Events[0].Actor != keeper {
			t.Fatalf("keeper %d: expected a direct pass", keeper)
		}
		if g.Events[0].Skill != "" || g.ready[keeper] != 100 {
			t.Errorf("keeper %d: uncontested pass recorded skill %q, ready at %d, want no skill and ready at 100", keeper, g.Events[0].Skill, g.ready[keeper])
		}
	}
}

func TestCustomSkillCooldown(t *testing.T) {
	p := lineup()
	for i := range p {
		p[i].Active, p[i].Skill = true, "relay"
		p[i].SkillRule = SkillRule{ID: "relay", Trigger: "pass", Bonus: 35, Cooldown: 137, Effect: "pass", Dedicated: true}
	}
	long := p
	for i := range long {
		long[i].SkillRule.Cooldown = 300
	}
	var blocked, changed bool
	for seed := range uint32(16) {
		r := Simulate(clubs, p, seed)
		other := Simulate(clubs, long, seed)
		changed = changed || r.Score != other.Score
		var ready [14]int
		for _, e := range r.Events {
			want := ""
			if e.Kind == "pass" && e.Actor%7 != 0 {
				if e.Second >= ready[e.Actor] {
					want, ready[e.Actor] = "relay", e.Second+137
				} else {
					blocked = true
				}
			}
			if e.Skill != want {
				t.Fatalf("seed %d at %d: player %d %s skill %q, want %q", seed, e.Second, e.Actor, e.Kind, e.Skill, want)
			}
		}
	}
	if !blocked || !changed {
		t.Fatal("cooldown must block reuse and changing it must affect play, not just skill labels")
	}
}

func TestRatingsAndSkillsAffectPlay(t *testing.T) {
	for change, label := range []string{"attack", "defense", "playmaking", "physical", "keeping", "skills"} {
		strong := lineup()
		for i := range 7 {
			if change == 5 {
				strong[i].Active = true
			} else {
				strong[i].Stats[change] += 60
			}
		}
		margin := 0
		for seed := range uint32(128) {
			base := Simulate(clubs, lineup(), seed)
			boost := Simulate(clubs, strong, seed)
			margin += (boost.Score[0] - boost.Score[1]) - (base.Score[0] - base.Score[1])
			for _, e := range base.Events {
				if e.Skill != "" {
					t.Fatal("inactive skill triggered")
				}
			}
		}
		if margin <= 0 {
			t.Errorf("improving %s did not improve aggregate goal difference: %d", label, margin)
		}
	}
}

func TestCloseRangeSave(t *testing.T) {
	for team := range 2 {
		g := game{Report: Report{Players: lineup()}, rng: rand.New(rand.NewPCG(1, 7)), owner: team*7 + 6}
		keeper := (1 - team) * 7
		g.positions[g.owner] = [2]int{attackX(team, 910), 275}
		g.positions[keeper] = [2]int{attackX(team, 948), 290}
		for range 100 {
			if !g.shoot() {
				break
			}
		}
		last := len(g.Events) - 1
		mid := attackX(team, g.Events[last-1].Ball[0])
		if g.Events[last].Kind != "save" || mid <= 910 || mid >= 948 {
			t.Errorf("team %d: shot should travel from 910 through %d to 948", team, mid)
		}
	}
}

func TestFailedSaveKeepsSkillReady(t *testing.T) {
	p := lineup()
	p[7].Active = true
	g := game{Report: Report{Players: p}, rng: rand.New(rand.NewPCG(1, 7)), owner: 6}
	g.positions[6] = [2]int{750, 300}
	for range 100 {
		if g.shoot() {
			if boost, _ := g.bonus(7, "save"); boost != 20 {
				t.Fatal("failed save must not spend the skill cooldown")
			}
			return
		}
		if boost, _ := g.bonus(7, "save"); boost != 0 {
			t.Fatal("successful save must start cooldown")
		}
		g.second += 300
		g.owner = 6
	}
	t.Fatal("no goal in sample")
}

func TestMatchInvariants(t *testing.T) {
	p := lineup()
	for i := range p {
		p[i].Active = true
	}
	var triggered [14]bool
	var counts, shots, goals int
	for seed := range uint32(256) {
		r := Simulate(clubs, p, seed)
		n := len(r.Events)
		if n < 65 || n > 95 || r.Events[0].Kind != "kickoff" || r.Events[0].Second != 0 || r.Events[n-1].Kind != "end" {
			t.Fatalf("seed %d: invalid match boundaries (%d events)", seed, n)
		}
		var score, attempts, saved [2]int
		var ready [14]int
		var moved [14]bool
		prev := Event{Second: -1}
		owner, restart := -1, 0
		half := false
		for j, e := range r.Events {
			fail := func(reason string) {
				t.Helper()
				t.Fatalf("seed %d event %d: %s (%s -> %+v)", seed, j, reason, prev.Kind, e)
			}
			a, b := e.Actor, e.Target
			if a < 0 || a >= 14 || b < 0 || b >= 14 || e.Second <= prev.Second || e.Second > 5400 {
				fail("player index or clock")
			}
			if e.Ball[0] < 0 || e.Ball[0] > 1000 || e.Ball[1] < 0 || e.Ball[1] > 600 {
				fail("ball out of bounds")
			}
			for i, pos := range e.Positions {
				if pos[0] < 0 || pos[0] > 1000 || pos[1] < 0 || pos[1] > 600 {
					fail("player out of bounds")
				}
				if i == 0 && pos[0] > 100 || i == 7 && pos[0] < 900 {
					fail("keeper left goal area")
				}
				if e.Kind != "kickoff" {
					dx, dy := pos[0]-prev.Positions[i][0], pos[1]-prev.Positions[i][1]
					if dx*dx+dy*dy > 130*130 {
						fail("player jumped during play")
					}
					moved[i] = moved[i] || dx != 0 || dy != 0
				}
			}
			if e.Skill != "" {
				kinds := map[string]string{"GK": "save", "DF": "intercept", "MF": "pass", "FW": "shot"}
				if e.Skill != p[a].Skill || e.Kind != kinds[p[a].Position] || e.Second < ready[a] {
					fail("wrong skill or cooldown")
				}
				ready[a], triggered[a] = e.Second+300, true
			}
			if (prev.Kind == "shot") != (e.Kind == "save" || e.Kind == "goal") || (restart >= 0) != (e.Kind == "kickoff") {
				fail("missing or unexpected shot result or restart")
			}
			if prev.Kind == "shot" && (e.Ball[0]-prev.Ball[0])*(1-2*(prev.Actor/7)) <= 0 {
				fail("shot reversed direction before reaching goal or keeper")
			}
			team := a / 7
			switch e.Kind {
			case "kickoff":
				if team != restart || a != b || e.Ball != [2]int{500, 300} {
					fail("wrong kickoff")
				}
				for side := range 2 {
					var depth [7]int
					for i := range depth {
						x := e.Positions[side*7+i][0]
						depth[i] = 500 + (x-500)*(1-2*side)
					}
					if depth[0] >= min(depth[1], depth[2]) || max(depth[1], depth[2]) >= slices.Min(depth[3:6]) ||
						slices.Max(depth[3:6]) >= depth[6] || depth[6] > 500 {
						fail("expected GK, two defenders, three midfielders and a forward in own half")
					}
				}
				owner, restart = a, -1
			case "pass":
				if a != owner || a == b || b/7 != team {
					fail("pass disconnected")
				}
				owner = b
			case "dribble":
				if a != owner || a != b && b/7 == team || (e.Ball[0]-prev.Ball[0])*(1-2*team) <= 0 {
					fail("dribble disconnected or backwards")
				}
			case "intercept":
				if b != owner || team == owner/7 {
					fail("interception disconnected")
				}
				owner = a
			case "shot":
				if a != owner || b != (1-team)*7 || (e.Ball[0]-prev.Ball[0])*(1-2*team) <= 0 {
					fail("shot disconnected or wrong goal")
				}
				attempts[team]++
			case "save":
				if a != prev.Target || b != prev.Actor {
					fail("wrong keeper")
				}
				saved[team]++
				owner = a
			case "goal":
				if a != prev.Actor || b != prev.Target || e.Ball != [2]int{1000 * (1 - team), 300} {
					fail("wrong scorer or goal")
				}
				score[team]++
				restart = 1 - team
			case "halftime":
				if half || e.Second != 2700 {
					fail("invalid halftime")
				}
				half, restart = true, 1
			case "end":
				if !half || e.Second != 5400 || j != n-1 {
					fail("invalid end")
				}
			default:
				fail("unknown event kind")
			}
			if e.Score != score || e.Kind != "shot" && e.Kind != "goal" && e.Ball != e.Positions[owner] {
				fail("score or ball not at expected position")
			}
			prev = e
		}
		if slices.Contains(moved[:], false) || r.Score != score || r.Shots != attempts || r.Saves != saved ||
			attempts[0] != score[0]+saved[1] || attempts[1] != score[1]+saved[0] {
			t.Fatalf("seed %d: static player or totals do not reconcile", seed)
		}
		counts += n
		shots += attempts[0] + attempts[1]
		goals += score[0] + score[1]
	}
	if slices.Contains(triggered[:], false) {
		t.Fatalf("not all roles used skills: %v", triggered)
	}
	t.Logf("per match: %.1f events, %.1f shots, %.1f goals", float64(counts)/256, float64(shots)/256, float64(goals)/256)
}
