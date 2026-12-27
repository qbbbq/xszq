package game

import (
	"football/internal/match"
	"strings"
	"testing"
)

func TestSkillOutcomeRules(t *testing.T) {
	cfg := SkillConfig{Trigger: "intercept", Cooldown: 3000, Contact: match.LiveSkill{Exclusive: true, Chance: 10000, Target: "opponent", Count: 1, Exit: 2000, Down: 5000, Injury: 3000, Duration: 3, Loss: 10}}
	if !cfg.valid() {
		t.Fatal(cfg.configError())
	}
	for _, n := range []int{4999, 5001} {
		cfg.Contact.Down = n
		if cfg.valid() {
			t.Fatal("invalid total", n)
		}
	}
	cfg.Contact.Exclusive = false
	if !cfg.valid() {
		t.Fatal("legacy sum", cfg.configError())
	}
	end := AnimationEnding{MS: 1000, Color: "#00FF21", Power: 4, Text: "倒地"}
	endings := AnimationOutcomes{Down: end, Injury: end, Exit: end}
	if !endings.Valid() {
		t.Fatal(endings)
	}
	for _, bad := range []AnimationEnding{{MS: 999, Color: end.Color, Power: 3}, {MS: 7001, Color: end.Color, Power: 3}, {MS: 1000, Power: 6, Color: end.Color}, {MS: 2000, Color: "red", Power: 3}, {MS: 2000, Power: 3, Color: end.Color, Text: strings.Repeat("a", 25)}, {MS: 2000, Power: 1, Color: end.Color, Text: "\n"}} {
		endings.Exit = bad
		if endings.Valid() {
			t.Fatal(bad)
		}
	}
}
