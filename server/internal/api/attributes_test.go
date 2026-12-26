package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAttributeAdmin(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	raw := adminCall(t, c.router, "POST", "/admin/api/players", token, adminPlayerJSON, 201)
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil || row["base_attributes"] == nil {
		t.Fatal(string(raw))
	}
	v := row["base_attributes"].(map[string]any)
	v["shooting"] = 222
	data, _ := json.Marshal(v)
	edit := strings.Replace(adminPlayerJSON, `"id":9001,"player_id":900,"code":"admin-test",`, "", 1)
	edit = strings.Replace(edit, `"base_stats":[120,80,100,110,30]`, `"base_attributes":`+string(data), 1)
	const player = "/admin/api/players/9001"
	raw = adminCall(t, c.router, "PUT", player, token, edit, 200)
	if !strings.Contains(string(raw), `"attribute_source":"edited"`) || !strings.Contains(string(raw), `"shooting":222`) {
		t.Fatal(string(raw))
	}
	for _, bad := range []string{`"shooting":null`, `"shooting":10000`, `"shooting":1,"shooting":2`, `"resistance":1`} {
		adminCall(t, c.router, "PUT", player, token, strings.Replace(edit, `"shooting":222`, bad, 1), 400)
	}
	const path = "/admin/api/equipment/boots"
	body := `{"base_attributes":` + string(data) + `}`
	adminCall(t, c.router, "PUT", path, "", body, 401)
	adminCall(t, c.router, "PUT", path, token, body, 200)
	raw = adminCall(t, c.router, "GET", path, token, "", 200)
	if !strings.Contains(string(raw), `"shooting":222`) {
		t.Fatal(string(raw))
	}
	for _, bad := range []string{`{}`, `{"base_attributes":{}}`, strings.Replace(body, `"shooting":222`, `"shooting":null`, 1), strings.Replace(body, `"shooting":222`, `"shooting":-1`, 1)} {
		adminCall(t, c.router, "PUT", path, token, bad, 400)
	}
}
