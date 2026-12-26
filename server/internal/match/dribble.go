package match

// A one-second self boost applies before the duel roll, not just after a win.
func (g *game) duelEffects(a int, r SkillRule) {
	if !r.ShortCooldown || r.Effects == nil {
		return
	}
	for _, e := range *r.Effects {
		if e.Scope == "self" && (e.Kind == "stat" || e.Kind == "attribute") && e.Seconds == 1 {
			g.startEffect(a, a, e)
		}
	}
}

type DribbleControl struct {
	Timing  string `json:"timing"`
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Chance  int    `json:"chance"`
	Radius  int    `json:"radius"`
	Count   int    `json:"count"`
	Seconds int    `json:"seconds"`
	Stat    int    `json:"stat"`
	Loss    int    `json:"loss"`
}

type DribbleProtection struct {
	Injury  int `json:"injury"`
	Down    int `json:"down"`
	Exit    int `json:"exit"`
	Seconds int `json:"seconds"`
}

func (p DribbleProtection) reduce(r LiveSkill) LiveSkill {
	r.Injury = max(0, r.Injury-p.Injury*100)
	r.Down = max(0, r.Down-p.Down*100)
	r.Exit = max(0, r.Exit-p.Exit*100)
	return r
}

// A zero duration covers only this contest, including the interceptor's contact.
func (g *game) protect(a int, p *DribbleProtection) {
	g.protectedUntil[a] = g.now() + g.ticks(p.Seconds)
	g.startEffect(a, a, Effect{Scope: "self", Kind: "protection", Seconds: max(1, p.Seconds)})
}

func (g *game) contactAgainst(i int, r LiveSkill) LiveSkill {
	if p := g.Players[i].SkillRule.Protection; p != nil && (g.now() < g.protectedUntil[i] || g.contestGuard == i+1) {
		return p.reduce(r)
	}
	return r
}

func (g *game) dribbleControl(a, duel int, c *DribbleControl) {
	targets := []int{duel}
	if c.Target == "area" {
		targets = g.controlTargets(a, a, PlayRule{Radius: c.Radius, Keeper: true})
		targets = targets[:min(len(targets), c.Count)]
	}
	if len(targets) == 0 || targets[0] == a || !g.liveChance(c.Chance*100) {
		return
	}
	kind := c.Kind
	if kind == "confuse" {
		kind = "confuse_lock"
	}
	var cast activation
	for _, i := range targets {
		if g.skip(&cast, i) {
			continue
		}
		g.applyEffect(a, i, Effect{Scope: "opponent", Kind: kind, Seconds: c.Seconds}, &cast)
		if c.Loss > 0 {
			g.applyEffect(a, i, Effect{Scope: "opponent", Kind: "stat", Stat: c.Stat, Percent: -c.Loss, Seconds: c.Seconds}, &cast)
		}
	}
}
