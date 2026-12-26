package match

import "sort"

type TransferRule struct {
	ToStat     int    `json:"to_stat,omitempty" optional:"true"` // zero retains the drained attribute
	Stat       int    `json:"stat"`                              // 5 selects all five attributes independently
	Percent    int    `json:"percent"`
	Seconds    int    `json:"seconds"`
	From       string `json:"from"`
	To         string `json:"to"`
	FromKeeper bool   `json:"from_keeper"`
	ToKeeper   bool   `json:"to_keeper"`
	Weighted   bool   `json:"weighted"`
	Ratio      int    `json:"ratio"`
	Stack      bool   `json:"stack"`
	Resist     bool   `json:"resist"`
}

type TransferInterval struct {
	Source int     `json:"source"`
	Stat   int     `json:"stat"`
	Start  int     `json:"start"`
	End    int     `json:"end"`
	Points [14]int `json:"points"`
}

type transfer struct {
	toStat                  int
	actor, stat, end, ratio int
	limits, weights         [14]int
	recipients              [14]bool
}

// Largest remainder allocation; stable ties follow the frozen lineup order.
func distribute(weights [14]int, total int) (out [14]int) {
	var order []int
	sum := 0
	for i, w := range weights {
		if w > 0 {
			order = append(order, i)
			sum += w
		}
	}
	if sum == 0 || total == 0 {
		return
	}
	left := total
	for _, i := range order {
		out[i] = total * weights[i] / sum
		left -= out[i]
	}
	sort.SliceStable(order, func(i, j int) bool { return total*weights[order[i]]%sum > total*weights[order[j]]%sum })
	for _, i := range order[:left] {
		out[i]++
	}
	return
}

func (g *game) startTransfer(actor, target int, r TransferRule, cast *activation) {
	now := g.now()
	if r.Percent <= 0 || now >= g.ticks(5400) {
		return
	}
	kept := g.transfers[:0]
	for _, old := range g.transfers {
		if old.actor != actor && old.end > now {
			kept = append(kept, old)
		}
	}
	g.transfers = kept
	for stat := 0; stat < 5; stat++ {
		if stat != r.Stat && r.Stat != 5 {
			continue
		}
		b := transfer{actor: actor, stat: stat, end: min(g.ticks(5400), now+g.ticks(r.Seconds)), ratio: r.Ratio}
		b.toStat = stat
		if r.ToStat == 1 && stat == 0 {
			b.toStat = r.ToStat
		}
		sum := 0
		for i, p := range g.Players {
			if g.out[i] {
				continue
			}
			if i/7 == actor/7 {
				if i%7 == 0 && !r.ToKeeper || !(r.To == "team" || r.To == "self" && i == actor || r.To == p.Position) {
					continue
				}
				b.recipients[i] = true
				b.weights[i] = 1
				if r.Weighted {
					b.weights[i] = p.Stats[b.toStat]
				}
				continue
			}
			if i%7 == 0 && !r.FromKeeper || !(r.From == "team" || r.From == "opponent" && i == target || r.From == p.Position) {
				continue
			}
			if r.Resist && g.skip(cast, i) {
				continue
			}
			b.limits[i] = p.Stats[stat]
			sum += b.limits[i]
		}
		b.limits = distribute(b.limits, sum*r.Percent/100)
		available := g.transferBudget(now)
		for _, old := range g.transfers {
			if old.stat != stat {
				continue
			}
			points := old.allocate(g, &available)
			if !r.Stack {
				for i, v := range points {
					if v < 0 {
						b.limits[i] = 0
					}
				}
			}
		}
		for i := range b.limits {
			b.limits[i] = min(b.limits[i], available[i][stat])
		}
		if b.allocate(g, &available) != [14]int{} {
			g.transfers = append(g.transfers, b)
		}
	}
}

func (g *game) transferBudget(at int) (budget [14][5]int) {
	for i := range budget {
		budget[i] = g.baseStateAt(i, at).stats
	}
	return
}

func (b transfer) allocate(g *game, budget *[14][5]int) (points [14]int) {
	var weights, even [14]int
	for i, yes := range b.recipients {
		if yes && !g.out[i] {
			weights[i] = b.weights[i]
			even[i] = 1
		}
	}
	if weights == [14]int{} {
		weights = even
	}
	if weights == [14]int{} {
		return
	}
	sum := 0
	for i, limit := range b.limits {
		if g.out[i] || limit == 0 {
			continue
		}
		take := min(limit, budget[i][b.stat])
		budget[i][b.stat] -= take
		points[i] = -take
		sum += take
	}
	gain := distribute(weights, sum*b.ratio/100)
	for i, v := range gain {
		points[i] += v
	}
	return
}

// Rebuild only the unplayed suffix when statuses, lineups or transfers change.
// Future stateAt queries are read-only, including keeper impact-time checks.
func (g *game) projectTransfers() {
	if len(g.transfers) == 0 && len(g.Transfers) == 0 {
		return
	}
	var last [14][5]int
	now := g.now()
	past := g.Transfers[:0]
	for _, row := range g.Transfers {
		if row.Start < now {
			row.End = min(row.End, now)
			past = append(past, row)
			last[row.Source][row.Stat] = len(past)
		}
	}
	g.Transfers = past
	// Record debit and credit separately when their attributes differ. Both
	// replay and live stats consume these same single-attribute intervals.
	appendInterval := func(actor, stat, start, end int, points [14]int) {
		if points == [14]int{} {
			return
		}
		if n := last[actor][stat]; n > 0 {
			prev := &g.Transfers[n-1]
			if prev.End == start && prev.Points == points {
				prev.End = end
				return
			}
		}
		g.Transfers = append(g.Transfers, TransferInterval{actor, stat, start, end, points})
		last[actor][stat] = len(g.Transfers)
	}
	boundaries := []int{now}
	live := g.transfers[:0]
	for _, b := range g.transfers {
		if b.end > now {
			live = append(live, b)
			boundaries = append(boundaries, b.end)
		}
	}
	g.transfers = live
	for _, s := range g.Statuses {
		if s.End > now {
			boundaries = append(boundaries, s.End)
		}
	}
	sort.Ints(boundaries)
	for j, at := range boundaries[1:] {
		start := boundaries[j]
		if start == at {
			continue
		}
		budget := g.transferBudget(start)
		for _, b := range live {
			if start >= b.end {
				continue
			}
			points := b.allocate(g, &budget)
			if points == [14]int{} {
				continue
			}
			if b.toStat != b.stat {
				var gain [14]int
				for i, x := range points {
					if x > 0 {
						gain[i], points[i] = x, 0
					}
				}
				appendInterval(b.actor, b.toStat, start, at, gain)
			}
			appendInterval(b.actor, b.stat, start, at, points)
		}
	}
}
