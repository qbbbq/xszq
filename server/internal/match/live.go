package match

import "math/rand/v2"

// Only version-bound match skills carry Live. Archived rules and fixed drills
// retain their original cadence. All probabilities here are basis points.
type LiveSkill struct {
	Chance            int    `json:"chance"`
	Target            string `json:"target"`
	Count             int    `json:"count"`
	ExcludeKeeper     bool   `json:"exclude_keeper"`
	Injury            int    `json:"injury"`
	Exit              int    `json:"exit"`
	Loss              int    `json:"loss"`
	Down              int    `json:"down"`
	Duration          int    `json:"duration"`
	InjuryRollSeconds int    `json:"injury_roll_seconds,omitempty" optional:"true"`
}

// Integer match seconds; fractional cooldowns must be rounded up before use.
func EffectiveCooldown(base, reduction int) int {
	return max(2700, min(base, 5401)-max(0, reduction))
}

func (r SkillRule) liveCooldown() int {
	if r.ShortCooldown {
		return max(300, min(r.Cooldown, 5401))
	}
	return EffectiveCooldown(r.Cooldown, 0)
}

func (g *game) liveRoll(n int) int {
	if g.contact == nil {
		g.contact = rand.New(rand.NewPCG(uint64(g.Seed), 43))
	}
	return g.contact.IntN(n)
}

func (g *game) liveChance(bp int) bool {
	return bp >= 10000 || (bp > 0 && g.liveRoll(10000) < bp)
}

func (g *game) resolveContact(actor, target int, r LiveSkill, cast *activation) {
	if r.Exit+r.Injury+r.Down == 0 {
		return
	}
	start := (1 - actor/7) * 7
	var candidates []int
	for i := start; i < start+7; i++ {
		if g.out[i] || (i == start && r.ExcludeKeeper) {
			continue
		}
		if r.Target == "opponent" && i != target || r.Target == "keeper" && i != start {
			continue
		}
		candidates = append(candidates, i)
	}
	for n := 0; n < max(1, r.Count) && len(candidates) > 0; n++ {
		idx := g.liveRoll(len(candidates))
		i := candidates[idx]
		candidates = append(candidates[:idx], candidates[idx+1:]...)
		rates := g.contactAgainst(i, r)
		roll := g.liveRoll(10000)
		if roll < rates.Exit {
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "exit"}, cast)
			continue
		}
		injured := roll < rates.Exit+rates.Injury && r.Loss > 0 && !g.skip(cast, i)
		if injured {
			stat := 5 // All five stats, except for keeper-only contact.
			if r.Target == "keeper" {
				stat = 4
			}
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "injury", Seconds: 5400, Stat: stat, Percent: -r.Loss}, cast)
		}
		// Keep the independent draw even when the injury roll takes precedence.
		down := g.liveChance(rates.Down)
		seconds := r.Duration
		if injured && r.InjuryRollSeconds > 0 {
			down, seconds = true, r.InjuryRollSeconds
		}
		if down {
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "down", Seconds: seconds}, cast)
		}
	}
}
