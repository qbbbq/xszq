package api

import (
	"encoding/json"
	"fmt"
	"football/internal/cards"
	"football/internal/game"
	"testing"
)

func TestStarterPacksAndCompactActions(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const route = "/admin/api/starter-kit"
	for _, amount := range []int{-1, 10000000} {
		adminCall(t, c.router, "PUT", route, token, fmt.Sprintf(`{"revision":1,"vouchers":%d,"items":[],"cards":[],"gear":[]}`, amount), 400)
	}
	adminCall(t, c.router, "PUT", route, token, `{"revision":1,"vouchers":888,"items":[{"id":110,"quantity":2},{"id":111,"quantity":2}],"cards":[],"gear":[]}`, 200)
	c.call("register", `{"username":"pack-test","password":"example-password","manager":"m","club":"c"}`, "", 201, nil)
	c.login("pack-test")
	var first struct {
		game.Snapshot
		Tag string `json:"catalog_tag"`
	}
	c.call("team?snapshot=1", "", "", 200, &first)
	if first.Wallet.Vouchers != 888 || first.Tag == "" || len(first.Versions) == 0 {
		t.Fatal("missing grant or catalog")
	}
	path := "actions?snapshot=1&catalog=" + first.Tag
	for _, item := range []int{110, 111} {
		body := fmt.Sprintf(`{"kind":"open_pack","item":%d}`, item)
		key := fmt.Sprint(item)
		var resp struct {
			Team    map[string]json.RawMessage `json:"team_snapshot"`
			Rewards map[uint64]int             `json:"rewards"`
		}
		short := c.call(path, body, key, 200, &resp)
		if resp.Team["versions"] != nil || resp.Team["version_profiles"] != nil || resp.Team["reuse_catalog"] == nil || len(resp.Rewards) != 1 {
			t.Fatal("expected compact snapshot")
		}
		expected := cards.Orange
		if item == 111 {
			expected = cards.Veteran
		}
		found := false
		for _, v := range first.Versions {
			if v.Quality == expected && resp.Rewards[v.ID] == 1 {
				found = true
			}
		}
		if !found {
			t.Fatal("wrong quality", item)
		}
		old := c.call("actions", body, key, 200, nil) + c.call("team", "", "", 200, nil)
		t.Logf("pack %d: old two JSON responses %d bytes; compact one %d bytes", item, len(old), len(short))
		if len(short) >= len(old) {
			t.Fatal("compact snapshot not smaller")
		}
	}
	c.call(path, `{"kind":"open_all","nice_count":0,"legend_count":0,"orange_count":1,"veteran_count":1}`, "batch", 200, nil)
	adminCall(t, c.router, "PUT", route, token, `{"revision":2,"vouchers":0,"items":[],"cards":[],"gear":[]}`, 200)
	c.login("pack-test")
	var after game.Snapshot
	c.call("team?snapshot=1&catalog=stale", "", "", 200, &after)
	if len(after.Versions) == 0 || len(after.Cards) != 4 || after.Wallet.Vouchers != 888 || after.Items[9].Available != 0 || after.Items[10].Available != 0 {
		t.Fatal("stale catalog, duplicate grant, or wrong pack counts")
	}
	c.call("register", `{"username":"no-grant","password":"example-password","manager":"m","club":"c"}`, "", 201, nil)
	c.login("no-grant")
	var empty game.Snapshot
	c.call("team", "", "", 200, &empty)
	if empty.Wallet.Vouchers != 0 {
		t.Fatal("zero not persisted")
	}
}
