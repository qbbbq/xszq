package match

import "math/rand/v2"

type ReboundRule struct {
	Chance   int  `json:"chance"` // basis points
	Cooldown int  `json:"cooldown"`
	Miss     bool `json:"miss"`
	Save     bool `json:"save"`
	Block    bool `json:"block"`
}

func (r ReboundRule) allows(kind string) bool {
	return kind == "miss" && r.Miss || kind == "save" && r.Save || kind == "intercept" && r.Block
}

// Called after the first result and its effects, before a restart. A taken
// rebound owns the entire remainder of this play, even when it fails to score.
func (g *game) tryRebound(shooter int, kind string) (taken, scored bool) {
	n := len(g.Events)
	if n < 2 || g.Events[n-2].Kind != "shot" || g.Events[n-2].Rebound || g.Events[n-1].Kind != kind {
		return false, false
	}
	at := g.second + 1
	whistle := 2700
	if g.second >= 2700 {
		whistle = 5400
	}
	if at+6 >= whistle {
		return false, false
	}
	first := shooter / 7 * 7
	for i := first; i < first+7; i++ {
		p := g.Players[i]
		r := p.SkillRule.Rebound
		if !p.Active || p.Skill == "" || p.SkillRule.Live == nil || g.out[i] || at < g.reboundReady[i] || r.Chance <= 0 || !r.allows(kind) {
			continue
		}
		state := g.stateAt(i, at)
		if state.stun || state.down {
			continue
		}
		if g.reboundRNG == nil {
			g.reboundRNG = rand.New(rand.NewPCG(uint64(g.Seed), 44))
		}
		if g.reboundRNG.IntN(10000) >= r.Chance {
			continue
		}
		g.second, g.owner = at, i
		g.endPossession(1 - shooter/7)
		g.reboundReady[i] = at + EffectiveCooldown(r.Cooldown, 0)
		return true, g.aimedShot(true)
	}
	return false, false
}
