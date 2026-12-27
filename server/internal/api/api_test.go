package api

import (
	"encoding/json"
	"fmt"
	"football/internal/attributes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testClient struct {
	t      *testing.T
	router http.Handler
	token  string
}

func newTestClient(t *testing.T, demo bool) *testClient {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return &testClient{t: t, router: New(game.New(db, demo))}
}

func (c *testClient) call(path, body, key string, want int, out any) string {
	c.t.Helper()
	method := "POST"
	if body == "" {
		method = "GET"
	}
	req := httptest.NewRequest(method, "/v1/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	c.router.ServeHTTP(w, req)
	if w.Code != want {
		c.t.Fatalf("%s: %d want %d", path, w.Code, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatal(err)
		}
	}
	return w.Body.String()
}

func (c *testClient) login(username string) {
	c.t.Helper()
	var auth struct{ Token string }
	c.call("login", fmt.Sprintf(`{"username":%q,"password":"example-password"}`, username), "", 200, &auth)
	if auth.Token == "" {
		c.t.Fatal("没有登录令牌")
	}
	c.token = auth.Token
}

func TestEnhanceRequiresLevelJSON(t *testing.T) {
	for _, material := range []string{`"item":101`, `"material_id":2`} {
		for _, level := range []string{"", `,"expected_level":0`, `,"expected_level":9`, `,"expected_level":null`} {
			body := `{"kind":"enhance","card_id":1,` + material + level + `}`
			if json.Unmarshal([]byte(body), new(actionRequest)) == nil {
				t.Errorf("accepted %s", body)
			}
		}
	}
}

func TestLineupARequiresDemoAndOptIn(t *testing.T) {
	const request = `{"username":"old","password":"example-password","manager":"coach","club":"city","lineup_a":true}`
	real := newTestClient(t, false)
	real.call("register", request, "", 400, nil)
	real.call("login", `{"username":"old","password":"example-password"}`, "", 401, nil)
	demo := newTestClient(t, true)
	demo.call("register", strings.Replace(request, "true", "false", 1), "", 201, nil)
	demo.login("old")
	var before, after game.Snapshot
	demo.call("team", "", "", 200, &before)
	if len(before.Players) != 7 || before.Players[0].VersionID != 1 {
		t.Fatal("default squad changed")
	}
	demo.call("register", request, "", 409, nil)
	demo.call("register", strings.Replace(request, "old", "new", 1), "", 201, nil)
	demo.login("old")
	demo.call("team", "", "", 200, &after)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("existing account changed")
	}
}

func TestTeamVersionProfiles(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"album","password":"example-password","manager":"coach","club":"city","lineup_a":true}`, "", 201, nil)
	c.login("album")
	var team struct {
		game.Snapshot
		Profiles map[string]map[string]any `json:"version_profiles"`
	}
	c.call("team", "", "", 200, &team)
	if team.Profiles == nil {
		t.Fatal("GET /v1/team missing version_profiles object")
	}
	if len(team.Profiles) != len(team.Versions) {
		t.Fatalf("got %d profiles for %d versions", len(team.Profiles), len(team.Versions))
	}
	rows, err := game.UnifiedCatalog()
	if err != nil || len(team.Profiles) != len(rows)+8 || team.Profiles["2601001"]["skill_status"] != "implemented" {
		t.Fatal(len(team.Profiles), err)
	}
	for id := 2600001; id <= 2600007; id++ {
		if team.Profiles[fmt.Sprint(id)]["skill_status"] != "implemented" {
			t.Fatalf("日本队版本 %d 缺少实战技能", id)
		}
	}
	if len(team.Players) == 0 || team.Players[0].VersionID != 201 || team.Players[0].SkillActive || team.Players[0].SkillStatus != "implemented" || team.Players[0].Stats == team.Players[0].BaseStats {
		t.Fatal("版本201已接入但佩戴+8卡不能激活+9技能")
	}
	for _, p := range team.Players {
		if p.VersionID == 104 || p.VersionID == 105 || p.VersionID == 301 {
			t.Fatalf("unexpected version %d player", p.VersionID)
		}
	}
	for _, card := range team.Cards {
		if card.VersionID == 104 || card.VersionID == 105 || card.VersionID == 301 {
			t.Fatalf("unexpected version %d card", card.VersionID)
		}
	}
	var want map[string]map[string]any
	if err := json.Unmarshal([]byte(`{
		"105": {"preview_key":"crown",
			"skill_rule":{"id":"blue_white_crown","trigger":"shot","bonus":0,"on_target_bonus":15,"goal_bonus":13,"cooldown":300,"effect":"blue_white_crown","dedicated":true,"effects":[
				{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":0,"percent":4,"seconds":900}]}},
		"301": {"preview_key":"red_black",
			"skill_rule":{"id":"red_black_soul","trigger":"intercept","bonus":0,"direct_chance":35,"cooldown":900,"effect":"red_black_soul","dedicated":true,"effects":[
				{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":1,"percent":6,"seconds":900},
				{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":3,"percent":6,"seconds":900},
				{"scope":"enemies","exclude_keeper":false,"kind":"shot_chance","stat":0,"percent":-8,"seconds":300}]}}
	}`), &want); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		id := fmt.Sprint(row.VersionID)
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		var profile map[string]any
		if err := json.Unmarshal(data, &profile); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"version_id", "player_id", "code", "quality", "name", "position"} {
			delete(profile, key)
		}
		profile["level"] = nil
		profile["attribute_source"] = "estimated"
		profile["growth_factor"] = map[int]float64{1: 100, 7: 105, 2: 110, 3: 120, 4: 120, 5: 124, 6: 124, 8: 128}[int(row.Quality)]
		named, ok := team.Profiles[id]["base_attributes"].(map[string]any)
		raw, err := json.Marshal(named)
		var values attributes.Values
		if !ok || len(named) != 15 || err != nil || json.Unmarshal(raw, &values) != nil || values.Summary() != [5]int(row.BaseStats) {
			t.Fatal("invalid attributes", id, named)
		}
		profile["base_attributes"] = named
		profile["skill_status"], profile["preview_key"] = "none", ""
		profile["skill_rule"] = map[string]any{"id": "", "trigger": "", "bonus": 0.0, "cooldown": 0.0, "effect": "", "dedicated": false}
		if row.Skill != "" {
			profile["skill_status"] = "described"
		}
		if live, ok := team.Profiles[id]["live_description"].(string); ok {
			if row.Skill == "" || !strings.Contains(live, "冷却") {
				t.Fatal("错误技能绑定", id)
			}
			profile["skill_status"], profile["live_description"] = "implemented", live
		}
		if special, ok := want[id]; ok {
			profile["skill_status"], profile["preview_key"], profile["skill_rule"] = "implemented", special["preview_key"], special["skill_rule"]
		}
		if !reflect.DeepEqual(team.Profiles[id], profile) {
			t.Errorf("version %s: got %v, want %v", id, team.Profiles[id], profile)
		}
	}
}

func TestPreviewCardsStayWithLoginOwner(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"whysss","password":"example-password","manager":"coach","club":"city"}`, "", 201, nil)
	denied := c.call("login", `{"username":"whysss","password":"wrong-password"}`, "", 401, nil)
	if strings.Contains(denied, "token") {
		t.Fatal("failed preview login exposed a token")
	}
	c.login("whysss")
	var team game.Snapshot
	before := c.call("team", "", "", 200, &team)
	var previewIDs []uint64
	for _, card := range team.Cards {
		if card.VersionID != 105 && card.VersionID != 301 {
			continue
		}
		if card.Level != 9 || card.PlayerID != nil || card.Locked {
			t.Fatalf("preview card is not unworn/unlocked +9: %+v", card)
		}
		previewIDs = append(previewIDs, card.ID)
		c.call("actions", fmt.Sprintf(`{"kind":"use","card_id":%d}`, card.ID), fmt.Sprint("cannot-use-preview-", card.ID), 400, nil)
	}
	if len(previewIDs) != 2 || len(team.Cards) != 15 || len(team.Players) != 7 {
		t.Fatal("preview login must grant cards only, not player bodies")
	}
	c.login("whysss")
	if before != c.call("team", "", "", 200, nil) {
		t.Fatal("repeated preview login changed assets")
	}
	c.call("register", `{"username":"other","password":"example-password","manager":"coach","club":"city"}`, "", 201, nil)
	c.login("other")
	var other game.Snapshot
	otherBefore := c.call("team", "", "", 200, &other)
	if len(other.Cards) != 13 || len(other.Players) != 7 {
		t.Fatal("preview cards leaked into another account")
	}
	for _, id := range previewIDs {
		c.call("actions", fmt.Sprintf(`{"kind":"dismantle","card_id":%d,"expected_level":9}`, id), fmt.Sprint("foreign-dismantle-", id), 400, nil)
		c.call("actions", fmt.Sprintf(`{"kind":"equip","card_id":%d,"player_id":%d}`, id, other.Players[0].ID), fmt.Sprint("foreign-equip-", id), 400, nil)
	}
	c.call("crown-drill", `{}`, "", 200, nil)
	if otherBefore != c.call("team", "", "", 200, nil) {
		t.Fatal("foreign actions or crown drill changed the other account")
	}
	c.login("whysss")
	if before != c.call("team", "", "", 200, nil) {
		t.Fatal("another account modified the preview owner's assets")
	}
}

func TestLineupASquadAndSwaps(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"coachA","password":"example-password","manager":"coach","club":"city","lineup_a":true}`, "", 201, nil)
	c.login("coachA")
	var team game.Snapshot
	c.call("team", "", "", 200, &team)
	if len(team.Players) != 11 || len(team.Cards) != 14 || team.Wallet.Films != 10 {
		t.Fatalf("unexpected lineup A assets: %d players, %d cards, %d films", len(team.Players), len(team.Cards), team.Wallet.Films)
	}
	for i, p := range team.Players {
		if p.ID == 0 || p.VersionID != uint64(201+i) || p.Starter != (i < 7) {
			t.Fatalf("player %d: %+v", i, p)
		}
	}
	for i, card := range team.Cards[:13] {
		var version uint64 = 101
		if i == 12 {
			version = 102
		}
		if card.VersionID != version || card.Level != 1 || card.PlayerID != nil || card.Locked {
			t.Fatalf("unexpected demo card: %+v", card)
		}
	}
	card := team.Cards[13]
	if card.ID == 0 || card.VersionID != 201 || card.Level != 8 || card.PlayerID == nil || *card.PlayerID != team.Players[0].ID || card.Locked {
		t.Fatalf("unexpected Shearer card: %+v", card)
	}
	swap := func(bench, starter, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"kind":"swap","player_id":%d,"starter_id":%d}`, team.Players[bench].ID, team.Players[starter].ID)
		c.call("actions", body, fmt.Sprintf("swap-%d-%d", bench, starter), status, nil)
		if status == 200 {
			team.Players[bench].Starter, team.Players[starter].Starter = true, false
		}
	}
	swap(7, 6, 400)
	swap(7, 1, 200)
	swap(8, 2, 200)
	swap(9, 4, 200)
	swap(10, 0, 200)
	team.Lineup.Slots = [7]uint64{7, 10, 6, 9, 8, 4, 11}
	team.Lineup.Bench = []uint64{1, 2, 3, 5}
	if len(team.Lineup.SlotAttributes) != 7 {
		t.Fatal("missing lineup attributes")
	}
	for i := range team.Lineup.SlotAttributes {
		slot := &team.Lineup.SlotAttributes[i]
		base := team.Players[team.Lineup.Slots[slot.SlotID-1]-1].Attributes
		final := base
		final.BallControl = base.BallControl * 105 / 100
		final.Passing = base.Passing * 105 / 100
		final.Awareness = base.Awareness * 105 / 100
		slot.BaseAttributes, slot.FinalAttributes = base, final
		slot.BaseStats, slot.FinalStats = base.Summary(), final.Summary()
	}
	team.Lineup.Score = 0
	for _, p := range team.Players {
		if p.Starter {
			team.Lineup.Score += p.Rating
		}
	}
	c.login("coachA")
	var after game.Snapshot
	c.call("team", "", "", 200, &after)
	if !reflect.DeepEqual(team, after) {
		t.Fatalf("unexpected team after login: %+v", after.Players)
	}
}

func TestManagerFlow(t *testing.T) {
	c := newTestClient(t, true)
	call := c.call
	call("team", "", "", 401, nil)
	call("login", `{"username":"a","password":"wrong"}`, "", 401, nil)
	call("register", `{"username":"a"} {}`, "", 400, nil)
	call("register", `{"username":"`+strings.Repeat("a", 10000)+`"}`, "", 413, nil)
	register := `{"username":"coach1","password":"example-password","manager":"小陈","club":"南城"}`
	call("register", register, "", 201, nil)
	call("register", register, "", 409, nil)
	c.login("coach1")
	var team game.Snapshot
	call("team", "", "", 200, &team)
	if len(team.Players) != 7 || len(team.Cards) != 13 || team.Club != "南城" {
		t.Fatal("初始资产不匹配")
	}
	var preview struct {
		Chances  []int `json:"enhancement_chances"`
		PerLevel int64 `json:"dismantle_per_level"`
	}
	call("team", "", "", 200, &preview)
	if !slices.Equal(preview.Chances, []int{10000, 8500, 7000, 5500, 4000, 3000, 2000, 1000}) || preview.PerLevel != 100 {
		t.Errorf("unexpected preview: %+v", preview)
	}
	cards := team.Cards
	call("actions", `{"owner":1,"kind":"use","card_id":1}`, "a", 400, nil)
	call("actions", `{"kind":"use","card_id":1}`, "", 400, nil)
	var used, upgraded game.Result
	for _, id := range []string{"1", "0", "null"} {
		call("actions", fmt.Sprintf(`{"kind":"use","card_id":%d,"starter_id":%s}`, cards[0].ID, id), "bad-use", 400, nil)
	}
	call("actions", fmt.Sprintf(`{"kind":"use","card_id":%d}`, cards[0].ID), "use", 200, &used)
	body := fmt.Sprintf(`{"kind":"enhance","card_id":%d,"expected_level":1,"material_id":%d,"film":true}`, cards[1].ID, cards[2].ID)
	a := call("actions", body, "attempt", 200, &upgraded)
	if a != call("actions", body, "attempt", 200, nil) || upgraded.Level != 2 || !upgraded.Success {
		t.Fatal("重放结果异常")
	}
	call("actions", fmt.Sprintf(`{"kind":"enhance","card_id":%d,"expected_level":1,"material_id":%d}`, cards[1].ID, cards[3].ID), "stale", 409, nil)
	equip := fmt.Sprintf(`{"kind":"equip","card_id":%d,"player_id":%d}`, cards[1].ID, used.PlayerID)
	call("actions", equip, "attempt", 409, nil)
	call("actions", equip, "wear", 200, nil)
	starter := team.Players[6].ID
	swap := fmt.Sprintf(`{"kind":"swap","player_id":%d,"starter_id":%d}`, used.PlayerID, starter)
	for _, extra := range []string{`"card_id":0`, `"material_id":null`, `"film":false`, `"owner":1`} {
		call("actions", strings.TrimSuffix(swap, "}")+","+extra+"}", "bad-swap", 400, nil)
	}
	var swapped game.Result
	first := call("actions", swap, "swap", 200, &swapped)
	if !swapped.Success || swapped.Kind != "swap" || swapped.PlayerID != used.PlayerID || first != call("actions", swap, "swap", 200, nil) {
		t.Fatal("unexpected swap replay", swapped)
	}
	call("actions", swap, "repeat", 400, nil)
	call("actions", fmt.Sprintf(`{"kind":"swap","player_id":%d,"starter_id":%d}`, used.PlayerID, team.Players[0].ID), "swap", 409, nil)
	c.login("coach1")
	call("team", "", "", 200, &team)
	if len(team.Players) != 8 || len(team.Cards) != 11 || team.Cards[0].PlayerID == nil || *team.Cards[0].PlayerID != used.PlayerID || team.Cards[0].Level != 2 {
		t.Fatal("重登后佩戴或强化状态异常")
	}
	count := 0
	for _, p := range team.Players {
		if p.Starter {
			count++
		}
		if (p.ID == starter && p.Starter) || (p.ID == used.PlayerID && !p.Starter) {
			t.Fatalf("wrong starter after swap: %+v", p)
		}
	}
	if count != 7 {
		t.Fatalf("got %d starters after swap", count)
	}
	call("actions", fmt.Sprintf(`{"kind":"unequip","player_id":%d}`, used.PlayerID), "remove", 200, nil)
	call("actions", fmt.Sprintf(`{"kind":"dismantle","card_id":%d,"expected_level":1}`, upgraded.CardID), "stale", 409, nil)
	call("actions", fmt.Sprintf(`{"kind":"dismantle","card_id":%d}`, upgraded.CardID), "missing", 400, nil)
	call("actions", fmt.Sprintf(`{"kind":"dismantle","card_id":%d,"expected_level":2}`, upgraded.CardID), "sell", 200, nil)
	call("team", "", "", 200, &team)
	if team.Wallet.Coins != 200 || len(team.Cards) != 10 {
		t.Fatal("分解后背包不匹配")
	}
}
