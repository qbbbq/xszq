package match

import "math"

const (
	defenseReviewMS = 600
	switchLead      = .2   // seconds
	defenseEpsilon  = 1e-9 // selection tolerances only; never used to award a touch
)

var primaryRoles = [...]string{"cover", "press", "lane"}

// These tasks never grant
// contact, change the holder, or consume any of the match random streams.
type defenseUnit struct {
	trace         *defenseTrace // match lifetime, independent of possession changes
	tasks         [14]defenseTask
	flight        passFlight
	owner, threat int
	available     [14]bool
	nextReview    int
}

type defenseTask struct {
	role   string
	target int
	to     point
	since  int
}

type passFlight struct {
	start, end   point
	at, duration int
}

func (d *defenseUnit) clear() {
	if d != nil {
		if d.trace != nil {
			d.trace.last = [14]int{}
		}
		*d = defenseUnit{trace: d.trace}
	}
}

func (d *defenseUnit) beginPass(start, end point, at, duration int) {
	*d = defenseUnit{trace: d.trace, flight: passFlight{start, end, at, duration}}
}

// The simulation is read-only until all tasks have been chosen. In particular,
// neither the movement target nor the intended receiver is an input here.
type defenseView struct {
	s         *simulation
	values    *[14]ability
	available [14]bool
	first     int // defending keeper; outfield players follow in frozen order
	dir       float64
	net, ball point
	threat    int
	end       point
	flightSec float64
	reserved  []point // targets already committed to higher priority roles
}

func (d *defenseUnit) plan(s *simulation, values *[14]ability) bool {
	if s.dead != nil || s.shotInFlight || s.owner < 0 && d.flight.duration == 0 {
		d.clear()
		return false
	}
	team := s.last / 7
	v := defenseView{s: s, values: values, first: 7 * (1 - team), dir: float64(1 - 2*team), net: goal(team), ball: s.ball, threat: -1}
	for i := range v.available {
		v.available[i] = s.can(i)
	}
	if d.flight.duration > 0 {
		v.observeFlight(d.flight)
	} else {
		v.predict()
	}
	changed := d.nextReview == 0 || d.owner != s.owner || d.threat != v.threat
	review := changed || d.available != v.available || s.ms >= d.nextReview
	lostPress := false
	var tasks [14]defenseTask
	// Reserve every valid incumbent before filling vacancies. A review of one
	// role must not silently recruit another role's runner halfway through a hold.
	if !changed {
		for i := v.first + 1; i < v.first+7; i++ {
			old := d.tasks[i]
			if old.role == "" || old.role == "recover_run" {
				continue
			}
			job, ok := v.candidate(i, old.role)
			if !ok || !v.available[i] {
				review = true
				if old.role == "press" {
					lostPress = true
				}
				continue
			}
			job.since = old.since
			tasks[i] = job
		}
	}
	var reserved [3]point
	v.reserved = reserved[:0]
	for _, role := range primaryRoles {
		emergency := role == "cover" || role == "press" && lostPress
		v.assign(role, review, emergency, &tasks)
	}
	if review {
		d.nextReview = s.ms + defenseReviewMS
	}
	v.shape(&tasks)
	d.owner, d.threat, d.available, d.tasks = s.owner, v.threat, v.available, tasks
	return true
}

func (v *defenseView) assign(role string, review, emergency bool, tasks *[14]defenseTask) {
	current := -1
	for i := v.first + 1; i < v.first+7; i++ {
		if tasks[i].role == role {
			if clearTarget(tasks[i].to, v.reserved) {
				current = i
			} else {
				tasks[i] = defenseTask{}
			}
			break
		}
	}
	if current >= 0 && (!review || v.s.ms-tasks[current].since < defenseReviewMS) {
		v.reserved = append(v.reserved, tasks[current].to)
		return
	}
	// A newly reachable vacancy is evaluated immediately, not at the next
	// periodic review. Only an uncovered danger with no spare defender can
	// invalidate a lower priority role (e.g. the last presser was beaten).
	i, job := v.choose(role, current, tasks, false)
	if i < 0 && emergency {
		i, job = v.choose(role, current, tasks, true)
	}
	if i >= 0 {
		v.reserved = append(v.reserved, job.to)
	}
	if i >= 0 && i != current {
		if current >= 0 {
			tasks[current] = defenseTask{}
		}
		job.since = v.s.ms
		tasks[i] = job
	}
}

func (v *defenseView) predict() {
	best := math.Inf(-1)
	for j := 7 - v.first + 1; j < 14-v.first; j++ {
		if !v.available[j] || j == v.s.owner {
			continue
		}
		p := v.s.pos[j].add(v.s.velocity[j].mul(.3)).field()
		d := v.ball.dist(p)
		if d < 2-defenseEpsilon || d > 38+defenseEpsilon {
			continue
		}
		space := 8.
		for i := v.first + 1; i < v.first+7; i++ {
			if v.available[i] {
				space = min(space, p.dist(v.s.pos[i]))
			}
		}
		gain := v.ball.dist(v.net) - p.dist(v.net)
		score := gain - .45*math.Abs(d-12) + .75*space
		if score > best+defenseEpsilon {
			best, v.threat, v.end = score, j, p
		}
	}
}

// Account for status boundaries splitting a single ballStep. Clip the actual
// ray at its first touchline or goal-line crossing, not at a clamped corner.
func (v *defenseView) observeFlight(f passFlight) {
	step := f.end.sub(f.start).mul(1 / float64(f.duration))
	elapsed := float64(v.s.ms - f.at)
	v.ball = f.start.add(step.mul(elapsed))
	left := float64(f.duration) - elapsed
	for _, axis := range [][3]float64{{v.ball.x, step.x, 60}, {v.ball.y, step.y, 40}} {
		if axis[1] > 0 {
			left = min(left, (axis[2]-axis[0])/axis[1])
		} else if axis[1] < 0 {
			left = min(left, -axis[0]/axis[1])
		}
	}
	v.end = v.ball.add(step.mul(max(0, left)))
	v.flightSec = max(0, left) / 1000
	best := 10.
	for j := 7 - v.first; j < 14-v.first; j++ {
		if d := v.s.pos[j].dist(v.end); v.available[j] && j != v.s.last && d < best-defenseEpsilon {
			best, v.threat = d, j
		}
	}
}

func (v *defenseView) eta(i int, to point) float64 {
	return arrivalTime(v.s.pos[i], v.s.velocity[i], to, 4+.02*v.values[i].speed)
}

func (v *defenseView) choose(role string, current int, tasks *[14]defenseTask, emergency bool) (int, defenseTask) {
	best, rank := -1, math.Inf(1)
	var job defenseTask
	limit := math.Inf(1)
	if current >= 0 {
		limit = v.eta(current, tasks[current].to) - switchLead
	}
	for i := v.first + 1; i < v.first+7; i++ {
		other := tasks[i].role
		canRelease := emergency && (other == "lane" || role == "cover" && other == "press")
		if !v.available[i] || other != "" && i != current && !canRelease {
			continue
		}
		candidate, ok := v.candidate(i, role)
		if !ok || !clearTarget(candidate.to, v.reserved) {
			continue
		}
		eta := v.eta(i, candidate.to)
		if i != current && eta > limit+defenseEpsilon {
			continue
		}
		a := v.values[i]
		fit := a.mind
		switch role {
		case "press":
			fit = a.aggression
		case "lane":
			fit = .8*a.tackle + .2*a.mind
		}
		cost := max(0, candidate.to.dist(v.s.home[i])-v.s.pos[i].dist(v.s.home[i]))
		score := eta + .035*cost - .65*aware(fit)
		if score < rank-defenseEpsilon || math.Abs(score-rank) <= defenseEpsilon && i == current {
			best, job, rank = i, candidate, score
		}
	}
	return best, job
}

func (v *defenseView) candidate(i int, role string) (defenseTask, bool) {
	a, p := v.values[i], v.s.pos[i]
	job := defenseTask{role: role, target: v.s.last}
	switch role {
	case "cover":
		risk := v.ball
		if (v.threat >= 0 || v.flightSec > 0) && v.end.dist(v.net) < risk.dist(v.net)-defenseEpsilon {
			risk, job.target = v.end, v.threat
		}
		d := risk.dist(v.net)
		if d > 10+19*aware(a.mind)+defenseEpsilon {
			return job, false
		}
		job.to = risk.add(v.net.sub(risk).mul(min(.5, 9/max(1, d))))
		return job, p.dist(job.to) <= 4+7*aware(a.mind)+defenseEpsilon && (p.x-v.ball.x)*v.dir >= -1-defenseEpsilon
	case "press":
		if v.s.owner < 0 || (p.x-v.ball.x)*v.dir < -1.5-defenseEpsilon {
			return job, false
		}
		rangeM := 2.6 + min(8, a.aggression*.023)
		if v.exposed(i) {
			rangeM *= .55
		}
		if v.s.ms < v.s.buildUntil {
			// Don't abandon the entire defensive half to press a deep outlet.
			rangeM -= min(4, max(0, v.ball.dist(v.net)-29)*.32)
		}
		job.to = v.ball.add(point{v.dir * 1.05, 0}).field()
		return job, p.dist(v.ball) <= max(markRadius, rangeM)+defenseEpsilon
	case "lane":
		job.target = v.threat
		return v.cut(i, job)
	}
	return job, false
}

func (v *defenseView) exposed(i int) bool {
	if v.threat < 0 || (v.end.x-v.s.pos[i].x)*v.dir <= defenseEpsilon {
		return false
	}
	for k := v.first + 1; k < v.first+7; k++ {
		p := v.s.pos[k]
		if k != i && v.available[k] && (p.x-v.ball.x)*v.dir > 2+defenseEpsilon && p.dist(v.net) < v.end.dist(v.net)+3-defenseEpsilon {
			return false
		}
	}
	return true
}

func (v *defenseView) cut(i int, job defenseTask) (defenseTask, bool) {
	line := v.end.sub(v.ball)
	length2 := dot(line, line)
	if length2 < .01 || v.s.owner >= 0 && v.threat < 0 {
		return job, false
	}
	p, a := v.s.pos[i], v.values[i]
	f := dot(p.sub(v.ball), line) / length2
	if v.s.owner >= 0 {
		// Anticipation, not a read of the next pass. The nearer the player is
		// to the corridor, the less skill it takes to recognise the opening.
		job.to = v.ball.add(line.mul(min(.8, max(.28, f))))
		reach := 1 + min(7, a.tackle*.022)*(.6+.6*aware(a.mind))
		return job, f > defenseEpsilon && f < 1-defenseEpsilon && p.dist(job.to) < reach+defenseEpsilon
	}
	if f < -defenseEpsilon || v.flightSec <= 0 {
		return job, false
	}
	f = min(1, max(0, f))
	// Try the projection first, then lead the ball toward the actual end.
	// This is only a running target: send still judges all contacts itself.
	for n := 0; n <= 4; n++ {
		t := f + (1-f)*float64(n)/4
		job.to = v.ball.add(line.mul(t)).field()
		contact := job.to.add(limited(p.sub(job.to), 1.15))
		if v.eta(i, contact) <= t*v.flightSec+defenseEpsilon {
			return job, true
		}
	}
	return job, false
}
