package match

import "math/rand/v2"

// BondSkill is frozen with the lineup. Target and Partner are version IDs,
// Chance is in basis points, and Duration and Cooldown are match seconds.
type BondSkill struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Target   uint64 `json:"target"`
	Partner  uint64 `json:"partner,omitempty"`
	Chance   int    `json:"chance"`
	Percent  int    `json:"percent"`
	Duration int    `json:"duration"`
	Cooldown int    `json:"cooldown"`
	Limit    int    `json:"limit"`
}

type bondState struct {
	ready, used int
	rng         *rand.Rand
}

// Only a personal cast can initiate a link. The pair's state always lives on
// Target, even when Partner made the play.
func (s *simulation) triggerBond(actor int, kind string) {
	p := &s.Players[actor]
	if len(p.Bonds) == 0 || p.VersionID == 0 || s.out[actor] || s.ms >= 2*halfMS || (kind != "genius" && kind != "king") {
		return
	}
	for slot, skill := range p.Bonds {
		if skill.Kind != kind || skill.Target != p.VersionID {
			continue
		}
		if s.castBond(actor, slot, actor, actor) {
			s.triggerDuo(actor)
		}
		return
	}
}

func (s *simulation) triggerDuo(actor int) {
	first := actor / 7 * 7
	for owner := first; owner < first+7; owner++ {
		if s.out[owner] {
			continue
		}
		for slot, link := range s.Players[owner].Bonds {
			if link.Kind != "duo" || link.Target != s.Players[owner].VersionID || link.Target == 0 || link.Partner == 0 || link.Partner == link.Target {
				continue
			}
			if actor != owner {
				if s.Players[actor].VersionID == link.Partner {
					s.castBond(owner, slot, actor, owner)
				}
				continue
			}
			for i := first; i < first+7; i++ {
				if !s.out[i] && s.Players[i].VersionID == link.Partner {
					s.castBond(owner, slot, actor, i)
					break
				}
			}
		}
	}
}

func (s *simulation) castBond(owner, slot, actor, target int) bool {
	skills := s.Players[owner].Bonds
	b := skills[slot]
	if s.bonds[owner] == nil {
		s.bonds[owner] = make([]bondState, len(skills))
	}
	state := &s.bonds[owner][slot]
	if state.used >= b.Limit || state.ready > s.ms || b.Chance <= 0 || b.Duration <= 0 || b.Percent <= 0 {
		return false
	}
	if state.rng == nil {
		state.rng = rand.New(rand.NewPCG(uint64(s.Seed), uint64(46+owner+14*slot)))
	}
	if state.rng.IntN(10000) >= b.Chance {
		return false
	}
	state.used++
	state.ready = s.ms + b.Cooldown*1000
	percent := b.Percent
	if b.Kind == "king" && s.Score[actor/7] < s.Score[1-actor/7] {
		percent += b.Percent
	}
	end := min(2*halfMS, s.ms+b.Duration*1000)
	// record would consume the native skill and clear a pending assist.
	s.Events = append(s.Events, Event{
		Second: s.ms / 1000, MS: s.ms, UntilMS: end, Kind: "bond", Detail: b.Kind, Skill: b.Name,
		Actor: actor, Target: target, Ball: s.ball.wire(), Positions: s.positions, Score: s.Score,
	})
	s.addStatus(Status{
		Source: actor, Target: target, Start: s.ms, End: end, Kind: b.Kind, Percent: percent,
	}, activeStatus{bondEvent: len(s.Events)})
	return true
}

func (s *simulation) bondPercent(i int, kind string) int {
	for _, ref := range s.active[i] {
		a := s.Statuses[ref.index]
		if a.Kind == kind && a.Start <= s.ms && s.ms < a.End {
			return a.Percent
		}
	}
	return 0
}
