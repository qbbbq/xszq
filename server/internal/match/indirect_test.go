package match

import "testing"

func TestIndirectLooseSecondTouch(t *testing.T) {
	for _, kind := range []string{"indirect_free_kick", ""} {
		s := drill()
		s.Players[6].Active = true
		s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
		s.send(4, point{45, 34}, s.effective(6), kind)
		if s.owner != -1 || s.Events[1].Kind != "loose" {
			t.Fatal(s.Events)
		}
		spot := s.ball
		for n := 0; n < 30 && s.owner < 0 && s.dead == nil; n++ {
			s.chase()
		}
		last := s.Events[len(s.Events)-1]
		if kind == "" {
			if s.owner != 6 || last.Kind != "recover" || s.dead != nil {
				t.Fatal("ordinary recovery", last)
			}
			continue
		}
		if s.owner != -1 || s.dead == nil || s.dead.team != 1 || s.dead.kind != "indirect_free_kick" || s.dead.spot != spot || last.Kind != "foul" || last.Actor != 6 || last.Detail != "indirect_free_kick" {
			t.Fatal("illegal recovery", last, s.dead)
		}
		if s.Shots != [2]int{} || len(s.Incidents) != 0 {
			t.Fatal("shot or card on second touch")
		}
	}
}

func TestIndirectRelease(t *testing.T) {
	for _, touch := range []string{"pass", "intercept", "recover", "out"} {
		t.Run(touch, func(t *testing.T) {
			s := drill()
			s.Players[6].Active = true
			s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
			aim := point{30, 20}
			switch touch {
			case "pass":
				s.pos[4] = aim
			case "intercept":
				s.pos[8] = point{40, 20}
				s.Players[8].Active = true
				s.Players[8].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100}
			case "out":
				aim = point{45, 42}
			}
			s.send(4, aim, s.effective(6), "indirect_free_kick")
			if touch == "recover" {
				s.pos[8] = s.ball
				s.chase()
			}
			if e := s.Events[len(s.Events)-1]; e.Kind != touch {
				t.Fatal(e)
			}
			// A later loose ball is playable by the former kicker.
			s.dead = nil
			s.owner = -1
			s.ball = s.pos[6]
			s.chase()
			if s.owner != 6 || s.dead != nil {
				t.Fatal(s.Events)
			}
		})
	}
}

func TestIndirectDirectEntry(t *testing.T) {
	s := drill()
	s.Players[6].Active = true
	s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
	s.send(4, point{61, 20}, s.effective(6), "indirect_free_kick")
	if s.Score != [2]int{} || s.dead == nil || s.dead.kind != "goal_kick" || s.dead.team != 1 || s.indirectPending {
		t.Fatal(s.Events, s.dead)
	}
}
