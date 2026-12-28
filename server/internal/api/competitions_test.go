package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"football/internal/game"
)

func TestAdminSkillConflicts(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/skill-conflicts"
	const body = `{"revision":0,"block_direct":true,"immune":true}`
	adminCall(t, c.router, "GET", path, "", "", 401)
	adminCall(t, c.router, "PUT", path, "", body, 401)
	token := adminLogin(t, c.router)
	read := func(want string) {
		t.Helper()
		got := adminCall(t, c.router, "GET", path, token, "", 200)
		if string(got) != want {
			t.Fatal(string(got))
		}
	}
	read(`{"revision":0,"block_direct":false,"immune":false}`)
	for _, bad := range []string{`{"revision":0,"immune":true}`, `{"revision":0,"block_direct":true,"immune":false,"extra":true}`, `{"revision":0,"block_direct":true,"immune":null}`} {
		adminCall(t, c.router, "PUT", path, token, bad, 400)
	}
	adminCall(t, c.router, "PUT", path, token, body, 200)
	adminCall(t, c.router, "PUT", path, token, body, 409)
	read(`{"revision":1,"block_direct":true,"immune":true}`)
	adminCall(t, c.router, "PUT", path, token, `{"revision":1,"block_direct":false,"immune":true}`, 200)
	read(`{"revision":2,"block_direct":false,"immune":true}`)
	adminCall(t, c.router, "PUT", path, token, `{"revision":2,"block_direct":false,"immune":true,"allow_tackle":true}`, 200)
	read(`{"revision":3,"block_direct":false,"immune":true,"allow_tackle":true}`)
	adminCall(t, c.router, "PUT", path, token, `{"revision":3,"block_direct":false,"immune":false}`, 200)
	read(`{"revision":4,"block_direct":false,"immune":false,"allow_tackle":true}`)
}

func TestAdminTransfer(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	rows, err := s.Skills()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID != 1000287 {
			continue
		}
		const path = "/admin/api/skills/1000287"
		edit := row.Edit
		send := func(method, url string, status int) []byte {
			t.Helper()
			body, _ := json.Marshal(edit)
			return adminCall(t, c.router, method, url, token, string(body), status)
		}
		edit.Config.Transfer.From = "opponent"
		send("PUT", path, 400)
		edit.Config.Transfer.From = "team"
		stat := edit.Config.Transfer.Stat
		edit.Config.Transfer.Stat = 6
		send("PUT", "/admin/api/skills/105", 400)
		edit.Config.Transfer.Stat = stat
		edit.Config.Transfer.Ratio = 120
		edit.Config.Transfer.Weighted = true
		trial := send("POST", path+"/trial", 200)
		if !strings.Contains(string(trial), "gain_seconds") {
			t.Fatal(string(trial))
		}
		send("PUT", path, 200)
		send("PUT", path, 409)
		edit.Revision++
		edit.Reset = true
		send("PUT", path, 200)
		return
	}
	t.Fatal("缺少志行风骨")
}

func TestAdminRebound(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	rows, err := s.Skills()
	if err != nil {
		t.Fatal(err)
	}
	var edit game.SkillEdit
	for _, row := range rows {
		if row.ID == 1000512 {
			edit = row.Edit
		}
	}
	const path = "/admin/api/skills/1000512"
	put := func(url string, status int) {
		t.Helper()
		body, _ := json.Marshal(edit)
		adminCall(t, c.router, "PUT", url, token, string(body), status)
	}
	put("/admin/api/skills/105", 400)
	edit.Config.Rebound.Cooldown = 2699
	put(path, 400)
	edit.Config.Rebound.Cooldown = 3300
	edit.Config.Rebound.Chance = 10001
	put(path, 400)
	edit.Config.Rebound.Chance = 1925
	edit.Config.Rebound.Block = true
	put(path, 200)
	put(path, 409)
	edit.Revision++
	edit.Reset = true
	put(path, 200)
	rows, err = s.Skills()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == 1000512 && !row.Custom && row.Edit.Config.Rebound.Chance == 1800 && row.Edit.Revision == 2 {
			return
		}
	}
	t.Fatal("补射未恢复默认")
}

func TestAdminSkills(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/skills"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	var rows []game.SkillRow
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path, token, "", 200), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == 105 {
			data, _ := json.Marshal(row.Edit)
			adminCall(t, c.router, "PUT", path+"/105", token, strings.Replace(string(data), `"cooldown":3000`, `"cooldown":2000`, 1), 400)
			adminCall(t, c.router, "POST", path+"/105/trial", token, string(data), 200)
			adminCall(t, c.router, "PUT", path+"/105", token, string(data), 200)
			adminCall(t, c.router, "PUT", path+"/105", token, string(data), 409)
			return
		}
	}
	t.Fatal("缺少蓝白加冕")
}

func TestAdminSkillsDribbleAndDirectSave(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const path = "/admin/api/skills/1000610"
	const base = `{"revision":0,"reset":false,"config":{"trigger":"dribble","cooldown":3000,"direct":0,"aim":0,"goal":0,"save":0,"yellow":0,"red":0,"effects":[],`
	var edit game.SkillEdit
	edit.Config.Contact.Chance = 10000
	edit.Config.Contact.Count = 1
	edit.Config.Contact.Duration = 180
	edit.Config.Contact.Target = "opponent"
	contact, _ := json.Marshal(edit.Config.Contact)
	rebound, _ := json.Marshal(edit.Config.Rebound)
	body := base + `"contact":` + string(contact) + `,"rebound":` + string(rebound) + `,"control":{"timing":"after","kind":"freeze","target":"opponent","chance":100,"radius":0,"count":1,"seconds":1,"stat":0,"loss":0},"protection":{"injury":30,"down":20,"exit":10,"seconds":0}}}`
	for _, bad := range []string{`"loss":0.5`, `"loss":0,"loss":0`, `"other":0`, `"loss":null`} {
		adminCall(t, c.router, "PUT", path, token, strings.Replace(body, `"loss":0`, bad, 1), 400)
	}
	adminCall(t, c.router, "POST", path+"/trial", token, body, 200)
	adminCall(t, c.router, "PUT", path, token, body, 200)
	read := func() game.SkillEdit {
		var rows []game.SkillRow
		if err := json.Unmarshal(adminCall(t, c.router, "GET", "/admin/api/skills", token, "", 200), &rows); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ID == 1000610 {
				return row.Edit
			}
		}
		t.Fatal("缺少突破版本")
		return game.SkillEdit{}
	}
	edit = read()
	if edit.Config.Control == nil || edit.Config.Protection == nil {
		t.Fatal(edit)
	}
	edit.Config.Trigger, edit.Config.DirectSave = "save", 35
	edit.Config.Control, edit.Config.Protection = nil, nil
	data, _ := json.Marshal(edit)
	adminCall(t, c.router, "PUT", path, token, string(data), 200)
	if got := read().Config; got.DirectSave != 35 || got.Control != nil || got.Protection != nil {
		t.Fatal(got)
	}
}

func TestAdminResistance(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/players/201/resistance"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	adminCall(t, c.router, "PUT", path, token, `{"rate":10001,"reset":false}`, 400)
	got := adminCall(t, c.router, "PUT", path, token, `{"rate":123,"reset":false}`, 200)
	if !strings.Contains(string(got), `"rate":123`) {
		t.Fatal(string(got))
	}
}

func TestAdminWeeklyLeague(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/league"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	raw := adminCall(t, c.router, "GET", path, token, "", 200)
	if !strings.Contains(string(raw), `"phase":"idle"`) || !strings.Contains(string(raw), `"group_size":16`) {
		t.Fatal(string(raw))
	}
	adminCall(t, c.router, "POST", path, token, `{"action":"open","id":0,"confirm":false,"round":0}`, 400)
	adminCall(t, c.router, "POST", path, token, `{"action":"pause","id":0,"confirm":true,"round":0}`, 400)
}

func TestLeagueAPI(t *testing.T) {
	c := newTestClient(t, true)
	c.call("contests/league", `{}`, "", 401, nil)
	c.call("contests/league/history", `{"page":1}`, "", 401, nil)
	c.call("contests/league/join", `{"season_id":1}`, "", 401, nil)
	c.call("register", `{"username":"coach1","password":"example-password","manager":"教练","club":"教练队"}`, "", 201, nil)
	c.login("coach1")
	var view map[string]string
	raw := c.call("contests/league", `{}`, "", 200, &view)
	if len(view) != 2 || view["message"] != "联赛尚未开启" || view["schedule"] != "常规周赛参考（北京时间，日期待定）\n报名：周一 00:00 至 周五 22:00\n首轮开赛：周六 09:00\n预计结束：周六 23:30\n结果公布：周日 00:00" {
		t.Fatal(raw)
	}
	c.call("contests/league/join", `{"season_id":1,"owner":2}`, "", 400, nil)
	c.call("contests/league/join", `{"season_id":1}`, "", 404, nil)
	c.call("contests/league/history", `{"page":1,"owner":2}`, "", 400, nil)
	c.call("contests/league/history", `{"page":0}`, "", 400, nil)
	var archive game.LeagueHistory
	c.call("contests/league/history", `{"page":1}`, "", 200, &archive)
	if archive.Items == nil || len(archive.Items) != 0 || archive.Page != 1 || archive.Honors.Seasons != 0 {
		t.Fatal(archive)
	}
	c.call("contests/league/results", `{}`, "", 404, nil)
	c.call("contests/league/replay", `{"season_id":1,"round":1}`, "", 404, nil)
}

func TestManagerDirectory(t *testing.T) {
	c, s := adminFixture(t)
	c.call("contests/managers", `{"page":1}`, "", 401, nil)
	c.call("register", `{"username":"coach1","password":"example-password","manager":"甲","club":"甲队"}`, "", 201, nil)
	c.login("coach1")
	_, err := s.BotBatch("test", game.BotInput{RequestID: "directory-bots-12345", Quantity: 6, Low: 560, High: 560}, false)
	if err != nil {
		t.Fatal(err)
	}
	c.call("register", `{"username":"coach2","password":"example-password","manager":"乙","club":"乙队"}`, "", 201, nil)
	var page game.TeamPage
	c.call("contests/managers", `{"page":1}`, "", 200, &page)
	if page.Total != 7 || len(page.Items) != 6 || page.Items[0].Manager != "乙" || !page.Items[1].IsBot {
		t.Fatal(page)
	}
	var view struct{ Players []any }
	raw := c.call("contests/visit", fmt.Sprintf(`{"id":%d}`, page.Items[0].ID), "", 200, &view)
	if len(view.Players) != 7 || strings.Contains(raw, `"coins"`) || strings.Contains(raw, `"cards"`) || strings.Contains(raw, `"username"`) {
		t.Fatal("公开阵容字段异常")
	}
	if !strings.Contains(raw, `"is_bot":false`) {
		t.Fatal("真人详情缺少身份")
	}
	bot := page.Items[1]
	var opponents game.TeamPage
	raw = c.call("contests/opponents", `{"page":1,"high":6993}`, "", 200, &opponents)
	if bot.AvatarSeed == 0 || !strings.Contains(raw, `"avatar_seed":`) || len(opponents.Items) != 7 ||
		opponents.Items[1].ID != bot.ID || opponents.Items[1].AvatarSeed != bot.AvatarSeed {
		t.Fatal(opponents)
	}
	raw = c.call("contests/visit", fmt.Sprintf(`{"id":%d}`, bot.ID), "", 200, nil)
	if !strings.Contains(raw, `"is_bot":true`) {
		t.Fatal("电脑详情缺少身份")
	}
	c.call("contests/visit", `{"id":1}`, "", 400, nil)
	c.call("contests/managers", `{"page":2}`, "", 200, &page)
	if len(page.Items) != 1 || !page.Items[0].IsBot {
		t.Fatal(page)
	}
}

func TestContestAPI(t *testing.T) {
	c := newTestClient(t, true)
	c.call("contests/history", `{}`, "", 401, nil)
	for _, user := range []string{"coach1", "coach2"} {
		c.call("register", fmt.Sprintf(`{"username":%q,"password":"example-password","manager":"教练","club":%q}`, user, user+"队"), "", 201, nil)
	}
	c.login("coach1")
	var page struct{ Items []struct{ ID uint64 } }
	raw := c.call("contests/opponents", `{"page":1,"kind":"human","keyword":"队","high":6993}`, "", 200, &page)
	if len(page.Items) != 1 || page.Items[0].ID != 2 || strings.Contains(raw, "password") {
		t.Fatal(raw)
	}
	c.call("contests/preview", `{"kind":"challenge","opponent":1}`, "", 400, nil)
	var preview struct{ ID uint64 }
	c.call("contests/preview", `{"kind":"challenge","opponent":2}`, "", 200, &preview)
	key := fmt.Sprintf(`{"id":%d}`, preview.ID)
	first := c.call("contests/start", key, "", 200, nil)
	c.login("coach2")
	c.call("contests/history", `{"page":1}`, "", 200, &page)
	if len(page.Items) != 1 || c.call("contests/replay", key, "", 200, nil) != first {
		t.Fatal("客队无法回看比赛")
	}
}

func TestAdminContestRecords(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	c.call("register", `{"username":"recordcoach","password":"example-password","manager":"教练","club":"主队"}`, "", 201, nil)
	c.login("recordcoach")
	c.call("contests/preview", `{"kind":"friendly"}`, "", 200, nil)
	c.call("contests/start", `{"id":1}`, "", 200, nil)
	adminCall(t, c.router, "GET", "/admin/api/contests", "", "", 401)
	history := adminCall(t, c.router, "GET", "/admin/api/contests?kind=friendly&page=1", token, "", 200)
	detail := adminCall(t, c.router, "GET", "/admin/api/contests/1", token, "", 200)
	if !strings.Contains(string(history), "海风练习队") || !strings.Contains(string(detail), "final_stats") {
		t.Fatal("缺少赛事记录或开赛属性")
	}
}
