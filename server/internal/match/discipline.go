package match

import "math/rand/v2"

type Incident struct {
	Second int    `json:"second"`
	Player int    `json:"player"`
	Kind   string `json:"kind"`
}

type activation struct {
	contactKind     string
	checked, immune [14]bool
	damage          bool
}

func (r SkillRule) valid() bool {
	return r.Cooldown >= 0 && r.RedBP >= 0 && r.YellowBP >= 0 && r.YellowBP <= 10000-r.RedBP
}

func resisted(rate, roll int) bool { return roll < rate }

// Neither stream consumes the movement/shot sequence. Only actual incidents are saved.
func (g *game) skip(c *activation, i int) bool {
	if !c.checked[i] {
		if g.checks == nil {
			g.checks = rand.New(rand.NewPCG(uint64(g.Seed), 41))
		}
		c.checked[i] = true
		c.immune[i] = resisted(g.Players[i].Resistance, g.checks.IntN(10000))
	}
	return c.immune[i]
}

func (g *game) activate(actor, target int, r SkillRule) {
	if g.out[actor] {
		return
	}
	var cast activation
	if r.Trigger == "pass" && r.Play != (PlayRule{}) {
		g.passEffects(actor, target, r.Play, &cast)
	}
	if r.Effects != nil {
		for _, e := range *r.Effects {
			g.applyEffect(actor, target, e, &cast)
		}
	}
	if r.Live != nil {
		g.resolveContact(actor, target, *r.Live, &cast)
		g.startTransfer(actor, target, r.Transfer, &cast)
	}
	if !cast.damage || r.RedBP+r.YellowBP == 0 {
		return
	}
	if g.referee == nil {
		g.referee = rand.New(rand.NewPCG(uint64(g.Seed), 42))
	}
	roll := g.referee.IntN(10000)
	if roll < r.RedBP {
		g.incident(actor, "red")
	} else if roll < r.RedBP+r.YellowBP {
		if g.yellow[actor] {
			g.incident(actor, "second_yellow")
		} else {
			g.incident(actor, "yellow")
		}
	}
}

func (g *game) incident(i int, kind string) {
	if g.precise {
		g.IncidentMS = append(g.IncidentMS, g.ms)
	}
	g.Incidents = append(g.Incidents, Incident{g.second, i, kind})
	if kind == "yellow" {
		g.yellow[i] = true
		return
	}
	g.out[i] = true
	for _, list := range g.active {
		for _, ref := range list {
			s := g.Statuses[ref.index]
			if s.Kind == "duo" && (s.Source == i || s.Target == i) {
				g.endStatus(ref)
			}
		}
	}
}

func (g *game) teammate(actor int) int {
	for i := actor/7*7 + 6; i >= actor/7*7; i-- {
		if i != actor && !g.out[i] {
			return i
		}
	}
	return -1
}

func (g *game) ensureOwner() bool {
	if !g.out[g.owner] {
		return true
	}
	if next := g.teammate(g.owner); next >= 0 {
		g.owner = next
		return true
	}
	for i := range g.out {
		if !g.out[i] {
			g.endPossession(g.owner / 7)
			g.owner = i
			return true
		}
	}
	return false
}

// A field player can intercept in the shot corridor but never becomes a keeper.
func (g *game) openGoal(a, keeper int, onTarget bool) bool {
	team := a / 7
	from := g.positions[a]
	end := [2]int{attackX(team, 1000), 300}
	if !onTarget {
		end[1] = 460
	}
	g.second += 4
	kind, actor, target := "miss", a, keeper
	if onTarget {
		kind = "goal"
		for i := keeper + 1; i < keeper+7; i++ {
			p := g.positions[i]
			if g.out[i] || attackX(team, p[0]) <= attackX(team, from[0]) || from[0] == end[0] {
				continue
			}
			dy := p[1] - from[1] - (end[1]-from[1])*(p[0]-from[0])/(end[0]-from[0])
			state := g.stateAt(i, g.second)
			if dy >= -20 && dy <= 20 && !state.down && !state.stun {
				kind, actor, target, end = "intercept", i, a, p
				g.owner = i
				break
			}
		}
	}
	g.Events[len(g.Events)-1].Ball = [2]int{(from[0] + end[0]) / 2, (from[1] + end[1]) / 2}
	if kind == "goal" {
		return g.finishGoal(a, keeper, end, false)
	}
	g.record(kind, actor, target, end, "")
	if taken, goal := g.tryRebound(a, kind); taken {
		return goal
	}
	if kind == "miss" {
		g.second += 2
		g.owner = keeper
		if g.stateAt(keeper, g.second).frozen {
			for i := keeper + 1; i < keeper+7; i++ {
				if !g.out[i] && !g.stateAt(i, g.second).frozen {
					g.owner = i
					break
				}
			}
		}
		if g.ensureOwner() {
			g.record("goal_kick", g.owner, g.owner, g.positions[g.owner], "")
		}
	}
	return kind == "goal"
}
