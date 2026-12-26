package api

import (
	"football/internal/match"
	"strings"
	"testing"
)

func TestTacticsAPI(t *testing.T) {
	c := newTestClient(t, true)
	const body = `{"penalty":[8,7],"direct":[6,5],"indirect":4,"left_corner":3,"right_corner":2,"throw_in":1,"corner_plan":"near"}`
	c.call("tactics", "", "", 401, nil)
	c.call("tactics", body, "", 401, nil)
	c.call("register", `{"username":"a","password":"example-password","manager":"a","club":"a","lineup_a":true}`, "", 201, nil)
	c.call("register", `{"username":"b","password":"example-password","manager":"b","club":"b"}`, "", 201, nil)
	c.login("a")
	before := c.call("tactics", "", "", 200, nil)
	if got := c.call("tactics", body, "", 200, nil); got != body {
		t.Fatal(got)
	}
	for _, bad := range []string{`{}`, `{"owner":1,` + body[1:], `{"indirect":4,` + body[1:], strings.Replace(body, "near", "bad", 1), strings.Replace(body, "[8,7]", "[8]", 1), strings.Replace(body, "[8,7]", "[8,7,0]", 1), strings.Replace(body, "[8,7]", "[8,8]", 1), strings.Replace(body, "[8,7]", "[12,7]", 1), strings.Replace(body, "[8,7]", "[null,7]", 1)} {
		c.call("tactics", bad, "", 400, nil)
	}
	if c.call("tactics", "", "", 200, nil) != body {
		t.Fatal("invalid save changed plan")
	}
	c.login("b")
	if c.call("tactics", "", "", 200, nil) != before {
		t.Fatal("cross-team read")
	}
	c.call("tactics", body, "", 400, nil)
	if strings.Contains(c.call("contests/visit", `{"id":1}`, "", 200, nil), "corner_plan") {
		t.Fatal("private plan exposed")
	}
}

func TestAttributePracticeRoutes(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"a","password":"example-password","manager":"a","club":"a"}`, "", 201, nil)
	c.login("a")
	for _, path := range []string{"practice", "skill-drill", "crown-drill", "red-black-drill"} {
		var r match.Report
		raw := c.call(path, `{}`, "", 200, &r)
		if !strings.HasPrefix(r.Rules, "attributes-v1") || strings.Contains(raw, "resistance") || r.Events[len(r.Events)-1].MS != 5400000 {
			t.Errorf("%s: %s", path, r.Rules)
		}
		for _, p := range r.Players {
			if p.Attributes.Summary() != p.Stats {
				t.Errorf("%s: missing attributes", path)
				break
			}
		}
	}
}
