package api

import (
	"encoding/json"
	"strings"
	"testing"

	"football/internal/game"
)

func TestAdminStarterKit(t *testing.T) {
	c, _ := adminFixture(t)
	const path = "/admin/api/starter-kit"
	const body = `{"revision":1,"items":[{"id":106,"quantity":9999}],"cards":[{"version_id":101,"level":9,"quantity":999}],"gear":[{"kind":"boots","level":0,"quantity":1}]}`
	for _, p := range []string{path, path + "/options"} {
		adminCall(t, c.router, "GET", p, "", "", 401)
	}
	adminCall(t, c.router, "PUT", path, "", body, 401)
	token := adminLogin(t, c.router)
	var opts game.StarterKitOptions
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path+"/options", token, "", 200), &opts); err != nil || len(opts.Items) != 11 || len(opts.Gear) != 3 || len(opts.Cards) == 0 || opts.Cards[0].VersionID == 0 || opts.Cards[0].Name == "" || opts.Cards[0].Quality == 0 {
		t.Fatal("options", err)
	}
	get := func() string { return string(adminCall(t, c.router, "GET", path, token, "", 200)) }
	before := get()
	var defaults game.StarterKit
	if err := json.Unmarshal([]byte(before), &defaults); err != nil || defaults.Revision != 1 || len(defaults.Gear) != 3 || len(defaults.Cards) != 2 || defaults.Items[0].Quantity != 10 {
		t.Fatal(before)
	}
	for _, change := range [][2]string{
		{`"revision":1`, `"revision":1,"revision":1`}, {`"revision":1,`, ``}, {`"revision":1`, `"revision":0`},
		{`"items"`, `"Items"`}, {`[{"id":106,"quantity":9999}]`, `null`}, {`"id":106`, `"id":100`},
		{`"id":106`, `"id":106,"extra":1`}, {`9999`, `10000`}, {`9999`, `0`}, {`9999`, `2.0`},
		{`"level":0,`, ``}, {`"level":0`, `"level":10`}, {`"level":0`, `"level":-1`}, {`boots`, `BOOTS`},
		{`"level":9`, `"level":0`}, {`"level":9`, `"level":10`}, {`"version_id":101`, `"version_id":999999999`},
		{`"quantity":999}`, `"quantity":1000}`}, {`"quantity":1}`, `"quantity":2}`},
		{`"quantity":9999}`, `"quantity":1},{"id":106,"quantity":2}`},
		{`"quantity":999}`, `"quantity":1},{"version_id":101,"level":9,"quantity":2}`},
		{`"quantity":999}`, `"quantity":0}`}, {`"quantity":1}`, `"quantity":0}`},
	} {
		adminCall(t, c.router, "PUT", path, token, strings.Replace(body, change[0], change[1], 1), 400)
	}
	adminCall(t, c.router, "PUT", path, token, body+`{}`, 400)
	adminCall(t, c.router, "PUT", path, token, body+strings.Repeat(" ", 128<<10), 413)
	if get() != before {
		t.Fatal("invalid writes changed defaults")
	}
	updated := string(adminCall(t, c.router, "PUT", path, token, body, 200))
	adminCall(t, c.router, "PUT", path, token, body, 409)
	if updated != strings.Replace(body, `"revision":1`, `"revision":2`, 1) || get() != updated {
		t.Fatal(updated, get())
	}
	adminCall(t, c.router, "PUT", path, token, `{"revision":2,"items":[],"cards":[],"gear":[]}`, 200)
	if got := get(); got != `{"revision":3,"items":[],"cards":[],"gear":[]}` {
		t.Fatal(got)
	}
}
