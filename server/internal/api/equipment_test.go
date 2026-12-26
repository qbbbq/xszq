package api

import (
	"encoding/json"
	"fmt"
	"football/internal/game"
	"slices"
	"strings"
	"testing"
)

func TestLineupAPlayerJSON(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"a","password":"example-password","manager":"coach","club":"city","lineup_a":true}`, "", 201, nil)
	c.login("a")
	var team struct {
		Players   []json.RawMessage
		Equipment []json.RawMessage
	}
	c.call("team", "", "", 200, &team)
	if len(team.Players) != 11 || len(team.Equipment) != 3 {
		t.Fatalf("got %d players and %d items", len(team.Players), len(team.Equipment))
	}
	t.Logf("player: %s, equipment: %s", team.Players[0], team.Equipment)
	rows, err := game.UnifiedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for i := range team.Players {
		index := slices.IndexFunc(rows, func(r game.UnifiedSourceRecord) bool { return r.VersionID == uint64(201+i) })
		if index < 0 {
			t.Fatal("missing A version", i)
		}
		row := rows[index]
		var p struct {
			Rating               int
			Level                json.RawMessage
			VersionID            uint64 `json:"version_id"`
			Country, Club, Skill string
			SkillLevel           int   `json:"skill_level"`
			Active               *bool `json:"skill_active"`
			Base                 []int `json:"base_stats"`
			Gear                 []int `json:"gear_bonus"`
			Card                 []int `json:"card_bonus"`
			Stats                []int
		}
		if err := json.Unmarshal(team.Players[i], &p); err != nil {
			t.Fatal(err)
		}
		if p.VersionID != row.VersionID || p.Rating != row.Rating || string(p.Level) != "null" || p.Country != row.Country || p.Club != row.Club || p.Skill != row.Skill || row.SkillLevel == nil || p.SkillLevel != *row.SkillLevel || p.Active == nil || *p.Active || !slices.Equal(p.Base, row.BaseStats) {
			t.Fatalf("bad profile: %s", team.Players[i])
		}
		if len(p.Base) != 5 || len(p.Gear) != 5 || len(p.Card) != 5 || len(p.Stats) != 5 {
			t.Fatalf("bad dimensions: %s", team.Players[i])
		}
		for j, base := range p.Base {
			if base <= 0 || p.Stats[j] != base+p.Gear[j]+p.Card[j] {
				t.Fatalf("bad stats: %s", team.Players[i])
			}
		}
		if i == 0 && (p.Country != "英格兰" || p.Skill != "纽卡之子" || p.SkillLevel != 9 || !slices.Equal(p.Stats, []int{151, 51, 107, 115, 34})) {
			t.Fatalf("unexpected Shearer: %s", team.Players[i])
		}
	}
	for i, kind := range []string{"boots", "gloves", "medal"} {
		var item struct {
			ID         int
			Kind, Name string
			Bonus      []int
			Player     json.RawMessage `json:"player_id"`
		}
		if err := json.Unmarshal(team.Equipment[i], &item); err != nil {
			t.Fatal(err)
		}
		if item.ID == 0 || item.Kind != kind || item.Name == "" || len(item.Bonus) != 5 || string(item.Player) != []string{"1", "null", "null"}[i] {
			t.Fatalf("bad item: %s", team.Equipment[i])
		}
	}
}

func TestGrowthActionJSON(t *testing.T) {
	c, s := adminFixture(t)
	p, id := walletPlayerAccount(t, c.router, s, "growth", "coach", "club")
	for _, item := range []int{103, 107, 108, 109} {
		if _, err := s.AdminGrantItem(id, "admin", fmt.Sprint(item), item, 2); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{
		`{"kind":"enhance_gear","gear_id":1,"item":105}`,
		`{"kind":"use_exp","player_id":1,"item":103,"expected_level":1,"film":false}`,
		`{"kind":"open_all","nice_count":2}`,
		`{"kind":"open_all","nice_count":2,"legend_count":null}`,
		`{"kind":"open_all","nice_count":2,"legend_count":2,"legend_count":2}`,
		`{"kind":"redeem_choice","item":109}`,
		`{"kind":"redeem_random","item":109,"version_id":0}`,
		`{"kind":"open_pack","item":107,"Item":108}`,
		`{"kind":"open_pack","item":109}`,
	} {
		p.call("actions", bad, "bad", 400, nil)
	}
	p.call("actions", `{"kind":"redeem_random","item":109}`, "short", 409, nil)
	for i, body := range []string{
		`{"kind":"use_exp","player_id":1,"item":103,"expected_level":1}`,
		`{"kind":"open_pack","item":107}`,
		`{"kind":"open_all","nice_count":1,"legend_count":2}`,
	} {
		key := fmt.Sprint(i)
		var r game.Result
		first := p.call("actions", body, key, 200, &r)
		if !r.Success || !r.MaterialConsumed || p.call("actions", body, key, 200, nil) != first {
			t.Fatal(first)
		}
		if i != 0 && r.Rewards == nil {
			t.Fatal(first)
		}
	}
	var team game.Snapshot
	p.call("team", "", "", 200, &team)
	if team.Players[0].GrowthLevel != 2 || team.Players[0].Experience != 1000 || team.Items[6].Available != 0 || team.Items[7].Available != 0 || team.Items[8].Available != 2 || team.GearEnhancementChances != [9]int{10000, 9000, 8000, 7000, 6000, 5000, 4000, 3000, 2000} {
		t.Fatal(team.Items)
	}
}

func TestGearActionJSON(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"a","password":"example-password","manager":"coach","club":"city"}`, "", 201, nil)
	c.login("a")
	for _, kind := range []string{"wear_gear", "remove_gear"} {
		body := fmt.Sprintf(`{"kind":%q,"player_id":2,"gear_id":1}`, kind)
		for _, extra := range []string{`"card_id":0`, `"material_id":null`, `"film":false`, `"expected_level":0`, `"starter_id":0`, `"owner":1`, `"gear_id":3`, `"PLAYER_ID":3`} {
			c.call("actions", strings.TrimSuffix(body, "}")+","+extra+"}", "bad", 400, nil)
		}
		c.call("actions", strings.Replace(body, `,"player_id":2`, "", 1), "bad", 400, nil)
		c.call("actions", strings.Replace(body, `,"gear_id":1`, "", 1), "bad", 400, nil)
		c.call("actions", body, "", 400, nil)
		first := c.call("actions", body, kind, 200, nil)
		if c.call("actions", body, kind, 200, nil) != first {
			t.Fatal("inconsistent action replay")
		}
		c.call("actions", strings.Replace(body, `"gear_id":1`, `"gear_id":3`, 1), kind, 409, nil)
		c.login("a")
		var team struct {
			Equipment []struct {
				Player *int `json:"player_id"`
			}
		}
		c.call("team", "", "", 200, &team)
		if len(team.Equipment) != 3 || (team.Equipment[0].Player != nil) != (kind == "wear_gear") {
			t.Fatal("gear state lost at login")
		}
	}
	c.call("actions", `{"kind":"use","card_id":1,"gear_id":null}`, "bad", 400, nil)
}
