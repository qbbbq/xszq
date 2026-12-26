package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAdminTeamGeneration(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const base = "/admin/api/teams"
	const input = `{"request_id":"preview-1234567890","low":560,"high":560,"tolerance":0,"quantity":2,"style":"","formation_id":0,"manager":"","club":"","preview":true}`
	adminCall(t, c.router, "POST", base+"/generate", "", input, 401)
	adminCall(t, c.router, "POST", base+"/generate", token, strings.Replace(input, `"quantity":2`, `"quantity":0`, 1), 400)
	first := adminCall(t, c.router, "POST", base+"/generate", token, input, 200)
	const reroll = `{"request_id":"preview-1234567890","index":1}`
	second := adminCall(t, c.router, "POST", base+"/reroll", token, reroll, 200)
	var before, after struct{ Items []json.RawMessage }
	if json.Unmarshal(first, &before) != nil || json.Unmarshal(second, &after) != nil || len(after.Items) != 2 || string(before.Items[0]) != string(after.Items[0]) {
		t.Fatal("重抽影响了其他行")
	}
	count := func(want int) {
		var data struct{ Total int }
		raw := adminCall(t, c.router, "GET", base+"?kind=bot&low=560&high=560", token, "", 200)
		if json.Unmarshal(raw, &data) != nil || data.Total != want || strings.Contains(string(raw), "password") {
			t.Fatalf("玩家数 %d，预期 %d", data.Total, want)
		}
	}
	count(0)
	for range 2 {
		adminCall(t, c.router, "POST", base+"/confirm", token, `{"request_id":"preview-1234567890"}`, 200)
	}
	count(2)
	adminCall(t, c.router, "POST", base+"/reroll", token, reroll, 409)
	raw := adminCall(t, c.router, "GET", base+"/1", token, "", 200)
	var detail struct {
		Score   int
		Members []struct{ Stats []int }
	}
	if json.Unmarshal(raw, &detail) != nil || detail.Score != 560 || len(detail.Members) != 7 || len(detail.Members[0].Stats) != 5 || strings.Contains(string(raw), "password") {
		t.Fatal("球队详情不完整")
	}
	direct := strings.ReplaceAll(strings.Replace(input, "preview-1234567890", "direct-12345678901", 1), "true", "false")
	for range 2 {
		adminCall(t, c.router, "POST", base+"/generate", token, direct, 200)
	}
	count(4)
	adminCall(t, c.router, "POST", base+"/regenerate", token, `{"ids":[1,2]}`, 200)
	count(4)
	adminCall(t, c.router, "POST", base+"/delete", token, `{"ids":[1,2]}`, 200)
	count(2)
}
