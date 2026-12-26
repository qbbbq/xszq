package match

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestOpenGoalOutcomes(t *testing.T) {
	for _, want := range []string{"miss", "goal", "intercept"} {
		g := game{owner: 6, rng: rand.New(rand.NewPCG(9, 7))}
		g.out[7] = true
		g.positions[6] = [2]int{750, 300}
		if want == "intercept" {
			g.positions[8] = [2]int{820, 300}
		}
		bonus := 20
		if want == "miss" {
			bonus = -80
		}
		g.Players[6] = Player{Active: true, Skill: "射门", SkillRule: SkillRule{ID: "blue_white_crown", Trigger: "shot", OnTargetBonus: bonus}}
		if g.shoot() != (want == "goal") || g.Events[1].Kind != want || g.Saves[1] != 0 || g.owner == 7 {
			t.Fatal(want, g.Events)
		}
	}
}

func TestDiscipline(t *testing.T) {
	for _, rate := range []int{50, 200, 300} {
		if !resisted(rate, rate-1) || resisted(rate, rate) {
			t.Fatal(rate)
		}
	}
	g := game{second: 100}
	rule := SkillRule{Cooldown: 60, YellowBP: 10000, Effects: &EffectSet{
		{Scope: "enemies", Kind: "stun", Seconds: 30},
		{Scope: "enemies", Kind: "down", Seconds: 30},
		{Scope: "enemies", Kind: "injury", Stat: 0, Percent: -30, Seconds: 120},
		{Scope: "enemies", Kind: "stat", Stat: 0, Percent: -10, Seconds: 120},
	}}
	g.Players[6].SkillRule = rule
	for i := 7; i < 14; i++ {
		g.Players[i].Stats[0] = 100
		g.Players[i].Resistance = 10000
	}
	g.record("shot", 6, 7, [2]int{}, "技能")
	if len(g.Incidents) != 0 || g.ready[6] != 160 || g.stateAt(7, 101).stats[0] != 90 || len(g.Statuses) != 7 {
		t.Fatal(g.Incidents, g.Statuses)
	}
	g.Players[7].Resistance, g.Players[8].Resistance = 0, 0
	g.second = 160
	g.record("shot", 6, 7, [2]int{}, "技能")
	if !g.yellow[6] || g.out[6] || g.stateAt(7, 160).stats[0] != 60 || g.stateAt(9, 160).down {
		t.Fatal(g.Incidents)
	}
	g.second = 220
	g.record("shot", 6, 7, [2]int{}, "技能")
	if !g.out[6] || g.Incidents[len(g.Incidents)-1].Kind != "second_yellow" {
		t.Fatal(g.Incidents)
	}
}

func TestEmptyGoalAndExit(t *testing.T) {
	g := game{owner: 6, second: 5, rng: rand.New(rand.NewPCG(10, 10))}
	g.Players[6] = Player{Active: true, Skill: "重炮", SkillRule: SkillRule{Trigger: "shot", RedBP: 10000, Effects: &EffectSet{{Kind: "exit", Scope: "opponent"}}}}
	g.shoot()
	if !g.out[7] || !g.out[6] || g.Saves[1] != 0 || len(g.Incidents) != 2 {
		t.Fatal(g.Incidents, g.Saves)
	}
	var squad [14]Player
	for i := range squad {
		squad[i] = Player{Active: true, Skill: "冲撞", SkillRule: SkillRule{Trigger: "pass", RedBP: 10000, Effects: &EffectSet{{Kind: "exit", Scope: "enemies"}}}}
	}
	r := Simulate([2]string{}, squad, 19)
	if len(r.Incidents) != 8 || r.Events[len(r.Events)-1].Second != 5400 || !reflect.DeepEqual(r, Simulate([2]string{}, squad, 19)) {
		t.Fatal(r.Incidents)
	}
	for i := range g.out {
		g.out[i] = i != 0
	}
	g.kickoff(1)
	g.advance()
	if g.owner != 0 || g.Events[len(g.Events)-1].Kind != "dribble" {
		t.Fatal("仅剩门将不能向自己传球")
	}
	g.out[0] = true
	if g.ensureOwner() {
		t.Fatal("双方无人")
	}
}
