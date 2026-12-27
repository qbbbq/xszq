package match

import (
	"reflect"
	"testing"
)

func TestRunsBalance(t *testing.T) {
	checkBalance(t, func(c [2]string, p [14]Player, seed uint32) Report {
		return SimulateWithRuns(c, p, seed, nil, ConflictPolicy{}, [2]SetPieces{})
	})
}
func TestRunsReplay(t *testing.T) {
	play := func(trace *defenseTrace) Report {
		return simulateFixture(clubs, detailedLineup(), 42, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: trace}, fixtureOptions{progressive: true, runs: true})
	}
	a := play(&defenseTrace{})
	checkTrace(t, a)
	if !reflect.DeepEqual(a, play(&defenseTrace{})) {
		t.Fatal("non-repeatable replay")
	}
	a.Motion = nil
	if !reflect.DeepEqual(a, play(nil)) {
		t.Fatal("animation changed match facts")
	}
}
func TestRunsAttributes(t *testing.T) {
	lo := ability{mind: 40, position: 40, reaction: 40, pass: 40}
	hi := ability{mind: 240, position: 240, reaction: 240, pass: 240}
	for _, team := range []int{0, 1} {
		s := drill()
		i := team*7 + 6
		k := 7 - team*7
		dir := float64(1 - 2*team)
		at := func(d, y float64) point { return point{30 + dir*d, y} }
		s.owner = team*7 + 3
		s.last = s.owner
		s.ball = at(3, 25)
		s.smart[i] = true
		s.Players[i].Position = "FW"
		s.pos[i] = at(14.5, 20)
		s.pos[k] = at(29, 20)
		for j := k + 1; j < k+7; j++ {
			s.pos[j] = at(15, 20)
		}
		line := s.offsideLine(team)
		if line != 15 {
			t.Fatal(line)
		}
		a, _ := s.supportRun(i, at(20, 20), 1, line, lo)
		b, _ := s.supportRun(i, at(20, 20), 1, line, hi)
		if dir*(b.x-a.x) <= 0 || dir*(b.x-30) >= line {
			t.Fatal(a, b)
		}
		s.next = 1000
		early, _ := s.supportRun(i, at(20, 20), 1, line, hi)
		s.next = 0
		s.ball = at(-2, 25)
		far, _ := s.supportRun(i, at(20, 20), 1, line, hi)
		if early != at(20, 20) || far != early {
			t.Fatal("unexpected permanent line tracking", early, far)
		}
		s.ball = at(3, 25)
		s.trackOffside(s.owner, "")
		if s.offside[i] {
			t.Fatal("onside")
		}
		aim := s.leadRun(i, s.pos[i], hi)
		if dir*(aim.x-30) <= line {
			t.Fatal("no through ball", aim)
		}
		s.pos[i] = aim
		if s.offside[i] {
			t.Fatal("late run changed release flag")
		}
		s.trackOffside(s.owner, "")
		if !s.offside[i] || s.leadRun(i, aim, hi) != aim {
			t.Fatal("illegal early run")
		}
		s.Players[i].Position = "MF"
		s.home[i] = at(-3, 33)
		a, _ = s.supportRun(i, s.home[i], .75, line, lo)
		b, _ = s.supportRun(i, s.home[i], .75, line, hi)
		if b.y <= a.y || dir*(b.x-a.x) <= 0 {
			t.Fatal("wide", a, b)
		}
		s.home[i] = at(-3, 20)
		a, _ = s.supportRun(i, s.home[i], .75, line, lo)
		b, _ = s.supportRun(i, s.home[i], .75, line, hi)
		if b.dist(at(-2, 18)) >= a.dist(at(-2, 18)) {
			t.Fatal("outlet", a, b)
		}
		s.ball = at(21, 22)
		base := at(28.8, 20)
		a, pa := s.closeAngle(k, base, lo)
		b, pb := s.closeAngle(k, base, hi)
		if pb <= pa || b.dist(s.ball) >= a.dist(s.ball) {
			t.Fatal("keeper", a, b)
		}
		t.Logf("side=%d keeper depth %.2f vs %.2f m, pace %.3f vs %.3f", team, dir*(goal(team).x-a.x), dir*(goal(team).x-b.x), pa, pb)
		s.pos[k+1] = at(24, 22)
		if p, _ := s.closeAngle(k, base, hi); p != base {
			t.Fatal("covered keeper", p)
		}
	}
}
func TestRunsCover(t *testing.T) {
	s := drill()
	s.defense = &defenseUnit{}
	s.Players[8].Position = "DF"
	s.home[8] = point{49, 20}
	s.pos[8] = s.home[8]
	s.pos[5] = point{48, 20}
	s.velocity[5] = point{0, 6}
	s.ball = point{42, 20}
	v := defenseView{s: s, first: 7, dir: 1, net: goal(0), ball: s.ball, values: &[14]ability{}}
	v.available[5] = true
	v.values[8] = ability{mind: 220, pressure: 180}
	old := v.zone(8)
	s.runs = true
	newJob := v.zone(8)
	if newJob.target != 5 || newJob.to.y <= old.to.y || newJob.to.y > 22 {
		t.Fatal(old, newJob)
	}
}
