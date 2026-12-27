package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"strings"
	"testing"
)

func TestAdminRBAC(t *testing.T) {
	c, s := adminFixture(t)
	root := adminLogin(t, c.router)
	router := gin.New()
	registerAdmin(router, s, AdminOptions{})
	for _, r := range router.Routes() {
		if !strings.HasPrefix(r.Path, "/admin/api/") {
			continue
		}
		p := strings.TrimPrefix(r.Path, "/admin/api")
		if p == "/login" || p == "/logout" || p == "/me" || strings.HasPrefix(p, "/system/") {
			continue
		}
		if adminRoutes[r.Method+" "+p] == "" {
			t.Errorf("unmapped %s %s", r.Method, p)
		}
	}
	call := func(token, method, path, body string, want int) string {
		return string(adminCall(t, c.router, method, "/admin/api"+path, token, body, want))
	}
	role := `{"revision":0,"name":"队务","original":"","permissions":["teams.view"],"remove":false}`
	call(root, "POST", "/system/roles", role, 204)
	call(root, "POST", "/system/roles", role, 409)
	input := `{"revision":1,"username":"helper","label":"客服","enabled":true,"roles":["队务","财务管理员"],"password":"temporary-only-123","create":true}`
	call(root, "POST", "/system/accounts", strings.Replace(input, "helper", "operator", 1), 400)
	call(root, "POST", "/system/accounts", input, 204)
	login := func() string {
		var out struct {
			Token    string
			Identity adminIdentity
		}
		if err := json.Unmarshal([]byte(call("", "POST", "/login", `{"username":"helper","password":"temporary-only-123"}`, 200)), &out); err != nil || out.Identity.Root || out.Token == "" {
			t.Fatal("identity")
		}
		return out.Token
	}
	helper := login()
	call(helper, "GET", "/teams", "", 200)
	call(helper, "GET", "/wallets", "", 200)
	call(helper, "GET", "/system/permissions", "", 403)
	call(helper, "POST", "/system/roles", role, 403)
	call(helper, "POST", "/players/1/card-grants", "{}", 403)
	call(helper, "GET", "/players/1/card-grants", "", 403)
	call(helper, "GET", "/players", "", 403)
	call(root, "POST", "/system/roles", `{"revision":2,"name":"队务","original":"队务","permissions":[],"remove":false}`, 204)
	call(helper, "GET", "/teams", "", 403)
	call(helper, "GET", "/wallets", "", 200)
	update := strings.NewReplacer(`"revision":1`, `"revision":3`, `"create":true`, `"create":false`, `"enabled":true`, `"enabled":false`, `temporary-only-123`, ``).Replace(input)
	call(root, "POST", "/system/accounts", update, 204)
	call(helper, "GET", "/wallets", "", 401)
	call(root, "POST", "/system/accounts", strings.NewReplacer(`"revision":3`, `"revision":4`, `"enabled":false`, `"enabled":true`).Replace(update), 204)
	call(helper, "GET", "/wallets", "", 401)
	helper = login()
	call(root, "POST", "/system/accounts", strings.NewReplacer(`"revision":3`, `"revision":5`, `"enabled":false`, `"enabled":true`, `"password":""`, `"password":"new-secret-1234"`).Replace(update), 204)
	call(helper, "GET", "/me", "", 401)
	events := call(root, "GET", "/system/events", "", 200)
	directory := call(root, "GET", "/system/permissions", "", 200)
	if !strings.Contains(events, `"operator":"helper"`) || !strings.Contains(events, "禁用管理员") || strings.Contains(events+directory, "secret") || strings.Contains(directory, "$2a$") {
		t.Fatal("audit/secret handling")
	}
}
