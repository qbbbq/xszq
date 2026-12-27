package match

import "math"

// Time to sprint speed from rest. Steering and braking spend the same acceleration budget.
const sprintSeconds = .68

func dot(a, b point) float64 { return a.x*b.x + a.y*b.y }

func limited(v point, limit float64) point {
	if n := v.dist(point{}); n > limit {
		return v.mul(limit / n)
	}
	return v
}

// Estimate arrival in seconds, not distance alone. First shed transverse motion,
// then solve the accelerated leg along the target direction, including reversal.
func arrivalTime(p, v, to point, speed float64) float64 {
	d := p.dist(to)
	if d < .001 {
		return 0
	}
	u := to.sub(p).mul(1 / d)
	along := min(speed, dot(v, u))
	a := speed / sprintSeconds
	turn := v.sub(u.mul(along)).dist(point{}) / a
	ramp := (speed - along) / a
	covered := (along + speed) * ramp / 2
	if covered >= d {
		return turn + (math.Sqrt(along*along+2*a*d)-along)/a
	}
	return turn + ramp + (d-covered)/speed
}

func (job defenseTask) advance(p, v point, speed, sec float64) (point, point) {
	accel := speed / sprintSeconds
	v = limited(v, speed)
	pace := speed
	if job.role == "" {
		pace *= .72
	}
	// Account for the incoming half-step, then reserve a step and the braking
	// distance for the new velocity. A sudden reversal can require an overshoot;
	// never snap the runner to the target or zero the contact velocity.
	remaining := job.to.sub(p).sub(v.mul(sec / 2))
	dv := accel * sec
	brake := math.Sqrt(2*accel*remaining.dist(point{})+dv*dv) - dv
	want := limited(remaining.mul(1/sec), min(pace, brake))
	next := v.add(limited(want.sub(v), dv))
	step := v.add(next).mul(sec / 2)
	to := p.add(step).field()
	if to.x == 0 && next.x < 0 || to.x == 60 && next.x > 0 {
		next.x = 0
	}
	if to.y == 0 && next.y < 0 || to.y == 40 && next.y > 0 {
		next.y = 0
	}
	return to, next
}

// Secondary runners yield to planned primary runs, not to predicted touches.
// Only their targets change; nobody is pushed out of an existing contact.
func (v *defenseView) shape(tasks *[14]defenseTask) {
	var occupied [6]point
	n := 0
	for i := v.first + 1; i < v.first+7; i++ {
		if tasks[i].role != "" {
			occupied[n] = tasks[i].to
			n++
		}
	}
	for i := v.first + 1; i < v.first+7; i++ {
		if !v.available[i] || tasks[i].role != "" {
			continue
		}
		job := v.zone(i)
		job.to = openTarget(job.to, occupied[:n])
		tasks[i] = job
		occupied[n] = job.to
		n++
	}
}

func (v *defenseView) zone(i int) defenseTask {
	p, home := v.s.pos[i], v.s.home[i]
	depth := math.Abs(home.x - v.net.x)
	width := math.Abs(home.y - 20)
	to := home
	if v.s.ms < v.s.buildUntil {
		to.x = v.net.x - v.dir*(3+.62*depth)
	} else {
		to.x += (v.ball.x - 30) * (.22 + depth*.006)
	}
	to.y += (v.ball.y - home.y) * (.08 + .01*width)
	job := defenseTask{target: -1}
	best := 5 + 6*aware(v.values[i].mind)
	if v.s.Players[i].SkillRule.Play.Mode == "offball" {
		best += 4
	}
	for j := 7 - v.first + 1; j < 14-v.first; j++ {
		if j == v.s.last || !v.available[j] {
			continue
		}
		mark := v.s.pos[j]
		d := to.dist(mark) + .2*p.dist(mark)
		if d < best-defenseEpsilon {
			job.target, best = j, d
		}
	}
	if job.target >= 0 {
		mark := v.s.pos[job.target]
		if v.s.runs && v.s.Players[i].Position == "DF" {
			// Short lead only from current velocity, not from the intended pass.
			lead := .32*aware(v.values[i].mind) + .12*aware(v.values[i].pressure)
			mark = mark.add(limited(v.s.velocity[job.target].mul(lead), 2)).field()
		}
		goalSide := mark.add(limited(v.net.sub(mark), 1.6))
		weight := .4 + .4*aware(v.values[i].mind)
		if v.s.Players[i].SkillRule.Play.Mode == "offball" {
			weight = .95
		}
		to = to.add(goalSide.sub(to).mul(weight))
	}
	// Keep the fallback zone goal-side even after recovery. Restoring an
	// advanced home anchor at the exit threshold makes a beaten player shuttle
	// back and forth across that threshold while the ball is stationary.
	line := max(1, math.Abs(v.ball.x-v.net.x)-3-.1*width-.05*depth)
	if (v.net.x-to.x)*v.dir > line {
		to.x = v.net.x - v.dir*line
	}
	behind := (v.ball.x - p.x) * v.dir
	if behind > 1.5+defenseEpsilon || v.s.defense.tasks[i].role == "recover_run" && behind > -1+defenseEpsilon {
		job.role, job.target = "recover_run", v.s.last
		to.y += (v.ball.y - to.y) * .35
	}
	job.to = to.field()
	return job
}

func clearTarget(to point, occupied []point) bool {
	for _, p := range occupied {
		if to.dist(p) < tackleRadius-defenseEpsilon {
			return false
		}
	}
	return true
}

func openTarget(to point, occupied []point) point {
	if clearTarget(to, occupied) {
		return to
	}
	// Each occupied point can rule out two neighbours on the same side of
	// the touchline. Search both directions, without clamping to a blocked edge.
	for offset := 1; offset <= 2*len(occupied); offset++ {
		for _, sign := range [...]float64{1, -1} {
			candidate := to.add(point{0, sign * float64(offset) * 1.6})
			if candidate == candidate.field() && clearTarget(candidate, occupied) {
				return candidate
			}
		}
	}
	return to
}
