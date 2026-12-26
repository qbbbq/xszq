package api

import (
	"encoding/json"
	"fmt"
	"football/internal/game"
	"strings"
	"testing"
)

func TestDrawHTTP(t *testing.T) {
	c, s := adminFixture(t)
	p, id := walletPlayerAccount(t, c.router, s, "drawhttp", "coach", "club")
	token := adminLogin(t, c.router)
	walletAdminRequest(t, c.router, "POST", fmt.Sprintf("/admin/api/wallets/%d/adjust", id), token, "fund", "", walletAdjustBody("vouchers", "grant", 3000, "test"), 200)
	c.call("draw", "", "", 401, nil)
	const body = `{"pool":"orange","revision":1}`
	p.call("draw/single", body, "", 400, nil)
	for _, raw := range []string{`{"pool":"orange","revision":1,"slot":0}`, `{"pool":"orange","revision":1,"round_id":0}`, `{"pool":"orange","revision":1,"revision":1}`, `{"pool":"orange","revision":1,"owner":1}`, `{"pool":"orange","revision":0}`} {
		p.call("draw/single", raw, "bad", 400, nil)
	}
	var back map[string]any
	first := p.call("draw/single", body, "pay", 200, &back)
	if len(back) != 2 || back["round_id"] == nil || back["backs"] != float64(5) || p.call("draw/single", body, "pay", 200, nil) != first {
		t.Fatal(first)
	}
	p.call("draw/ten", body, "pay", 409, nil)
	var state map[string]any
	raw := p.call("draw", "", "", 200, &state)
	for _, word := range []string{"version_id", "portrait", "special", "bands", "bp", "candidate", "weight"} {
		if strings.Contains(raw, word) {
			t.Fatal(raw)
		}
	}
	pending := state["pending"].(map[string]any)
	if len(pending) != 4 || pending["pool"] != "orange" || pending["revision"] != float64(1) || pending["round_id"] != back["round_id"] || pending["backs"] != float64(5) || state["result"] != nil {
		t.Fatal(raw)
	}
	base := fmt.Sprintf(`{"pool":"orange","revision":1,"round_id":%.0f`, back["round_id"])
	for _, suffix := range []string{`}`, `,"slot":null}`, `,"slot":5}`, `,"slot":-1}`, `,"slot":2,"slot":3}`} {
		p.call("draw/choose", base+suffix, "pick", 400, nil)
	}
	var result map[string]any
	res := p.call("draw/choose", base+`,"slot":0}`, "pick", 200, &result)
	if result["round_id"] != back["round_id"] || len(result["cards"].([]any)) != 1 || strings.Contains(res, "candidate") {
		t.Fatal(res)
	}
	raw = p.call("draw", "", "", 200, &state)
	got := state["result"].(map[string]any)
	if state["pending"] != nil || got["round_id"] != back["round_id"] || got["pool"] != "orange" || got["revision"] != float64(1) || len(got["cards"].([]any)) != 1 {
		t.Fatal(raw)
	}
	var ack map[string]any
	p.call("draw/shown", base+`}`, "seen", 200, &ack)
	if ack["shown"] != true {
		t.Fatal(ack)
	}
	p.call("draw", "", "pay", 200, &state)
	if state["owner_id"] != float64(id) || state["last_round_id"] != back["round_id"] || state["receipt_round_id"] != back["round_id"] || state["result"] != nil {
		t.Fatal("shown payment lost", state)
	}
	p.call("draw/ten", body, "stale", 409, nil)
	p.call("draw/ten", `{"pool":"orange","revision":1,"last_round_id":0}`, "late", 409, nil)
	p.call("draw/shown", base+`,"last_round_id":0}`, "extra", 400, nil)
	next := fmt.Sprintf(`{"pool":"orange","revision":1,"last_round_id":%.0f}`, back["round_id"])
	p.call("draw/ten", next, "ten", 200, &result)
	p.call("draw/ten", next, "ten", 200, nil)
	p.call("draw/ten", next, "another", 409, nil)
	p.call("draw/ten", body, "ten", 409, nil)
	p.call("draw", "", "pay", 200, &state)
	if state["receipt_round_id"] != back["round_id"] || state["last_round_id"] != result["round_id"] {
		t.Fatal("unrelated recovery", state)
	}
	p.call("draw", "", "unknown", 200, &state)
	if state["receipt_round_id"] != float64(0) {
		t.Fatal("unrelated key confirmed", state)
	}
	other, _ := walletPlayerAccount(t, c.router, s, "drawother", "other", "away")
	other.call("draw", "", "pay", 200, &state)
	if state["owner_id"] == float64(id) || state["last_round_id"] != float64(0) || state["receipt_round_id"] != float64(0) {
		t.Fatal("cross-account receipt", state)
	}
	if result["round_id"] == back["round_id"] || len(result["cards"].([]any)) != 10 {
		t.Fatal(result)
	}
	for _, path := range []string{"records", "stats"} {
		data := adminCall(t, c.router, "GET", "/admin/api/draw/"+path+"?username=drawhttp&club=club&pool=orange&revision=1", token, "", 200)
		if !strings.Contains(string(data), `"cost":1100`) || strings.Contains(string(data), "candidate") {
			t.Fatal(string(data))
		}
	}
}

func TestDrawAdminHTTP(t *testing.T) {
	c, s := adminFixture(t)
	const path = "/admin/api/draw"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	var admin struct {
		Configs  []game.DrawConfig `json:"configs"`
		CanWrite bool              `json:"can_write"`
	}
	data := adminCall(t, c.router, "GET", path, token, "", 200)
	if json.Unmarshal(data, &admin) != nil || !admin.CanWrite || len(admin.Configs) != 2 {
		t.Fatal(string(data))
	}
	cfg := admin.Configs[0]
	cfg.SinglePrice = 321
	b, _ := json.Marshal(cfg)
	adminCall(t, c.router, "PUT", path, token, string(b), 200)
	adminCall(t, c.router, "PUT", path, token, string(b), 409)
	audit := adminCall(t, c.router, "GET", path+"/audit?pool=orange&revision=2", token, "", 200)
	if !strings.Contains(string(audit), `"operator":"operator"`) {
		t.Fatal(string(audit))
	}
	cfg.Revision++
	cfg.Bands[0].BP++
	bad, _ := json.Marshal(cfg)
	adminCall(t, c.router, "PUT", path, token, string(bad), 400)
	for _, q := range []string{"pool=x", "page_size=51", "from=1&to=1", "revision=0", "owner_id=-1", "club=a&club=b", "extra=x"} {
		adminCall(t, c.router, "GET", path+"/records?"+q, token, "", 400)
	}
	for _, access := range []string{"read", "off", "typo"} {
		h := New(s, AdminOptions{Username: "operator", Password: "test-only-password", DrawAccess: access})
		k := adminLogin(t, h)
		code := 403
		if access == "read" {
			code = 200
		}
		for _, suffix := range []string{"", "/records", "/audit", "/stats"} {
			out := adminCall(t, h, "GET", path+suffix, k, "", code)
			if strings.Contains(string(out), `"can_write":true`) {
				t.Fatal(access)
			}
		}
		adminCall(t, h, "PUT", path, k, string(b), 403)
	}
}
