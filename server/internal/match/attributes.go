package match

import (
	"football/internal/attributes"
	"math"
	"slices"
)

// P is the ordinary contest, not the shot or skill probability.
func P(a, b float64) float64 {
	a, b = max(0, a), max(0, b)
	scale := max(a, b)
	if scale == 0 {
		return .5
	}
	a, b = a/scale, b/scale
	a, b = a*a*a*a, b*b*b*b
	return min(.98, max(.02, a/(a+b)))
}

func fatigue(stamina, half, elapsed int) float64 {
	t := float64(elapsed) / halfMS
	loss := .2 * t
	if half == 1 {
		loss = .05 + .25*t
	}
	return 1 - loss*150/(150+float64(max(0, stamina)))
}

func curve(x float64, percent ...float64) float64 {
	t := min(float64(len(percent)-1), max(0, x/50))
	i := int(t)
	return (percent[i] + (percent[min(i+1, len(percent)-1)]-percent[i])*(t-float64(i))) / 100
}

func aware(x float64) float64 { return curve(x, 15, 30, 50, 65, 78, 87, 93, 96, 98) }

func passRate(x, d float64) float64 {
	mid := curve(x, 20, 40, 60, 75, 85, 91, 95, 97, 98)
	if d < 25 {
		return mid + (curve(x, 40, 65, 82, 91, 96, 98, 99, 99, 99)-mid)*min(1, (25-d)/15)
	}
	return mid + (curve(x, 5, 20, 35, 50, 65, 76, 85, 91, 95)-mid)*min(1, (d-25)/20)
}

type ability struct {
	speed, shoot, free, aggression, pressure, tackle, ball, pass, mind, control, strength, reaction, position, handling float64
}

func (s *simulation) effective(i int) ability {
	p := s.Players[i]
	v := p.Attributes
	if v == (attributes.Values{}) {
		v = attributes.Uniform(p.Stats)
	}
	var pct, delta [5]int
	var individual [AttributeCount]int
	loss, confused := 0, false
	genius := 0
	for _, ref := range s.active[i] {
		a := s.Statuses[ref.index]
		if a.Start > s.ms || a.End <= s.ms {
			continue
		}
		switch a.Kind {
		case "stat", "injury":
			pct[a.Stat] += a.Percent
		case "attribute":
			individual[a.Stat] += a.Percent
		case "duo":
			pct[0] += a.Percent
		case "genius":
			genius = a.Percent
		case "confuse":
			loss = max(loss, -a.Percent)
			confused = confused || a.Percent >= 0
		}
	}
	for _, tr := range s.Transfers {
		if tr.Start <= s.ms && s.ms < tr.End {
			delta[tr.Stat] += tr.Points[i]
		}
	}
	// Legacy physique effects never changed fatigue. Only explicit stamina does.
	stamina := v.Stamina * max(0, 100+individual[10]) / 100
	f := fatigue(stamina, s.half, s.ms-s.half*halfMS)
	stat := func(index, n int) float64 {
		group := index / 3
		x := float64(n) * float64(max(0, 100+pct[group]+individual[index])) / 100
		if group == 1 || group == 2 {
			l := loss
			if group == 2 && confused {
				l = max(50, l)
			}
			x *= float64(100-l) / 100
		}
		return max(0, x+float64(delta[group])) * f
	}
	boost := 1 + float64(genius)/100
	return ability{
		stat(0, v.Speed) * boost, stat(1, v.Shooting), stat(2, v.FreeKick),
		stat(3, v.Aggression), stat(4, v.Interference), stat(5, v.Tackling),
		stat(6, v.BallControl) * boost, stat(7, v.Passing), stat(8, v.Awareness),
		stat(9, v.Control), stat(11, v.Strength),
		stat(12, v.Reaction), stat(13, v.Positioning), stat(14, v.Handling),
	}
}

func (s *simulation) pressured(a int) ability {
	v := s.effective(a)
	var effects [7]float64
	for i := range s.pos {
		if i/7 != a/7 && s.can(i) && s.pos[i].dist(s.pos[a]) <= markRadius {
			effects[i%7] = .4 * P(s.effective(i).pressure, v.control)
		}
	}
	slices.Sort(effects[:])
	loss := 0.
	for _, x := range effects {
		loss = loss*.5 + x
	}
	f := 1 - math.Min(.6, loss)*(1-float64(s.bondPercent(a, "genius"))/100)
	v.pass *= f
	v.shoot *= f
	v.mind *= f
	return v
}
