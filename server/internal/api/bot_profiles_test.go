package api

import (
	"encoding/json"
	"strings"
	"testing"

	"football/internal/game"
)

func TestAdminBotProfiles(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	const path = "/admin/api/teams/profiles"
	const ids = `{"ids":[1]}`
	adminCall(t, c.router, "POST", path+"/preview", "", ids, 401)
	adminCall(t, c.router, "PUT", path, "", `{"items":[]}`, 401)
	if _, err := s.BotBatch("test", game.BotInput{RequestID: "profile-test-1234", Low: 560, High: 560, Quantity: 1}, false); err != nil {
		t.Fatal(err)
	}
	preview := func() game.BotProfileChange {
		raw := adminCall(t, c.router, "POST", path+"/preview", token, ids, 200)
		var out struct{ Items []game.BotProfileChange }
		if json.Unmarshal(raw, &out) != nil || len(out.Items) != 1 || out.Items[0].After.ID != 1 {
			t.Fatal(string(raw))
		}
		return out.Items[0]
	}
	item := preview()
	item.After = item.Before
	item.After.Manager = "雨天也踢7"
	raw, err := json.Marshal(map[string]any{"items": []game.BotProfileChange{item}})
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	adminCall(t, c.router, "PUT", path, token, strings.Replace(body, `"id":1`, `"id":1,"is_bot":true`, 1), 400)
	got := adminCall(t, c.router, "PUT", path, token, body, 200)
	if string(got) != `{"updated":1}` || preview().Before != item.After {
		t.Fatal(string(got))
	}
	adminCall(t, c.router, "PUT", path, token, body, 409)
}

func TestAdminBotProfilesFullBatch(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	rows, err := s.BotBatch("test", game.BotInput{RequestID: "profile-full-batch", Low: 560, High: 560, Quantity: 100}, false)
	if err != nil {
		t.Fatal(err)
	}
	var ids []uint64
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	const path = "/admin/api/teams/profiles"
	request, err := json.Marshal(map[string]any{"ids": ids})
	if err != nil {
		t.Fatal(err)
	}
	raw := adminCall(t, c.router, "POST", path+"/preview", token, string(request), 200)
	var batch struct {
		Items []game.BotProfileChange `json:"items"`
	}
	if err := json.Unmarshal(raw, &batch); err != nil || len(batch.Items) != 100 {
		t.Fatalf("preview: %v, count %d", err, len(batch.Items))
	}
	for i := range batch.Items {
		batch.Items[i].After.Manager = strings.Repeat("球", 64)
		batch.Items[i].After.AvatarSeed = 2147483647
	}
	body, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	if got := adminCall(t, c.router, "PUT", path, token, string(body), 200); string(got) != `{"updated":100}` {
		t.Fatal(string(got))
	}
}
