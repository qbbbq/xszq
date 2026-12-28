package api

import (
	"context"
	"encoding/json"
	"fmt"
	"football/internal/game"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStudioLifecycle(t *testing.T) {
	t.Setenv("SKILL_AI_PROVIDER", "")
	t.Setenv("SKILL_AI_URL", "")
	t.Setenv("SKILL_AI_MODEL", "")
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	skills, err := s.Skills()
	if err != nil {
		t.Fatal(err)
	}
	var id uint64
	for _, v := range skills {
		if v.Enabled {
			id = v.ID
			break
		}
	}
	if id == 0 {
		t.Fatal("missing enabled skill")
	}
	path := fmt.Sprintf("/admin/api/skills/%d/animation", id)
	call := func(method, endpoint string, body any, want int) string {
		b, _ := json.Marshal(body)
		return string(adminCall(t, c.router, method, endpoint, token, string(b), want))
	}
	live := func() string { return call("GET", "/v1/skill-animations", nil, 200) }
	adminCall(t, c.router, "GET", path, "", "", 401)
	var plan game.AnimationPlan
	generate := func(prompt, mode string, scenes []game.AnimationScene, want int) {
		data := call("POST", path+"/generate", studioPrompt{Prompt: prompt, Mode: mode, Scenes: scenes, Outcomes: plan.Outcomes}, want)
		if want == 200 {
			if json.Unmarshal([]byte(data), &plan) != nil || !plan.Valid() {
				t.Fatal(data)
			}
		}
	}
	generate("罗花圈", "ai", []game.AnimationScene{}, 503)
	generate("罗花圈", "local", []game.AnimationScene{}, 200)
	if len(plan.Scenes) != 3 || plan.Scenes[0].MS != 1350 || plan.Scenes[1].Kind != "wreath" || plan.Scenes[1].MS != 1900 || plan.Scenes[2].MS != 480 || plan.Outcomes == nil || plan.Outcomes.Exit.MS != 6100 {
		t.Fatal(plan)
	}
	generate("加蓝色闪电，更强", "local", plan.Scenes, 200)
	if len(plan.Scenes) != 4 || plan.Scenes[1].Power != 4 || plan.Scenes[2].Color != "#43A9FF" {
		t.Fatal(plan)
	}
	save := studioEdit{Action: "save", Plan: plan, Prompt: "不能公开的创作说明"}
	call("PUT", path, save, 200)
	call("PUT", path, save, 409)
	if live() != `{"items":[]}` {
		t.Fatal("draft leaked")
	}
	call("PUT", path, map[string]any{"action": "publish", "number": 1, "revision": 1}, 200)
	if data := live(); !strings.Contains(data, "wreath") || !strings.Contains(data, `"exit":{"ms":6100`) || strings.Contains(data, "创作说明") || strings.Contains(data, "operator") {
		t.Fatal(data)
	}
	save.Revision = 2
	invalidName := plan
	invalidName.Name = "射门\n换行"
	if invalidName.Valid() {
		t.Fatal("control character in skill name accepted")
	}
	save.Plan.Scenes[1].Kind = "script"
	call("PUT", path, save, 400)
	save.Plan.Scenes[1].Kind = "focus"
	save.Plan.Scenes[1].MS = 2900
	call("PUT", path, save, 400)
	call("PUT", path, map[string]any{"action": "withdraw", "revision": 2}, 200)
	if live() != `{"items":[]}` {
		t.Fatal("not withdrawn")
	}
}
func TestStudioModel(t *testing.T) {
	t.Setenv("SKILL_AI_PROVIDER", "")
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	path := "/admin/api/skills/1000287/animation/generate"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || r.Header.Get("Authorization") != "Bearer fake" {
			t.Error("incorrect model request")
			w.WriteHeader(400)
			return
		}
		stage := "wolf"
		if strings.Contains(req.Messages[1].Content, "非法") {
			stage = "execute"
		}
		content := fmt.Sprintf(`{"scenes":[{"kind":"approach","ms":700,"power":2,"color":"#101820","text":""},{"kind":"%s","ms":1200,"power":4,"color":"#FF0033","text":"出击"},{"kind":"return","ms":650,"power":3,"color":"#FAFAFA","text":""}]}`, stage)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	defer srv.Close()
	t.Setenv("SKILL_AI_URL", srv.URL)
	t.Setenv("SKILL_AI_MODEL", "test")
	t.Setenv("SKILL_AI_KEY", "fake")
	data := adminCall(t, c.router, "POST", path, token, `{"mode":"ai","prompt":"黑狼出击","scenes":[]}`, 200)
	if !strings.Contains(string(data), "wolf") {
		t.Fatal(string(data))
	}
	adminCall(t, c.router, "POST", path, token, `{"mode":"ai","prompt":"非法","scenes":[]}`, 400)
}
func TestStudioProvider(t *testing.T) {
	t.Setenv("SKILL_AI_URL", "https://example.invalid/compatible")
	t.Setenv("SKILL_AI_MODEL", "")
	t.Setenv("SKILL_AI_KEY", "")
	t.Setenv("SKILL_AI_PROVIDER", "deepseek")
	if studioSettings().endpoint != "" {
		t.Fatal("missing key must disable AI")
	}
	t.Setenv("SKILL_AI_KEY", "placeholder")
	cfg := studioSettings()
	if cfg.endpoint != "https://api.deepseek.com/chat/completions" || cfg.model != "deepseek-flash" || !cfg.deepseek || cfg.label != "DeepSeek" {
		t.Fatal("wrong preset")
	}
	t.Setenv("SKILL_AI_PROVIDER", "compatibl")
	t.Setenv("SKILL_AI_MODEL", "fixture")
	if studioSettings().endpoint != "" {
		t.Fatal("unknown provider")
	}
	t.Setenv("SKILL_AI_PROVIDER", "compatible")
	if studioSettings().deepseek || studioSettings().endpoint == "" {
		t.Fatal("compatibility mode")
	}
	for _, v := range []string{"http://example.invalid/api", "https://u:p@example.invalid", "https://example.invalid/api?secret=1", "://"} {
		t.Setenv("SKILL_AI_URL", v)
		if studioSettings().endpoint != "" {
			t.Error("invalid address accepted")
		}
	}
}

func TestStudioDeepSeekTurns(t *testing.T) {
	t.Setenv("SKILL_AI_PROVIDER", "deepseek")
	t.Setenv("SKILL_AI_KEY", "fixture-only")
	t.Setenv("SKILL_AI_MODEL", "")
	cfg := studioSettings()
	plan := game.AnimationPlan{Version: 1, SkillID: 88, Name: "烈焰", Trigger: "shot"}
	result := localScenes(studioPrompt{Prompt: "旋风蓄力，火焰射门"})
	if len(result) != 6 || result[2].Kind != "wind" || result[3].Kind != "fire" || result[2].Color == result[3].Color {
		t.Fatal(result)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		var req struct {
			Model    string
			Thinking struct{ Type string }
			Format   struct{ Type string } `json:"response_format"`
			Messages []struct{ Role, Content string }
		}
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer fixture-only" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "deepseek-flash" || req.Thinking.Type != "disabled" || req.Format.Type != "json_object" || len(req.Messages) != 2 || req.Messages[1].Role != "user" {
			t.Error("request format")
			w.WriteHeader(400)
			return
		}
		var turn struct {
			Name, Trigger, Instruction string
			Scenes                     []game.AnimationScene
		}
		if json.Unmarshal([]byte(req.Messages[1].Content), &turn) != nil || turn.Name != "烈焰" || turn.Trigger != "shot" || turn.Scenes == nil {
			t.Error("missing turn context")
		}
		if strings.Contains(req.Messages[0].Content, `"kind":"wind"`) || strings.Contains(req.Messages[0].Content, "从零创作") != (n == 1) || strings.Contains(req.Messages[0].Content, "修改当前分镜") != (n == 2) {
			t.Error("template leak or wrong creative mode")
		}
		reply := append([]game.AnimationScene(nil), result...)
		if n == 1 {
			if len(turn.Scenes) != 0 || turn.Instruction != "旋风蓄力，火焰射门" {
				t.Error("first turn")
			}
		} else {
			if !reflect.DeepEqual(turn.Scenes, result) || turn.Instruction != "只把火焰改成紫色" {
				t.Error("lost previous scenes")
			}
			reply[3].Color = "#A45CDB"
		}
		raw, _ := json.Marshal(map[string]any{"scenes": reply})
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": string(raw)}}}})
	}))
	defer srv.Close()
	// Replace the transport destination for this test only, never contact the provider.
	cfg.endpoint = srv.URL
	for _, prompt := range []string{"旋风蓄力，火焰射门", "只把火焰改成紫色"} {
		story, err := studioModel(context.Background(), cfg, plan, prompt)
		if err != nil {
			t.Fatal(err)
		}
		plan.Scenes = story.Scenes
		if err != nil || !plan.Valid() {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 || plan.Scenes[3].Color != "#A45CDB" || plan.Scenes[2] != result[2] {
		t.Fatal("wrong continuation")
	}
}

func TestStudioRemoteErrors(t *testing.T) {
	t.Setenv("SKILL_AI_PROVIDER", "compatible")
	t.Setenv("SKILL_AI_MODEL", "mock")
	t.Setenv("SKILL_AI_KEY", "fixture-only")
	var status atomic.Int32
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if status.Load() == 200 {
			fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"content":"{\"scenes\":[]}"}}]}`)
			return
		}
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, "private model diagnostics")
	}))
	defer srv.Close()
	t.Setenv("SKILL_AI_URL", srv.URL)
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	path := "/admin/api/skills/1000287/animation"
	get := func() string { return string(adminCall(t, c.router, "GET", path, token, "", 200)) }
	before := get()
	if !strings.Contains(before, "兼容模型") || strings.Contains(before, srv.URL) || strings.Contains(before, "fixture-only") {
		t.Fatal("provider status leaked config")
	}
	for code, hint := range map[int]string{401: "鉴权", 402: "余额", 429: "频繁", 504: "超时", 500: "不可用", 200: "合法分镜"} {
		status.Store(int32(code))
		got := string(adminCall(t, c.router, "POST", path+"/generate", token, `{"mode":"ai","prompt":"火焰","scenes":[]}`, 502))
		if !strings.Contains(got, hint) || strings.Contains(got, "private") || strings.Contains(got, "fixture-only") {
			t.Fatal(code, got)
		}
	}
	if get() != before || calls.Load() != 6 {
		t.Fatal("unexpected writes or retries")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if _, err := studioModel(ctx, studioSettings(), game.AnimationPlan{}, "测试"); err != slowModel {
		t.Fatal("timeout", err)
	}
}
