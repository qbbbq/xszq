package match

import "testing"

func dribbleGame() *game {
	g := playGame()
	g.Players[4].SkillRule = SkillRule{Trigger: "dribble", Play: PlayRule{Mode: "duel", Radius: 300}, Live: &LiveSkill{Chance: 10000}}
	return g
}

func TestDribbleTiming(t *testing.T) {
	for _, timing := range []string{"before", "after"} {
		g := dribbleGame()
		g.Players[4].SkillRule.Control = &DribbleControl{Kind: "confuse", Timing: timing, Target: "opponent", Chance: 100, Seconds: 5, Count: 1}
		g.contest(4, 4, true, g.positions[4])
		if timing == "after" {
			if g.owner != 9 || len(g.Statuses) != 0 || g.ready[4] != 0 {
				t.Fatal(g.Report)
			}
			continue
		}
		s := g.stateAt(9, 104)
		if g.owner != 4 || !s.frozen || !s.stun || s.stats != g.Players[9].Stats || g.stateAt(9, 105).frozen || len(g.Statuses) != 1 || g.Statuses[0].Kind != "confuse_lock" {
			t.Fatal(g.Report)
		}
	}
}

func TestDribbleAreaAfterSuccess(t *testing.T) {
	g := dribbleGame()
	g.Players[9].Active = false
	g.positions[8] = [2]int{180, 300}
	g.Players[8].Active = false
	// Both opponents are within 300 cm (120 and 300 cm respectively).
	g.Players[4].SkillRule.Control = &DribbleControl{Kind: "freeze", Timing: "after", Target: "area", Radius: 300, Count: 1, Chance: 100, Seconds: 5, Stat: 5, Loss: 20}
	g.contest(4, 4, true, [2]int{800, 500})
	if g.owner != 4 || !g.stateAt(8, 100).frozen || g.stateAt(9, 100).frozen || g.stateAt(8, 100).stats != [5]int{80, 80, 80, 80, 80} || g.stateAt(8, 105).stats != g.Players[8].Stats {
		t.Fatal(g.Events)
	}
}

func TestDribbleGuardAgainstIntercept(t *testing.T) {
	for _, seconds := range []int{0, 5} {
		g := dribbleGame()
		g.Players[4].SkillRule.Protection = &DribbleProtection{Exit: 100, Seconds: seconds}
		g.Players[9].SkillRule.Live.Exit = 10000
		g.contest(4, 4, true, g.positions[4])
		if g.owner != 9 || g.out[4] || g.ready[4] != 2800 || g.Events[0].DribbleSkill == "" || g.Events[0].Skill == "" {
			t.Fatal(g.Report)
		}
		if seconds > 0 {
			g.second += seconds - 1
			g.resolveContact(9, 4, *g.Players[9].SkillRule.Live, &activation{})
			if g.out[4] {
				t.Fatal("防护提前失效")
			}
			g.second++
		}
		g.resolveContact(9, 4, *g.Players[9].SkillRule.Live, &activation{})
		if !g.out[4] {
			t.Fatal("防护超时")
		}
	}
}

func TestDirectSave(t *testing.T) {
	for _, mode := range []string{"ordinary", "aimed", "rebound"} {
		for _, rate := range []int{0, 100} {
			g := playGame()
			g.owner = 6
			g.Players[7] = Player{Active: true, Skill: "铁壁", SkillRule: SkillRule{Trigger: "save", Bonus: -200, DirectSave: rate, Live: &LiveSkill{Chance: 10000}}}
			if mode == "ordinary" {
				g.shoot()
			} else {
				g.assist[6] = PlayRule{Aim: 100, Goal: 100}
				g.aimedShot(mode == "rebound")
				if rate == 0 && g.Score[0] != 1 {
					t.Fatal(g.Report)
				}
			}
			if rate == 100 && (g.Saves[1] != 1 || g.Score[0] != 0 || !g.Events[1].DirectSave || g.Events[1].Skill != "铁壁") {
				t.Fatal(g.Report)
			}
			if rate == 0 && g.Events[1].DirectSave {
				t.Fatal(g.Report)
			}
		}
	}
}

func TestDirectSaveFallback(t *testing.T) {
	// Same seed and shot, but the keeper bonus still decides the normal roll.
	for _, bonus := range []int{-200, 200} {
		g := playGame()
		g.owner = 6
		g.Players[7] = Player{Active: true, Skill: "扑救", SkillRule: SkillRule{Trigger: "save", Bonus: bonus, DirectSave: 1, Live: &LiveSkill{Chance: 10000}}}
		g.shoot()
		if g.Events[1].DirectSave || (g.Saves[1] == 1) != (bonus > 0) {
			t.Fatal(bonus, g.Events)
		}
	}
}

func TestDribbleProtectionRates(t *testing.T) {
	r := LiveSkill{Injury: 4000, Down: 2000, Exit: 1500}
	got := (DribbleProtection{Injury: 30, Down: 20, Exit: 30}).reduce(r)
	if got.Injury != 1000 || got.Down != 0 || got.Exit != 0 {
		t.Fatal(got)
	}
}
