package match

import (
	"cmp"
	"encoding/json"
	"slices"
)

const reportBudget = 600000

// Compare the sampled position with where a timed linear interpolation would
// put the runner, not with the nearest point on the spatial line. A pause on a
// straight run, acceleration and a reversal must all survive simplification.
func simplifyRun(path [][3]int, tolerance float64, out [][3]int) [][3]int {
	if len(path) < 3 {
		return out
	}
	a, b := path[0], path[len(path)-1]
	worst, split := tolerance*tolerance, 0
	for j := 1; j < len(path)-1; j++ {
		p := path[j]
		f := float64(p[0]-a[0]) / float64(b[0]-a[0])
		dx := (float64(p[1]-a[1]) - f*float64(b[1]-a[1])) * .06
		dy := (float64(p[2]-a[2]) - f*float64(b[2]-a[2])) / 15
		if err := dx*dx + dy*dy; err > worst {
			worst, split = err, j
		}
	}
	if split == 0 {
		return out
	}
	out = simplifyRun(path[:split+1], tolerance, out)
	out = append(out, path[split])
	return simplifyRun(path[split:], tolerance, out)
}

// The main replay supplies the coordinate at every event. Use those instants
// as interpolation anchors without writing the same point twice. A missed
// challenge without a main event needs its own anchor.
func compactRun(seg MotionSegment, events map[int]bool, attempts map[int]bool, key bool) [][3]int {
	tolerance := .2 // metres
	if key {
		tolerance = .09
	}
	var out [][3]int
	start := 0
	for j, p := range seg.Points {
		if j != 0 && j != len(seg.Points)-1 && !events[p[0]] && !attempts[p[0]] {
			continue
		}
		out = simplifyRun(seg.Points[start:j+1], tolerance, out)
		if !events[p[0]] {
			out = append(out, p)
		}
		start = j
	}
	return out
}

// Preserve approach and recovery around a real attempt, including a lane
// vacated shortly before the ball passed. No skill or success is inferred.
func keyRun(seg MotionSegment, times []int) bool {
	i, _ := slices.BinarySearch(times, seg.StartMS-600)
	return i < len(times) && times[i] <= seg.EndMS+1200
}

func (tr *defenseTrace) pack(r *Report, budget int) *Motion {
	if len(tr.runs)+len(tr.attempts) == 0 {
		return nil
	}
	base, err := json.Marshal(r)
	if err != nil {
		return nil
	}
	m := Motion{Version: 1, Attempts: slices.Clone(tr.attempts), Segments: slices.Clone(tr.runs)}
	events := make(map[int]bool, len(r.Events))
	for i := range r.Events {
		events[r.Events[i].MS] = true
	}
	var times [14][]int
	var anchors [14]map[int]bool
	for _, a := range m.Attempts {
		if anchors[a.Actor] == nil {
			anchors[a.Actor] = make(map[int]bool)
		}
		times[a.Actor] = append(times[a.Actor], a.MS)
		anchors[a.Actor][a.MS] = true
	}
	key := make([]bool, len(m.Segments))
	for i, seg := range m.Segments {
		key[i] = keyRun(seg, times[seg.Actor])
		m.Segments[i].Points = compactRun(seg, events, anchors[seg.Actor], key[i])
	}
	// Report.Motion is the final optional field in a nonempty JSON object.
	return fitMotion(&m, key, budget-len(base)-len(`,"motion":`))
}

func jsonBytes(v any) int {
	b, _ := json.Marshal(v) // Motion contains only strings and bounded integers.
	return len(b)
}

// Remove optional details in deterministic order. Never reorder the output,
// renumber an event or truncate a point list into an incomplete path.
func fitMotion(m *Motion, key []bool, budget int) *Motion {
	excess := jsonBytes(m) - budget
	if excess <= 0 {
		return m
	}
	order := make([]int, len(m.Segments))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if key[i] != key[j] {
			if key[i] {
				return 1
			}
			return -1
		}
		a, b := m.Segments[i], m.Segments[j]
		return cmp.Compare(a.EndMS-a.StartMS, b.EndMS-b.StartMS)
	})
	left := len(order)
	for _, important := range []bool{false, true} {
		for _, i := range order {
			s := &m.Segments[i]
			if key[i] == important && len(s.Points) > 0 {
				excess -= len(`,"points":`) + jsonBytes(s.Points)
				s.Points = nil
				if excess <= 0 {
					break
				}
			}
		}
		if excess <= 0 {
			break
		}
		for _, i := range order {
			if key[i] != important {
				continue
			}
			excess -= jsonBytes(m.Segments[i]) + 1
			left--
			if left == 0 {
				excess -= len(`,"segments":[]`) - 1
			}
			m.Segments[i] = MotionSegment{}
			if excess <= 0 {
				break
			}
		}
		if excess <= 0 {
			break
		}
	}
	m.Segments = slices.DeleteFunc(m.Segments, func(s MotionSegment) bool { return s.Role == "" })
	for excess > 0 && len(m.Attempts) > 0 {
		last := len(m.Attempts) - 1
		excess -= jsonBytes(m.Attempts[last]) + 1
		m.Attempts = m.Attempts[:last]
	}
	if len(m.Segments)+len(m.Attempts) == 0 {
		return nil
	}
	return m
}
