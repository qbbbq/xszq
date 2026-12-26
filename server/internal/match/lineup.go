package match

type Place struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

type Shape [14]Place

// SimulateLineup requires a validated squad, with each keeper first in its half.
func SimulateLineup(clubs [2]string, players [14]Player, seed uint32, shape Shape) Report {
	return simulate(clubs, players, seed, &shape)
}

func (g *game) anchor(i int, kickoff bool) [2]int {
	if i%7 == 0 {
		return [2]int{40, 300}
	}
	p := g.shape[i]
	x := map[string]int{"DF": 235, "MF": 455, "FW": 655}[g.Players[i].Position] + (1-p.Row)*50
	if kickoff {
		x = 60 + x*3/5
	}
	return [2]int{x, 100 + p.Column*100}
}

// Prefer the most advanced line and its central player, including strikerless teams.
func (g *game) kicker(team int) int {
	best, score := team*7, -1
	for i := team*7 + 1; i < team*7+7; i++ {
		if g.out[i] {
			continue
		}
		p := g.anchor(i, false)
		dy := p[1] - 300
		if rank := p[0]*1000 - dy*dy; rank > score {
			best, score = i, rank
		}
	}
	return best
}

func (g *game) receiver(actor int) int {
	var roles [3]string
	switch g.Players[actor].Position {
	case "GK":
		roles = [3]string{"DF", "MF", "FW"}
	case "MF":
		roles = [3]string{"FW", "MF", "DF"}
	default:
		roles = [3]string{"MF", "FW", "DF"}
	}
	start := actor / 7 * 7
	var options [6]int
	for _, role := range roles {
		n := 0
		for i := start + 1; i < start+7; i++ {
			if !g.out[i] && i != actor && g.Players[i].Position == role {
				options[n] = i
				n++
			}
		}
		if n != 0 {
			return options[g.rng.IntN(n)]
		}
	}
	return start
}
