package match

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestExclusiveContact(t *testing.T) {
	r := LiveSkill{Exclusive: true, Exit: 2000, Injury: 3000, Down: 5000, Target: "opponent", Count: 1, Loss: 10, Duration: 10}
	counts := map[string]int{}
	for n := 0; n < 10000; n++ {
		counts[r.exclusiveResult(r, n)]++
	}
	if counts["down"] != 5000 || counts["exit"] != 2000 || counts["injury"] != 3000 {
		t.Fatal(counts)
	}
	reduced := (DribbleProtection{Exit: 10, Injury: 10, Down: 25}).reduce(r)
	for n, want := range map[int]string{0: "exit", 999: "exit", 1000: "", 1999: "", 2000: "injury", 3999: "injury", 4000: "", 5000: "down", 7500: "", 9999: ""} {
		if got := r.exclusiveResult(reduced, n); got != want {
			t.Fatal(n, got, want)
		}
	}
	for _, kind := range []string{"down", "exit", "injury"} {
		rule := r
		rule.Down, rule.Exit, rule.Injury = 0, 0, 0
		switch kind {
		case "down":
			rule.Down = 10000
		case "exit":
			rule.Exit = 10000
		case "injury":
			rule.Injury = 10000
			rule.InjuryRollSeconds = 3
		}
		for _, resist := range []int{0, 10000} {
			var g game
			g.precise = true
			g.ms = 1321
			g.Players[8].Resistance = resist
			g.Players[6].SkillRule = SkillRule{Live: &rule}
			g.record("intercept", 6, 8, [2]int{}, "罗花圈")
			if resist != 0 {
				if len(g.ContactResults)+len(g.Incidents)+len(g.Statuses) != 0 {
					t.Fatal("resisted result")
				}
				continue
			}
			if len(g.ContactResults) != 1 || g.ContactResults[0] != (ContactResult{Actor: 6, Target: 8, MS: 1321, Kind: kind}) {
				t.Fatal(kind, g.ContactResults)
			}
			if kind == "exit" && (!g.out[8] || len(g.Statuses) != 0) || kind == "injury" && (len(g.Statuses) != 6 || g.Statuses[5].End != 4321) || kind == "down" && (len(g.Statuses) != 1 || g.Statuses[0].Kind != "down") {
				t.Fatal(kind, g.Statuses)
			}
		}
	}
}

func TestLegacyContactStillOverlaps(t *testing.T) {
	var g game
	g.second = 45
	r := LiveSkill{Down: 10000, Injury: 10000, Target: "opponent", Loss: 11, Duration: 4}
	g.resolveContact(3, 9, r, &activation{})
	if len(g.Statuses) != 6 || len(g.ContactResults) != 1 || g.ContactResults[0].Kind != "injury" || g.ContactResults[0].MS != 45000 {
		t.Fatal(g.Statuses, g.ContactResults)
	}
	b, _ := json.Marshal(r)
	if bytes.Contains(b, []byte("exclusive")) {
		t.Fatal("legacy configuration changed")
	}
	var immune game
	immune.contestGuard = 10
	immune.Players[9].SkillRule.Protection = &DribbleProtection{Injury: 100, Down: 100, Exit: 100}
	r.Exclusive = true
	r.Down = 0
	immune.resolveContact(3, 9, r, &activation{})
	if len(immune.ContactResults) != 0 {
		t.Fatal("protection leaked")
	}
}
