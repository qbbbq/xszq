package match

import (
	"encoding/json"
	"football/internal/attributes"
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestSkillShotImpact(t *testing.T) {
	for _, tc := range []struct {
		raw, name string
		impact    float64
	}{
		{`{"id":"version_105","shot_impact":100}`, "改名重炮", 60},
		{`{"id":"version_1000236","shot_impact":130}`, "普通射门", 78},
		{`{"id":"version_1000236","shot_impact":130}`, "", 60},
		{`{"id":"version_105"}`, "历史重炮", 78},
		{`{"id":"version_1000236"}`, "历史改名", 60},
		{`{"id":"legacy_cannon"}`, "射门", 78},
		{`{"id":"custom_9010"}`, "重炮", 60},
	} {
		var rule SkillRule
		if err := json.Unmarshal([]byte(tc.raw), &rule); err != nil {
			t.Fatal(err)
		}
		for seed := uint64(0); seed < 24; seed++ {
			s := drill()
			s.limit = 0
			s.buildUntil = 1 // Skip the unrelated regroup roll on possession change.
			s.Players[6].Skill, s.Players[6].SkillRule = tc.name, rule
			s.rng = rand.New(rand.NewPCG(seed, 7))
			roll := rand.New(rand.NewPCG(seed, 7))
			roll.Float64() // Guaranteed save, followed by the handling roll.
			want := roll.Float64() < P(60, tc.impact)
			if !s.trySave(6, 7, 1, -100, ability{handling: 60}, 80, 100, false, false, tc.name) || (s.Events[0].Detail == "held") != want {
				t.Errorf("%s %q seed %d: expected held=%t", tc.raw, tc.name, seed, want)
				break
			}
		}
	}
}

func TestSkillIndividualAttributes(t *testing.T) {
	s := simulation{game: &game{precise: true}}
	s.Players[1].Attributes = attributes.Uniform([5]int{100, 100, 100, 100, 100})
	for i := 0; i < 15; i++ {
		s.startEffect(1, 1, Effect{Scope: "self", Kind: "attribute", Stat: i, Percent: i + 1, Seconds: 3600})
	}
	s.startEffect(1, 1, Effect{Scope: "self", Kind: "stat", Percent: 10, Seconds: 10})
	s.startEffect(8, 1, Effect{Scope: "opponent", Kind: "attribute", Stat: 1, Percent: -25, Seconds: 10})
	want := ability{111, 87, 113, 104, 105, 106, 107, 108, 109, 110, 112, 113, 114, 115}
	if got := s.effective(1); got != want || len(s.Statuses) != 17 {
		t.Fatalf("independent buffs/debuffs and legacy group: %+v, statuses %d", got, len(s.Statuses))
	}
	s.ms = 10000
	if got := s.effective(1); got.shoot != 102*fatigue(111, 0, s.ms) {
		t.Fatal("stamina or expiry", got)
	}
	s.startEffect(1, 1, Effect{Scope: "self", Kind: "attribute", Stat: 1, Percent: -100, Seconds: 60})
	if got := s.effective(1); got.shoot != 0 || got.speed != 101*fatigue(111, 0, s.ms) {
		t.Fatal("replacement changed other attributes", got)
	}
}

func TestSkillInactiveCustomMarking(t *testing.T) {
	players := detailedLineup()
	p := &players[1]
	p.Active, p.Skill, p.SkillRule = false, "无球盯防", SkillRule{}
	want := Simulate(clubs, players, 12)
	p.SkillRule = SkillRule{ID: "custom_9010", Trigger: "mark", Play: PlayRule{Mode: "offball", Radius: 500}, Live: &LiveSkill{Chance: 10000}}
	got := Simulate(clubs, players, 12)
	if !reflect.DeepEqual(got.Events, want.Events) || !reflect.DeepEqual(got.Motion, want.Motion) {
		t.Fatal("inactive skill changed match movement")
	}
}
