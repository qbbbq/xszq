package api

import (
	"encoding/json"
	"fmt"
	"football/internal/game"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSweepStudio(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	list, err := s.Skills()
	if err != nil {
		t.Fatal(err)
	}
	var id, pass uint64
	for _, v := range list {
		if v.Enabled && v.Edit.Config.Trigger == "intercept" {
			id = v.ID
		}
		if v.Enabled && v.Edit.Config.Trigger == "pass" {
			pass = v.ID
		}
	}
	if id == 0 || pass == 0 {
		t.Fatal("missing fixture skill")
	}
	url := func(i uint64) string { return fmt.Sprintf("/admin/api/skills/%d/animation", i) }
	var book struct {
		Sweep game.AnimationPlan
		Book  game.AnimationBook
	}
	if json.Unmarshal(adminCall(t, c.router, "GET", url(pass), token, "", 200), &book) != nil || !book.Sweep.Valid() || book.Sweep.Name != "横扫" || !book.Sweep.HasSweep() || book.Book.Revision != 0 {
		t.Fatal(book)
	}
	gen := func(i uint64, p studioPrompt, status int) game.AnimationPlan {
		body, _ := json.Marshal(p)
		data := adminCall(t, c.router, "POST", url(i)+"/generate", token, string(body), status)
		var result game.AnimationPlan
		if status == 200 && (json.Unmarshal(data, &result) != nil || !result.Valid() || !result.HasSweep() || result.Outcomes == nil || result.SkillID != i) {
			t.Fatal(string(data))
		}
		return result
	}
	local := studioPrompt{Mode: "local", Prompt: "横扫，防守刀光", Scenes: []game.AnimationScene{}}
	gen(pass, local, 400)
	p := gen(id, local, 200)
	if len(p.Scenes) != 3 || p.Scenes[1].MS != 1800 || p.Outcomes.Injury.MS != 2100 {
		t.Fatal(p)
	}
	p.Outcomes.Down.Text = "倒地"
	q := gen(id, studioPrompt{Mode: "local", Prompt: "紫色刀光，慢一点", Scenes: p.Scenes, Outcomes: p.Outcomes}, 200)
	if len(q.Scenes) != 3 || q.Scenes[1].MS != 2000 || q.Scenes[1].Color != "#A45CDB" || q.Outcomes.Down.Text != "倒地" {
		t.Fatal(q)
	}
	gen(id, studioPrompt{Mode: "local", Prompt: "加罗花圈", Scenes: p.Scenes, Outcomes: p.Outcomes}, 400)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "sweep 横扫") {
			t.Error("no sweep vocabulary")
			http.Error(w, "invalid", 400)
			return
		}
		var turn studioPrompt
		if json.Unmarshal([]byte(req.Messages[1].Content), &turn) != nil {
			t.Error("bad request")
		}
		raw, _ := json.Marshal(studioStoryboard{Scenes: q.Scenes, Outcomes: turn.Outcomes})
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(raw)}}}})
	}))
	defer srv.Close()
	t.Setenv("SKILL_AI_PROVIDER", "compatible")
	t.Setenv("SKILL_AI_MODEL", "mock")
	t.Setenv("SKILL_AI_KEY", "")
	t.Setenv("SKILL_AI_URL", srv.URL)
	gen(id, studioPrompt{Mode: "ai", Prompt: "拦截刀光", Scenes: []game.AnimationScene{}}, 200)
	revised := gen(id, studioPrompt{Mode: "ai", Prompt: "横扫调色", Scenes: p.Scenes, Outcomes: p.Outcomes}, 200)
	if revised.Outcomes.Down.Text != "倒地" {
		t.Fatal(revised)
	}
	if b, e := s.AnimationBook(id); e != nil || b.Revision != 0 || b.Published != nil {
		t.Fatal("preview must not write", e, b)
	}
}
