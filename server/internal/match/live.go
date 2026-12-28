package match

import "math/rand/v2"

// Only version-bound match skills carry Live. Archived rules and fixed drills
// retain their original cadence. All probabilities here are basis points.
type LiveSkill struct {
	// With this opt-in, the unused end of the exclusive interval is a miss.
	AllowMiss         bool   `json:"allow_miss,omitempty" optional:"true"`
	Exclusive         bool   `json:"exclusive,omitempty" optional:"true"`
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

// ContactResult ties a single target's actual effect to the casting event.
// Unlike an incident, it also identifies the caster. Recorded after resistance.
type ContactResult struct {
	Actor  int    `json:"actor"`
	Target int    `json:"target"`
	MS     int    `json:"ms"`
	Kind   string `json:"kind"`
}

// Each protected interval shrinks in place: lost mass is a miss, not a
// conversion of a prevented injury into an unrelated knockdown.
func (r LiveSkill) exclusiveResult(rates LiveSkill, roll int) string {
	switch {
	case roll < rates.Exit:
		return "exit"
	case roll >= r.Exit && roll < r.Exit+rates.Injury:
		return "injury"
	case roll >= r.Exit+r.Injury && roll < r.Exit+r.Injury+rates.Down:
		return "down"
	}
	return ""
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
		cast.contactKind = ""
		selection := ""
		if r.Exclusive {
			selection = r.exclusiveResult(rates, roll)
		}
		if roll < rates.Exit {
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "exit"}, cast)
			g.recordContact(actor, i, cast.contactKind)
			continue
		}
		injuryHit := roll < rates.Exit+rates.Injury
		if r.Exclusive {
			injuryHit = selection == "injury"
		}
		injured := injuryHit && r.Loss > 0 && !g.skip(cast, i)
		if injured {
			stat := 5 // All five stats, except for keeper-only contact.
			if r.Target == "keeper" {
				stat = 4
			}
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "injury", Seconds: 5400, Stat: stat, Percent: -r.Loss}, cast)
		}
		// Preserve the independent RNG stream for legacy skills only.
		down := selection == "down"
		if !r.Exclusive {
			down = g.liveChance(rates.Down)
		}
		seconds := r.Duration
		if injured && r.InjuryRollSeconds > 0 {
			down, seconds = true, r.InjuryRollSeconds
		}
		if down {
			g.applyEffect(actor, i, Effect{Scope: "opponent", Kind: "down", Seconds: seconds}, cast)
		}
		g.recordContact(actor, i, cast.contactKind)
	}
}

func (g *game) recordContact(actor, target int, kind string) {
	if kind == "" {
		return
	}
	ms := g.ms
	if !g.precise {
		ms = g.second * 1000
	}
	g.ContactResults = append(g.ContactResults, ContactResult{Actor: actor, Target: target, MS: ms, Kind: kind})
}
