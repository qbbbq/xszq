package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func TestAdminOptionalClubHTTP(t *testing.T) {
	_, s := adminFixture(t)
	r := gin.New()
	registerAdmin(r, s, AdminOptions{Username: "operator", Password: "test-only-password"})
	token := adminLogin(t, r)
	server := httptest.NewServer(r)
	defer server.Close()
	call := func(t *testing.T, method, path, body string, status int, out any) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+"/admin/api/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, status)
		}
		if out != nil {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	const club = `"club":"测试队",`
	t.Run("create", func(t *testing.T) {
		body := strings.Replace(adminPlayerJSON, club, "", 1)
		for _, bad := range []string{`"club":null,`, `"club":1,`, `"Club":"x",`, club + club} {
			call(t, "POST", "players", strings.Replace(adminPlayerJSON, club, bad, 1), 400, nil)
		}
		call(t, "POST", "players", strings.Replace(body, `"country":"中国",`, "", 1), 400, nil)
		var p struct{ Club *string }
		call(t, "POST", "players", body, 201, &p)
		if p.Club == nil || *p.Club != "" {
			t.Fatal("missing club must create an empty string")
		}
	})
	t.Run("edit", func(t *testing.T) {
		body := strings.NewReplacer("9001", "9002", `"player_id":900,`, `"player_id":902,`, "admin-test", "club-edit").Replace(adminPlayerJSON)
		call(t, "POST", "players", body, 201, nil)
		fields := strings.Replace(body, `"id":9002,"player_id":902,"code":"club-edit",`, "", 1)
		fields = strings.Replace(fields, "测试球员", "改名", 1)
		for _, tc := range []struct{ value, want string }{{"", "测试队"}, {`"club":"",`, ""}} {
			call(t, "PUT", "players/9002", strings.Replace(fields, club, tc.value, 1), 200, nil)
			var p struct{ Name, Club string }
			call(t, "GET", "players/9002", "", 200, &p)
			if p.Name != "改名" || p.Club != tc.want {
				t.Fatal(p)
			}
		}
	})
	t.Run("import", func(t *testing.T) {
		body := strings.Replace(importPayload, `"club":"示例队",`, "", 1)
		var preview struct{ Items []game.PlayerImportPreview }
		call(t, "POST", "player-imports/preview", body, 200, &preview)
		if len(preview.Items) != 1 || preview.Items[0].Error != "" {
			t.Fatal(preview)
		}
		var result game.PlayerImportResult
		call(t, "POST", "player-imports", body, 200, &result)
		if len(result.IDs) != 1 || result.IDs[0] != preview.Items[0].ID {
			t.Fatal(result.IDs)
		}
		var p struct{ Club *string }
		call(t, "GET", fmt.Sprintf("players/%d", result.IDs[0]), "", 200, &p)
		if p.Club == nil || *p.Club != "" {
			t.Fatal("missing import club must persist as empty")
		}
	})
}

func TestAdminPlayerClubs(t *testing.T) {
	c, _, db := adminFixtureDB(t)
	token := adminLogin(t, c.router)
	const players = "/admin/api/players"
	clubs := func() []string {
		t.Helper()
		var options struct{ Clubs []string }
		data := adminCall(t, c.router, "GET", "/admin/api/player-countries", token, "", 200)
		if err := json.Unmarshal(data, &options); err != nil {
			t.Fatal(err)
		}
		for i, club := range options.Clubs {
			if club == "" || strings.TrimSpace(club) != club || i > 0 && options.Clubs[i-1] >= club {
				t.Fatalf("expected sorted unique non-empty clubs, got %q at %d", club, i)
			}
		}
		return options.Clubs
	}
	for i, club := range []string{" Z测试队 ", "Z测试队", "A测试队", ""} {
		body := strings.NewReplacer("9001", fmt.Sprint(9001+i), "admin-test", fmt.Sprintf("club-%d", i), "测试队", club).Replace(adminPlayerJSON)
		adminCall(t, c.router, "POST", players, token, body, 201)
	}
	// Older profiles may contain padding that SQL TRIM does not remove.
	if err := db.Exec("UPDATE game_version_profiles SET club = ? WHERE version_id = 9002", "\tZ测试队\u3000").Error; err != nil {
		t.Fatal(err)
	}
	if got := clubs(); !slices.Contains(got, "Z测试队") || !slices.Contains(got, "A测试队") {
		t.Fatal("missing off-page clubs or untrimmed option", got)
	}
	adminCall(t, c.router, "DELETE", players+"/9003", token, "", 204)
	if got := clubs(); slices.Contains(got, "A测试队") || !slices.Contains(got, "Z测试队") {
		t.Fatal("deleted version still contributes clubs", got)
	}
	fields := strings.Replace(adminPlayerJSON, `"id":9001,"player_id":900,"code":"admin-test",`, "", 1)
	for _, id := range []string{"9001", "9002"} {
		adminCall(t, c.router, "PUT", players+"/"+id, token, strings.Replace(fields, "测试队", "", 1), 200)
	}
	if slices.Contains(clubs(), "Z测试队") {
		t.Fatal("cleared club still listed")
	}
}

func TestAdminPlayerCountriesAndFilters(t *testing.T) {
	c, _ := adminFixture(t)
	const countries = "/admin/api/player-countries"
	const players = "/admin/api/players"
	adminCall(t, c.router, "GET", countries, "", "", 401)
	token := adminLogin(t, c.router)
	options := func() ([]string, int) {
		var out struct {
			Items []string `json:"items"`
			Next  int      `json:"next_id"`
		}
		if err := json.Unmarshal(adminCall(t, c.router, "GET", countries, token, "", 200), &out); err != nil || out.Next <= 0 || out.Items == nil {
			t.Fatal(out, err)
		}
		return out.Items, out.Next
	}
	_, id := options()
	for i := 0; i < 11; i++ {
		body := strings.NewReplacer("9001", fmt.Sprint(id+i), "admin-test", fmt.Sprintf("player-%d", id+i), "中国", "测试国").Replace(adminPlayerJSON)
		adminCall(t, c.router, "POST", players, token, body, 201)
		if i == 0 {
			adminCall(t, c.router, "POST", players, token, strings.Replace(body, fmt.Sprint(id), fmt.Sprint(id+1), 1), 409)
		}
	}
	items, next := options()
	if !slices.Contains(items, "测试国") || slices.Contains(items, "") || len(slices.Compact(items)) != len(items) || next != id+11 {
		t.Fatal(items, next)
	}
	for query, total := range map[string]int64{
		"country=测试国&player_type=custom&position=RW&quality=5&keyword=player-&page_size=10&page=2": 11,
		"country=测试国&player_type=active": 0, "country=测试国&player_type=retired": 0, "country=测试": 0,
	} {
		var page game.CatalogPage
		data := adminCall(t, c.router, "GET", players+"?"+query, token, "", 200)
		if err := json.Unmarshal(data, &page); err != nil || page.Total != total || total == 11 && (len(page.Items) != 1 || page.Items[0].ID != uint64(id+10)) {
			t.Fatal(query, page, err)
		}
	}
	adminCall(t, c.router, "GET", players+"?player_type=unknown", token, "", 400)
	adminCall(t, c.router, "DELETE", fmt.Sprintf("%s/%d", players, id+10), token, "", 204)
	if _, after := options(); after != next {
		t.Fatal("删除后编号被复用", after)
	}
	for i := 1; i <= 8; i++ {
		body := strings.NewReplacer("9001", fmt.Sprint(next+i), "admin-test", fmt.Sprintf("type-%d", i), "中国", "类型测试", `"quality":5`, fmt.Sprintf(`"quality":%d`, i)).Replace(adminPlayerJSON)
		adminCall(t, c.router, "POST", players, token, body, 201)
	}
	for kind, want := range map[string][]int{"active": {1, 2, 3, 7}, "retired": {4}, "custom": {5, 6, 8}} {
		var page game.CatalogPage
		data := adminCall(t, c.router, "GET", players+"?country=类型测试&player_type="+kind, token, "", 200)
		if err := json.Unmarshal(data, &page); err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, item := range page.Items {
			got = append(got, item.Quality)
		}
		if !slices.Equal(got, want) {
			t.Fatal(kind, got, want)
		}
	}
}
