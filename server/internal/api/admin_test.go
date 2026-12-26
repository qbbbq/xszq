package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const adminPlayerJSON = `{"id":9001,"player_id":900,"code":"admin-test","name":"测试球员","quality":5,"positions":["CF","LW","RW"],"rating":100,"level":30,"country":"中国","club":"测试队","base_stats":[120,80,100,110,30],"skill":"测试射门","skill_level":7,"birthday":"","birthday_note":"","bio":"","portrait_file":"","portrait_default":false,"skill_description":""}`

func TestAdminNullableAndCapabilities(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	body := strings.NewReplacer(`"level":30`, `"level":null`, `"skill":"测试射门","skill_level":7`, `"skill":"","skill_level":null`, `"quality":5`, `"quality":8`).Replace(adminPlayerJSON)
	for _, field := range []string{`"source_id":"马尔蒂尼"`, `"preview_key":"crown"`, `"skill_rule":{}`, `"skill_status":"implemented"`, `"Level":null`, `"level":null`} {
		adminCall(t, c.router, "POST", "/admin/api/players", token, `{`+field+`,`+body[1:], 400)
	}
	adminCall(t, c.router, "POST", "/admin/api/players", token, body, 201)
	p, err := s.CatalogPlayer(9001)
	if err != nil || p.Level != nil || p.SkillLevel != nil || p.SkillStatus != "none" {
		t.Fatal(p, err)
	}
	for _, id := range []string{"105", "301", "9001"} {
		var target game.CatalogPlayer
		path := "/admin/api/players/" + id
		if err := json.Unmarshal(adminCall(t, c.router, "GET", path, token, "", 200), &target); err != nil {
			t.Fatal(err)
		}
		level := 9
		target.Skill, target.SkillLevel = "蓝白加冕", &level
		if id == "105" {
			target.Skill = "红黑之魂"
		}
		data, _ := json.Marshal(target.PlayerFields)
		if id != "9001" {
			adminCall(t, c.router, "PUT", path, token, string(data), 409)
			continue
		}
		if err := json.Unmarshal(adminCall(t, c.router, "PUT", path, token, string(data), 200), &target); err != nil || target.SkillStatus != "described" || target.PreviewKey != "" {
			t.Fatal(target, err)
		}
	}
}

func adminFixture(t *testing.T) (*testClient, *game.Service) {
	c, s, _ := adminFixtureDB(t)
	return c, s
}

func adminFixtureDB(t *testing.T) (*testClient, *game.Service, *gorm.DB) {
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
	s := game.New(db, true)
	return &testClient{t: t, router: New(s, AdminOptions{Username: "operator", Password: "test-only-password"})}, s, db
}

func adminCall(t *testing.T, h http.Handler, method, path, token, body string, want int) []byte {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	if strings.HasPrefix(path, "/admin/api") && w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("管理响应可缓存")
	}
	return w.Body.Bytes()
}

func adminLogin(t *testing.T, h http.Handler) string {
	t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	data := adminCall(t, h, "POST", "/admin/api/login", "", `{"username":"operator","password":"test-only-password"}`, 200)
	if err := json.Unmarshal(data, &out); err != nil || out.Token == "" {
		t.Fatal("无登录令牌", err)
	}
	return out.Token
}

func TestAdminHTTPFlow(t *testing.T) {
	c, s := adminFixture(t)
	adminCall(t, New(s), "POST", "/admin/api/login", "", `{}`, 503)
	adminCall(t, c.router, "GET", "/admin/api/players", "", "", 401)
	adminCall(t, c.router, "POST", "/admin/api/login", "", `{"username":"operator","password":"wrong"}`, 401)
	token := adminLogin(t, c.router)
	c.token = token
	c.call("team", "", "", 401, nil)
	c.call("register", `{"username":"player","password":"example-password","manager":"教练","club":"球队"}`, "", 201, nil)
	c.login("player")
	adminCall(t, c.router, "GET", "/admin/api/players", c.token, "", 401)
	adminCall(t, c.router, "GET", "/admin/api/positions", token, "", 200)
	adminCall(t, c.router, "POST", "/admin/api/players", token, adminPlayerJSON, 201)
	var page game.CatalogPage
	data := adminCall(t, c.router, "GET", "/admin/api/players?position=RW&quality=5&keyword=admin-test&page=1&page_size=10", token, "", 200)
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].PositionAbbreviation != "CF / LW / RW" {
		t.Fatal(page)
	}
	record := page.Items[0]
	fields, _ := json.Marshal(record.PlayerFields)
	adminCall(t, c.router, "PUT", "/admin/api/players/9001", token, string(fields), 200)
	adminCall(t, c.router, "GET", "/admin/api/players/9001", token, "", 200)
	adminCall(t, c.router, "DELETE", "/admin/api/players/1", token, "", 409)
	adminCall(t, c.router, "DELETE", "/admin/api/players/9001", token, "", 204)
	adminCall(t, c.router, "GET", "/admin/api/players/9001", token, "", 404)
	adminCall(t, c.router, "POST", "/admin/api/logout", token, `{}`, 204)
	adminCall(t, c.router, "GET", "/admin/api/players", token, "", 401)
}

func TestAdminStrictRequests(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	for _, body := range []string{
		"null", `{}`, adminPlayerJSON + ` {}`,
		strings.Replace(adminPlayerJSON, `"CF","LW","RW"`, `"CF","LW","RW","CAM"`, 1),
		strings.Replace(adminPlayerJSON, `"CF","LW","RW"`, `"CF","CF"`, 1),
		strings.Replace(adminPlayerJSON, `[120,80,100,110,30]`, `[120,80,100,110]`, 1),
		strings.Replace(adminPlayerJSON, `[120,80,100,110,30]`, `[120,80,100,110,30,0]`, 1),
		strings.Replace(adminPlayerJSON, `[120,80,100,110,30]`, `[null,80,100,110,30]`, 1),
		strings.Replace(adminPlayerJSON, `[120,80,100,110,30]`, `null`, 1),
		strings.Replace(adminPlayerJSON, `["CF","LW","RW"]`, `null`, 1),
		strings.Replace(adminPlayerJSON, `"LW"`, `null`, 1),
		strings.Replace(adminPlayerJSON, `"portrait_default":false`, `"portrait_default":null`, 1),
		strings.Replace(adminPlayerJSON, `"name":"测试球员"`, `"name":null`, 1),
		strings.Replace(adminPlayerJSON, `"id":9001`, `"id":9001,"id":9002`, 1),
		strings.Replace(adminPlayerJSON, `"id":9001`, `"ID":9001`, 1),
		strings.Replace(adminPlayerJSON, `"id":9001`, `"owner":1,"id":9001`, 1),
	} {
		adminCall(t, c.router, "POST", "/admin/api/players", token, body, 400)
	}
	adminCall(t, c.router, "POST", "/admin/api/players", token, `{"name":"`+strings.Repeat("x", 9000)+`"}`, 413)
	for _, query := range []string{"page=0", "page=-1", "page=abc", "page=999999999999999999999", "page_size=11", "quality=0", "quality=9", "position=FW", "other=1", "page=1&page=2", "keyword=%ZZ"} {
		adminCall(t, c.router, "GET", "/admin/api/players?"+query, token, "", 400)
	}
	adminCall(t, c.router, "PUT", "/admin/api/players/1", token, adminPlayerJSON, 400)
}

func TestAdminCatalogRoutesAndGrowth(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const path = "/admin/api/players/105/growth"
	for _, route := range []string{path, "/admin/api/player-imports", "/admin/api/player-audit", "/admin/api/player-countries"} {
		adminCall(t, c.router, "GET", route, "", "", 401)
		adminCall(t, c.router, "GET", route, token, "", 200)
	}
	adminCall(t, c.router, "PUT", path, "", `{"factor":120}`, 401)
	adminCall(t, c.router, "PUT", "/admin/api/players/1000001/growth", token, `{"factor":120}`, 400)
	for _, body := range []string{`{"factor":0}`, `{"factor":501}`, `{"factor":110,"extra":1}`} {
		adminCall(t, c.router, "PUT", path, token, body, 400)
	}
	for _, body := range []string{`{"factor":1}`, `{"factor":500}`} {
		adminCall(t, c.router, "PUT", path, token, body, 200)
		if got := string(adminCall(t, c.router, "GET", path, token, "", 200)); got != body {
			t.Fatalf("成长系数回读 %s，预期 %s", got, body)
		}
	}
	c.call("register", `{"username":"growthtest","password":"example-password","manager":"教练","club":"球队"}`, "", 201, nil)
	c.login("growthtest")
	var team game.Snapshot
	c.call("team", "", "", 200, &team)
	if team.VersionProfiles[105].GrowthFactor != 500 || team.VersionProfiles[1000001].GrowthFactor != 105 {
		t.Fatal("定制成长系数未生效或改变了普通版本")
	}
}

func TestAdminEditsReachTeamWithoutAssetMutation(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	c.call("register", `{"username":"snapshot","password":"example-password","manager":"教练","club":"球队"}`, "", 201, nil)
	c.login("snapshot")
	var before, after game.Snapshot
	c.call("team", "", "", 200, &before)
	data := adminCall(t, c.router, "GET", "/admin/api/players/1", token, "", 200)
	var p game.CatalogPlayer
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	p.BaseAttributes = nil // Legacy admin client sends only base_stats.
	p.BaseStats[0] = 222
	level := 9
	p.Skill, p.SkillLevel = "测试扑救", &level
	body, _ := json.Marshal(p.PlayerFields)
	adminCall(t, c.router, "PUT", "/admin/api/players/1", token, string(body), 200)
	c.call("team", "", "", 200, &after)
	if after.Players[0].BaseStats[0] != 222 || after.Players[0].SkillLevel == nil || *after.Players[0].SkillLevel != 9 {
		t.Fatal("游戏未读取编辑")
	}
	if !reflect.DeepEqual(before.Cards, after.Cards) || !reflect.DeepEqual(before.Equipment, after.Equipment) || before.Wallet != after.Wallet {
		t.Fatal("修改了资产")
	}
	c.call("practice", `{}`, "", 200, nil)
	_ = s
}
