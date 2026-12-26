package game

import (
	"reflect"
	"testing"
)

func TestFormationMatchSides(t *testing.T) {
	a := Formation{ID: 11, FormationInput: formationInput()}
	b := Formation{ID: 12, FormationInput: formationInput()}
	a.Bonuses = []FormationBonus{{"all", "attack", 5}}
	a.Counters = []FormationCounter{{12, "all", "defense", 70}, {12, "back", "defense", 60}}
	b.Counters = []FormationCounter{{11, "all", "attack", 10}, {13, "all", "attack", 90}}
	var left, right [7][5]int
	left[0] = [5]int{101, 10, 1, 2, 3}
	right[0] = [5]int{98, 100, 0, 0, 0}
	right[1] = right[0]
	got := calculateFormationMatch(a, b, left, right)
	if got.Left.Slots[0].FinalStats[0] != 95 || len(got.Left.MatchedRules) != 1 {
		t.Fatal(got.Left)
	}
	if got.Right.Slots[0].FinalStats[1] != 30 || got.Right.Slots[1].ReductionPercent[1] != 100 || got.Right.Slots[1].FinalStats[1] != 0 {
		t.Fatal(got.Right)
	}
	reverse := calculateFormationMatch(b, a, right, left)
	if !reflect.DeepEqual(got.Left, reverse.Right) || !reflect.DeepEqual(got.Right, reverse.Left) {
		t.Fatal("主客场顺序改变了规则")
	}
}

func TestFormationSlotStats(t *testing.T) {
	own := Formation{ID: 8, FormationInput: formationInput()}
	own.Slots[0], own.Slots[6] = own.Slots[6], own.Slots[0]
	own.Bonuses = []FormationBonus{{"front", "attack", 20}}
	other := Formation{ID: 9, FormationInput: formationInput()}
	other.Counters = []FormationCounter{{8, "front", "attack", 10}}
	var stats [7][5]int
	stats[0] = [5]int{17, 0, 0, 0, 95}
	stats[6] = [5]int{100, 12, 30, 42, 1}
	before := stats
	got := calculateFormationSide(own, other, stats)
	if len(got.Slots) != 7 || len(got.MatchedRules) != 1 {
		t.Fatal(got)
	}
	if got.Slots[0].SlotID != 7 || got.Slots[0].FinalStats != [5]int{108, 12, 30, 42, 1} || got.Slots[6].FinalStats != before[0] || stats != before {
		t.Fatal(got)
	}
	for i := range stats {
		stats[i] = before[6]
	}
	if !reflect.DeepEqual(calculateFormationSide(own, other, stats), previewFormationSide(own, other, before[6])) {
		t.Fatal("预览和比赛不一致")
	}
}
