// Package attributes holds the public player stats shared by game and match.
package attributes

import "strings"

type Values struct {
	Speed        int `json:"speed"`
	Shooting     int `json:"shooting"`
	FreeKick     int `json:"free_kick"`
	Aggression   int `json:"aggression"`
	Interference int `json:"interference"`
	Tackling     int `json:"tackling"`
	BallControl  int `json:"ball_control"`
	Passing      int `json:"passing"`
	Awareness    int `json:"awareness"`
	Control      int `json:"control"`
	Stamina      int `json:"stamina"`
	Strength     int `json:"strength"`
	Reaction     int `json:"reaction"`
	Positioning  int `json:"positioning"`
	Handling     int `json:"handling"`
}

// Legacy order: attack, defense, organization, physique, goalkeeping.
type triple [3]int
type groups [5]triple

func (v Values) groups() groups {
	return groups{
		{v.Speed, v.Shooting, v.FreeKick},
		{v.Aggression, v.Interference, v.Tackling},
		{v.BallControl, v.Passing, v.Awareness},
		{v.Control, v.Stamina, v.Strength},
		{v.Reaction, v.Positioning, v.Handling},
	}
}

func (g groups) values() Values {
	return Values{
		g[0][0], g[0][1], g[0][2],
		g[1][0], g[1][1], g[1][2],
		g[2][0], g[2][1], g[2][2],
		g[3][0], g[3][1], g[3][2],
		g[4][0], g[4][1], g[4][2],
	}
}

func round(n, divisor int) int {
	if n < 0 {
		return (n - divisor/2) / divisor
	}
	return (n + divisor/2) / divisor
}

func (v Values) Summary() (out [5]int) {
	for i, t := range v.groups() {
		out[i] = round(t[0]+t[1]+t[2], 3)
	}
	return out
}

// Uniform copies each legacy bonus to all three members of its group.
func Uniform(base [5]int) Values {
	var g groups
	for i, n := range base {
		g[i] = triple{n, n, n}
	}
	return g.values()
}

// Split uses position defaults, overridden per group by explicit traits.
func Split(base [5]int, position, traits string) Values {
	var w groups
	wing := triple{38, 30, 22}
	power := triple{27, 40, 23}
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "FW", "CF":
		w[0], w[2], w[3] = triple{31, 36, 23}, triple{35, 25, 30}, triple{30, 27, 33}
	case "LW", "RW", "WM":
		w[0], w[2], w[3] = wing, triple{36, 30, 24}, triple{32, 34, 24}
	case "MF", "CM", "CAM":
		w[0], w[2], w[3] = triple{29, 28, 33}, triple{28, 34, 28}, triple{32, 33, 25}
	case "CDM", "CWP":
		w[1], w[2], w[3] = triple{27, 32, 31}, triple{25, 31, 34}, triple{25, 33, 32}
	case "DF", "CB":
		w[1], w[2], w[3] = triple{29, 26, 35}, triple{24, 30, 36}, triple{24, 30, 36}
	case "LB", "RB":
		w[0], w[1], w[3] = triple{36, 25, 29}, triple{25, 34, 31}, triple{26, 36, 28}
	case "GK":
		w[3], w[4] = triple{33, 22, 35}, triple{34, 29, 27}
	}
	has := func(tags ...string) bool {
		for _, tag := range tags {
			if strings.Contains(traits, tag) {
				return true
			}
		}
		return false
	}
	switch {
	case has("任意球", "定位球"):
		w[0] = triple{24, 28, 38}
	case has("强力中锋", "力量型", "重炮", "强力前锋"):
		w[0] = power
	case has("速度", "疾风", "快马", "飞翼"):
		w[0] = wing
	case has("射门", "射术", "终结"):
		w[0] = triple{28, 38, 24}
	}
	switch {
	case has("抢断", "铲断"):
		w[1] = triple{27, 25, 38}
	case has("干扰", "盯人", "贴防"):
		w[1] = triple{25, 38, 27}
	case has("侵略", "上抢"):
		w[1] = triple{36, 25, 29}
	}
	switch {
	case has("传球", "直塞", "长传", "短传"):
		w[2] = triple{25, 38, 27}
	case has("控球", "盘带", "过人") && !has("手控球"):
		w[2] = triple{38, 26, 26}
	case has("意识", "视野", "跑位"):
		w[2] = triple{25, 28, 37}
	}
	switch {
	case has("力量", "强壮", "强力", "重炮"):
		w[3] = triple{26, 26, 38}
	case has("体能", "耐力", "体力"):
		w[3] = triple{27, 38, 25}
	case has("控制", "平衡"):
		w[3] = triple{36, 28, 26}
	}
	switch {
	case has("反应", "神扑", "扑救"):
		w[4] = triple{36, 27, 27}
	case has("位置感", "站位"):
		w[4] = triple{27, 36, 27}
	case has("手控球", "抱稳", "铁手"):
		w[4] = triple{27, 27, 36}
	}
	g := Uniform(base).groups()
	for i, weights := range w {
		if weights != (triple{}) {
			g[i] = allocate(base[i], weights)
		}
	}
	return g.values()
}

func allocate(mean int, weights triple) (out triple) {
	total := weights[0] + weights[1] + weights[2]
	// Saturate the largest share, then apportion the remaining sum by
	// weight. Rounding the earlier field up on ties preserves field order.
	const limit = 9999
	if mean > 0 && mean <= limit {
		for i, w := range weights {
			if w != max(weights[0], weights[1], weights[2]) || 3*mean*w <= limit*total {
				continue
			}
			left := 3*mean - limit
			a, b := 0, 2
			if i == 0 {
				a = 1
			} else if i == 2 {
				b = 1
			}
			out[i] = limit
			out[a] = max(left-limit, min(limit, round(left*weights[a], total-w)))
			out[b] = left - out[a]
			return out
		}
	}
	// Only the residual needs apportionment; avoid multiplying the full mean.
	whole, residual := mean/total, 3*(mean%total)
	sign := 1
	if residual < 0 {
		sign, residual = -1, -residual
	}
	left := residual
	var remainder triple
	for i, weight := range weights {
		n := residual * weight
		out[i], remainder[i] = whole*3*weight+sign*(n/total), n%total
		left -= n / total
	}
	// At most two points remain. Strict comparison preserves field order on ties.
	for ; left > 0; left-- {
		best := 0
		for i, r := range remainder {
			if r > remainder[best] {
				best = i
			}
		}
		out[best] += sign
		remainder[best] = -1
	}
	return out
}

func (v Values) Add(other Values) Values {
	g := v.groups()
	for i, t := range other.groups() {
		for j, n := range t {
			g[i][j] += n
		}
	}
	return g.values()
}

func (v Values) Sub(other Values) Values {
	g := v.groups()
	for i, t := range other.groups() {
		for j, n := range t {
			g[i][j] -= n
		}
	}
	return g.values()
}

func (v Values) Percent(percent int) Values {
	return v.scale(percent, 100)
}

func (v Values) scale(numerator, divisor int) Values {
	g := v.groups()
	for i, t := range g {
		for j, n := range t {
			g[i][j] = round(n*numerator, divisor)
		}
	}
	return g.values()
}

// LevelBonus takes a factor in hundredths, rounding only after scaling each trait.
func (v Values) LevelBonus(level, factor int) Values {
	return v.scale((max(1, level)-1)*factor, 10000)
}

func (v Values) Growth(level, cardLevel, factor int) Values {
	return v.Add(v.LevelBonus(level, factor)).Add(v.Percent(2 * max(0, cardLevel)))
}

// Equipment returns the enhanced bonus of one item, including its base.
func (v Values) Equipment(level int) Values {
	return v.Percent(100 + 10*max(0, level))
}
