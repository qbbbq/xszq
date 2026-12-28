package api

import (
	"encoding/json"
	"fmt"
	"football/internal/game"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStudioBlueprintFlow(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	enc := func(v any) string {
		r, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(r)
	}
	call := func(method, path string, data any, status int, out any) {
		t.Helper()
		r := adminCall(t, c.router, method, "/admin/api/"+path, token, enc(data), status)
		if out != nil {
			if err := json.Unmarshal(r, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"scenes\":[]}"}}]}`)
	}))
	defer srv.Close()
	t.Setenv("SKILL_AI_PROVIDER", "compatible")
	t.Setenv("SKILL_AI_URL", srv.URL)
	t.Setenv("SKILL_AI_MODEL", "mock")
	t.Setenv("SKILL_AI_KEY", "")
	const gen = "skill-library/animation/generate"
	const prompt = "球员射门时，足球变成一个巨大的土豆射向球门方向。"
	input := studioPrompt{Prompt: prompt, Mode: "ai", Trigger: "auto", Scenes: []game.AnimationScene{}}
	var plan game.AnimationPlan
	call("POST", gen, input, 200, &plan)
	if !plan.Valid() || plan.Trigger != "shot" || plan.Scenes[1].Form == nil || plan.Scenes[1].Form.Shape != "potato" || plan.Scenes[1].Form.Size != 110 || hits.Load() != 0 {
		t.Fatal(plan, hits.Load())
	}
	input.Trigger = "pass"
	call("POST", gen, input, 400, nil)
	input.Trigger = "shot"
	input.Prompt = "足球变成一个茶壶"
	call("POST", gen, input, 400, nil)
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
	input.Mode = "local"
	call("POST", gen, input, 400, nil)
	input.Prompt = "足球变成大西瓜"
	var melon game.AnimationPlan
	call("POST", gen, input, 200, &melon)
	if melon.Scenes[1].Form.Shape != "watermelon" {
		t.Fatal(melon)
	}
	var lib []game.SkillBlueprint
	call("GET", "skill-library", nil, 200, &lib)
	if len(lib) != 1 || lib[0].Edit.Skill != "横扫" || lib[0].Edit.Enabled || !lib[0].Plan.Valid() {
		t.Fatal(lib)
	}
	bp := game.SkillBlueprint{Edit: game.SkillEdit{Skill: "土豆重炮", SkillLevel: 2, SkillDescription: "变形射门", Config: game.SkillConfig{Trigger: "shot", Cooldown: 3000, Aim: 4}}, Plan: &plan, Prompt: prompt}
	bp.Edit.Config.Contact.Chance = 6000
	bp.Edit.Config.Contact.Target = "opponent"
	bp.Edit.Config.Contact.Count = 1
	bp.Edit.Config.Contact.Duration = 3
	body := map[string]any{}
	json.Unmarshal([]byte(enc(bp)), &body)
	body["edit"].(map[string]any)["config"].(map[string]any)["effects"] = []any{}
	var saved game.SkillBlueprint
	call("POST", "skill-library", body, 200, &saved)
	if saved.ID < 1 || saved.Plan.Name != "土豆重炮" || saved.Plan.SkillID != saved.ID || saved.Edit.Revision != 1 {
		t.Fatal(saved)
	}
	call("POST", "skill-library", body, 409, nil)
	saved.Edit.SkillDescription = "全新射门"
	var next game.SkillBlueprint
	call("POST", "skill-library", saved, 200, &next)
	call("POST", "skill-library", saved, 409, nil)
	var options []game.SkillOption
	call("GET", "player-skill-options", nil, 200, &options)
	var pick game.SkillOption
	for _, o := range options {
		if o.Skill == "土豆重炮" && o.Choice.Source == "library" {
			pick = o
		}
	}
	if pick.Level != 2 || pick.Choice.Revision != 2 {
		t.Fatal(pick)
	}
	var player map[string]any
	json.Unmarshal([]byte(adminPlayerJSON), &player)
	player["skill"] = pick.Skill
	player["skill_description"] = pick.Description
	player["skill_level"] = pick.Level
	player["skill_choice"] = pick.Choice
	call("POST", "players", player, 201, nil)
	b, err := s.AnimationBook(9001)
	if err != nil || b.Published != nil || len(b.History) != 1 || b.History[0].Plan.SkillID != 9001 || b.History[0].Plan.Name != pick.Skill || b.History[0].Plan.Scenes[1].Form.Shape != "potato" {
		t.Fatal(b, err)
	}
	row, err := s.AnimationSkill(9001)
	if err != nil || row.Enabled || !row.Custom || row.Edit.Config.Aim != 4 {
		t.Fatal(row, err)
	}
	var original game.SkillOption
	var after []game.SkillOption
	call("GET", "player-skill-options", nil, 200, &after)
	for _, x := range after {
		if x.Choice.Source == "player" && x.Choice.ID == 9001 {
			original = x
		}
	}
	if original.Skill != pick.Skill {
		t.Fatal(original)
	}
	player["id"] = 9002
	player["player_id"] = 902
	player["code"] = "copy-2"
	player["skill_choice"] = original.Choice
	call("POST", "players", player, 201, nil)
	cloned, err := s.AnimationSkill(9002)
	if err != nil || cloned.Edit.Config.Aim != 4 || cloned.Enabled {
		t.Fatal(err, cloned)
	}
	old, err := s.AnimationBook(9002)
	if err != nil || len(old.History) != 0 {
		t.Fatal("must not copy another player's unapproved animation")
	}
	for _, k := range []string{"id", "code", "player_id"} {
		delete(player, k)
	}
	player["skill"] = "  新技能甲  "
	player["skill_choice"] = game.SkillChoice{Source: "new"}
	call("PUT", "players/9001", player, 200, nil)
	lib = nil // json.Unmarshal otherwise reuses pointers from the previous response.
	call("GET", "skill-library", nil, 200, &lib)
	if len(lib) != 3 {
		t.Fatal(lib)
	}
	var made bool
	for _, v := range lib {
		if v.Edit.Skill == "新技能甲" && !v.Edit.Enabled && v.Plan == nil {
			made = true
		}
	}
	if !made {
		t.Fatal(lib)
	}
	player["skill"] = pick.Skill
	call("PUT", "players/9001", player, 409, nil)
	player["skill_choice"] = map[string]any{"source": "library", "id": pick.Choice.ID, "revision": 2, "binding": "", "auto_publish": true}
	call("PUT", "players/9001", player, 400, nil)
	row, err = s.AnimationSkill(9001)
	if err != nil || !strings.Contains(row.Skill, "新技能甲") {
		t.Fatal(row, err)
	}
	if _, e := s.AnimationBook(saved.ID + (1 << 53)); e == nil {
		t.Fatal("library ID accessible as player animation")
	}
}
func TestStudioDrawingAndPermissions(t *testing.T) {
	c, _ := adminFixture(t)
	root := adminLogin(t, c.router)
	call := func(token, method, path, body string, status int) []byte {
		t.Helper()
		return adminCall(t, c.router, method, "/admin/api/"+path, token, body, status)
	}
	call(root, "POST", "system/roles", `{"revision":0,"name":"录入","original":"","permissions":["players.view","players.create"],"remove":false}`, 204)
	call(root, "POST", "system/accounts", `{"revision":1,"username":"roster","label":"录入人员","enabled":true,"roles":["录入"],"password":"temporary-only-123","create":true}`, 204)
	var who struct{ Token string }
	json.Unmarshal(call("", "POST", "login", `{"username":"roster","password":"temporary-only-123"}`, 200), &who)
	call(who.Token, "GET", "player-skill-options", "", 200)
	call(who.Token, "POST", "skill-library", "{}", 403)
	call(who.Token, "POST", "players", strings.Replace(adminPlayerJSON, `{`, `{"skill_choice":{"source":"new","id":0,"revision":0,"binding":""},`, 1), 403)
	call(who.Token, "POST", "players", adminPlayerJSON, 201)
	var lib []game.SkillBlueprint
	json.Unmarshal(call(root, "GET", "skill-library", "", 200), &lib)
	if len(lib) != 1 {
		t.Fatal(lib)
	}
	raw, _ := json.Marshal(lib[0])
	call(root, "POST", "skill-library", string(raw), 200)
	call(root, "POST", "skill-library", string(raw), 409)
	const custom = `{"scenes":[{"kind":"approach","color":"#FFEBCD","power":3,"ms":650,"text":""},{"kind":"morph","color":"#336699","power":5,"ms":1520,"text":"","form":{"shape":"custom","size":91,"spin":0,"arc":70,"parts":[{"shape":"oval","x":0,"y":0,"w":155,"h":120,"angle":0,"color":"#FFD666"},{"shape":"triangle","x":72,"y":0,"w":52,"h":78,"angle":90,"color":"#CC5522"}]}},{"kind":"return","color":"#FFEBCD","power":3,"ms":380,"text":""}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, custom)
	}))
	defer srv.Close()
	t.Setenv("SKILL_AI_PROVIDER", "compatible")
	t.Setenv("SKILL_AI_URL", srv.URL)
	t.Setenv("SKILL_AI_MODEL", "mock")
	t.Setenv("SKILL_AI_KEY", "")
	const endpoint = "skill-library/animation/generate"
	var p game.AnimationPlan
	json.Unmarshal(call(root, "POST", endpoint, `{"mode":"ai","trigger":"auto","scenes":[],"prompt":"球员射门时，足球变成一条黄色小鱼"}`, 200), &p)
	if !p.Valid() || p.Scenes[1].Form.Shape != "custom" || len(p.Scenes[1].Form.Parts) != 2 {
		t.Fatal(p)
	}
	for _, prompt := range []string{"不要把足球变成土豆，换成茶壶", "把土豆改成小鱼", "足球不要变成土豆", "不要把足球变成土豆"} {
		if shape, _ := ballRequest(prompt); shape != "" {
			t.Fatal(prompt, shape)
		}
	}
	if missingVisual("先旋风再火焰", p) != "火焰" || missingVisual("去掉旋风", p) != "" {
		t.Fatal("missing effect guard")
	}
	if shape, _ := ballRequest("把土豆换成西瓜"); shape != "watermelon" {
		t.Fatal(shape)
	}
}
