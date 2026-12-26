package api

import (
	"encoding/json"
	"strings"
	"testing"

	"football/internal/game"
)

func TestAlbumRoutes(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/album"
	adminCall(t, c.router, "GET", path, "", "", 401)
	c.call("album", `{}`, "", 401, nil)
	c.call("register", `{"username":"albumtest","password":"example-password","manager":"小明","club":"南城"}`, "", 201, nil)
	c.login("albumtest")
	adminCall(t, c.router, "GET", path, c.token, "", 401)
	admin := adminLogin(t, c.router)
	var config game.AlbumConfig
	raw := adminCall(t, c.router, "GET", path, admin, "", 200)
	if err := json.Unmarshal(raw, &config); err != nil || len(config.Bonds) != 12 || config.Revision != 1 {
		t.Fatal("missing starter groups", err)
	}
	var view game.AlbumView
	c.call("album", `{}`, "", 200, &view)
	if len(view.Config.Bonds) != 0 || view.Progress.Sequence != 0 || view.Progress.Counts == nil {
		t.Fatal("leaked drafts or invalid new user")
	}
	for i := range config.Bonds {
		config.Bonds[i].Enabled = true
	}
	input, _ := json.Marshal(config)
	adminCall(t, c.router, "PUT", path, admin, string(input), 200)
	adminCall(t, c.router, "PUT", path, admin, string(input), 409)
	adminCall(t, c.router, "PUT", path, admin, `{"revision":2}`, 400)
	c.call("album", `{}`, "", 200, &view)
	if len(view.Config.Bonds) != 12 || view.Config.Revision != 2 {
		t.Fatal("publication failed")
	}
	c.call("album/equip", `{"revision":2,"sequence":0,"equipped":["duo"],"title":""}`, "", 400, nil)
	c.call("album/collect", `{"cards":[],"revision":2,"sequence":0}`, "", 400, nil)
	if !strings.Contains(string(adminCall(t, c.router, "GET", path+"/sources", admin, "", 200)), `"bp":100,"group_size":1`) {
		t.Fatal("missing star pool")
	}
	adminCall(t, c.router, "GET", path+"/records?owner=1", admin, "", 200)
	adminCall(t, c.router, "GET", path+"/records?owner=999999", admin, "", 404)
	if !strings.Contains(string(adminCall(t, c.router, "GET", path+"/audits", admin, "", 200)), `"revision":2`) {
		t.Fatal("missing audit")
	}
}
