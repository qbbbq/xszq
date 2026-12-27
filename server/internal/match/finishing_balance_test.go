package match

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"football/internal/attributes"
)

func TestBalancedSaveShape(t *testing.T) {
	if balancedSaveRate(110, 100, 160, 100) != saveRate(110, 100, 160, 100) {
		t.Fatal("ordinary uncapped save changed")
	}
	// For a LV30 +9 keeper the old clamp discarded both power and placement.
	prev := 1.0
	for _, d := range []float64{40, 90, 160, 250} {
		rate := balancedSaveRate(369, 276, d, 124)
		if saveRate(369, 276, d, 124) != .98 || !(rate < prev && rate > .02 && rate < .98) || balancedSaveRate(369, 276, d, 135) >= rate {
			t.Fatalf("zone=%g chance=%g", d, rate)
		}
		if d > 40 && balancedSaveRate(369, 286, d, 124) <= rate {
			t.Fatal("position ignored", d)
		}
		prev = rate
	}
	for _, d := range []float64{40, 90, 160, 250} {
		last := 0.0
		for r := 0; r <= 1000; r++ {
			p := balancedSaveRate(float64(r), 230, d, 123)
			if math.IsNaN(p) || p < .02 || p > .98 || p < last || r > 200 && p == last {
				t.Fatal("non-monotone reaction", r, d, p, last)
			}
			last = p
		}
	}
	if balancedSaveRate(0, 0, 250, 1000) != .02 {
		t.Fatal("lost lower bound")
	}
}

func TestBalancedSaveReplay(t *testing.T) {
	p := detailedLineup()
	for i := range p {
		p[i].Attributes = attributes.Uniform([5]int{250, 200, 210, 214, 348})
		p[i].Stats = p[i].Attributes.Summary()
		p[i].Active = false
	}
	play := func(trace *defenseTrace) Report {
		return simulateFixture(clubs, p, 42, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: trace}, fixtureOptions{progressive: true, runs: true, balancedSaves: true})
	}
	r := SimulateWithFinishing(clubs, p, 42, nil, ConflictPolicy{}, [2]SetPieces{})
	if !reflect.DeepEqual(r, play(&defenseTrace{})) {
		t.Fatal("V4 replay changed")
	}
	checkTrace(t, r)
	r.Motion = nil
	if !reflect.DeepEqual(r, play(nil)) {
		t.Fatal("motion capture affected saves")
	}
}

// A single match can produce the same outcome on both curves. Compare the
// actual first roll for independent shots, including rolls between the curves.
func TestOrdinarySaveRollByModel(t *testing.T) {
	var distinct int
	for seed := uint64(0); seed < 128; seed++ {
		roll := rand.New(rand.NewPCG(seed, 7)).Float64()
		old := saveRate(369, 276, 250, 124)
		current := balancedSaveRate(369, 276, 250, 124)
		if roll >= current && roll < old {
			distinct++
		}
		for _, v4 := range []bool{false, true} {
			s := drill()
			s.rng = rand.New(rand.NewPCG(seed, 7))
			s.balancedSaves = v4
			s.limit = 0
			want := roll < old
			if v4 {
				want = roll < current
			}
			got := s.trySave(6, 7, 4, 0, ability{reaction: 369, position: 276, handling: 240}, 124, 230, false, false, "")
			if got != want {
				t.Fatalf("seed=%d v4=%v got=%v want=%v", seed, v4, got, want)
			}
		}
	}
	if distinct == 0 {
		t.Fatal("no roll separated the models")
	}
}

func TestBalancedDirectSaveAtContact(t *testing.T) {
	s := drill()
	s.balancedSaves = true
	s.Players[6].Active = true
	s.Players[6].SkillRule.OnTargetBonus = 100
	s.Players[6].SkillRule.GoalBonus = 100
	s.Players[7].Active = true
	s.Players[7].SkillRule.DirectSave = 100
	s.shootBall(s.effective(6), "", false, 0)
	shot, save := s.Events[0], s.Events[1]
	if shot.Kind != "shot" || save.Kind != "save" || !save.DirectSave || save.MS <= shot.MS || save.Ball[0] > save.Positions[7][0] || shot.Aim[0] != 1000 || shot.Speed != 79 || s.Saves[1] != 1 {
		t.Fatal(shot, save)
	}
}
