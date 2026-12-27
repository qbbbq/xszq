package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"football/internal/game"
)

func portraitPayload(t *testing.T, size int, value byte) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	img.Pix[0], img.Pix[3] = value, 255
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return `{"png":"` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `","source":"https://example.org/来源","author":"摄影者","license":"CC BY 4.0"}`
}

func TestPortraitSync(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	const upload = "/admin/api/portraits"
	const players = "/admin/api/players"
	const bind = players + "/2600001/portrait"
	body := portraitPayload(t, 192, 10)
	adminCall(t, c.router, "POST", upload, "", body, 401)
	adminCall(t, c.router, "PUT", bind, "", "{}", 401)
	adminCall(t, c.router, "POST", upload, token, strings.Repeat(" ", 384<<10)+body, 413)
	for _, bad := range []string{
		portraitPayload(t, 191, 0),
		strings.Replace(body, `"png":"`, `"png":"data:image/png;base64,`, 1),
		strings.Replace(body, "摄影者", "  ", 1),
		strings.Replace(body, "CC BY 4.0", "", 1),
		strings.Replace(body, "https://example.org/来源", "", 1),
		`{"png":"x",` + body[1:],
		strings.Replace(body, `"png":"`, `"png":"`+strings.Repeat("A", 360000), 1),
	} {
		adminCall(t, c.router, "POST", upload, token, bad, 400)
	}
	put := func(body string) string {
		raw := adminCall(t, c.router, "POST", upload, token, body, 200)
		var out struct {
			File string `json:"file"`
		}
		if json.Unmarshal(raw, &out) != nil || out.File == "" {
			t.Fatal(string(raw))
		}
		return out.File
	}
	file := put(body)
	if put(body) != file || put(strings.Replace(body, "摄影者", "https://example.org/作者", 1)) != file {
		t.Fatal("different file on retry")
	}
	data := adminCall(t, c.router, "GET", "/v1/portraits/"+file, "", "", 200)
	if fmt.Sprintf("sync_%x.png", sha256.Sum256(data)) != file {
		t.Fatal(file)
	}
	credits := adminCall(t, c.router, "GET", "/v1/portrait-credits/"+file, "", "", 200)
	if string(credits) != `{"source":"https://example.org/来源","author":"摄影者","license":"CC BY 4.0"}` {
		t.Fatal(string(credits))
	}
	image := adminCall(t, c.router, "GET", "/admin/media/portraits/"+file, "", "", 200)
	meta := adminCall(t, c.router, "GET", "/admin/media/portrait-credits/"+file, "", "", 200)
	if string(image) != string(data) || string(meta) != string(credits) {
		t.Fatal("admin portrait or credits differ from game data")
	}
	missing := "sync_" + strings.Repeat("0", 64) + ".png"
	adminCall(t, c.router, "GET", "/v1/portraits/"+missing, "", "", 404)
	adminCall(t, c.router, "GET", "/v1/portrait-credits/face_default.png", "", "", 404)
	count := func() int64 {
		var page game.CatalogPage
		raw := adminCall(t, c.router, "GET", players+"?country=日本&missing_portrait=1", token, "", 200)
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		return page.Total
	}
	before := count()
	adminCall(t, c.router, "GET", players+"?missing_portrait=0", token, "", 400)
	assign := func(f, prev string, status int) {
		raw := adminCall(t, c.router, "PUT", bind, token, `{"file":"`+f+`","previous":"`+prev+`"}`, status)
		if status == 200 && string(raw) != `{"file":"`+f+`"}` {
			t.Fatal(string(raw))
		}
	}
	assign(missing, "face_default.png", 400)
	assign(file, "", 409)
	assign(file, "face_default.png", 200)
	assign(file, "face_default.png", 200)
	other := put(portraitPayload(t, 192, 11))
	assign(other, "face_default.png", 409)
	if count() != before-1 {
		t.Fatal("missing portrait total")
	}
	p, err := s.CatalogPlayer(2600001)
	if err != nil || p.PortraitDefault || p.PortraitFile != file {
		t.Fatal(p, err)
	}
	assign(other, file, 200)
	if _, err := s.UpdateCatalogPlayer(2600001, p.PlayerFields); err != game.ErrConflict {
		t.Fatalf("stale player update: %v", err)
	}
	adminCall(t, c.router, "POST", players, token, strings.Replace(adminPlayerJSON, `"portrait_file":""`, `"portrait_file":"`+missing+`"`, 1), 400)

	const imports = "/admin/api/player-imports"
	for _, path := range []string{imports, imports + "/preview"} {
		for _, bad := range []string{`"portrait_file":null`, `"portrait_file":"","portrait_file":""`, `"Portrait_file":""`} {
			adminCall(t, c.router, "POST", path, token, strings.Replace(importPayload, `"birthday":`, bad+`,"birthday":`, 1), 400)
		}
	}
	for _, f := range []string{missing, "static.png", "", file} {
		payload := strings.Replace(importPayload, `"birthday":""`, `"birthday":"","portrait_file":"`+f+`"`, 1)
		raw := adminCall(t, c.router, "POST", imports+"/preview", token, payload, 200)
		if f != file && f != "" {
			if bytes.Contains(raw, []byte(`"error":""`)) {
				t.Fatal(string(raw))
			}
			adminCall(t, c.router, "POST", imports, token, payload, 400)
			continue
		}
		if !bytes.Contains(raw, []byte(`"error":""`)) {
			t.Fatal(string(raw))
		}
		if f == "" {
			continue
		}
		var result game.PlayerImportResult
		raw = adminCall(t, c.router, "POST", imports, token, payload, 200)
		if json.Unmarshal(raw, &result) != nil || len(result.IDs) != 1 {
			t.Fatal(string(raw))
		}
		p, err = s.CatalogPlayer(result.IDs[0])
		if err != nil || p.PortraitDefault || p.PortraitFile != file {
			t.Fatal(p, err)
		}
		var card game.PortraitUpload
		if err := json.Unmarshal([]byte(portraitPayload(t, 192, 12)), &card); err != nil {
			t.Fatal(err)
		}
		upgrade := fmt.Sprintf(`{"version_id":%d,"original_file":%q,"png":"","card_png":%q,`, p.ID, file, card.PNG) + string(credits[1:])
		const pairs = "/admin/api/portrait-pairs"
		for _, bad := range []string{strings.Replace(upgrade, file, missing, 1), strings.Replace(upgrade, "摄影者", "其他作者", 1), strings.Replace(upgrade, "CC BY 4.0", "CC0", 1)} {
			adminCall(t, c.router, "POST", pairs, token, bad, 400)
		}
		var pair game.PortraitPair
		raw = adminCall(t, c.router, "POST", pairs, token, upgrade, 200)
		if json.Unmarshal(raw, &pair) != nil || pair.Original != file || pair.Card == file {
			t.Fatal(string(raw))
		}
		if got := adminCall(t, c.router, "GET", "/v1/portrait-credits/"+pair.Card, "", "", 200); !bytes.Equal(got, credits) {
			t.Fatal(string(got))
		}
		path := fmt.Sprintf("%s/%d/portrait", players, p.ID)
		adminCall(t, c.router, "PUT", path, token, fmt.Sprintf(`{"file":%q,"previous":%q,"pair_id":%q,"previous_pair_id":"","previous_default":false}`, pair.Card, file, pair.ID), 200)
		adminCall(t, c.router, "PUT", path, token, fmt.Sprintf(`{"file":%q,"previous":%q,"pair_id":%q,"previous_pair_id":%q}`, file, pair.Card, pair.ID, pair.ID), 200)
	}
}

func TestPortraitMissingFilter(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const players = "/admin/api/players"
	adminCall(t, c.router, "POST", players, token, adminPlayerJSON, 201)
	for _, tc := range []struct {
		file        string
		defaultFlag bool
		total       int64
	}{
		{"", false, 1}, {"face_default.png", false, 1}, {"static.png", true, 1}, {"static.png", false, 0},
	} {
		fields := adminPlayerJSON[strings.Index(adminPlayerJSON, `"name":`):]
		body := strings.Replace("{"+fields, `"portrait_file":"","portrait_default":false`, fmt.Sprintf(`"portrait_file":%q,"portrait_default":%t`, tc.file, tc.defaultFlag), 1)
		adminCall(t, c.router, "PUT", players+"/9001", token, body, 200)
		raw := adminCall(t, c.router, "GET", players+"?keyword=admin-test&missing_portrait=1", token, "", 200)
		var page game.CatalogPage
		if json.Unmarshal(raw, &page) != nil || page.Total != tc.total {
			t.Fatal(tc, string(raw))
		}
	}
}

func TestPortraitPairs(t *testing.T) {
	c, s, db := adminFixtureDB(t)
	token := adminLogin(t, c.router)
	const upload = "/admin/api/portrait-pairs"
	const players = "/admin/api/players"
	const edit = players + "/9001"
	const bind = edit + "/portrait"
	type pair struct{ ID, Original, Card string }
	body := func(id int, size int, value byte) string {
		var card game.PortraitUpload
		if err := json.Unmarshal([]byte(portraitPayload(t, size, value)), &card); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf(`{"version_id":%d,"card_png":%q,`, id, card.PNG) + portraitPayload(t, 192, 20)[1:]
	}
	data := body(9001, 192, 21)
	adminCall(t, c.router, "POST", upload, "", data, 401)
	adminCall(t, c.router, "POST", upload, token, strings.Repeat(" ", 768<<10)+data, 413)
	for _, bad := range []string{body(0, 192, 21), body(9001, 191, 21), strings.Replace(data, "摄影者", " ", 1), `{"png":"",` + data[1:]} {
		adminCall(t, c.router, "POST", upload, token, bad, 400)
	}
	var count int64
	if err := db.Table("game_portraits").Count(&count).Error; err != nil || count != 0 {
		t.Fatal("invalid pair published an image", count, err)
	}
	put := func(data string) pair {
		var p pair
		raw := adminCall(t, c.router, "POST", upload, token, data, 200)
		if json.Unmarshal(raw, &p) != nil || p.ID == "" || p.Original == p.Card {
			t.Fatal(string(raw))
		}
		return p
	}
	a := put(data)
	if put(strings.Replace(data, "摄影者", "其他署名", 1)) != a {
		t.Fatal("non-idempotent upload")
	}
	for _, file := range []string{a.Original, a.Card} {
		image := adminCall(t, c.router, "GET", "/v1/portraits/"+file, "", "", 200)
		credits := adminCall(t, c.router, "GET", "/v1/portrait-credits/"+file, "", "", 200)
		if fmt.Sprintf("sync_%x.png", sha256.Sum256(image)) != file || !bytes.Contains(credits, []byte("摄影者")) {
			t.Fatal(file, string(credits))
		}
	}
	other := put(body(2600001, 192, 22))
	if other.Original != a.Original || other.ID == a.ID {
		t.Fatal("expected one shared crop, separate pairs")
	}
	change := func(file, id, previous, oldPair string) string {
		return fmt.Sprintf(`"portrait_file":%q,"portrait_change":{"pair_id":%q,"previous":%q,"previous_pair_id":%q}`, file, id, previous, oldPair)
	}
	create := func(fields string) string { return strings.Replace(adminPlayerJSON, `"portrait_file":""`, fields, 1) }
	update := func(fields string) string {
		payload := create(fields)
		return "{" + payload[strings.Index(payload, `"name":`):]
	}
	for _, bad := range []string{
		change(a.Card, other.ID, "", ""), change(other.Original, other.ID, "", ""), change("static.png", a.ID, "", ""),
		change(other.Card, a.ID, "", ""), change(a.Card, a.ID, "stale", ""),
		strings.Replace(change(a.Card, a.ID, "", ""), `"previous":""`, `"previous":null`, 1),
		strings.Replace(change(a.Card, a.ID, "", ""), `"previous":""`, `"previous":"","previous":""`, 1),
	} {
		adminCall(t, c.router, "POST", players, token, create(bad), 400)
	}
	adminCall(t, c.router, "POST", players, token, create(change(a.Card, a.ID, "", "")), 201)
	check := func(path, file string, want pair) {
		t.Helper()
		var got struct {
			File string `json:"portrait_file"`
			Pair pair   `json:"portrait_pair"`
		}
		raw := adminCall(t, c.router, "GET", path, token, "", 200)
		if json.Unmarshal(raw, &got) != nil || got.File != file || got.Pair != want {
			t.Fatal(string(raw))
		}
	}
	check(edit, a.Card, a)
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	check(edit, a.Card, a)
	if raw := adminCall(t, c.router, "GET", players+"?keyword=admin-test", token, "", 200); !bytes.Contains(raw, []byte(a.Original)) {
		t.Fatal(string(raw))
	}
	assign := func(path, file, id, previous, oldPair string, status int) {
		t.Helper()
		adminCall(t, c.router, "PUT", path, token, fmt.Sprintf(`{"file":%q,"pair_id":%q,"previous":%q,"previous_pair_id":%q}`, file, id, previous, oldPair), status)
	}
	assign(players+"/2600001/portrait", other.Original, other.ID, "face_default.png", "", 200)
	assign(bind, a.Original, a.ID, a.Card, a.ID, 200)
	assign(bind, a.Original, a.ID, a.Card, a.ID, 200)
	check(edit, a.Original, a)
	check(players+"/2600001", other.Original, other)
	b := put(body(9001, 192, 23))
	check(edit, a.Original, a) // Upload alone, or abandoning an edit, cannot replace an active pair.
	if err := db.Exec(`CREATE TRIGGER reject_portrait BEFORE UPDATE ON game_version_profiles WHEN NEW.version_id=9001 BEGIN SELECT RAISE(ABORT,'test write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	adminCall(t, c.router, "PUT", edit, token, update(change(b.Card, b.ID, a.Original, a.ID)), 503)
	check(edit, a.Original, a)
	if err := db.Exec(`DROP TRIGGER reject_portrait`).Error; err != nil {
		t.Fatal(err)
	}
	adminCall(t, c.router, "PUT", edit, token, update(change(b.Original, b.ID, a.Original, a.ID)), 200)
	assign(bind, a.Card, a.ID, a.Original, a.ID, 409)
	adminCall(t, c.router, "PUT", edit, token, update(change(a.Card, a.ID, a.Original, a.ID)), 409)
	adminCall(t, c.router, "PUT", edit, token, update(change(other.Card, b.ID, a.Original, b.ID)), 400)
	adminCall(t, c.router, "PUT", edit, token, update(change("static.png", b.ID, a.Original, b.ID)), 400)
	adminCall(t, c.router, "PUT", edit, token, update(`"portrait_file":"`+b.Card+`"`), 409)
	check(edit, b.Original, b)
	assign(bind, other.Card, "", b.Original, a.ID, 409)
	adminCall(t, c.router, "PUT", edit, token, update(change(other.Card, "", b.Original, a.ID)), 409)
	check(edit, b.Original, b)
	adminCall(t, c.router, "PUT", edit, token, update(change(b.Card, b.ID, b.Original, b.ID)), 200)
	adminCall(t, c.router, "PUT", edit, token, update(`"portrait_file":"`+b.Card+`"`), 200)
	check(edit, b.Card, b)
	if err := s.SetPlayerPortrait(9001, other.Card, b.Card); err != nil {
		t.Fatal(err)
	}
	check(edit, other.Card, pair{})
	check(players+"/2600001", other.Original, other)
	adminCall(t, c.router, "PUT", edit, token, update(change(a.Original, a.ID, other.Card, "")), 200)
	check(edit, a.Original, a)
	adminCall(t, c.router, "PUT", edit, token, update(change(other.Card, "", a.Original, a.ID)), 200)
	check(edit, other.Card, pair{})
	assign(bind, a.Original, a.ID, other.Card, "", 200)
	for _, bad := range []string{`"pair_id":""`, `"previous_pair_id":""`, `"pair_id":null`, `"pair_id":"` + a.ID + `"`} {
		adminCall(t, c.router, "PUT", bind, token, fmt.Sprintf(`{"file":%q,"previous":%q,%s}`, a.Card, a.Original, bad), 400)
	}
	check(edit, a.Original, a)
}
