package match

import "testing"

func transferGame() *game {
	g := &game{second: 100}
	for i := range g.Players {
		g.Players[i].Stats[0] = 100
		if i >= 7 {
			g.Players[i].Stats[0] = 140
		}
	}
	g.Players[7].Stats[0] += 20
	g.Players[4].SkillRule = SkillRule{Live: &LiveSkill{}, Transfer: TransferRule{Percent: 10, Seconds: 360, From: "team", To: "team", Ratio: 100, Stack: true, FromKeeper: true, ToKeeper: true}}
	return g
}

func TestTransferBalance(t *testing.T) {
	g := transferGame()
	g.record("pass", 4, 6, [2]int{}, "掠夺")
	sum := func(at int) [2]int {
		var total [2]int
		for i := range g.Players {
			if !g.out[i] {
				total[i/7] += g.stateAt(i, at).stats[0]
			}
		}
		return total
	}
	if sum(460) != [2]int{700, 1000} || sum(100) != [2]int{800, 900} || g.stateAt(0, 100).stats[0] != 115 || g.stateAt(2, 100).stats[0] != 114 {
		t.Fatal(sum(100))
	}
	g.second = 200
	g.record("pass", 4, 6, [2]int{}, "掠夺")
	if sum(460) != [2]int{800, 900} {
		t.Fatal("刷新")
	}
	g.second = 220
	g.incident(0, "red")
	g.incident(7, "exit")
	g.record("pass", 2, 3, [2]int{}, "")
	if sum(221) != [2]int{684, 756} || sum(560) != [2]int{600, 840} {
		t.Fatal(sum(221))
	}
	if len(g.Transfers) == 0 {
		t.Fatal("缺少点数回放")
	}
}

func TestTransferAllStatsAndZeroWeights(t *testing.T) {
	g := transferGame()
	r := &g.Players[4].SkillRule.Transfer
	r.Stat = 5
	r.Weighted = true
	g.Players[7].Stats[1] = 100
	g.record("pass", 4, 6, [2]int{}, "掠夺")
	if g.stateAt(0, 101).stats[1] != 2 || g.stateAt(6, 101).stats[1] != 1 || g.stateAt(7, 101).stats[1] != 90 {
		t.Fatal(g.Transfers)
	}
	g.second = 110
	g.incident(4, "red")
	g.record("pass", 2, 3, [2]int{}, "")
	if g.stateAt(0, 111).stats[1] != 2 || g.stateAt(7, 111).stats[1] != 90 {
		t.Fatal("发动者离场不应取消全队效果")
	}
}

func TestTransferLimits(t *testing.T) {
	g := transferGame()
	r := &g.Players[4].SkillRule.Transfer
	r.Percent = 80
	r.Resist = true
	r.To = "self"
	g.Players[7].Resistance = 10000
	g.record("pass", 4, 6, [2]int{}, "掠夺")
	if g.stateAt(4, 100).stats[0] != 772 || g.stateAt(7, 100).stats[0] != 160 {
		t.Fatal("抵抗")
	}
	g.Players[3].SkillRule = g.Players[4].SkillRule
	g.second = 120
	g.record("pass", 3, 6, [2]int{}, "掠夺")
	if g.stateAt(3, 120).stats[0] != 268 || g.stateAt(8, 120).stats[0] != 0 {
		t.Fatal("重复掠夺超额")
	}
	g.second = 130
	g.startEffect(4, 8, Effect{Scope: "opponent", Kind: "stat", Percent: -50, Seconds: 60})
	g.record("pass", 3, 6, [2]int{}, "")
	if g.stateAt(3, 130).stats[0] != 240 || g.stateAt(4, 130).stats[0] != 730 || g.stateAt(3, 190).stats[0] != 268 {
		t.Fatal("临时减益")
	}
}

func TestTransferWeightsAndRefresh(t *testing.T) {
	g := transferGame()
	r := &g.Players[4].SkillRule.Transfer
	r.Weighted = true
	r.Ratio = 150
	g.Players[0].Stats[0] = 0
	g.Players[1].Stats[0] = 200
	g.record("pass", 4, 6, [2]int{}, "掠夺")
	if g.stateAt(1, 100).stats[0] != 243 || g.stateAt(0, 100).stats[0] != 0 {
		t.Fatal(g.Transfers)
	}
	g.second = 101
	g.record("pass", 2, 3, [2]int{}, "")
	if len(g.Transfers) != 1 {
		t.Fatal("无关事件不应拆分区间")
	}
	g.second = 120
	g.Players[3].SkillRule = g.Players[4].SkillRule
	g.Players[3].SkillRule.Transfer.Stack = false
	g.record("pass", 3, 6, [2]int{}, "掠夺")
	if g.stateAt(1, 120).stats[0] != 243 {
		t.Fatal("禁叠加")
	}
	g.second = 140
	g.Players[8].SkillRule = g.Players[4].SkillRule
	g.Players[8].SkillRule.Transfer.Ratio = 100
	g.record("pass", 8, 9, [2]int{}, "掠夺")
	if g.stateAt(1, 140).stats[0] != 223 {
		t.Fatal("重复转移收益")
	}
}
