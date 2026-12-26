package game

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

// FormationError exposes only deliberately authored business messages, never SQL.
type FormationError struct {
	Kind    error
	Message string
}

func (e *FormationError) Error() string { return e.Message }
func (e *FormationError) Unwrap() error { return e.Kind }
func formationError(kind error, format string, args ...any) error {
	return &FormationError{kind, fmt.Sprintf(format, args...)}
}

var formationStats = []string{"attack", "defense", "organization", "physical", "keeping"}

func formationStatIndex(stat string) int {
	for i, s := range formationStats {
		if s == stat {
			return i
		}
	}
	return -1
}
func formationZone(zone string) bool {
	return zone == "goalkeeper" || zone == "front" || zone == "midfield" || zone == "back"
}
func formationScope(scope string) bool { return scope == "all" || formationZone(scope) }
func validFormationBonus(scope, stat string, percent int) bool {
	return formationScope(scope) && formationStatIndex(stat) >= 0 && percent >= 1 && percent <= 100
}

func validateFormation(p FormationInput) ([3]int, error) {
	var counts [3]int
	bad := func(message string) ([3]int, error) { return counts, formationError(ErrInvalid, "%s", message) }
	if !utf8.ValidString(p.Description) || utf8.RuneCountInString(p.Description) > 500 {
		return bad("阵型说明不能超过 500 个字符")
	}
	if len(p.Slots) != 7 {
		return bad("阵型必须恰好有七个站位")
	}
	keepers := 0
	seen := map[int]bool{}
	for i, s := range p.Slots {
		if s.SlotID < 1 || s.SlotID > 7 || seen[s.SlotID] {
			return bad("站位编号必须为不重复的 1～7")
		}
		seen[s.SlotID] = true
		if formationPlaceLabel(s.Place) == "" {
			return bad(fmt.Sprintf("站位 %d 的固定位置无效", s.SlotID))
		}
		if !formationZone(s.Zone) {
			return bad(fmt.Sprintf("站位 %d 的分区无效", s.SlotID))
		}
		switch s.Zone {
		case "goalkeeper":
			if s.Place != "mid_center" {
				return bad("门将必须居中")
			}
			keepers++
		case "front":
			counts[0]++
		case "midfield":
			counts[1]++
		case "back":
			counts[2]++
		}
		for _, other := range p.Slots[:i] {
			if s.Zone == other.Zone && s.Place == other.Place {
				return bad(fmt.Sprintf("站位 %d 与 %d 在同一分区内重叠", s.SlotID, other.SlotID))
			}
		}
		if len(s.AllowedPositions) == 0 || len(s.AllowedPositions) > 11 {
			return bad(fmt.Sprintf("站位 %d 必须设置允许上场的位置", s.SlotID))
		}
		types := map[string]bool{}
		for _, code := range s.AllowedPositions {
			if types[code] || legacyPosition(code) == "" {
				return bad(fmt.Sprintf("站位 %d 含重复或未知位置", s.SlotID))
			}
			types[code] = true
			if (s.Zone == "goalkeeper") != (code == "GK") {
				return bad("门将站位只允许 GK，其他站位不能允许 GK")
			}
		}
	}
	if keepers != 1 || counts[2] < 1 {
		return bad("阵型必须恰好有一个门将，且至少有一个后卫站位")
	}
	if len(p.Bonuses) > 25 || len(p.Counters) > 100 {
		return bad("增益最多 25 条，克制最多 100 条")
	}
	bonuses := map[string]bool{}
	for _, r := range p.Bonuses {
		key := r.Scope + ":" + r.Stat
		if !validFormationBonus(r.Scope, r.Stat, r.Percent) || bonuses[key] {
			return bad("增益范围或属性无效、百分比不在 1～100，或存在重复规则")
		}
		bonuses[key] = true
	}
	counters := map[string]bool{}
	for _, r := range p.Counters {
		key := fmt.Sprintf("%d:%s:%s", r.TargetFormationID, r.Scope, r.Stat)
		if !safeCatalogID(r.TargetFormationID) || !validFormationBonus(r.Scope, r.Stat, r.Percent) || counters[key] {
			return bad("克制目标、范围或属性无效，或存在重复规则")
		}
		counters[key] = true
	}
	return counts, nil
}

func FormationSlotAccepts(playerPositions, allowedPositions []string) bool {
	for _, a := range playerPositions {
		for _, b := range allowedPositions {
			if a == b {
				return true
			}
		}
	}
	return false
}

func positionPercent(positions []string, slot FormationSlot) int {
	if FormationSlotAccepts(positions, slot.AllowedPositions) {
		return 100
	}
	if slot.Zone == "goalkeeper" || slices.Contains(positions, "GK") {
		return 0
	}
	best := 0
	for _, code := range positions {
		role := legacyPosition(code)
		if role == "" || role == "GK" {
			continue
		}
		switch {
		case role == "DF" && slot.Zone == "back", role == "MF" && slot.Zone == "midfield", role == "FW" && slot.Zone == "front":
			return 100
		case role == "MF" || slot.Zone == "midfield":
			best = max(best, 85)
		default:
			best = max(best, 70)
		}
	}
	return best
}

func positionValue(value, percent int) int { return (value*percent + 50) / 100 }

func positionStats(stats [5]int, percent int) [5]int {
	for i, value := range stats {
		stats[i] = positionValue(value, percent)
	}
	return stats
}

func formationShape(counts [3]int) string {
	return fmt.Sprintf("%d-%d-%d", counts[0], counts[1], counts[2])
}
func formationSuffix(n uint64) string {
	result := ""
	for n > 0 {
		n--
		result = string(rune('A'+n%26)) + result
		n /= 26
	}
	return result
}
func formationAttribute(base, bonus, reduction int) int {
	return int(int64(base) * int64(100+bonus) * int64(100-min(100, reduction)) / 10000)
}
