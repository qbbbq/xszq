package game

import (
	"football/internal/match"
	"testing"
)

func TestSweepBindings(t *testing.T) {
	cfg := SkillConfig{Trigger: "intercept", Cooldown: 3000, Contact: match.LiveSkill{Chance: 10000, AllowMiss: true, Exclusive: true, Target: "opponent", Count: 1, Injury: 2000, Down: 4000, Duration: 3, Loss: 5, InjuryRollSeconds: 3}}
	if !cfg.valid() {
		t.Fatal(cfg.configError())
	}
	f := func(k string) AnimationScene { return AnimationScene{Kind: k, MS: 1200, Color: "#62E8FF", Power: 4} }
	row := SkillRow{ID: 88, Enabled: true}
	row.Edit.Skill = "横扫"
	row.Edit.Config = cfg
	plan := AnimationPlan{Name: "横扫", SkillID: 88, Version: 1, Trigger: "intercept", Scenes: []AnimationScene{f("approach"), f("sweep"), f("return")}}
	if !animationPlayable(row, plan) {
		t.Fatal("missing valid sweep")
	}
	for _, k := range []string{"wreath", "sweep"} {
		for _, i := range []int{1, 2} {
			q := plan
			q.Scenes = []AnimationScene{f("approach"), f("sweep"), f("sweep"), f("return")}
			q.Scenes[i] = f(k)
			if q.Valid() {
				t.Fatal(k)
			}
		}
	}
	for _, trigger := range []string{"pass", "shot", "save", "mark", "dribble"} {
		q := plan
		q.Trigger = trigger
		if q.Valid() {
			t.Fatal(trigger)
		}
	}
	for i := 0; i < 6; i++ {
		c := cfg
		switch i {
		case 0:
			c.Contact.Count = 2
		case 1:
			c.Contact.Exit = 100
		case 2:
			c.Contact.Injury = 6100
		case 3:
			c.Contact.Target = "random"
		case 4:
			c.Contact.Exclusive = false
		case 5:
			c.Trigger = "dribble"
		}
		if c.valid() {
			t.Fatal(i, c)
		}
		row.Edit.Config = c
		if i != 2 && animationPlayable(row, plan) {
			t.Fatal("incompatible live binding", i)
		}
	}
	row.Edit.Config = cfg
	row.Edit.Skill = "其他技能"
	if animationPlayable(row, plan) {
		t.Fatal("wrong skill")
	}
}
