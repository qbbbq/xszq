package match

import "slices"

// Shared skills operate in the engine's native clock: legacy seconds or simulation milliseconds.
func (g *game) now() int {
	if g.precise {
		return g.ms
	}
	return g.second
}

func (g *game) ticks(seconds int) int {
	if g.precise {
		return seconds * 1000
	}
	return seconds
}

// Convert once, after the last skill query. Keep legacy second fields and exact
// parallel timelines without changing the existing row layouts.
func (s *simulation) replay() Report {
	r := s.Report
	r.Statuses = slices.Clone(r.Statuses)
	// A restart can cancel a possession effect in the same millisecond.
	// Omit empty intervals before constructing the parallel replay timeline.
	r.Statuses = slices.DeleteFunc(r.Statuses, func(a Status) bool { return a.Start == a.End })
	r.Transfers = slices.Clone(r.Transfers)
	for i := range r.Statuses {
		a := &r.Statuses[i]
		r.StatusMS = append(r.StatusMS, [2]int{a.Start, a.End})
		a.Start /= 1000
		a.End /= 1000
	}
	for i := range r.Transfers {
		a := &r.Transfers[i]
		r.TransferMS = append(r.TransferMS, [2]int{a.Start, a.End})
		a.Start /= 1000
		a.End /= 1000
	}
	for i := range r.Players {
		r.Players[i].Resistance = 0
	}
	if s.defense != nil && s.defense.trace != nil {
		r.Motion = s.defense.trace.pack(&r, reportBudget)
	}
	return r
}
