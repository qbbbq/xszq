package api

import (
	"encoding/json"
	"fmt"
	"football/internal/game"
	"football/internal/match"
	"testing"
)

func TestNationAPI(t *testing.T) {
	c, s := adminFixture(t)
	const path = "/admin/api/nations"
	adminCall(t, c.router, "GET", path, "", "", 401)
	c.call("nations", "", "", 401, nil)
	token := adminLogin(t, c.router)
	var list struct {
		Seasons []game.NationSeason `json:"seasons"`
	}
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path, token, "", 200), &list); err != nil || len(list.Seasons) != 1 || list.Seasons[0].Status != "draft" {
		t.Fatal(err, list)
	}
	p, _ := walletPlayerAccount(t, c.router, s, "nationaluser", "coach", "club")
	var state game.NationState
	p.call("nations", "", "", 200, &state)
	if state.Season != nil {
		t.Fatal("草稿泄露")
	}
	season := list.Seasons[0]
	put := func(action string, code int) {
		b, err := json.Marshal(map[string]any{"action": action, "season": season})
		if err != nil {
			t.Fatal(err)
		}
		adminCall(t, c.router, "PUT", path, token, string(b), code)
	}
	put("publish", 200)
	put("publish", 409)
	p.call("nations", "", "", 200, &state)
	if state.Season == nil || len(state.Teams) != 5 || state.Remaining != 5 {
		t.Fatal("发布后状态异常")
	}
	play := fmt.Sprintf(`{"season":%d,"difficulty":1}`, season.ID)
	p.call("nations/play", play, "", 400, nil)
	var result game.NationResult
	for range 2 {
		p.call("nations/play", play, "match1", 200, &result)
	}
	if result.Report == nil {
		t.Fatal("缺少战报")
	}
	p.call("nations", "", "", 200, &state)
	if state.Remaining != 4 {
		t.Fatal(state.Remaining)
	}
	var h game.NationHistory
	query := fmt.Sprintf("?season=%d", season.ID)
	p.call("nations/history"+query, "", "", 200, &h)
	if len(h.Records) != 1 {
		t.Fatal(h)
	}
	var r match.Report
	p.call(fmt.Sprintf("nations/replay?id=%d", h.Records[0].ID), "", "", 200, &r)
	if r.Seed != result.Report.Seed || r.Score != result.Report.Score {
		t.Fatal("回放不一致")
	}
	adminCall(t, c.router, "GET", path+"/records"+query, token, "", 200)
	season = *state.Season
	put("end", 200)
	if err := s.SettleNations(); err != nil {
		t.Fatal(err)
	}
	p.call("nations/play", play, "late", 409, nil)
}
