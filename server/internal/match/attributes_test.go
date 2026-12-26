package match

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"football/internal/attributes"
)

func TestAttributeMath(t *testing.T) {
	for _, c := range [][3]float64{{2, 1, 16. / 17}, {0, 0, .5}, {-1, 2, .02}, {1e300, 0, .98}, {2e300, 1e300, 16. / 17}} {
		if math.Abs(P(c[0], c[1])-c[2]) > 1e-12 {
			t.Fatal(c)
		}
	}
	for i, want := range []float64{1, .9, .975, .85} {
		if got := fatigue(150, i/2, (i%2)*halfMS); math.Abs(got-want) > 1e-12 {
			t.Fatal(i, got)
		}
	}
	if saveRate(100, 0, 40, 100) != saveRate(100, 400, 40, 100) || math.Abs(saveRate(110, 100, 160, 100)-saveRate(100, 100, 160, 100)-.03) > 1e-10 {
		t.Fatal("keeper formula")
	}
	if passRate(150, 25) != .75 || math.Abs(passRate(150, 35)-.625) > 1e-10 {
		t.Fatal("passing")
	}
}

func detailedLineup() [14]Player {
	p := lineup()
	for i := range p {
		p[i].Attributes = attributes.Uniform(p[i].Stats)
		p[i].Resistance = 10000
		p[i].Active = true
	}
	return p
}

func TestAttributeReplay(t *testing.T) {
	old := Simulate(clubs, lineup(), 12)
	b, _ := json.Marshal(old)
	if bytes.Contains(b, []byte(`"attributes"`)) || bytes.Contains(b, []byte(`"ms"`)) {
		t.Fatal("legacy fields")
	}
	p := detailedLineup()
	r := Simulate(clubs, p, 12)
	if !reflect.DeepEqual(r, Simulate(clubs, p, 12)) {
		t.Fatal("seed")
	}
	b, err := json.Marshal(r)
	t.Log(len(b), len(r.Events), r.Score, r.Shots, r.Saves)
	if err != nil || len(b) > 1500000 || bytes.Contains(b, []byte("resistance")) || r.Players[0].Resistance != 0 {
		t.Fatal("wire format", err)
	}
	counts := map[string]int{}
	prev := r.Events[0]
	for _, e := range r.Events {
		counts[e.Kind]++
		if e.Skill != "" {
			counts["skill"]++
		}
		if e.MS < prev.MS || e.Second != e.MS/1000 {
			t.Fatal("clock", e)
		}
		for j, pos := range e.Positions {
			if math.Sqrt(laneDistance(pos, prev.Positions[j], prev.Positions[j]))/100 > 5.6*float64(e.MS-prev.MS)/1000+.1 {
				t.Fatal("teleport", j, prev, e)
			}
		}
		if e.Kind == "halftime" && e.MS != halfMS {
			t.Fatal(e)
		}
		prev = e
	}
	t.Log(counts)
	for _, kind := range []string{"halftime", "end", "pass_start", "pass", "intercept", "skill", "shot", "save", "foul", "throw_in"} {
		if counts[kind] == 0 {
			t.Error(kind)
		}
	}
	if prev.MS != 2*halfMS || prev.Kind != "end" {
		t.Fatal(prev)
	}
}

func TestRestartOrder(t *testing.T) {
	s := simulation{game: &game{Report: Report{Players: detailedLineup()}}}
	s.plans[1] = SetPieces{Penalty: [2]uint64{13, 11}, Direct: [2]uint64{13, 11}, Indirect: 11, LeftCorner: 11, RightCorner: 10, ThrowIn: 11}
	s.out[12] = true
	for _, kind := range []string{"penalty", "direct_free_kick", "indirect_free_kick", "corner", "throw_in", "goal_kick"} {
		want := 10
		if kind == "goal_kick" {
			want = 7
		}
		if got := s.taker(1, kind, true); got != want {
			t.Error(kind, got)
		}
	}
	s.startEffect(10, 10, Effect{Scope: "self", Kind: "freeze", Seconds: 30})
	if s.taker(1, "penalty", true) == 10 || s.taker(1, "corner", false) != 9 {
		t.Fatal("unavailable")
	}
	for i := 7; i < 14; i++ {
		s.out[i] = true
	}
	if s.taker(1, "penalty", true) != -1 {
		t.Fatal("no taker")
	}
}

func TestAttributeReplayBudget(t *testing.T) {
	for _, levels := range [][2]int{{150, 150}, {300, 100}, {400, 400}} {
		p := detailedLineup()
		for i := range p {
			n := levels[i/7]
			p[i].Stats = [5]int{n, n, n, n, n}
			p[i].Attributes = attributes.Uniform(p[i].Stats)
		}
		r := SimulateWithSetPieces(clubs, p, 23, nil, ConflictPolicy{}, [2]SetPieces{{Penalty: [2]uint64{7}, CornerPlan: "near"}, {CornerPlan: "short"}})
		b, err := json.Marshal(r)
		if err != nil || len(b) > 1500000 {
			t.Fatal(levels, len(b), err)
		}
		counts := map[string]int{}
		for _, e := range r.Events {
			counts[e.Kind]++
			if e.Kind == "save" && e.Detail == "spill" {
				counts["spill"]++
			}
		}
		if counts["goal"] != r.Score[0]+r.Score[1] || counts["shot"] != r.Shots[0]+r.Shots[1] || counts["save"] != r.Saves[0]+r.Saves[1] {
			t.Fatal("scoreboard", levels)
		}
		t.Log(levels, len(b), r.Score, r.Shots, r.Saves, counts)
	}
}
