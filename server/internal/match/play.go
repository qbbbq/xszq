package match

import (
	"math"
	"math/rand/v2"
	"sort"
)

type PlayRule struct {
	Mode        string `json:"mode"`
	Radius      int    `json:"radius"` // centimetres; zero is unrestricted
	Safe        bool   `json:"safe"`
	Unstoppable bool   `json:"unstoppable"`
	Control     string `json:"control"`
	Order       string `json:"order"`
	Count       int    `json:"count"`
	Keeper      bool   `json:"keeper"`
	Seconds     int    `json:"seconds"`
	Loss        int    `json:"loss"`
	Aim         int    `json:"aim"`
	Goal        int    `json:"goal"`
}

// 60 x 40 metre logical pitch. Project onto a finite segment in physical
// units, not the perspective image. A zero-length segment is a point.
func laneDistance(p, a, b [2]int) float64 {
	dx, dy := float64((b[0]-a[0])*6), float64((b[1]-a[1])*20)/3
	x, y := float64((p[0]-a[0])*6), float64((p[1]-a[1])*20)/3
	if d := dx*dx + dy*dy; d > 0 {
		t := min(1, max(0, (x*dx+y*dy)/d))
		x -= t * dx
		y -= t * dy
	}
	return x*x + y*y
}

func (g *game) eligible(i int, action string) bool {
	p := g.Players[i]
	r := p.SkillRule
	if g.locked(i) || !p.Active || p.Skill == "" || r.Trigger != action || g.now() < g.ready[i] || g.now() >= g.ticks(5400) || r.Live == nil || r.Live.Chance <= 0 {
		return false
	}
	s := g.stateAt(i, g.now())
	return !s.down && !s.stun
}

// Marking is independent of the single ball event at this instant.
type Mark struct {
	Second int `json:"second"`
	Actor  int `json:"actor"`
	Target int `json:"target"`
}

func (g *game) markOffBall(a int) {
	first := a / 7 * 7
	for i := 7 - first; i < 14-first; i++ {
		r := g.Players[i].SkillRule
		if r.Play.Mode != "offball" || !g.eligible(i, "mark") {
			continue
		}
		target, best := -1, math.Inf(1)
		for j := first; j < first+7; j++ {
			if j == a || g.out[j] || j == first && !r.Play.Keeper {
				continue
			}
			d := laneDistance(g.positions[i], g.positions[j], g.positions[j])
			if d <= float64(r.Play.Radius*r.Play.Radius) && d < best {
				target, best = j, d
			}
		}
		if target < 0 {
			continue
		}
		if _, name := g.bonus(i, "mark"); name != "" {
			g.Marks = append(g.Marks, Mark{Second: g.second, Actor: i, Target: target})
			if g.precise {
				g.MarkMS = append(g.MarkMS, g.ms)
			}
			g.ready[i] = g.now() + g.ticks(r.liveCooldown())
			g.activate(i, target, r)
			if g.precise {
				g.projectTransfers()
			}
		}
	}
}

// Keep the normal per-keyframe movement budget. Defenders can anticipate a
// passing lane but do not know which teammate the carrier will actually pick.
func (g *game) closeSpace(prior [14][2]int) {
	a := g.owner
	first := a / 7 * 7
	for i := 7 - first + 1; i < 14-first; i++ {
		r := g.Players[i].SkillRule.Play
		if r.Mode == "" || !g.eligible(i, "intercept") && !g.eligible(i, "mark") {
			continue
		}
		point := g.positions[a]
		if r.Mode == "offball" || r.Mode == "lane" {
			best := math.Inf(1)
			for j := first; j < first+7; j++ {
				if g.out[j] || j == a || j == first && !r.Keeper {
					continue
				}
				pos := g.positions[j]
				if r.Mode == "lane" {
					for k := range pos {
						pos[k] = (pos[k] + g.positions[a][k]) / 2
					}
				}
				d := laneDistance(prior[i], pos, pos)
				if d < best {
					best, point = d, pos
				}
			}
			if math.IsInf(best, 1) {
				continue
			}
		}
		// Stop just short of the opponent instead of stacking both sprites.
		distance := math.Sqrt(laneDistance(prior[i], point, point))
		gap := min(100.0, float64(r.Radius)*0.8)
		if distance <= gap {
			g.positions[i] = prior[i]
			continue
		}
		for k, limit := range [2]int{95, 70} {
			step := int(float64(point[k]-prior[i][k]) * (1 - gap/distance))
			g.positions[i][k] = prior[i][k] + max(-limit, min(limit, step))
		}
	}
}

func (g *game) duelTarget(a int, r PlayRule) int {
	target, best := a, math.Inf(1)
	first := (1 - a/7) * 7
	for i := first; i < first+7; i++ {
		if g.out[i] || i == first && !r.Keeper {
			continue
		}
		d := laneDistance(g.positions[i], g.positions[a], g.positions[a])
		if d <= float64(r.Radius*r.Radius) && d < best {
			target, best = i, d
		}
	}
	return target
}

func (g *game) contactDistance(i, a, to int, dribble bool) float64 {
	start, end := g.positions[a], g.positions[a]
	switch g.Players[i].SkillRule.Play.Mode {
	case "holder":
	case "lane":
		if dribble {
			return math.Inf(1)
		}
		end = g.positions[to]
	default:
		return math.Inf(1)
	}
	return laneDistance(g.positions[i], start, end)
}

func (g *game) contactAllowed(i, a, to int, dribble bool) bool {
	r := g.Players[i].SkillRule.Play
	return r.Mode == "" || g.contactDistance(i, a, to, dribble) <= float64(r.Radius*r.Radius)
}

func (g *game) contactDefender(a, to int, dribble, safe, skipDirect bool) int {
	first := (1 - a/7) * 7
	target, best := -1, math.Inf(1)
	for i := first + 1; i < first+7; i++ {
		r := g.Players[i].SkillRule
		if r.Play.Mode == "" || safe && r.DirectChance == 0 || skipDirect && r.DirectChance > 0 || !g.eligible(i, "intercept") {
			continue
		}
		d := g.contactDistance(i, a, to, dribble)
		if d <= float64(r.Play.Radius*r.Play.Radius) && d < best {
			target, best = i, d
		}
	}
	return target
}

func (g *game) controlTargets(a, to int, r PlayRule) []int {
	first := (1 - a/7) * 7
	var ids []int
	var rank [14]float64
	for i := first; i < first+7; i++ {
		if g.out[i] || i == first && !r.Keeper {
			continue
		}
		start := g.positions[to]
		if r.Order == "lane" {
			start = g.positions[a]
		}
		d := laneDistance(g.positions[i], start, g.positions[to])
		if r.Radius > 0 && d > float64(r.Radius*r.Radius) {
			continue
		}
		if r.Order == "defense" {
			d = -float64(g.stateAt(i, g.now()).stats[1])
		}
		rank[i] = d
		ids = append(ids, i)
	}
	sort.SliceStable(ids, func(i, j int) bool { return rank[ids[i]] < rank[ids[j]] })
	return ids
}

func (g *game) passEffects(a, to int, r PlayRule, cast *activation) {
	if !g.precise && r.Aim+r.Goal > 0 {
		g.assist[to] = r
	}
	if r.Control == "" {
		return
	}
	ids := g.controlTargets(a, to, r)
	if r.Order == "random" {
		if g.playRNG == nil {
			g.playRNG = rand.New(rand.NewPCG(uint64(g.Seed), 45))
		}
		g.playRNG.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	}
	for _, i := range ids[:min(len(ids), r.Count)] {
		g.applyEffect(a, i, Effect{Scope: "opponent", Kind: r.Control, Seconds: r.Seconds, Percent: -r.Loss}, cast)
	}
}
