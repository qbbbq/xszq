package match

import (
	"math/rand/v2"
	"testing"
)

func reboundGame(seed uint64) *game {
	g := &game{owner: 6, second: 100, rng: rand.New(rand.NewPCG(seed, 7))}
	g.positions[6] = [2]int{800, 300}
	g.Players[6] = Player{Active: true, Skill: "左右开弓", SkillRule: SkillRule{Cooldown: 3000, Trigger: "shot", Live: &LiveSkill{Chance: 10000}, Rebound: ReboundRule{Chance: 10000, Cooldown: 3300, Miss: true, Save: true}}}
	return g
}

func TestReboundIndependent(t *testing.T) {
	results := map[string]bool{}
	for seed := uint64(0); seed < 100; seed++ {
		g := reboundGame(seed)
		scored := g.shoot()
		kind := g.Events[1].Kind
		if kind == "goal" {
			if g.Shots[0] != 1 || g.reboundReady[6] != 0 {
				t.Fatal(seed)
			}
			continue
		}
		results[kind] = true
		if g.Shots[0] != 2 || g.ready[6] != 3100 || g.reboundReady[6] != 3405 || !g.Events[2].Rebound || g.Events[2].Second != 105 || g.Events[3].Second != 109 || scored != (g.Score[0] == 1) {
			t.Fatal(seed, g.Events)
		}
		saves := 0
		for _, e := range g.Events {
			if e.Kind == "save" {
				saves++
			}
		}
		if saves != g.Saves[1] {
			t.Fatal(seed)
		}
	}
	if !results["miss"] || !results["save"] {
		t.Fatal(results)
	}
}

func TestReboundSelection(t *testing.T) {
	for _, sec := range []int{2692, 2693, 5392, 5393} {
		g := reboundGame(1)
		g.second = sec
		g.Players[3] = g.Players[6]
		g.Players[4] = g.Players[6]
		g.out[3] = true
		g.out[7] = true
		g.reboundReady[4] = sec + 1
		g.record("shot", 6, 7, [2]int{}, "")
		g.record("miss", 6, 7, [2]int{}, "")
		taken, _ := g.tryRebound(6, "miss")
		if taken != (sec%2700 == 2692) || taken && (g.Events[2].Actor != 4 || g.Shots[0] != 1 || g.reboundReady[6] != 0) {
			t.Fatal(sec, g.Events)
		}
	}
	for _, kind := range []string{"intercept", "domain", "rewind", "goal", "miss"} {
		g := reboundGame(3)
		g.Players[6].SkillRule.Rebound.Miss = false
		g.record("shot", 6, 7, [2]int{}, "")
		g.record(kind, 6, 7, [2]int{}, "")
		if taken, _ := g.tryRebound(6, kind); taken {
			t.Fatal(kind)
		}
	}
}

func TestReboundBlock(t *testing.T) {
	for _, limit := range []string{"ok", "disabled", "down", "stun", "cooldown", "zero"} {
		g := reboundGame(4)
		g.out[7] = true
		g.positions[8] = [2]int{900, 300}
		g.Players[6].SkillRule.Rebound.Block = limit != "disabled"
		switch limit {
		case "down", "stun":
			g.startEffect(8, 6, Effect{Scope: "opponent", Kind: limit, Seconds: 120})
		case "cooldown":
			g.reboundReady[6] = 106
		case "zero":
			g.Players[6].SkillRule.Rebound.Chance = 0
		}
		g.record("shot", 6, 7, [2]int{}, "")
		g.openGoal(6, 7, true)
		if g.Events[1].Kind != "intercept" || (len(g.Events) > 2) != (limit == "ok") {
			t.Fatal(limit, g.Events)
		}
	}
}

func TestReboundEndsSavePossession(t *testing.T) {
	g := reboundGame(7)
	g.record("shot", 6, 7, [2]int{}, "")
	g.second += 4
	g.record("save", 7, 6, [2]int{}, "")
	g.Statuses = []Status{{Source: 7, Target: 7, Kind: "stat", Start: 104, End: 600}}
	g.active[7] = []activeStatus{{index: 0, possession: true}}
	if taken, _ := g.tryRebound(6, "save"); !taken || g.Statuses[0].End != 105 {
		t.Fatal(g.Statuses)
	}
}
