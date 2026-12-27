package match

import "math"

func (s *simulation) interceptor(i, a int, safe, skipDirect, allowed bool) (int, string, bool) {
	r := s.Players[i].SkillRule
	if !allowed || safe && r.DirectChance == 0 || skipDirect && r.DirectChance > 0 {
		return 0, "", false
	}
	boost, name := s.bonus(i, "intercept")
	if name != "" && r.DirectChance > 0 {
		if s.rng.IntN(100) < r.DirectChance {
			return boost, name, true
		}
		return 0, "", false
	}
	return boost, name, false
}

func (s *simulation) duel() {
	a := s.owner
	i := s.nearest(1-a/7, s.ball, -1)
	if s.ms < s.buildUntil && a%7 != 0 && i >= 0 && s.pos[i].dist(s.ball) < markRadius {
		s.next = min(s.next, s.ms+600)
	}
	if i < 0 || s.pos[i].dist(s.ball) > tackleRadius || s.cool[i] > s.ms {
		return
	}
	s.cool[i] = s.ms + 1800
	w := s.effective(i)
	if s.rng.Float64() >= curve(w.aggression, 5, 15, 30, 45, 60, 72, 82, 90, 95) {
		return
	}
	if s.pos[i].dist(s.ball) > 1.1 && s.velocity[i].dist(s.velocity[a]) > 8 && s.rng.IntN(100) < 8 {
		s.foul(i, a, true)
		return
	}
	s.triggerBond(a, "genius")
	v := s.effective(a)
	r := s.Players[a].SkillRule
	boost, name := 0, ""
	if r.Play.Mode != "duel" || s.duelTarget(a, r.Play) == i {
		boost, name = s.bonus(a, "dribble")
	}
	early := false
	if name != "" {
		s.duelEffects(a, r)
		v = s.effective(a)
		if r.Protection != nil {
			early = true
			s.protect(a, r.Protection)
			s.contestGuard = a + 1
			defer func() { s.contestGuard = 0 }()
		}
		if r.Control != nil && r.Control.Timing == "before" {
			early = true
			s.dribbleControl(a, i, r.Control)
			w = s.effective(i)
		}
	}
	if !s.can(i) {
		s.emit("dribble", a, i, name)
		return
	}
	block, skill, direct := s.interceptor(i, a, false, false, s.contactAllowed(i, a, a, true))
	win := direct || s.rng.Float64() < P(w.tackle+float64(block), v.ball+float64(boost))
	loser := i
	control := w.control
	incidents := len(s.Incidents)
	if win {
		loser = a
		control = v.control
		s.followUp = false
		s.take(i)
		e := s.emit("intercept", i, a, skill)
		e.Detail = "tackle"
		if early {
			s.ready[a] = s.ms + 1000*r.liveCooldown()
			e.DribbleSkill = name
		}
	} else {
		if name != "" && r.Control != nil && r.Control.Timing == "after" {
			s.dribbleControl(a, i, r.Control)
		}
		s.emit("dribble", a, i, name)
	}
	// Both outcomes have now been emitted, after any pre-duel bond and before
	// same-ms inertia, collision or a foul. A pre-contest lock returned above.
	if s.defense != nil && s.defense.trace != nil {
		s.defense.trace.attempt(i, s.ms, "reach", len(s.Events)-1)
	}
	if s.rng.Float64() < 90/(100+control) {
		s.drift[loser] = s.ms + int(math.Round(300000/(200+control)))
		s.emit("inertia", loser, loser, "").UntilMS = s.drift[loser]
	}
	gap := s.pos[i].sub(s.pos[a])
	speed := s.velocity[i].dist(s.velocity[a])
	danger := speed > 8
	if gap.dist(point{}) < 1.1 && speed > 1 && s.rng.Float64() < .3*P(w.strength, v.strength) && !s.out[a] {
		s.down[a] = s.ms + 1500 + int(1500*max(0, w.strength-v.strength)/max(1, w.strength))
		s.emit("collision", i, a, "").UntilMS = s.down[a]
	}
	for _, incident := range s.Incidents[incidents:] {
		if incident.Player == i {
			s.foul(i, a, false)
			return
		}
	}
	if s.out[i] || s.out[a] {
		return
	}
	facing := s.velocity[a]
	if facing == (point{}) {
		facing = point{float64(1 - 2*(a/7)), 0}
	}
	cos := (gap.x*facing.x + gap.y*facing.y) / max(.001, gap.dist(point{})*facing.dist(point{}))
	side := 1
	if cos > .5 {
		side = 0
	} else if cos < -.5 {
		side = 2
	}
	risk := [3]int{5, 10, 20}[side]
	if win {
		risk = [3]int{1, 3, 8}[side]
	}
	if danger {
		risk += 8
	}
	if s.rng.IntN(100) < risk {
		roll := s.rng.IntN(100)
		red := 1
		if danger {
			red = 6
		}
		if roll < red {
			s.incident(i, "red")
		} else if roll < red+10+side*10 {
			if s.yellow[i] {
				s.incident(i, "second_yellow")
			} else {
				s.incident(i, "yellow")
			}
		}
		s.foul(i, a, false)
	}
}

// Only an actual touch penalizes a player who was ahead of the ball and
// the second-last opponent at release. No defensive line tactic is implied.
func (s *simulation) trackOffside(a int, kind string) {
	s.offside = [14]bool{}
	if kind == "goal_kick" || kind == "throw_in" || kind == "corner" {
		return
	}
	team := a / 7
	line := s.offsideLine(team)
	for i := team * 7; i < team*7+7; i++ {
		s.offside[i] = i != a && float64(1-2*team)*(s.pos[i].x-30) > line
	}
}

func (s *simulation) offsideLine(team int) float64 {
	depth := func(p point) float64 { return float64(1-2*team) * (p.x - 30) }
	first, second := 0., 0.
	for i, p := range s.pos {
		if i/7 != team && !s.out[i] {
			x := depth(p)
			if x > first {
				first, second = x, first
			} else if x > second {
				second = x
			}
		}
	}
	return max(second, depth(s.ball))
}

func (s *simulation) illegalTouch(i int) bool {
	secondTouch := s.indirectPending && i == s.last
	flagged := s.offside[i] || secondTouch
	s.offside = [14]bool{}
	if !flagged {
		return false
	}
	team := 1 - i/7
	opponent := s.nearest(team, s.pos[i], -1)
	if opponent < 0 {
		opponent = team * 7
	}
	s.emit("foul", i, opponent, "").Detail = "indirect_free_kick"
	spot := s.pos[i]
	if secondTouch {
		spot = s.ball
	}
	s.stop("indirect_free_kick", team, spot)
	return true
}

// Dangerous play without contact and offside are indirect decisions.
func (s *simulation) foul(i, a int, indirect bool) {
	spot := s.pos[a]
	team := a / 7
	kind := "direct_free_kick"
	if indirect {
		kind = "indirect_free_kick"
	} else if math.Abs(spot.x-goal(team).x) <= 10 && math.Abs(spot.y-20) <= 10 {
		kind = "penalty"
		spot = point{goal(team).x - float64(1-2*team)*9, 20}
	}
	s.emit("foul", i, a, "").Detail = kind
	s.stop(kind, team, spot)
}
