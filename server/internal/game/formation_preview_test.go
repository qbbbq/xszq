package game

import (
	"reflect"
	"testing"
)

func TestFormationPreviewCalculation(t *testing.T) {
	s := New(database(t), true)
	a, err := s.SaveFormation(0, formationInput())
	check(t, err)
	b, err := s.CopyFormation(a.ID)
	check(t, err)
	a.Bonuses = []FormationBonus{{"all", "attack", 5}, {"front", "attack", 8}}
	a.Counters = []FormationCounter{{b.ID, "back", "defense", 100}}
	a, err = s.SaveFormation(a.ID, a.FormationInput)
	check(t, err)
	b.Counters = []FormationCounter{{a.ID, "all", "attack", 10}, {a.ID, "front", "attack", 100}}
	b, err = s.SaveFormation(b.ID, b.FormationInput)
	check(t, err)
	before, err := s.Formation(a.ID)
	check(t, err)
	result, err := s.PreviewFormations(a.ID, b.ID, []int{101, 100, 0, 100, 100})
	check(t, err)
	if result.Left.Slots[0].FinalStats[0] != 95 || result.Left.Slots[6].FinalStats[0] != 0 || result.Right.Slots[1].FinalStats[1] != 0 {
		t.Fatal(result)
	}
	after, err := s.Formation(a.ID)
	check(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("预览修改了模板")
	}
	same, err := s.PreviewFormations(a.ID, a.ID, []int{100, 100, 100, 100, 100})
	check(t, err)
	if same.Left.Slots[6].FinalStats[0] != 113 {
		t.Fatal("同模板误命中克制")
	}
}
