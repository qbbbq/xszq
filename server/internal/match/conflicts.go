package match

// Zero policy is A: a direct goal bypasses a domain, but can be reversed.
type ConflictPolicy struct {
	Revision    int  `json:"revision"`
	BlockDirect bool `json:"block_direct"`
	Immune      bool `json:"immune"`
	AllowTackle bool `json:"allow_tackle,omitempty" optional:"true"`
}

type Special struct {
	Flying int `json:"flying,omitempty"` // percent
	Domain int `json:"domain,omitempty"` // seconds
	Rewind int `json:"rewind,omitempty"` // percent
}

// Overlapping windows count once toward the team-wide ten-minute budget.
func (g *game) startDomain(team, duration int) {
	start := max(g.now(), g.domainEnd[team])
	extra := min(g.now()+g.ticks(duration)-start, g.ticks(600)-g.domainUsed[team])
	if extra > 0 {
		g.domainEnd[team] = start + extra
		g.domainUsed[team] += extra
	}
}

// All paths call this at impact, before awarding a goal or scheduling kickoff.
func (g *game) finishGoal(a, keeper int, end [2]int, direct bool) bool {
	if g.now() < g.domainEnd[keeper/7] && (!direct || g.policy.BlockDirect) {
		g.owner = keeper
		g.ensureOwner()
		g.record("domain", g.owner, a, g.positions[g.owner], "")
		return false
	}
	if !direct || !g.policy.Immune {
		for i := keeper; i < keeper+7; i++ {
			p := g.Players[i]
			r := p.SkillRule
			if r.Special.Rewind == 0 || r.Live == nil || !r.valid() || !p.Active || p.Skill == "" || g.locked(i) || g.now() >= g.ticks(5400) || g.now() < g.ready[i] {
				continue
			}
			state := g.stateAt(i, g.now())
			if state.stun || state.down || !g.liveChance(r.Live.Chance) || !g.liveChance(r.Special.Rewind*100) {
				continue
			}
			g.owner = i
			g.record("rewind", i, a, g.positions[i], p.Skill)
			g.ensureOwner()
			return false
		}
	}
	g.Score[a/7]++
	g.record("goal", a, keeper, end, "")
	return true
}
