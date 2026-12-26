package api

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

func TestMessageHTTPContract(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(filepath.Join(t.TempDir(), "messages.db")))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	s := game.New(db, true)
	c := &testClient{t: t, router: New(s, AdminOptions{Username: "operator", Password: "test-only-password"})}
	c.call("messages", `{"page":1}`, "", 401, nil)
	c.call("messages/read", `{"id":1}`, "", 401, nil)
	bulk := []string{"messages/read-all", "messages/delete-all"}
	for _, path := range bulk {
		c.call(path, `{"through_id":1}`, "", 401, nil)
	}
	for _, name := range []string{"first", "second"} {
		if err := s.Register(name, "example-password", name, name); err != nil {
			t.Fatal(err)
		}
	}
	c.login("first")
	for _, path := range bulk {
		for _, input := range []string{`{}`, `{"through_id":0}`, `{"through_id":-1}`, `{"through_id":9007199254740992}`,
			`{"through_id":"1"}`, `{"through_id":1,"owner_id":2}`, `{"through_id":1,"through_id":2}`, `{"through_id":1} {}`} {
			c.call(path, input, "", 400, nil)
		}
	}
	admin := adminLogin(t, c.router)
	publish := func(token, key, title string, status int) string {
		return string(walletAdminRequest(t, c.router, "POST", "/admin/api/announcements", token, key, "", fmt.Sprintf(`{"title":%q,"body":"正文"}`, title), status))
	}
	publish(c.token, "key", "标题", 401)
	publish(admin, "", "标题", 400)
	publish(admin, "key", " ", 400)
	if !strings.Contains(publish(admin, "key", "标题", 201), `"sent":2`) || !strings.Contains(publish(admin, "key", "标题", 200), `"replayed":true`) {
		t.Fatal("bad publish response")
	}
	publish(admin, "key", "changed", 409)
	c.call("messages", `{"page":0}`, "", 400, nil)
	c.call("messages", `{"page":1,"owner_id":2}`, "", 400, nil)
	var page struct {
		Items []struct {
			ID                    uint64
			Title, Body, Category string
			Read                  bool
			Created               int64 `json:"created_at"`
		}
		Total, Unread int
	}
	raw := c.call("messages", `{"page":1}`, "", 200, &page)
	if !strings.Contains(raw, `"has_claimable":false`) {
		t.Fatal(raw)
	}
	if page.Total != 1 || page.Unread != 1 || len(page.Items) != 1 || strings.Contains(raw, "owner_id") || !strings.Contains(raw, `"read":false`) {
		t.Fatal(raw)
	}
	m := page.Items[0]
	if m.Title != "标题" || m.Body != "正文" || m.Category != "announcement" || m.Created <= 0 {
		t.Fatal(m)
	}
	body, _ := json.Marshal(map[string]uint64{"id": m.ID})
	for range 2 {
		c.call("messages/read", string(body), "", 204, nil)
	}
	if !strings.Contains(c.call("team", "", "", 200, nil), `"unread_messages":0`) {
		t.Fatal("missing count")
	}
	c.login("second")
	c.call("messages/read", string(body), "", 404, nil)
	if !strings.Contains(c.call("team", "", "", 200, nil), `"unread_messages":1`) {
		t.Fatal("read leaked")
	}
	for i := range 10 {
		publish(admin, fmt.Sprint(i), "more", 201)
	}
	var p game.MessagePage
	c.call("messages", `{"page":2}`, "", 200, &p)
	if p.Total != 11 || p.ThroughID <= p.Items[0].ID {
		t.Fatal(p)
	}
	through := fmt.Sprintf(`{"through_id":%d}`, p.ThroughID)
	publish(admin, "late", "late", 201)
	for i, path := range bulk {
		for range 2 {
			if raw := c.call(path, through, "", 204, nil); raw != "" {
				t.Fatal(raw)
			}
		}
		c.login("second")
		c.call("messages", `{"page":1}`, "", 200, &p)
		if p.Total != []int64{12, 1}[i] || p.Unread != 1 || p.Items[0].Title != "late" || p.Items[0].Read {
			t.Fatal(p)
		}
	}
	c.call("messages/delete-all", fmt.Sprintf(`{"through_id":%d}`, p.ThroughID), "", 204, nil)
	c.login("second")
	c.call("messages", `{"page":1}`, "", 200, &p)
	if p.Total != 0 || p.Unread != 0 || p.ThroughID != 0 || len(p.Items) != 0 {
		t.Fatal(p)
	}
	c.login("first")
	c.call("messages", `{"page":1}`, "", 200, &p)
	if p.Total != 12 || p.Unread != 11 {
		t.Fatal(p)
	}
}
