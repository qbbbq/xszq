package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAdminCardGrantsHTTP(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	player, id := walletPlayerAccount(t, c.router, s, "grantA", "Manager A", "Club A")
	_, other := walletPlayerAccount(t, c.router, s, "grantB", "Manager B", "Club B")
	path := func(id uint64) string { return fmt.Sprintf("/admin/api/players/%d/card-grants", id) }
	const body = `{"version_id":103,"level":9,"quantity":2,"reason":"  补发  "}`
	for _, auth := range []string{"", player.token} {
		adminCall(t, c.router, "GET", path(id), auth, "", 401)
		walletAdminRequest(t, c.router, "POST", path(id), auth, "k", "", body, 401)
	}
	post := func(owner uint64, key, data string, status int) []byte {
		return walletAdminRequest(t, c.router, "POST", path(owner), token, key, "", data, status)
	}
	post(id, "", body, 400)
	post(id, strings.Repeat("x", 129), body, 400)
	post(0, "k", body, 400)
	post(999999, "k", body, 404)
	for _, bad := range []string{body+`{}`, `{"admin":"fake",`+body[1:], `{"level":1,`+body[1:],
		strings.Replace(body, `"level":9,`, "", 1), strings.Replace(body, "level", "Level", 1),
		strings.Replace(body, "103", "0", 1), strings.Replace(body, "2", `"2"`, 1),
		strings.Replace(body, "2", "101", 1), strings.Replace(body, "2", "0", 1),
		strings.Replace(body, "9", "10", 1), strings.Replace(body, "9", "null", 1),
		strings.Replace(body, "补发", "", 1), strings.Replace(body, "补发", strings.Repeat("字", 201), 1)} {
		post(id, "k", bad, 400)
	}
	for _, q := range []string{"?page=0", "?page=1&page=2", "?page_size=51", "?keyword=x"} {
		adminCall(t, c.router, "GET", path(id)+q, token, "", 400)
	}
	first := post(id, "k", body, 200)
	var record map[string]any
	if json.Unmarshal(first, &record) != nil || len(record) != 10 || record["admin"] != "operator" || record["account_id"] != float64(id) ||
		record["reason"] != "补发" || record["version_id"] != 103.0 || record["level"] != 9.0 || record["quantity"] != 2.0 ||
		record["name"] == "" || record["id"].(float64) < 1 || record["created_at"].(float64) < 1e12 || len(record["card_ids"].([]any)) != 2 {
		t.Fatalf("record: %s", first)
	}
	if !bytes.Equal(first, post(id, "k", strings.Replace(body, "  补发  ", "补发", 1), 200)) { t.Fatal("replay changed") }
	post(other, "k", body, 409)
	post(id, "k", strings.Replace(body, "2", "3", 1), 409)
	second := post(id, "k2", body, 200)
	for q, want := range map[string]string{"":fmt.Sprintf(`{"total":2,"page":1,"page_size":10,"records":[%s,%s]}`,second,first),
		"?page=2&page_size=1":fmt.Sprintf(`{"total":2,"page":2,"page_size":1,"records":[%s]}`,first)} {
		if got := adminCall(t,c.router,"GET",path(id)+q,token,"",200); string(got)!=want { t.Fatalf("history: %s",got) }
	}
	if got := adminCall(t,c.router,"GET",path(other),token,"",200); !bytes.Contains(got, []byte(`"records":[]`)) { t.Fatal(string(got)) }
}
