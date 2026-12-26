package match

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

func testBond(kind string, version uint64) BondSkill {
	return BondSkill{Kind: kind, Name: "test-" + kind, Target: version, Chance: 10000, Percent: 25, Duration: 3, Cooldown: 5, Limit: 2}
}

func TestBondGeniusDuel(t *testing.T) {
	s := drill()
	s.Players[6].VersionID = 103
	s.Players[6].Bonds = []BondSkill{testBond("genius", 103)}
	s.duel()
	if len(s.Events) != 0 {
		t.Fatal("no opponent in range")
	}
	s.pos[8] = s.ball.add(point{1, 0})
	s.Players[8].Attributes.Aggression = 400
	s.Players[8].Active = true
	s.Players[8].SkillRule.DirectChance = 100
	before := s.pressured(6)
	s.duel()
	if len(s.Events) < 2 || s.Events[0].Kind != "bond" || s.Events[0].Skill != "test-genius" || s.Events[1].Kind != "intercept" {
		t.Fatalf("expected pre-contest activation even on a lost duel: %+v", s.Events)
	}
	v := s.effective(6)
	if v.speed != 100 || v.ball != 100 || v.shoot != 80 || v.pass != 80 || s.ready[6] != 0 {
		t.Fatal("wrong traits or native cooldown", v, s.ready[6])
	}
	if got := s.pressured(6); got.pass <= before.pass || got.pass >= v.pass {
		t.Fatal("nearby pressure was not partially reduced", before, got)
	}
	s.pos[8] = point{}
	if s.pressured(6).pass != v.pass {
		t.Fatal("distant defender interfered")
	}
	s.ms = 3000
	if v := s.effective(6); v.speed != v.shoot || v.ball != v.pass {
		t.Fatal("genius persisted past expiry", v)
	}
}

func TestBondKingShot(t *testing.T) {
	for _, tc := range []struct {
		score [2]int
		want  int
	}{{[2]int{}, 25}, {[2]int{1, 0}, 25}, {[2]int{0, 1}, 50}} {
		s := drill()
		s.Score = tc.score
		s.ms, s.second = 1234, 1
		s.Players[6].VersionID = 104
		s.Players[6].Bonds = []BondSkill{testBond("king", 104)}
		s.Players[6].Active = true
		s.shootBall(s.pressured(6), "", false, 0)
		r := s.replay()
		if len(r.Statuses) != 1 || r.Statuses[0].Percent != tc.want || r.StatusMS[0] != [2]int{1234, 4234} {
			t.Fatal(tc.score, r.Statuses, r.StatusMS)
		}
		b, shot := r.Events[0], r.Events[1]
		if b.Kind != "bond" || b.Detail != "king" || b.MS != shot.MS || b.UntilMS != 4234 || shot.Kind != "shot" || shot.Skill != s.Players[6].Skill || s.ready[6] != 301234 {
			t.Fatal("native shot skill or replay changed", b, shot, s.ready[6])
		}
	}
}

func TestBondKingCurrentShot(t *testing.T) {
	shot := func(seed uint64, chance int, shoot float64) Event {
		s := drill()
		s.rng = rand.New(rand.NewPCG(seed, 7))
		s.Score[1] = 1
		if chance > 0 {
			king := testBond("king", 104)
			king.Chance = chance
			s.Players[6].VersionID, s.Players[6].Bonds = 104, []BondSkill{king}
		}
		v := s.effective(6)
		v.shoot = shoot
		s.shootBall(v, "", false, 0)
		for _, e := range s.Events {
			if e.Kind == "shot" {
				return e
			}
		}
		t.Fatal("missing shot")
		return Event{}
	}
	changed := false
	for seed := range uint64(32) {
		plain := shot(seed, 0, 80)
		if shot(seed, 1, 80) != plain {
			t.Fatal("failed cast changed the shot sequence", seed)
		}
		got := shot(seed, 10000, 80)
		if got != shot(seed, 0, 120) {
			t.Fatal("trailing bonus not applied at release", seed)
		}
		changed = changed || got != plain
	}
	if !changed {
		t.Fatal("king had no effect on placement")
	}
}

func TestBondDuoSharedBudget(t *testing.T) {
	s := drill()
	s.Players[4].VersionID, s.Players[6].VersionID = 103, 104
	duo := testBond("duo", 103)
	duo.Partner, duo.Cooldown, duo.Limit = 104, 2, 2
	s.Players[4].Bonds = []BondSkill{duo, testBond("genius", 103)}
	s.Players[6].Bonds = []BondSkill{testBond("king", 104)}
	s.ms = 321
	s.triggerBond(6, "king")
	if len(s.Events) != 2 || s.Events[1].Detail != "duo" || s.Events[1].Actor != 6 || s.Events[1].Target != 4 {
		t.Fatal("reverse trigger", s.Events)
	}
	if v := s.effective(4); math.Abs(v.shoot/v.pass-1.25) > 1e-8 || v.speed != v.shoot || v.free != v.shoot {
		t.Fatal("partner did not receive attack", v)
	}
	s.ms = 2320
	s.triggerBond(4, "genius")
	if len(s.Events) != 3 || s.Events[2].Detail != "genius" {
		t.Fatal("directions must share duo cooldown only", s.Events)
	}
	s.ms = 5320
	s.triggerBond(6, "king")
	if len(s.Events) != 3 || s.effective(4).shoot != s.effective(4).pass {
		t.Fatal("cooldown or expiry", s.Events)
	}
	s.ms = 7320
	s.triggerBond(4, "genius")
	s.ms = 12320
	s.triggerBond(6, "king")
	s.ms = 17320
	s.triggerBond(6, "king")
	if len(s.Events) != 6 || s.Events[4].Actor != 4 || s.Events[4].Target != 6 || s.Events[4].Detail != "duo" || s.Events[5].Detail != "king" {
		t.Fatal("wrong direction, limit or recursion", s.Events)
	}
}

func TestBondMissingOrOffField(t *testing.T) {
	for _, partner := range []int{4, 11} {
		s := drill()
		s.Players[partner].VersionID, s.Players[6].VersionID = 103, 104
		s.out[4] = true
		duo := testBond("duo", 104)
		duo.Partner = 103
		s.Players[6].Bonds = []BondSkill{duo, testBond("king", 104), testBond("genius", 103)}
		s.triggerBond(6, "genius")
		s.triggerBond(6, "king")
		if len(s.Events) != 1 || s.Events[0].Detail != "king" {
			t.Fatal("wrong version, dismissed or opposing partner", s.Events)
		}
	}
}

func TestBondDuoEndsOnDismissal(t *testing.T) {
	for _, dismissed := range []int{4, 6} {
		s := drill()
		s.Players[4].VersionID, s.Players[6].VersionID = 103, 104
		duo := testBond("duo", 103)
		duo.Partner = 104
		s.Players[4].Bonds = []BondSkill{duo}
		s.Players[6].Bonds = []BondSkill{testBond("king", 104)}
		s.triggerBond(6, "king")
		s.ms = 500
		s.incident(dismissed, "yellow")
		if s.effective(4).shoot <= s.effective(4).pass {
			t.Fatal("yellow card ended the link")
		}
		s.ms, s.second = 1234, 1
		s.incident(dismissed, "second_yellow")
		r := s.replay()
		if s.effective(4).shoot != s.effective(4).pass || r.StatusMS[1][1] != s.ms || r.Events[1].UntilMS != s.ms || r.StatusMS[0][1] != 3000 {
			t.Fatal("only the link should end at dismissal", dismissed, r.StatusMS)
		}
	}
}

func TestBondReplay(t *testing.T) {
	p := detailedLineup()
	for i := 1; i < 7; i++ {
		p[i].VersionID = uint64(100 + i)
		p[i].Bonds = []BondSkill{testBond("genius", p[i].VersionID), testBond("king", p[i].VersionID)}
	}
	duo := testBond("duo", 104)
	duo.Partner = 106
	p[4].Bonds = append(p[4].Bonds, duo)
	r := Simulate(clubs, p, 12)
	if !reflect.DeepEqual(r, Simulate(clubs, p, 12)) {
		t.Fatal("bond state leaked across matches")
	}
	for i := range r.Players {
		r.Players[i].VersionID, r.Players[i].Bonds = 0, nil
	}
	b, err := json.Marshal(r)
	var replay Report
	if err != nil || json.Unmarshal(b, &replay) != nil || !reflect.DeepEqual(r, replay) {
		t.Fatal("replay requires private kickoff settings", err)
	}
	seen := map[string]bool{}
	for _, e := range replay.Events {
		if e.Kind == "bond" {
			seen[e.Detail] = true
			if e.Second != e.MS/1000 || e.UntilMS <= e.MS || e.UntilMS > 2*halfMS || e.Skill == "" {
				t.Fatal(e)
			}
		}
	}
	if !seen["genius"] || !seen["king"] || !seen["duo"] {
		t.Fatal(seen)
	}
}
