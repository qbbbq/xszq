package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"football/internal/game"
	"football/internal/match"
)

func TestCrownDrill(t *testing.T) {
	const path = "crown-drill"
	var replay string
	for _, demo := range []bool{true, false} {
		c := newTestClient(t, demo)
		c.call(path, `{}`, "", 401, nil)
		c.token = "invalid"
		c.call(path, `{}`, "", 401, nil)
		for _, name := range []string{"whysss", "ordinary"} {
			c.call("register", fmt.Sprintf(`{"username":%q,"password":"example-password","manager":"coach","club":"city"}`, name), "", 201, nil)
			c.login(name)
			before := c.call("team", "", "", 200, nil)
			for _, body := range []string{` `, `null`, `[]`, `true`, `1`, `""`, `{} {}`, `{} null`, `{"seed":1}`, `{"players":[]}`, `{"owner":1}`, `{"effects":[]}`} {
				c.call(path, body, "", 400, nil)
			}
			c.call(path, `{"padding":"`+strings.Repeat("x", 9000)+`"}`, "", 413, nil)
			for _, tc := range []struct{ contentType, body string }{{"text/plain", "{}"}, {"application/json", ""}, {"", "{}"}} {
				req := httptest.NewRequest(http.MethodPost, "/v1/"+path, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", tc.contentType)
				req.Header.Set("Authorization", "Bearer "+c.token)
				w := httptest.NewRecorder()
				c.router.ServeHTTP(w, req)
				if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("unexpected invalid-request response: %d %v", w.Code, w.Header())
				}
			}
			var r match.Report
			got := c.call(path, `{}`, "", 200, &r)
			if got != c.call(path, `{}`, "", 200, nil) || (replay != "" && got != replay) || before != c.call("team", "", "", 200, nil) {
				t.Fatal("crown drill changed assets or depended on account/demo flag")
			}
			replay = got
			if r.Seed != 2 || r.Clubs != [2]string{"红方训练队", "蓝方训练队"} || strings.Contains(replay, "梅西") {
				t.Fatal("crown drill must use generic training teams")
			}
			for _, text := range []string{"attributes-v1", "试用", "15", "+13", "百分点", "4%", "900", "300"} {
				if !strings.Contains(r.Rules, text) {
					t.Errorf("rules missing %q: %s", text, r.Rules)
				}
			}
			for i, p := range r.Players {
				stats := [5]int{80, 80, 80, 80, 80}
				if i == 6 {
					stats = [5]int{165, 67, 123, 132, 37}
				}
				wantName := fmt.Sprintf("%s队%d号", []string{"红", "蓝"}[i/7], i%7+1)
				if p.ID != 0 || p.Name != wantName || p.Stats != stats || p.Active != (i == 6) || (i != 6 && (p.Skill != "" || p.SkillRule != match.PositionRule("training", p.Position))) {
					t.Fatalf("unexpected crown drill player %d: %+v", i, p)
				}
			}
			p := r.Players[6]
			rule := p.SkillRule
			if p.Skill != "蓝白加冕" || rule.ID != "blue_white_crown" || rule.Effect != "blue_white_crown" || rule.Trigger != "shot" || !rule.Dedicated || rule.Bonus != 0 || rule.OnTargetBonus != 15 || rule.GoalBonus != 13 || rule.Cooldown != 300 || !reflect.DeepEqual(rule.Effects, &match.EffectSet{{Scope: "allies", Kind: "stat", Stat: 0, Percent: 4, Seconds: 900}}) {
				t.Fatalf("unexpected crown drill rule: %+v", rule)
			}
			sim := match.Simulate(r.Clubs, r.Players, r.Seed)
			if !slices.Equal(sim.Events, r.Events) || !slices.Equal(sim.Statuses, r.Statuses) || sim.Score != r.Score || sim.Shots != r.Shots || sim.Saves != r.Saves {
				t.Fatal("crown report is not reproducible")
			}
			first := slices.IndexFunc(r.Events, func(e match.Event) bool { return e.Skill != "" })
			if first < 0 {
				t.Fatal("missing crown skill")
			}
			e := r.Events[first]
			if e.MS/1000 != e.Second || e.Actor != 6 || e.Kind != "shot" || e.Skill != "蓝白加冕" {
				t.Fatal(e)
			}
			for target := range 7 {
				if !slices.ContainsFunc(r.Statuses, func(s match.Status) bool {
					return s.Source == 6 && s.Target == target && s.Start == e.Second && s.End > s.Start && s.End <= s.Start+900 && s.Kind == "stat" && s.Stat == 0 && s.Percent == 4
				}) {
					t.Errorf("missing crown attack effect on player %d", target)
				}
			}
		}
	}
}

func TestDrillsReadActiveProfiles(t *testing.T) {
	c, s := adminFixture(t)
	c.call("register", `{"username":"drills","password":"example-password","manager":"coach","club":"city"}`, "", 201, nil)
	c.login("drills")
	for _, tc := range []struct {
		id   uint64
		slot int
		path string
	}{{105, 6, "crown-drill"}, {301, 1, "red-black-drill"}} {
		p, err := s.CatalogPlayer(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		p.BaseAttributes.Aggression, p.BaseAttributes.Interference, p.BaseAttributes.Tackling = 219, 219, 219
		p.BaseStats[1] = 219
		if _, err = s.UpdateCatalogPlayer(tc.id, p.PlayerFields); err != nil {
			t.Fatal(err)
		}
		var r match.Report
		c.call(tc.path, `{}`, "", 200, &r)
		if r.Players[tc.slot].Stats != [5]int(p.BaseStats) {
			t.Errorf("%s ignored active profile: %v", tc.path, r.Players[tc.slot].Stats)
		}
	}
}

func TestRedBlackDrill(t *testing.T) {
	const path = "red-black-drill"
	c := newTestClient(t, true)
	c.call(path, `{}`, "", 401, nil)
	c.token = "invalid"
	c.call(path, `{}`, "", 401, nil)
	var r match.Report
	var replay string
	for i, name := range []string{"regular", "preview"} {
		c.call("register", fmt.Sprintf(`{"username":%q,"password":"example-password","manager":"coach","club":"city","lineup_a":%t}`, name, i == 1), "", 201, nil)
		c.login(name)
		before := c.call("team", "", "", 200, nil)
		for _, body := range []string{` `, `null`, `[]`, `{} {}`, `{"seed":1}`, `{"players":[]}`} {
			c.call(path, body, "", 400, nil)
		}
		got := c.call(path, `{}`, "", 200, &r)
		if got != c.call(path, `{}`, "", 200, nil) || (i == 1 && got != replay) || before != c.call("team", "", "", 200, nil) {
			t.Fatal("drill changed account state or depended on the requesting team")
		}
		replay = got
	}
	if r.Seed != 2338 || strings.Contains(replay, "马尔蒂尼") || !strings.Contains(r.Rules, "试用") {
		t.Fatalf("seed %d rules %q", r.Seed, r.Rules)
	}
	for i, p := range r.Players {
		want := fmt.Sprintf("%s队%d号", []string{"红", "蓝"}[i/7], i%7+1)
		if p.ID != 0 || p.Name != want || p.Active != (i == 1) || (i != 1 && p.Skill != "") {
			t.Fatalf("unexpected training player: %+v", p)
		}
	}
	sim := match.Simulate(r.Clubs, r.Players, r.Seed)
	if !slices.Equal(sim.Events, r.Events) || !slices.Equal(sim.Statuses, r.Statuses) || sim.Score != r.Score || sim.Shots != r.Shots || sim.Saves != r.Saves {
		t.Fatal("drill is not a replay of the reported match")
	}
	first := slices.IndexFunc(r.Events, func(e match.Event) bool { return e.Skill != "" })
	if first < 0 {
		t.Fatal("no skill recorded")
	}
	e := r.Events[first]
	t.Logf("seed=%d first skill=%s second=%d", r.Seed, e.Skill, e.Second)
	if e.MS/1000 != e.Second || e.Kind != "intercept" || e.Actor != 1 || e.Skill != "红黑之魂" {
		t.Fatalf("unexpected first skill: %+v", e)
	}
	for i := range r.Players {
		if i == 6 || i == 13 {
			if !slices.ContainsFunc(r.Incidents, func(v match.Incident) bool {
				return v.Player == i && v.Second < e.Second && (v.Kind == "red" || v.Kind == "second_yellow")
			}) || slices.ContainsFunc(r.Statuses, func(s match.Status) bool {
				return s.Target == i && s.Start >= e.Second
			}) {
				t.Errorf("player %d must be sent off before activation and receive no new effects", i)
			}
			continue
		}
		if i < 7 {
			for _, stat := range []int{1, 3} {
				if !slices.Contains(r.Statuses, match.Status{Source: 1, Target: i, Start: e.Second, End: min(5400, e.Second+900), Kind: "stat", Stat: stat, Percent: 6}) {
					t.Errorf("missing stat %d for player %d", stat, i)
				}
			}
		} else if !slices.Contains(r.Statuses, match.Status{Source: 1, Target: i, Start: e.Second, End: min(5400, e.Second+300), Kind: "shot_chance", Percent: -8}) {
			t.Errorf("missing suppression for player %d", i)
		}
	}
}

func TestSkillDrill(t *testing.T) {
	c := newTestClient(t, true)
	c.call("skill-drill", `{}`, "", 401, nil)
	c.call("register", `{"username":"coach","password":"example-password","manager":"教练","club":"红队"}`, "", 201, nil)
	c.login("coach")
	for _, body := range []string{`null`, `{"seed":1}`, `{"effects":[]}`} {
		c.call("skill-drill", body, "", 400, nil)
	}
	var before, after game.Snapshot
	c.call("team", "", "", 200, &before)
	var r, replay match.Report
	c.call("skill-drill", `{}`, "", 200, &r)
	c.call("skill-drill", `{}`, "", 200, &replay)
	c.call("team", "", "", 200, &after)
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(r, replay) || r.Clubs[0] == before.Club {
		t.Fatal("演练必须使用固定训练队，不改变玩家资产")
	}
	for _, p := range r.Players {
		if p.ID != 0 || p.Name == "" {
			t.Fatal("演练不可借用真实球员实例")
		}
	}
	seen := map[string]int{}
	for _, s := range r.Statuses {
		if s.Start >= s.End || s.End > 5400 {
			t.Fatal(s)
		}
		seen[s.Kind]++
		if s.Percent > 0 {
			seen["buff"]++
		} else if s.Percent < 0 {
			seen["debuff"]++
		}
	}
	t.Log("演练状态", seen)
	for _, kind := range []string{"buff", "debuff", "stun", "down", "confuse"} {
		if seen[kind] == 0 {
			t.Errorf("演练缺少 %s", kind)
		}
	}
}

func TestPractice(t *testing.T) {
	c := newTestClient(t, true)
	c.call("practice", `{}`, "", 401, nil)
	c.call("register", `{"username":"coach","password":"example-password","manager":"教练","club":"红队","lineup_a":true}`, "", 201, nil)
	c.login("coach")
	c.call("practice", `{"score":[9,0]}`, "", 400, nil)
	var before, after game.Snapshot
	teamJSON := c.call("team", "", "", 200, &before)
	var report struct {
		Clubs   []string
		Players []struct {
			ID       uint64
			Position string
			Stats    [5]int
			Active   bool
		}
		Events []struct {
			Second int
			Kind   string
			Score  [2]int
		}
		Score [2]int
	}
	reportJSON := c.call("practice", `{}`, "", 200, &report)
	if len(report.Clubs) != 2 || report.Clubs[0] != "红队" || len(report.Players) != 14 || len(report.Events) < 40 {
		t.Fatal("练习赛不完整")
	}
	forward := report.Players[6]
	want := before.Lineup.SlotAttributes[6].FinalStats
	if forward.ID != before.Players[0].ID || forward.Position != "FW" || forward.Stats != want || forward.Active {
		t.Fatal("未采用装备和卡片加成后的真实首发")
	}
	for _, response := range []struct {
		body string
		slot int
	}{{teamJSON, 0}, {reportJSON, 6}} {
		var data struct {
			Players []struct {
				Skill string
				Rule  map[string]any `json:"skill_rule"`
			}
		}
		if err := json.Unmarshal([]byte(response.body), &data); err != nil {
			t.Fatal(err)
		}
		p := data.Players[response.slot]
		if p.Skill != "纽卡之子" || p.Rule["id"] != "version_201" || p.Rule["trigger"] != "shot" || p.Rule["cooldown"] != 3000.0 || p.Rule["on_target_bonus"] != 10.0 || p.Rule["goal_bonus"] != 6.0 {
			t.Errorf("slot %d: skill %q rule %v", response.slot, p.Skill, p.Rule)
		}
	}
	last := report.Events[len(report.Events)-1]
	if last.Second != 5400 || last.Kind != "end" || last.Score != report.Score {
		t.Fatal("终场时间或比分不符")
	}
	c.call("team", "", "", 200, &after)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("练习赛不应改写资产")
	}
}
