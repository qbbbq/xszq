package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"football/internal/game"
)

const formationJSON = `{"enabled":false,"description":"测试模板","slots":[
{"slot_id":1,"zone":"goalkeeper","place":"mid_center","allowed_positions":["GK"]},
{"slot_id":2,"zone":"back","place":"mid_center","allowed_positions":["CB"]},
{"slot_id":3,"zone":"midfield","place":"mid_left","allowed_positions":["CF","CM"]},
{"slot_id":4,"zone":"midfield","place":"mid_center","allowed_positions":["CM"]},
{"slot_id":5,"zone":"midfield","place":"low_center","allowed_positions":["CDM"]},
{"slot_id":6,"zone":"midfield","place":"mid_right","allowed_positions":["RW"]},
{"slot_id":7,"zone":"front","place":"mid_center","allowed_positions":["CF","LW","RW"]}],"bonuses":[],"counters":[]}`

func TestAdminFormationPlaces(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const path = "/admin/api/formations/places"
	adminCall(t, c.router, "GET", path, "", "", 401)
	data := adminCall(t, c.router, "GET", path, token, "", 200)
	var result struct{ Items []map[string]any }
	if err := json.Unmarshal(data, &result); err != nil || len(result.Items) != 15 {
		t.Fatal(string(data))
	}
	for i, p := range result.Items {
		code := []string{"high", "mid", "low"}[i/5] + "_" + []string{"wide_left", "left", "center", "right", "wide_right"}[i%5]
		label, _ := p["label"].(string)
		if len(p) != 4 || p["code"] != code || p["row"] != float64(i/5) || p["column"] != float64(i%5) || !strings.ContainsAny(label, "左右中") {
			t.Fatal(p)
		}
	}
}

func TestAdminFormationFlow(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	adminCall(t, c.router, "GET", "/admin/api/formations", "", "", 401)
	var a, b game.Formation
	data := adminCall(t, c.router, "POST", "/admin/api/formations", token, formationJSON, 201)
	if err := json.Unmarshal(data, &a); err != nil {
		t.Fatal(err)
	}
	if a.Name != "1-4-1A" {
		t.Fatal(a.Name)
	}
	data = adminCall(t, c.router, "GET", fmt.Sprintf("/admin/api/formations/%d", a.ID), token, "", 200)
	var detail struct{ Slots []map[string]any }
	if err := json.Unmarshal(data, &detail); err != nil || len(detail.Slots) != 7 {
		t.Fatal(string(data))
	}
	for _, slot := range detail.Slots {
		if len(slot) != 4 || slot["slot_id"] == nil || slot["zone"] == nil || slot["place"] == nil || slot["allowed_positions"] == nil {
			t.Fatal(slot)
		}
	}
	data = adminCall(t, c.router, "POST", fmt.Sprintf("/admin/api/formations/%d/copy", a.ID), token, `{}`, 201)
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	if b.Name != "1-4-1B" || b.Enabled {
		t.Fatal(b.Name)
	}
	a.Enabled = true
	a.Bonuses = []game.FormationBonus{{Scope: "all", Stat: "attack", Percent: 20}}
	body, _ := json.Marshal(a.FormationInput)
	adminCall(t, c.router, "PUT", fmt.Sprintf("/admin/api/formations/%d", a.ID), token, string(body), 200)
	b.Counters = []game.FormationCounter{{TargetFormationID: a.ID, Scope: "all", Stat: "attack", Percent: 10}}
	body, _ = json.Marshal(b.FormationInput)
	adminCall(t, c.router, "PUT", fmt.Sprintf("/admin/api/formations/%d", b.ID), token, string(body), 200)
	data = adminCall(t, c.router, "POST", "/admin/api/formations/preview", token, fmt.Sprintf(`{"left_id":%d,"right_id":%d,"base_stats":[100,100,100,100,100]}`, a.ID, b.ID), 200)
	var preview game.FormationPreview
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Left.Slots[0].Label != "门将" || !strings.Contains(preview.Left.Slots[2].Label, "左") || preview.Left.Slots[0].FinalStats[0] != 108 || preview.Right.Slots[0].FinalStats[0] != 100 {
		t.Fatal(string(data))
	}
	adminCall(t, c.router, "GET", "/admin/api/formations?keyword=1-4-1&enabled=true&page=1&page_size=10", token, "", 200)
	adminCall(t, c.router, "GET", "/admin/api/formations/options", token, "", 200)
	adminCall(t, c.router, "DELETE", fmt.Sprintf("/admin/api/formations/%d", a.ID), token, "", 409)
	b.Counters = []game.FormationCounter{}
	body, _ = json.Marshal(b.FormationInput)
	adminCall(t, c.router, "PUT", fmt.Sprintf("/admin/api/formations/%d", b.ID), token, string(body), 200)
	adminCall(t, c.router, "DELETE", fmt.Sprintf("/admin/api/formations/%d", a.ID), token, "", 204)
	adminCall(t, c.router, "GET", fmt.Sprintf("/admin/api/formations/%d", a.ID), token, "", 404)
}

func TestAdminFormationStrictJSON(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	for _, body := range []string{
		"null", `{}`, formationJSON + ` {}`,
		strings.Replace(formationJSON, `"enabled":false`, `"enabled":null`, 1),
		strings.Replace(formationJSON, `"enabled":false`, `"Enabled":false`, 1),
		strings.Replace(formationJSON, `"enabled":false`, `"enabled":false,"enabled":true`, 1),
		strings.Replace(formationJSON, `"place":"mid_center",`, ``, 1),
		strings.Replace(formationJSON, `"place":"mid_center"`, `"place":null`, 1),
		strings.Replace(formationJSON, `"place":`, `"place":"mid_center","place":`, 1),
		strings.Replace(formationJSON, `"place":`, `"Place":`, 1),
		strings.Replace(formationJSON, `"place":`, `"x":60,"place":`, 1),
		strings.Replace(formationJSON, `"place":`, `"y":300,"place":`, 1),
		strings.Replace(formationJSON, `"place":`, `"label":"旧","place":`, 1),
		strings.Replace(formationJSON, `"slot_id":1`, `"slot_id":1.5`, 1),
		strings.Replace(formationJSON, `"allowed_positions":["GK"]`, `"allowed_positions":[null]`, 1),
		strings.Replace(formationJSON, `"bonuses":[]`, `"bonuses":[{"scope":"all","stat":"attack","percent":null}]`, 1),
	} {
		adminCall(t, c.router, "POST", "/admin/api/formations", token, body, 400)
	}
	adminCall(t, c.router, "POST", "/admin/api/formations", token, `{"description":"`+strings.Repeat("x", 33000)+`"}`, 413)
	for _, query := range []string{"page=0", "page_size=100", "enabled=0", "enabled=true&enabled=false", "other=1", "keyword=%ZZ"} {
		adminCall(t, c.router, "GET", "/admin/api/formations?"+query, token, "", 400)
	}
	adminCall(t, c.router, "POST", "/admin/api/formations/preview", token, `{"left_id":1,"right_id":1,"base_stats":[1,2,3,4]}`, 400)
	adminCall(t, c.router, "POST", "/admin/api/players", token, `{"name":"`+strings.Repeat("x", 9000)+`"}`, 413)
}
