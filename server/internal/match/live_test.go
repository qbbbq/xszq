package match

import (
	"encoding/json"
	"testing"
)

func TestLiveCooldown(t *testing.T) {
	if EffectiveCooldown(3000, 600) != 2700 || EffectiveCooldown(3000, 180) != 2820 {
		t.Fatal("装备冷却")
	}
	var g game
	g.Players[6] = Player{Active: true, Skill: "射门", SkillRule: SkillRule{Trigger: "shot", Cooldown: 100, Live: &LiveSkill{Chance: 10000, Injury: 10000, Loss: 30, Target: "keeper"}}}
	for _, s := range []int{0, 2699, 2700, 5399, 5400} {
		g.second = s
		_, skill := g.bonus(6, "shot")
		if (skill != "") != (s == 0 || s == 2700) {
			t.Fatal(s, skill)
		}
		if skill != "" {
			g.record("shot", 6, 7, [2]int{}, skill)
		}
	}
	if len(g.Statuses) != 2 || g.Statuses[1].End != 5400 || g.Statuses[1].Stat != 4 || g.Statuses[1].Percent != -30 {
		t.Fatal(g.Statuses)
	}
}

func TestLiveExit(t *testing.T) {
	var g game
	g.Players[1].SkillRule = SkillRule{RedBP: 10000, Live: &LiveSkill{Exit: 10000, Down: 10000, Duration: 180, Target: "random"}}
	g.record("intercept", 1, 9, [2]int{}, "铲断")
	if len(g.Incidents) != 2 || g.Incidents[0].Player < 7 || !g.out[1] || len(g.Statuses) != 0 {
		t.Fatal(g.Incidents)
	}
}

func TestInjuryRollReplay(t *testing.T) {
	s := drill()
	s.ms, s.second = 1990, 1
	s.Players[8].Resistance = 0
	rule := SkillRule{Live: &LiveSkill{Target: "opponent", Injury: 10000, Loss: 15, InjuryRollSeconds: 3, Duration: 180}}
	s.Players[6].SkillRule = rule
	s.activate(6, 8, rule)
	p := s.pos[8]
	s.move(2999, s.ball, -1)
	if s.can(8) || s.pos[8] != p {
		t.Fatal("injured player moved before roll ended")
	}
	s.move(1, s.ball, -1)
	if !s.can(8) || s.pos[8] != p {
		t.Fatal("roll must expire at exactly 4990 ms")
	}
	data, err := json.Marshal(s.replay())
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if live := report.Players[6].SkillRule.Live; live == nil || live.InjuryRollSeconds != 3 {
		t.Fatal(live)
	}
	if len(report.Statuses) != 6 || len(report.StatusMS) != 6 {
		t.Fatal(report.Statuses, report.StatusMS)
	}
	for i, status := range report.Statuses {
		want := Status{Source: 6, Target: 8, Start: 1, End: 5400, Kind: "injury", Stat: i, Percent: -15}
		interval := [2]int{1990, 5400000}
		if i == 5 {
			want = Status{Source: 6, Target: 8, Start: 1, End: 4, Kind: "down"}
			interval = [2]int{1990, 4990}
		}
		if status != want || report.StatusMS[i] != interval {
			t.Fatal(status, report.StatusMS[i])
		}
	}
}

func TestInjuryRollContact(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		roll, down, resist, guard int
		injured                   bool
		wantDown                  int
	}{
		{"legacy injury", 0, 0, 0, 0, true, 0},
		{"legacy with down", 0, 10000, 0, 0, true, 180},
		{"simultaneous", 5, 10000, 0, 0, true, 5},
		{"resisted", 5, 10000, 10000, 0, false, 0},
		{"protected", 5, 0, 0, 100, false, 0},
		{"ordinary down", 5, 10000, 0, 100, false, 180},
		{"full time", 5400, 0, 0, 0, true, 5300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := game{second: 100, contestGuard: 8}
			g.Players[7].Resistance = tc.resist
			g.Players[7].SkillRule.Protection = &DribbleProtection{Injury: tc.guard}
			r := LiveSkill{Target: "keeper", Injury: 10000, Loss: 20, Down: tc.down, Duration: 180, InjuryRollSeconds: tc.roll}
			g.activate(6, 7, SkillRule{Live: &r, YellowBP: 10000})
			if g.yellow[6] != (tc.injured || tc.wantDown > 0) {
				t.Fatal(g.Incidents)
			}
			var injured bool
			var down int
			for _, status := range g.Statuses {
				switch status.Kind {
				case "injury":
					injured = true
				case "down":
					down += status.End - status.Start
				}
			}
			if injured != tc.injured || down != tc.wantDown {
				t.Fatal(g.Statuses)
			}
		})
	}
}

func TestInjuryRollPreservesDraws(t *testing.T) {
	r := LiveSkill{Target: "random", Count: 7, Injury: 10000, Loss: 20, Down: 3500, Duration: 180}
	var old, configured game
	old.resolveContact(6, 7, r, &activation{})
	r.InjuryRollSeconds = 4
	configured.resolveContact(6, 7, r, &activation{})
	if old.contact.Uint64() != configured.contact.Uint64() || old.checks.Uint64() != configured.checks.Uint64() {
		t.Fatal("roll changed the independent contact or resistance sequence")
	}
}
