package match

import "math"

const (
	halfMS           = 2700000
	stepMS           = 200
	decisionMS       = 2400
	counterWindowMS  = 18000
	buildMinMS       = 85000
	buildSpreadMS    = 50000
	kickBuildExtraMS = 60000
	markRadius       = 2.4
	tackleRadius     = 1.45
)

type point struct{ x, y float64 }

func (p point) add(q point) point    { return point{p.x + q.x, p.y + q.y} }
func (p point) sub(q point) point    { return point{p.x - q.x, p.y - q.y} }
func (p point) mul(f float64) point  { return point{p.x * f, p.y * f} }
func (p point) dist(q point) float64 { return math.Hypot(p.x-q.x, p.y-q.y) }
func (p point) field() point         { return point{max(0, min(60, p.x)), max(0, min(40, p.y))} }
func (p point) wire() [2]int         { return [2]int{int(math.Round(p.x / .06)), int(math.Round(p.y * 15))} }
func goal(team int) point            { return point{float64(60 * (1 - team)), 20} }

type simulation struct {
	*game
	progressiveBuild, runs             bool
	balancedSaves                      bool
	defense                            *defenseUnit // nil preserves the original movement model
	bonds                              [14][]bondState
	plans                              [2]SetPieces
	half, limit, next, challenge, last int
	pos, velocity, home                [14]point
	cool                               [14]int
	smart                              [14]bool
	offside                            [14]bool
	indirectPending                    bool // last is the kicker until another player touches the ball.
	ball                               point
	dead                               *restart
	looseSince                         int
	followUp                           bool
	attacking                          bool
	shotInFlight                       bool
	buildUntil                         int
	outlet                             point
}

func (g *game) locked(i int) bool {
	return g.out[i] || g.ms < g.down[i] || g.ms < g.drift[i]
}

func (s *simulation) can(i int) bool {
	if i < 0 || s.locked(i) {
		return false
	}
	st := s.stateAt(i, s.ms)
	return !st.stun && !st.down
}

func (s *simulation) emit(kind string, actor, target int, skill string) *Event {
	s.record(kind, actor, target, s.ball.wire(), skill)
	e := &s.Events[len(s.Events)-1]
	e.MS = s.ms
	return e
}

func (s *simulation) run() Report {
	s.precise = true
	s.Rules = "attributes-v1: 7人制，60x40米，两半场各45分钟，不换边。按毫秒重放，技能冷却按发动毫秒计算。"
	for i := range s.pos {
		p := [7][2]int{{35, 300}, {230, 190}, {230, 410}, {450, 105}, {470, 300}, {450, 495}, {650, 300}}[i%7]
		if s.shape != nil {
			p = s.anchor(i, false)
		}
		s.home[i] = point{float64(attackX(i/7, p[0])) * .06, float64(p[1]) / 15}.field()
		s.pos[i] = s.kickPosition(i)
		s.positions[i] = s.pos[i].wire()
	}
	for h, whistle := range []string{"halftime", "end"} {
		s.half = h
		s.limit = (h + 1) * halfMS
		s.stop("kickoff", h, point{30, 20})
		for s.ms < s.limit {
			switch {
			case s.dead != nil:
				s.restartPlay()
			case !s.can(s.owner):
				if s.owner >= 0 {
					s.owner = -1
					s.looseSince = s.ms
				}
				s.chase()
			case s.ms >= s.next:
				s.decide()
			default:
				s.move(min(stepMS, s.next-s.ms, max(0, s.challenge-s.ms)), s.ball, -1)
				if s.ms < s.limit && s.ms >= s.challenge && s.can(s.owner) {
					s.challenge = s.ms + 1000
					s.duel()
				}
			}
		}
		s.defense.clear()
		s.emit(whistle, s.last, s.last, "")
	}
	return s.replay()
}

func (s *simulation) kickPosition(i int) point {
	p := s.home[i]
	if i%7 != 0 {
		p.x = p.x*.6 + float64(4+16*(i/7))
	}
	return p.field()
}

func (s *simulation) nearest(team int, p point, exclude int) int {
	best, d := -1, math.Inf(1)
	for i := team * 7; i < team*7+7; i++ {
		if i == exclude || !s.can(i) {
			continue
		}
		gap := s.pos[i].dist(p)
		if i%7 == 0 && gap > 4 {
			gap += 25
		}
		if gap < d {
			best, d = i, gap
		}
	}
	return best
}

// Advance all runners against the same pre-step positions, including during flights and stoppages.
func (s *simulation) move(dt int, target point, receiver int) {
	end := min(s.ms+dt, s.limit)
	for s.ms < end {
		until := end
		for i, refs := range s.active {
			for _, at := range [...]int{s.down[i], s.drift[i]} {
				if at > s.ms {
					until = min(until, at)
				}
			}
			for _, ref := range refs {
				if at := s.Statuses[ref.index].End; at > s.ms {
					until = min(until, at)
				}
			}
		}
		for _, tr := range s.Transfers {
			if tr.End > s.ms {
				until = min(until, tr.End)
			}
		}
		s.step(until-s.ms, target, receiver)
	}
}

func (s *simulation) step(dt int, target point, receiver int) {
	sec := float64(dt) / 1000
	team := s.last / 7
	var values [14]ability
	for i := range values {
		values[i] = s.effective(i)
	}
	if s.ms/decisionMS != (s.ms+dt)/decisionMS || s.ms == 0 {
		for i := range s.smart {
			s.smart[i] = s.rng.Float64() < aware(values[i].mind)
		}
	}
	defending := s.defense != nil && s.defense.plan(s, &values)
	chase := [2]int{s.nearest(0, target, -1), s.nearest(1, target, -1)}
	if receiver >= 0 {
		chase[receiver/7] = receiver
	}
	line := 0.0
	if s.runs && s.owner >= 0 {
		line = s.offsideLine(team)
	}
	next := s.pos
	velocity := s.velocity
	for i, p := range s.pos {
		st := s.stateAt(i, s.ms)
		if s.out[i] || st.down || st.stun || s.down[i] > s.ms {
			velocity[i] = point{}
			continue
		}
		speed := 4 + .02*values[i].speed
		if s.ms < s.drift[i] {
			f := max(0., 1-float64(dt)/float64(s.drift[i]-s.ms))
			velocity[i] = s.velocity[i].mul(f)
			next[i] = p.add(velocity[i].mul(sec)).field()
			continue
		}
		side := i / 7
		if defending && side != team && i%7 != 0 {
			next[i], velocity[i] = s.defense.tasks[i].advance(p, s.velocity[i], speed, sec)
			continue
		}
		dir := float64(1 - 2*side)
		to := s.home[i]
		pace := .75
		to.x += (target.x - 30) * .48
		to.y += (target.y - 20) * .23
		switch {
		case s.dead != nil:
			to = s.dead.spots[i]
			pace = 1
		case i == s.owner:
			to = p
			if s.ms < s.buildUntil && i%7 != 0 {
				to = s.outlet
				pace = min(.85, p.dist(to)/max(.2, float64(s.next-s.ms)/1000)/speed)
			} else if s.attacking {
				to = goal(side)
				to.x -= dir * 5
				pace = .85
			}
		case s.shotInFlight && i%7 == 0:
			to = point{p.x, target.y}
			pace = 1
		case s.ms < s.buildUntil && i%7 != 0 && i != receiver && (s.owner >= 0 || receiver >= 0):
			// Keep width in possession and defend in two lines rather than swarming the outlet.
			to, pace = s.support(i, team, chase[side], target)
		case chase[side] == i && (s.owner < 0 || side != team) && (i%7 != 0 || target.dist(goal(1-side)) < 5 || i == receiver):
			to = target
			pace = 1
			if s.owner >= 0 && p.dist(target) < markRadius {
				to = target.add(point{-dir * .95, 0})
				pace = .8
			}
		case i%7 == 0:
			to = goal(1 - side).add(point{dir * 1.2, (target.y - 20) * .1})
		case side == team:
			if s.smart[i] {
				to.x += dir * 6
				if s.home[i].dist(goal(side)) < 26 {
					pace = 1
					to.x += dir * 4
				} else if math.Abs(to.y-20) > 6 {
					to.y = 20 + (to.y-20)*1.35
				}
			}
		case s.smart[i] || s.Players[i].SkillRule.Play.Mode != "":
			j := s.nearest(team, to, s.owner)
			if j >= 0 && j%7 != 0 {
				mode := s.Players[i].SkillRule.Play.Mode
				if mode == "offball" || s.pos[j].dist(goal(team)) < 16 {
					to = s.pos[j].add(point{dir * -1, 0})
					pace = .8
				} else {
					to = target.add(s.pos[j]).mul(.5)
				}
			} else {
				to.x -= dir * 5
			}
			if dir*(p.x-target.x) > 3 {
				pace = 1
				to.x = target.x - dir*2
			} else if dir*(to.x-p.x) < 0 {
				pace = .65
			}
		}
		if s.runs && s.dead == nil && !s.shotInFlight && s.owner >= 0 && i != s.owner {
			if side == team && i%7 != 0 && s.ms >= s.buildUntil {
				to, pace = s.supportRun(i, to, pace, line, values[i])
			} else if side != team && i%7 == 0 && (chase[side] != i || target.dist(goal(team)) >= 5) {
				to, pace = s.closeAngle(i, to, values[i])
			}
		}
		to = to.field()
		d := p.dist(to)
		if d > 0 {
			velocity[i] = to.sub(p).mul(min(speed*pace, d/sec) / d)
		} else {
			velocity[i] = point{}
		}
		next[i] = p.add(velocity[i].mul(sec)).field()
	}
	if defending && s.defense.trace != nil {
		s.defense.trace.step(s, &next, dt)
	}
	s.pos, s.velocity = next, velocity
	for i, p := range next {
		s.positions[i] = p.wire()
	}
	s.ms += dt
	s.second = s.ms / 1000
	if s.owner >= 0 {
		s.ball = s.pos[s.owner]
	}
}

func (s *simulation) support(i, team, nearest int, target point) (point, float64) {
	side := i / 7
	dir := float64(1 - 2*side)
	to := s.home[i]
	line := goal(1 - side).x
	to.x = line + dir*(5+.64*math.Abs(to.x-line))
	if s.progressiveBuild && side == team {
		to.x += dir * (3 + .18*(dir*(target.x-line)-20))
		if s.Players[i].Position == "FW" {
			to.x += dir * 3
		}
	}
	if side != team {
		if nearest == i && s.pos[i].dist(target) < 4 {
			return target.add(point{-dir * 1.1, 0}), .8
		}
		to.x -= dir * 3
		to.y += (target.y - 20) * .28
	} else if s.smart[i] {
		to.y = max(.6, min(39.4, 20+1.5*(to.y-20)))
	}
	return to, .75
}

func (s *simulation) decide() {
	a := s.owner
	s.markOffBall(a)
	if !s.can(a) {
		return
	}
	v := s.pressured(a)
	team := a / 7
	net := goal(team)
	d := s.ball.dist(net)
	smart := s.rng.Float64() < aware(v.mind)
	building := s.ms < s.buildUntil
	best, rank := -1, math.Inf(-1)
	for i := team * 7; i < team*7+7; i++ {
		if i == a || !s.can(i) {
			continue
		}
		p := s.pos[i]
		gap := s.ball.dist(p)
		if gap < 1 {
			continue
		}
		score := d - p.dist(net) + 8*passRate(v.pass, gap)
		if building {
			score = 14*passRate(v.pass, gap) - math.Abs(gap-12) - .4*math.Abs(p.dist(net)-40)
		}
		for j := range s.pos {
			if j/7 != team && s.can(j) && laneDistance(s.positions[j], s.positions[a], s.positions[i]) < 150*150 {
				score -= 5
			}
		}
		if !smart && (!building || gap < 24) {
			score = s.rng.Float64() * 12
		}
		if building && s.progressiveBuild {
			advance := float64(1-2*team) * (p.x - s.ball.x)
			score += .65*min(12, advance) - .4*max(0, gap-18)
		}
		if score > rank {
			best, rank = i, score
		}
	}
	angle := math.Atan2(7.32*math.Abs(net.x-s.ball.x), d*d-3.66*3.66)
	chance := curve(v.shoot, 5, 15, 30, 45, 60, 72, 82, 89, 95) * min(1.6, .45+angle*1.6) * min(1.4, 18/max(1, d))
	// A defender between the ball and the posts narrows the available shooting angle.
	for i := 7 * (1 - team); i < 7*(1-team)+7; i++ {
		if i%7 != 0 && s.can(i) && s.pos[i].dist(net) < d && laneDistance(s.positions[i], s.positions[a], net.wire()) < 130*130 {
			chance *= .3
		}
	}
	if smart && rank > 12 {
		chance *= .55
	}
	chance *= max(0, 1+float64(s.stateAt(a, s.ms).shotChance)/100)
	if (!building || s.progressiveBuild && d <= 16) && a%7 != 0 && d <= 14+.08*v.strength && s.rng.Float64() < chance {
		s.shootBall(v, "", false, 0)
		return
	}
	if best >= 0 && (building || a%7 == 0 || s.rng.Float64() < min(.93, .25+rank*.04)) {
		aim := s.pos[best]
		if !building && smart && s.pos[best].dist(net) < d {
			aim = aim.add(s.velocity[best].mul(.35)).field()
			if s.runs {
				aim = s.leadRun(best, aim, v)
			}
		}
		s.send(best, aim, v, "")
		return
	}
	s.next = s.ms + decisionMS
	s.attacking = true
	if a%7 != 0 {
		s.duel()
	}
	s.challenge = s.ms + 1100
}
