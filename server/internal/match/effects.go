package match

type EffectSet []Effect

// Attribute effects index the five ordered triples of attributes.Values.
// The separate kind keeps legacy stat indices (including 5 = all) unchanged.
const AttributeCount = 15

type Effect struct {
	Scope         string `json:"scope"` // self, opponent, allies or enemies
	ExcludeKeeper bool   `json:"exclude_keeper"`
	Kind          string `json:"kind"` // stat, attribute, shot_chance, stun, confuse or down
	Stat          int    `json:"stat"`
	Percent       int    `json:"percent"`
	Seconds       int    `json:"seconds"` // Zero lasts until the source team loses possession.
}

// Status uses replay player indices and the half-open match interval [Start, End).
type Status struct {
	Source  int    `json:"source"`
	Target  int    `json:"target"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Kind    string `json:"kind"`
	Stat    int    `json:"stat"`
	Percent int    `json:"percent"`
}

type activeStatus struct {
	index      int // Index into Report.Statuses, stable across appends.
	possession bool
	bondEvent  int // Replay event index + 1, or zero for native effects.
}

func (g *game) endStatus(ref activeStatus) {
	status := &g.Statuses[ref.index]
	status.End = min(status.End, g.now())
	if ref.bondEvent != 0 {
		g.Events[ref.bondEvent-1].UntilMS = status.End
	}
}

// Close the old possession before an interceptor or keeper starts a new one.
func (g *game) endPossession(team int) {
	for _, list := range g.active {
		for _, ref := range list {
			s := &g.Statuses[ref.index]
			if ref.possession && (team < 0 || s.Source/7 == team) {
				g.endStatus(ref)
			}
		}
	}
}

func (g *game) startEffect(source, target int, e Effect) {
	g.applyEffect(source, target, e, &activation{})
}

func (g *game) applyEffect(source, target int, e Effect, cast *activation) {
	now := g.now()
	if e.Seconds < 0 || now >= g.ticks(5400) {
		return
	}
	switch e.Kind {
	case "attribute":
		if e.Stat < 0 || e.Stat >= AttributeCount {
			return
		}
	case "stat", "injury":
		if e.Kind == "injury" && e.Percent >= 0 {
			return
		}
		if e.Stat == 5 {
			for stat := 0; stat < 5; stat++ {
				sub := e
				sub.Stat = stat
				g.applyEffect(source, target, sub, cast)
			}
			return
		}
		if e.Stat < 0 || e.Stat >= 5 {
			return
		}
	case "shot_chance", "stun", "freeze", "confuse", "confuse_lock", "protection", "down", "exit":
	default:
		return
	}
	first, last := source, source
	switch e.Scope {
	case "self":
	case "opponent":
		if target/7 == source/7 {
			return
		}
		first, last = target, target
	case "allies", "enemies":
		team := source / 7
		if e.Scope == "enemies" {
			team = 1 - team
		}
		first, last = team*7, team*7+6
	default:
		return
	}
	end := g.ticks(5400)
	if e.Seconds > 0 {
		end = min(end, now+g.ticks(min(5400, e.Seconds)))
	}
	for i := first; i <= last; i++ {
		if g.out[i] || e.ExcludeKeeper && i%7 == 0 {
			continue
		}
		if i/7 != source/7 && e.Kind != "stat" && e.Kind != "attribute" && e.Kind != "shot_chance" {
			if g.skip(cast, i) {
				continue
			}
			switch e.Kind {
			case "injury", "down", "exit":
				cast.damage = true
				// Injury may also immobilize the player; it is still one outcome.
				if cast.contactKind == "" || e.Kind != "down" {
					cast.contactKind = e.Kind
				}
			}
		}
		if e.Kind == "exit" {
			g.incident(i, "exit")
			continue
		}
		g.addStatus(Status{
			Source: source, Target: i, Start: now, End: end, Kind: e.Kind, Stat: e.Stat, Percent: e.Percent,
		}, activeStatus{possession: e.Seconds == 0})
	}
}

func (g *game) addStatus(status Status, next activeStatus) {
	i, now := status.Target, status.Start
	index := len(g.Statuses)
	list := g.active[i][:0]
	for _, ref := range g.active[i] {
		old := &g.Statuses[ref.index]
		if old.End <= now {
			continue
		}
		indexed := status.Kind == "stat" || status.Kind == "attribute" || status.Kind == "injury"
		if old.Source == status.Source && old.Kind == status.Kind && (!indexed || old.Stat == status.Stat) {
			g.endStatus(ref)
			if old.Start == now {
				index = ref.index
			}
			continue
		}
		list = append(list, ref)
	}
	next.index = index
	g.active[i] = append(list, next)
	if index == len(g.Statuses) {
		g.Statuses = append(g.Statuses, status)
	} else {
		g.Statuses[index] = status
	}
}

type playerState struct {
	stats      [5]int
	shotChance int
	stun, down bool
	frozen     bool
}

// Read-only: checking a keeper at impact must not advance the match clock.
func (g *game) stateAt(i, second int) playerState {
	state := g.baseStateAt(i, second)
	for _, row := range g.Transfers {
		if row.Start <= second && second < row.End {
			state.stats[row.Stat] += row.Points[i]
		}
	}
	return state
}

func (g *game) baseStateAt(i, second int) playerState {
	state := playerState{stats: g.Players[i].Stats}
	if len(g.active[i]) == 0 {
		return state
	}
	var percent [5]int
	var confused bool
	var passLoss int
	for _, ref := range g.active[i] {
		s := g.Statuses[ref.index]
		if second < s.Start || second >= s.End {
			continue
		}
		switch s.Kind {
		case "stat", "injury":
			percent[s.Stat] += s.Percent
		case "duo":
			percent[0] += s.Percent
		case "shot_chance":
			state.shotChance += s.Percent
		case "confuse":
			if s.Percent < 0 {
				passLoss = max(passLoss, -s.Percent)
			} else {
				confused = true
			}
		case "freeze", "confuse_lock":
			state.stun, state.frozen = true, true
		case "stun":
			state.stun = true
		case "down":
			state.down = true
		}
	}
	for j, delta := range percent {
		state.stats[j] = state.stats[j] * max(0, 100+delta) / 100
	}
	state.stats[1] = state.stats[1] * (100 - passLoss) / 100
	if confused {
		passLoss = max(passLoss, 50)
	}
	state.stats[2] = state.stats[2] * (100 - passLoss) / 100
	return state
}
