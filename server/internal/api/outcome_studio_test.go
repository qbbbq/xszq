package api

import (
	"context"
	"encoding/json"
	"football/internal/game"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStudioEndingContinuation(t *testing.T) {
	end := game.AnimationEnding{MS: 2400, Power: 3, Color: "#FFFFFF"}
	plan := game.AnimationPlan{Name: "罗花圈", Version: 1, SkillID: 98, Trigger: "intercept", Scenes: localScenes(studioPrompt{Prompt: "罗花圈"}), Outcomes: &game.AnimationOutcomes{Down: end, Exit: end, Injury: end}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("request")
			http.Error(w, "bad", 400)
			return
		}
		var turn struct {
			Outcomes    *game.AnimationOutcomes
			Instruction string
		}
		if json.Unmarshal([]byte(req.Messages[1].Content), &turn) != nil || turn.Outcomes == nil {
			t.Error("no endings")
			http.Error(w, "bad", 400)
			return
		}
		turn.Outcomes.Injury.Text = "痛！"
		switch turn.Instruction {
		case "丢失":
			turn.Outcomes = nil
		case "非法":
			turn.Outcomes.Exit.MS = 7001
		}
		raw, _ := json.Marshal(studioStoryboard{Scenes: plan.Scenes, Outcomes: turn.Outcomes})
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(raw)}}}})
	}))
	defer srv.Close()
	for _, prompt := range []string{"加受伤台词", "丢失", "非法"} {
		reply, err := studioModel(context.Background(), studioConfig{endpoint: srv.URL, model: "stub"}, plan, prompt)
		if prompt != "加受伤台词" {
			if err == nil {
				t.Fatal(prompt)
			}
			continue
		}
		if err != nil || reply.Outcomes.Injury.Text != "痛！" || reply.Outcomes.Exit != end || plan.Outcomes.Injury.Text != "" {
			t.Fatal(err, reply)
		}
	}
}
