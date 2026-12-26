package match

import "math"

// SetPieces references frozen Player.ID values, never global replay indices.
type SetPieces struct {
	Penalty     [2]uint64 `json:"penalty"`
	Direct      [2]uint64 `json:"direct"`
	Indirect    uint64    `json:"indirect"`
	LeftCorner  uint64    `json:"left_corner"`
	RightCorner uint64    `json:"right_corner"`
	ThrowIn     uint64    `json:"throw_in"`
	CornerPlan  string    `json:"corner_plan"`
}

type restart struct {
	kind                   string
	team, at, kicker, wall int
	spot                   point
	spots                  [14]point
	halfStart              bool
}

func (s *simulation) taker(team int, kind string, left bool) int {
	plan := s.plans[team]
	var ids [2]uint64
	switch kind {
	case "penalty":
		ids = plan.Penalty
	case "direct_free_kick":
		ids = plan.Direct
	case "indirect_free_kick":
		ids[0] = plan.Indirect
	case "throw_in":
		ids[0] = plan.ThrowIn
	case "corner":
		ids[0] = plan.RightCorner
		if left {
			ids[0] = plan.LeftCorner
		}
	case "goal_kick":
		if s.can(team * 7) {
			return team * 7
		}
	case "kickoff":
		i := team*7 + 6
		if s.shape != nil {
			i = s.kicker(team)
		}
		if s.can(i) {
			return i
		}
	}
	best, rank := -1, -1.
	for i := team * 7; i < team*7+7; i++ {
		if !s.can(i) {
			continue
		}
		v := s.effective(i)
		score := v.pass + .2*v.strength + .2*v.mind
		switch kind {
		case "penalty":
			score = max(v.shoot, v.free)
		case "direct_free_kick":
			score = v.free + .2*v.strength
		case "corner", "indirect_free_kick":
			score = v.free + .2*v.mind
		}
		if id := s.Players[i].ID; id != 0 {
			if id == ids[0] {
				return i
			}
			if id == ids[1] {
				score = math.Inf(1)
			}
		}
		if score > rank || score == rank && best == team*7 {
			best, rank = i, score
		}
	}
	return best
}

func (s *simulation) stop(kind string, team int, spot point) {
	s.defense.clear()
	s.indirectPending = false
	s.offside = [14]bool{}
	s.owner = -1
	s.followUp = false
	s.endPossession(-1)
	s.assist = [14]PlayRule{}
	delay := 12000
	switch kind {
	case "kickoff":
		delay = 44000
		if s.ms == 0 {
			delay = 0
		}
	case "penalty", "direct_free_kick":
		delay = 26000
	case "goal_kick":
		delay = 23000
	case "throw_in":
		delay = 7000
	}
	s.dead = &restart{kind: kind, team: team, spot: spot, kicker: -1, at: s.ms + delay}
	s.dead.halfStart = kind == "kickoff" && s.ms%halfMS == 0
}

func (s *simulation) setup(r *restart, a int) {
	r.kicker = a
	r.wall = 0
	net := goal(r.team)
	d := net.dist(r.spot)
	dir := float64(1 - 2*r.team)
	wall := 0
	if r.kind == "direct_free_kick" {
		wall = 4
		if d >= 20 {
			wall = max(0, 3-min(3, int((d-20)/5))) + s.rng.IntN(2)
		}
	}
	for i, p := range s.home {
		switch {
		case i == a:
			p = r.spot
		case r.kind == "kickoff":
			p = s.kickPosition(i)
		case i%7 == 0:
			p = goal(1 - i/7).add(point{float64(1 - 2*(i/7)), 0})
		case i/7 != r.team && r.wall < wall && s.can(i):
			p = r.spot.add(net.sub(r.spot).mul(min(.6, 7/max(1, d))))
			p.y += .8 * (float64(r.wall) - float64(wall-1)/2)
			r.wall++
		case r.kind == "corner":
			p.x = net.x - dir*float64(3+i%7*2)
			p.y = 20 + float64(i%7-3)*2
		case r.kind == "penalty":
			p.x = net.x - dir*float64(13+i%7)
		default:
			p.x += (r.spot.x - 30) * .45
		}
		r.spots[i] = p.field()
	}
}

func (s *simulation) restartPlay() {
	r := s.dead
	left := (r.spot.y < 20) == (r.team == 0)
	if !s.can(r.kicker) {
		a := s.taker(r.team, r.kind, left)
		if a < 0 {
			r.spots = s.pos
			s.move(stepMS, r.spot, -1)
			return
		}
		s.setup(r, a)
		if s.ms == 0 && r.kind == "kickoff" {
			s.pos = r.spots
			for i, p := range s.pos {
				s.positions[i] = p.wire()
			}
		}
	}
	a := r.kicker
	if s.ms < r.at || s.pos[a].dist(r.spot) > .01 {
		s.move(stepMS, r.spot, -1)
		return
	}
	s.dead = nil
	s.buildUntil = 0
	s.last = a
	if r.kind == "kickoff" || r.kind == "goal_kick" || r.spot.dist(goal(r.team)) > 30 {
		s.regroup()
	}
	if r.kind == "kickoff" && !s.progressiveBuild {
		s.buildUntil += kickBuildExtraMS
	} else if s.progressiveBuild && r.halfStart {
		s.buildUntil = s.ms + 30000
	}
	s.take(a)
	s.ball = r.spot
	e := s.emit(r.kind, a, a, "")
	e.Wall = r.wall
	v := s.effective(a)
	d := r.spot.dist(goal(r.team))
	if r.kind == "penalty" || r.kind == "direct_free_kick" && d <= 14+.08*v.strength {
		s.shootBall(v, r.kind, false, r.wall)
		return
	}
	aim := goal(r.team)
	dir := float64(1 - 2*r.team)
	smart := s.rng.Float64() < aware(v.mind)
	switch r.kind {
	case "corner":
		plan := s.plans[r.team].CornerPlan
		if plan == "" || plan == "auto" {
			plan = []string{"near", "far", "center", "short", "edge"}[s.rng.IntN(5)]
			if smart {
				plan = "center"
				if v.free < 100 {
					plan = "short"
				}
			}
		}
		e.Detail = plan
		aim.x -= dir * 6
		sign := 1.
		if r.spot.y < 20 {
			sign = -1
		}
		switch plan {
		case "near":
			aim.y += sign * 4
		case "far":
			aim.y -= sign * 4
		case "short":
			aim.y += sign * 14
		case "edge":
			aim.x -= dir * 9
		}
	case "kickoff":
		aim = point{30 - dir*8, 20}
	default:
		aim = r.spot.add(point{dir * min(22, 8+v.strength*.06), (20 - r.spot.y) * .6}).field()
	}
	to := s.nearest(r.team, aim, a)
	if !smart && !(s.progressiveBuild && r.kind == "kickoff") {
		var choices []int
		for i := r.team * 7; i < r.team*7+7; i++ {
			if i != a && s.can(i) {
				choices = append(choices, i)
			}
		}
		if len(choices) > 0 {
			to = choices[s.rng.IntN(len(choices))]
		}
	}
	if to < 0 {
		s.indirectPending = r.kind == "indirect_free_kick"
		s.owner = -1
		s.looseSince = s.ms
		return
	}
	if r.kind != "corner" {
		aim = s.pos[to]
	}
	s.send(to, aim, v, r.kind)
}
