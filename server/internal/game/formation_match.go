package game

import "football/internal/attributes"

func calculateFormationMatch(a, b Formation, left, right [7][5]int) FormationPreview {
	return FormationPreview{
		Left:  calculateFormationSide(a, b, left),
		Right: calculateFormationSide(b, a, right),
	}
}

// 模板已校验；五维按槽位编号减一索引，不能依赖模板的返回顺序。
func calculateFormationSide(own, opponent Formation, stats [7][5]int) FormationSidePreview {
	side := formationRules(own, opponent)
	for i := range side.Slots {
		p := &side.Slots[i]
		p.BaseStats = stats[p.SlotID-1]
		for j, b := range p.BaseStats {
			p.FinalStats[j] = formationAttribute(b, p.BonusPercent[j], p.ReductionPercent[j])
		}
	}
	return side
}

func formationAttributeSide(own, opponent Formation, values [7]attributes.Values) FormationSidePreview {
	side := formationRules(own, opponent)
	for i := range side.Slots {
		p := &side.Slots[i]
		p.applyAttributes(values[p.SlotID-1])
	}
	return side
}

func formationRules(own, opponent Formation) FormationSidePreview {
	side := FormationSidePreview{Formation: own, Slots: []FormationSlotPreview{}, MatchedRules: []FormationCounter{}}
	for _, c := range opponent.Counters {
		if c.TargetFormationID == own.ID {
			side.MatchedRules = append(side.MatchedRules, c)
		}
	}
	for _, slot := range own.Slots {
		label := map[string]string{"front": "前锋", "midfield": "中场", "back": "后卫", "goalkeeper": "门将"}[slot.Zone]
		if slot.Zone != "goalkeeper" {
			label += "·" + formationPlaceLabel(slot.Place)
		}
		p := FormationSlotPreview{SlotID: slot.SlotID, Label: label, Zone: slot.Zone}
		for _, b := range own.Bonuses {
			if b.Scope == "all" || b.Scope == slot.Zone {
				p.BonusPercent[formationStatIndex(b.Stat)] += b.Percent
			}
		}
		for _, c := range side.MatchedRules {
			if c.Scope == "all" || c.Scope == slot.Zone {
				p.ReductionPercent[formationStatIndex(c.Stat)] += c.Percent
			}
		}
		for i := range p.ReductionPercent {
			p.ReductionPercent[i] = min(100, p.ReductionPercent[i])
		}
		side.Slots = append(side.Slots, p)
	}
	return side
}
