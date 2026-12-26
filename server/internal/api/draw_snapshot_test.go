package api

import (
	"encoding/json"
	"testing"
)

func TestDrawSnapshotHTTP(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	const path = "/admin/api/draw"
	var out struct {
		Configs []map[string]any `json:"configs"`
	}
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path, token, "", 200), &out); err != nil {
		t.Fatal(err)
	}
	config := out.Configs[0]
	snapshot, _ := config["catalog_snapshot"].(string)
	if snapshot == "" || snapshot == out.Configs[1]["catalog_snapshot"] {
		t.Fatal("missing pool-specific catalog snapshot")
	}
	put := func(status int) {
		body, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		adminCall(t, c.router, "PUT", path, token, string(body), status)
	}
	delete(config, "catalog_snapshot")
	put(409)
	config["catalog_snapshot"] = out.Configs[1]["catalog_snapshot"]
	put(409)
	config["catalog_snapshot"] = snapshot
	put(200)
}
