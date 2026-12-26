package game

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"football/internal/cards"
	"football/internal/match"
)

func TestResistance(t *testing.T) {
	for i, want := range []int{0, 0, 0, 50, 200, 300, 300, 0, 300, 0} {
		if defaultResistance(cards.Quality(i)) != want {
			t.Fatal(i)
		}
	}
	db := database(t)
	s := New(db, true)
	check(t, s.RegisterWithLineup("silent-rate", "example-password", "经理人", "测试队", true))
	owner := uint64(1)
	preview, err := s.PreviewContest(owner, "friendly", 0)
	check(t, err)
	check(t, s.SetResistance(201, 0, false))
	started, err := s.StartContest(owner, preview.ID)
	check(t, err)
	v, err := s.Resistance(201)
	check(t, err)
	if v.Default != 200 || v.Rate != 0 || !v.Custom {
		t.Fatal(v)
	}
	check(t, s.SetResistance(201, 1234, false))
	a, _, err := competitionTeam(db, owner)
	check(t, err)
	b, _, err := competitionTeam(db, 0)
	check(t, err)
	raw, err := freezeFixture("friendly", 123, 1, [2]fixtureTeam{a, b})
	check(t, err)
	if !strings.Contains(string(raw), `"resistance":1234`) {
		t.Fatal("未锁定抵抗率")
	}
	check(t, s.SetResistance(201, 0, true))
	v, err = s.Resistance(201)
	check(t, err)
	if v.Rate != 200 || v.Custom {
		t.Fatal(v)
	}
	report, err := playFixture(raw)
	check(t, err)
	replay, err := s.StartContest(owner, preview.ID)
	check(t, err)
	visit, err := s.VisitTeam(2, owner)
	check(t, err)
	if !reflect.DeepEqual(started, replay) {
		t.Fatal("赛后修改影响旧战报")
	}
	var low gameVersion
	check(t, db.Where("quality IN ? AND tombstoned = ?", []int{1, 2, 7}, false).Take(&low).Error)
	if s.SetResistance(low.ID, 500, false) == nil {
		t.Fatal("低品质覆盖应被拒绝")
	}
	for _, data := range []any{visit, preview, started, replay, report, snapshot(t, s, owner)} {
		encoded, err := json.Marshal(data)
		check(t, err)
		if strings.Contains(strings.ToLower(string(encoded)), "resist") {
			t.Fatal("隐藏属性泄漏")
		}
	}
}

func TestLeagueDisciplineIsolation(t *testing.T) {
	db := database(t)
	s := New(db, true)
	var teams [2]fixtureTeam
	for i, name := range []string{"season-left", "season-right"} {
		owner := register(t, s, name)
		team, _, err := competitionTeam(db, owner)
		check(t, err)
		for j := range team.Starters {
			p := &team.Starters[j]
			p.Resistance = 0
			p.Player.Active, p.Player.Skill = true, "冲撞"
			p.Player.SkillRule = match.SkillRule{Trigger: "pass", Cooldown: 5400, RedBP: 10000, Effects: &match.EffectSet{{Kind: "exit", Scope: "enemies"}}}
		}
		teams[i] = team
	}
	var first match.Report
	for round := 1; round <= 2; round++ {
		raw, err := freezeFixture("league", int64(round), 19, teams)
		check(t, err)
		report, err := playFixture(raw)
		check(t, err)
		if len(report.Incidents) != 8 || report.Incidents[7].Kind != "red" {
			t.Fatal(round, report.Incidents)
		}
		if round == 1 {
			first = report
		} else if !reflect.DeepEqual(first, report) {
			t.Fatal("相同种子、首发的下轮比赛不应继承上轮纪律、伤病或冷却")
		}
	}
}
