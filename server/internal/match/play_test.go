package match

import (
	"math/rand/v2"
	"testing"
)

func playGame() *game {
	g := &game{second: 100, owner: 4, rng: rand.New(rand.NewPCG(1, 7))}
	g.positions[4] = [2]int{200, 300}
	g.positions[6] = [2]int{800, 300}
	g.positions[8] = [2]int{800, 300}
	g.positions[9] = [2]int{250, 300}
	for _, i := range []int{4, 8, 9} {
		g.Players[i] = Player{Active: true, Skill: "测试", Stats: [5]int{100, 100, 100, 100, 100}, SkillRule: SkillRule{Trigger: "intercept", DirectChance: 100, Live: &LiveSkill{Chance: 10000, Target: "opponent"}, Play: PlayRule{Mode: "holder", Radius: 300}}}
	}
	g.Players[4].SkillRule = SkillRule{Trigger: "pass", Live: &LiveSkill{Chance: 10000}, Play: PlayRule{Safe: true, Unstoppable: true}}
	return g
}

func TestPlayPriority(t *testing.T) {
	for _, allow := range []bool{false, true} {
		g := playGame()
		g.policy.AllowTackle = allow
		g.contest(4, 6, false, g.positions[6])
		if allow && (g.owner != 9 || g.ready[4] != 0 || g.ready[9] == 0 || g.Events[0].Target != 4) {
			t.Fatal(g.Events)
		}
		if !allow && (g.owner != 6 || g.ready[4] == 0 || g.ready[9] != 0) {
			t.Fatal(g.Events)
		}
		if g.ready[8] != 0 {
			t.Fatal("接球点旁的防守者隔空抢球")
		}
	}
	g := playGame()
	g.policy.AllowTackle = true
	g.positions[9][0]++
	g.contest(4, 6, false, g.positions[6])
	if g.owner != 6 {
		t.Fatal("超出接触范围")
	}
}

func TestPlayLane(t *testing.T) {
	g := playGame()
	g.policy.AllowTackle = true
	g.Players[9].SkillRule.Play.Mode = "lane"
	g.positions[9] = [2]int{500, 345}
	g.contest(4, 6, false, g.positions[6])
	if g.owner != 9 {
		t.Fatal("漏判线路边界")
	}
	if laneDistance([2]int{900, 300}, g.positions[4], g.positions[6]) <= 300*300 {
		t.Fatal("延长线不是传球路径")
	}
}

func TestPlayMark(t *testing.T) {
	g := playGame()
	g.positions[5] = [2]int{249, 300}
	g.Players[9].SkillRule = SkillRule{Trigger: "mark", Live: &LiveSkill{Chance: 10000}, Play: PlayRule{Mode: "offball", Radius: 150}, Effects: &EffectSet{{Scope: "opponent", Kind: "stun", Seconds: 120}}}
	g.contest(4, 6, false, g.positions[6])
	if g.owner != 6 || !g.stateAt(5, 101).stun || g.stateAt(4, 101).stun || g.ready[9] == 0 {
		t.Fatal(g.Events, g.Statuses)
	}
}

func TestPlayControl(t *testing.T) {
	g := playGame()
	g.Players[4].SkillRule.Play = PlayRule{Safe: true, Unstoppable: true, Control: "confuse", Order: "nearest", Count: 2, Seconds: 120, Loss: 50, Aim: 20, Goal: 15}
	g.Players[8].Resistance = 10000
	g.contest(4, 6, false, g.positions[6])
	if g.stateAt(8, 101).stats[1] != 100 || g.stateAt(9, 101).stats[1] != 50 || g.stateAt(9, 101).stats[2] != 50 || g.stateAt(9, 220).stats[2] != 100 || g.assist[6].Aim != 20 {
		t.Fatal(g.Statuses)
	}
	g.second = 200
	g.shoot()
	if g.assist[6].Aim != 0 {
		t.Fatal("助攻未消耗")
	}
}

func TestPlayFrequency(t *testing.T) {
	for _, mode := range []string{"holder", "lane", "offball"} {
		casts := 0
		for seed := uint32(0); seed < 500; seed++ {
			var squad [14]Player
			for i := range squad {
				squad[i].Stats = [5]int{100, 100, 100, 100, 100}
			}
			r := SkillRule{Trigger: "intercept", DirectChance: 100, Cooldown: 3000, Live: &LiveSkill{Chance: 10000}, Play: PlayRule{Mode: mode, Radius: 300}}
			if mode == "offball" {
				r.Trigger = "mark"
				r.DirectChance = 0
				r.Effects = &EffectSet{{Scope: "opponent", Kind: "freeze", Seconds: 120}}
			}
			squad[1] = Player{Active: true, Skill: "测试", SkillRule: r}
			report := Simulate([2]string{}, squad, seed)
			casts += len(report.Marks)
			for _, e := range report.Events {
				if e.Skill != "" {
					casts++
				}
			}
		}
		t.Log(mode, casts)
		if casts == 0 || casts > 1000 {
			t.Error("接触发动次数异常", mode)
		}
	}
}

func TestPlayFreezeAndLoss(t *testing.T) {
	g := playGame()
	g.Players[4].SkillRule.Play = PlayRule{Safe: true, Unstoppable: true, Order: "lane", Radius: 600, Count: 2, Seconds: 120, Control: "freeze"}
	g.contest(4, 6, false, g.positions[6])
	old := g.positions[8]
	g.follow(g.positions[6])
	if g.positions[8] != old || !g.stateAt(8, 219).stun || g.stateAt(8, 220).stun {
		t.Fatal(g.Statuses)
	}
	g = playGame()
	g.policy.AllowTackle = true
	g.Players[4].SkillRule.Play.Aim = 30
	g.contest(4, 6, false, g.positions[6])
	if g.assist[6].Aim != 0 || g.ready[4] != 0 {
		t.Fatal("被断仍触发助攻")
	}
}
