package match

import "math"

// Use only observable positions. A run never reserves a touch or overrides a restart.
func (s *simulation) supportRun(i int, to point, pace, line float64, a ability) (point, float64) {
	dir := float64(1 - 2*(i/7))
	home := s.home[i]
	read := aware(a.mind)
	wide := math.Abs(home.y-20) >= 9
	flank := math.Copysign(1, home.y-20)
	switch s.Players[i].Position {
	case "FW":
		// Check back before release; after release the actual receiver chases the pass.
		if s.owner >= 0 && s.smart[i] && dir*(s.ball.x-30) > -8 {
			to.x += dir * read * min(6, max(0, line-dir*(to.x-30)))
			pace = max(pace, .8+.2*read)
		}
	case "MF":
		if wide && (s.ball.y-20)*flank > 2 && dir*(s.ball.x-30) > -10 {
			to.y += read * (20 + flank*17 - to.y)
			to.x += dir * read * min(7, max(0, dir*(s.ball.x-to.x)+5))
			pace = max(pace, .74+.26*read)
		} else if !wide && s.ball.dist(home) < 21 {
			// Offer a diagonal rather than standing on the carrier's lane.
			if home.y == 20 {
				flank = math.Copysign(1, 20-s.ball.y)
			}
			outlet := point{s.ball.x - dir*5, s.ball.y + flank*7}
			if math.Abs(outlet.y-20) > 16 {
				outlet.y = s.ball.y - flank*7
			}
			to = to.add(limited(outlet.sub(to), 8).mul(read))
		}
	default:
		return to, pace
	}
	// A check is a timed adjustment before the carrier's decision, not a
	// permanent tether to the second defender. Late readers may still be caught.
	until := s.next - s.ms
	limit := line - (1.2 - .9*read)
	if s.owner >= 0 && s.smart[i] && until >= 0 && until <= int(120+220*read) &&
		math.Abs(dir*(s.pos[i].x-30)-line) <= 1 && s.ball.dist(s.pos[i]) <= 13 && dir*(to.x-30) > limit {
		to.x = 30 + dir*limit
	}
	return to.field(), pace
}

// In a central breakaway, narrow the angle. Never chase a predicted pass or
// cross the ball; the existing shot engine still owns contact and save odds.
func (s *simulation) closeAngle(i int, base point, a ability) (point, float64) {
	net := goal(1 - i/7)
	dir := float64(1 - 2*(i/7))
	gap := dir * (s.ball.x - net.x)
	if gap < 3 || gap >= 15 || math.Abs(s.ball.y-20) > 9 {
		return base, .75
	}
	for j := i + 1; j < i+7; j++ {
		if s.can(j) && dir*(s.ball.x-s.pos[j].x) > 0 && math.Abs(s.pos[j].y-s.ball.y) < 3 {
			return base, .75
		}
	}
	depth := min(gap-1.5, 1.2+min(1, (15-gap)/6)*(1+2.6*aware(a.position)))
	return net.add(s.ball.sub(net).mul(depth / gap)), .7 + .3*aware(a.reaction)
}

// A passer can lead an onside striker into space; send still resolves accuracy,
// interceptions and offside at the actual release position.
func (s *simulation) leadRun(i int, aim point, v ability) point {
	team := i / 7
	dir := float64(1 - 2*team)
	p := s.pos[i]
	if s.Players[i].Position != "FW" || !s.smart[i] || dir*(p.x-s.ball.x) < 3 || dir*s.velocity[i].x < -1 {
		return aim
	}
	gap := s.offsideLine(team) - dir*(p.x-30)
	if gap < 0 || gap > 2.5 || dir*(p.x-30) < 2 {
		return aim
	}
	runner := s.effective(i)
	flight := s.ball.dist(p) / (10 + .025*v.pass + .035*v.strength)
	lead := min(3.5, flight*(4+.02*runner.speed)*aware(runner.mind)*aware(v.pass))
	if lead > dir*(aim.x-p.x) {
		aim.x = p.x + dir*min(lead, max(0, dir*(goal(team).x-p.x)-1))
	}
	return aim.field()
}
