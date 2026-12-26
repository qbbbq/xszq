package match

import "testing"

func TestConflictMatrix(t *testing.T) {
	for bits := 0; bits < 8; bits++ {
		block, immune, direct := bits&1 != 0, bits&2 != 0, bits&4 != 0
		g := game{owner: 6, second: 100, policy: ConflictPolicy{BlockDirect: block, Immune: immune}}
		g.startDomain(1, 120)
		for _, i := range []int{8, 9} {
			g.Players[i] = Player{Skill: "倒流", Active: true, SkillRule: SkillRule{Trigger: "save", Live: &LiveSkill{Chance: 10000}, Special: Special{Rewind: 100}}}
		}
		scored := g.finishGoal(6, 7, [2]int{1000, 300}, direct)
		want := "domain"
		if direct && !block {
			want = "rewind"
			if immune {
				want = "goal"
			}
		}
		if g.Events[0].Kind != want || scored != (want == "goal") || (g.Score[0] == 1) != scored || (g.ready[8] > 0) != (want == "rewind") || g.ready[9] != 0 || g.Saves[1] != 0 {
			t.Fatal(bits, g.Events)
		}
	}
}

func TestConflictBoundary(t *testing.T) {
	g := game{owner: 6, second: 100}
	g.out[7] = true
	g.startDomain(1, 120)
	for _, sec := range []int{100, 219, 220} {
		g.second = sec - 4
		g.owner = 6
		g.record("shot", 6, 7, [2]int{}, "")
		if g.openGoal(6, 7, true) != (sec == 220) {
			t.Fatal(sec)
		}
	}
}

func TestConflictFlying(t *testing.T) {
	for _, block := range []bool{true, false} {
		g := game{owner: 6, second: 30, policy: ConflictPolicy{BlockDirect: block}}
		g.Players[6] = Player{Active: true, Skill: "飞仙", SkillRule: SkillRule{Trigger: "shot", Live: &LiveSkill{Chance: 10000}, Special: Special{Flying: 100}}}
		g.startDomain(1, 120)
		if g.shoot() == block || g.ready[6] != 2730 || g.Shots[0] != 1 || len(g.Events) != 2 || g.Events[1].Second != 34 {
			t.Fatal(g.Events)
		}
	}
}
