package match

import "math"

func (s *simulation) regroup() {
	// A turnover during circulation does not restart the entire build-up clock.
	if s.buildUntil == 0 || s.ms >= s.buildUntil+counterWindowMS {
		s.buildUntil = s.ms + buildMinMS + s.rng.IntN(buildSpreadMS+1)
	}
}

func (s *simulation) take(i int) {
	s.defense.clear()
	s.indirectPending = false
	if i/7 != s.last/7 {
		s.endPossession(s.last / 7)
		if !s.followUp {
			s.regroup()
		}
	}
	s.owner = i
	s.last = i
	s.next = s.ms + 1500
	s.challenge = s.ms + 450
	s.attacking = false
	if s.ms < s.buildUntil && i%7 != 0 {
		s.next = min(s.buildUntil+1500, s.ms+14000+s.rng.IntN(9001))
		s.challenge = s.ms + 1200
		dir := float64(1 - 2*(i/7))
		s.outlet = point{goal(1-i/7).x + dir*(12+s.rng.Float64()*14), max(.5, min(39.5, s.pos[i].y+s.rng.Float64()*16-8))}
		if s.progressiveBuild {
			depth := dir * (s.pos[i].x - goal(1-i/7).x)
			s.outlet.x = s.pos[i].x + dir*min(13, max(0, 33.5-depth))
			s.next = min(s.buildUntil+1500, s.next+7000)
			if depth >= 27 {
				// Carry into the wider channel instead of waiting in the central press.
				s.outlet.y = 5
				if s.pos[i].y > 20 {
					s.outlet.y = 35
				}
			}
			if depth >= 44 {
				s.next = s.ms + 1500
			}
		}
	}
}

func (s *simulation) chase() {
	prior := s.pos
	s.move(stepMS, s.ball, -1)
	if s.ms >= s.limit {
		return
	}
	best, arrival := -1, math.Inf(1)
	for i, p := range s.pos {
		if !s.can(i) || p.dist(s.ball) >= 1.2 {
			continue
		}
		// Both runners may reach the exact same point within one integration step.
		eta := prior[i].dist(s.ball) / (4 + .02*s.effective(i).speed)
		if eta < arrival || eta == arrival && s.rng.Float64() < P(s.effective(i).ball, s.effective(best).ball) {
			best, arrival = i, eta
		}
	}
	if best >= 0 {
		if s.illegalTouch(best) {
			return
		}
		if best/7 == s.last/7 {
			s.followUp = false
		}
		s.take(best)
		s.emit("recover", best, best, "")
	} else if s.ms-s.looseSince >= 2000 {
		s.emit("loose", s.last, s.last, "")
		s.looseSince = s.ms
	}
}

func (s *simulation) send(to int, aim point, v ability, kind string) {
	a := s.owner
	r := s.Players[a].SkillRule.Play
	boost, name := 0, ""
	if a%7 != 0 && (r.Control == "" || len(s.controlTargets(a, to, r)) > 0) {
		boost, name = s.bonus(a, "pass")
	}
	safe := name != "" && r.Safe
	skip := name != "" && r.Unstoppable && !s.policy.AllowTackle
	accuracy := v.pass
	if kind == "corner" || kind == "indirect_free_kick" || kind == "direct_free_kick" {
		accuracy = v.free
	}
	accuracy += float64(boost)
	d := s.ball.dist(aim)
	if !safe && s.rng.Float64() > passRate(accuracy, d) {
		theta := s.rng.Float64() * 2 * math.Pi
		aim = aim.add(point{math.Cos(theta), math.Sin(theta)}.mul(d * curve(accuracy, 60, 45, 30, 22, 15, 10, 7, 5, 3) * s.rng.Float64()))
	}
	speed := 10 + .025*accuracy + .035*v.strength
	s.trackOffside(a, kind)
	s.indirectPending = kind == "indirect_free_kick"
	e := s.emit("pass_start", a, to, name)
	e.Aim = aim.wire()
	e.Speed = int(math.Round(speed * 3.6))
	e.Detail = kind
	s.owner = -1
	s.followUp = false
	start := s.ball
	duration := max(1, int(math.Round(1000*start.dist(aim)/speed)))
	var tried [14]bool
	var watch passWatch
	var trace *defenseTrace
	if s.defense != nil {
		trace = s.defense.trace
		if trace != nil {
			line := aim.sub(start)
			watch = passWatch{start: start, line: line, length2: dot(line, line)}
			watch.observe(s)
			defer watch.finish(trace)
		}
		s.defense.beginPass(start, aim, s.ms, duration)
		defer s.defense.clear()
	}
	for t := 0; t < duration && s.ms < s.limit; {
		dt := min(60, duration-t, s.limit-s.ms)
		t += dt
		next := start.add(aim.sub(start).mul(float64(t) / float64(duration)))
		if s.ballStep(dt, next, aim, to, kind == "throw_in") {
			return
		}
		if trace != nil {
			watch.crossed(s)
		}
		for i, p := range s.pos {
			if tried[i] || i/7 == a/7 || !s.can(i) {
				continue
			}
			rule := s.Players[i].SkillRule.Play
			reach := p.dist(s.ball) <= 1.15
			allowed := rule.Mode == "" || rule.Mode == "holder" && t <= 60 && p.dist(start)*100 <= float64(rule.Radius) || rule.Mode == "lane" && p.dist(s.ball)*100 <= float64(rule.Radius)
			if !reach && (!allowed || rule.Mode == "" || !s.eligible(i, "intercept")) {
				continue
			}
			tried[i] = true
			block, skill, direct := s.interceptor(i, a, safe, skip, allowed)
			if trace != nil && (reach || skill != "") {
				watch.resolved[i] = true
			}
			if direct || !safe && (reach || skill != "") && s.rng.Float64() < P(s.effective(i).tackle+float64(block), s.effective(to).ball+float64(boost)) {
				s.take(i)
				s.offside = [14]bool{}
				s.emit("intercept", i, a, skill).Detail = "pass"
				if trace != nil && reach {
					trace.attempt(i, s.ms, "reach", len(s.Events)-1)
				}
				return
			}
			if trace != nil && reach && !safe {
				trace.attempt(i, s.ms, "reach", -1)
			}
		}
		for i := a / 7 * 7; i < a/7*7+7; i++ {
			if i == a || !s.can(i) || s.pos[i].dist(s.ball) > .95 || i != to && t < duration/2 {
				continue
			}
			if s.illegalTouch(i) {
				return
			}
			s.take(i)
			s.emit("pass", a, i, "")
			if name != "" && r.Aim+r.Goal > 0 {
				s.assist[i] = r
			}
			return
		}
	}
	if s.ms < s.limit {
		s.looseSince = s.ms
		s.emit("loose", a, to, "")
	}
}

// Clip the segment before moving the runners. At a simultaneous corner crossing
// the goal line takes precedence. Ending exactly on a line is still in play.
func (s *simulation) ballStep(dt int, next, aim point, to int, indirect bool) bool {
	if next == next.field() {
		s.move(dt, aim, to)
		s.ball = next
		return s.ms >= s.limit
	}
	delta := next.sub(s.ball)
	edge := next.field()
	tx, ty := math.Inf(1), math.Inf(1)
	if next.x != edge.x {
		tx = (edge.x - s.ball.x) / delta.x
	}
	if next.y != edge.y {
		ty = (edge.y - s.ball.y) / delta.y
	}
	f := min(tx, ty)
	hit := s.ball.add(delta.mul(f)).field()
	s.move(int(math.Round(f*float64(dt))), aim, to)
	s.ball = hit
	if s.ms >= s.limit {
		return true
	}
	s.offside = [14]bool{}
	team := s.last / 7
	if ty < tx {
		s.ball.y = edge.y
		s.emit("out", s.last, s.last, "").Detail = "touchline"
		s.stop("throw_in", 1-team, s.ball)
		return true
	}
	s.ball.x = edge.x
	defending := 0
	if edge.x == 60 {
		defending = 1
	}
	if hit.y >= 16.34 && hit.y <= 23.66 && !indirect && !s.indirectPending && team != defending {
		s.award(s.last, defending*7, false)
		return true
	}
	s.emit("out", s.last, s.last, "").Detail = "goal_line"
	if team == defending {
		y := 0.
		if hit.y > 20 {
			y = 40
		}
		s.stop("corner", 1-team, point{s.ball.x, y})
	} else {
		s.goalKick(defending)
	}
	return true
}

func (s *simulation) goalKick(team int) { s.stop("goal_kick", team, point{float64(3 + 54*team), 20}) }

func (s *simulation) deflect(i int, to point) {
	if s.indirectPending && s.illegalTouch(i) {
		return
	}
	s.indirectPending = false
	s.last = i
	s.owner = -1
	s.followUp = true
	s.emit("deflect", i, i, "").Aim = to.wire()
	start := s.ball
	duration := max(1, int(start.dist(to)*110))
	for t := 0; t < duration && s.ms < s.limit; {
		dt := min(100, duration-t, s.limit-s.ms)
		t += dt
		next := start.add(to.sub(start).mul(float64(t) / float64(duration)))
		if s.ballStep(dt, next, to, -1, false) {
			return
		}
	}
	s.looseSince = s.ms
	s.emit("loose", i, i, "")
}
