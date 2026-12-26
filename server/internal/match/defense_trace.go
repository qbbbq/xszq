package match

// The recorder lives for one match. It only observes completed steps and
// decisions. In particular, it never emits an event or drives a clock.
type defenseTrace struct {
	runs     []MotionSegment
	last     [14]int // segment index + 1
	attempts []MotionAttempt
}

func (tr *defenseTrace) step(s *simulation, next *[14]point, dt int) {
	for i, job := range s.defense.tasks {
		if job.role == "" {
			continue
		}
		p, q := s.pos[i].wire(), next[i].wire()
		tr.run(i, job, [3]int{s.ms, p[0], p[1]}, [3]int{s.ms + dt, q[0], q[1]})
	}
}

func (tr *defenseTrace) run(i int, job defenseTask, from, to [3]int) {
	if index := tr.last[i]; index > 0 && from[0] != halfMS {
		seg := &tr.runs[index-1]
		sameTarget := seg.Target == nil && job.target < 0 || seg.Target != nil && *seg.Target == job.target
		if seg.EndMS == from[0] && seg.Role == job.role && sameTarget {
			seg.EndMS = to[0]
			// Keep both ends of a pause, not each stationary step inside it.
			n := len(seg.Points)
			if n > 1 && samePosition(seg.Points[n-2], from) && samePosition(from, to) {
				seg.Points[n-1] = to
			} else {
				seg.Points = append(seg.Points, to)
			}
			return
		}
	}
	seg := MotionSegment{Actor: i, Role: job.role, StartMS: from[0], EndMS: to[0], Points: [][3]int{from, to}}
	if job.target >= 0 {
		target := job.target
		seg.Target = &target
	}
	tr.runs = append(tr.runs, seg)
	tr.last[i] = len(tr.runs)
}

func samePosition(a, b [3]int) bool { return a[1] == b[1] && a[2] == b[2] }

func (tr *defenseTrace) attempt(i, ms int, kind string, event int) {
	if i%7 == 0 {
		return
	}
	a := MotionAttempt{Actor: i, MS: ms, Kind: kind}
	if event >= 0 {
		a.EventIndex = &event
	}
	tr.attempts = append(tr.attempts, a)
}

// A player who correctly anticipated a pass can lose the lane assignment as
// soon as the measured ball speed makes it unreachable. Remember the run, not
// the intended receiver. Only the ball actually passing that point proves late.
type passWatch struct {
	start, line point
	length2     float64
	cut         [14]float64
	initialGap  [14]float64
	missMS      [14]int
	resolved    [14]bool
}

func (w *passWatch) observe(s *simulation) {
	if w.length2 < .01 {
		return
	}
	for i, job := range s.defense.tasks {
		if job.role != "lane" || w.resolved[i] || w.missMS[i] != 0 || !s.can(i) {
			continue
		}
		f := dot(job.to.sub(w.start), w.line) / w.length2
		cut := w.start.add(w.line.mul(f))
		if f <= 0 || f > 1+defenseEpsilon || job.to.dist(cut) > 1.15 {
			continue
		}
		// Reaching the cut before a handoff is not a late run, even if the
		// player has left that spot by the time the ball gets there.
		if s.pos[i].dist(cut) <= 1.15 {
			w.resolved[i] = true
			continue
		}
		if index := s.defense.trace.last[i]; index > 0 {
			seg := s.defense.trace.runs[index-1]
			p := seg.Points[0]
			from := point{float64(p[1]) * .06, float64(p[2]) / 15}
			gap := from.dist(cut)
			// Require actual progress beyond coordinate rounding error. The
			// player may still be braking in the opposite direction.
			if seg.EndMS == s.ms && s.pos[i].dist(cut)+.05 < gap {
				w.cut[i], w.initialGap[i] = min(1, f), gap
			}
		}
	}
}

func (w *passWatch) crossed(s *simulation) {
	w.observe(s)
	progress := dot(s.ball.sub(w.start), w.line)
	for i, f := range w.cut {
		if f <= 0 && w.missMS[i] == 0 {
			continue
		}
		if !s.can(i) {
			w.cut[i] = 0
			continue
		}
		if s.pos[i].dist(s.ball) <= 1.15 || f > 0 && s.pos[i].dist(w.start.add(w.line.mul(f))) <= 1.15 {
			w.resolved[i] = true
		}
		if f > 0 && progress+defenseEpsilon >= f*w.length2 {
			w.cut[i] = 0
			gap := s.pos[i].dist(w.start.add(w.line.mul(f)))
			if gap > 1.15 && gap+.05 < w.initialGap[i] {
				w.missMS[i] = s.ms
			}
		}
	}
}

// A later arrival or actual skill supersedes a provisional miss. Do not use
// send's tried bit: it also covers remote skill checks skipped by protection.
func (w *passWatch) finish(tr *defenseTrace) {
	for i, ms := range w.missMS {
		if ms > 0 && !w.resolved[i] {
			tr.attempt(i, ms, "late", -1)
		}
	}
}
