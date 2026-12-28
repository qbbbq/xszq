package match

import "testing"

func TestSweepCarrierOnly(t *testing.T) {
	r := LiveSkill{AllowMiss: true, Exclusive: true, Chance: 10000, Target: "opponent", Count: 1, Injury: 2000, Down: 4000, Duration: 4, InjuryRollSeconds: 3, Loss: 5}
	counts := map[string]int{}
	for n := 0; n < 10000; n++ {
		counts[r.exclusiveResult(r, n)]++
	}
	if counts["injury"] != 2000 || counts["down"] != 4000 || counts[""] != 4000 || counts["exit"] != 0 {
		t.Fatal(counts)
	}
	for _, actor := range []int{3, 10} {
		target := 13 - actor
		seen := map[string]bool{}
		for seed := 0; seed < 60; seed++ {
			var g game
			g.precise = true
			g.ms = 1321
			g.Seed = uint32(seed)
			g.Players[actor].SkillRule = SkillRule{Live: &r}
			g.record("intercept", actor, target, [2]int{}, "横扫")
			if len(g.ContactResults) > 1 || g.out[target] {
				t.Fatal(g.ContactResults)
			}
			if len(g.ContactResults) == 0 {
				if len(g.Statuses) != 0 {
					t.Fatal("miss with status")
				}
				seen[""] = true
				continue
			}
			hit := g.ContactResults[0]
			if hit.Target != target || hit.Actor != actor || hit.MS != 1321 {
				t.Fatal(hit)
			}
			seen[hit.Kind] = true
			if hit.Kind == "injury" && (len(g.Statuses) != 6 || g.Statuses[5].End != 4321) || hit.Kind == "down" && (len(g.Statuses) != 1 || g.Statuses[0].End != 5321) {
				t.Fatal(hit, g.Statuses)
			}
		}
		if !seen["down"] || !seen["injury"] || !seen[""] {
			t.Fatal(seen)
		}
	}
}
