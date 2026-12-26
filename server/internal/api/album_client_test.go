package api

import (
	"context"
	"encoding/json"
	"football/internal/game"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGodotAlbum(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("未指定 Godot")
	}
	c, _, db := adminFixtureDB(t)
	c.call("register", `{"username":"albumlive","password":"example-password","manager":"小明","club":"南城"}`, "", 201, nil)
	c.login("albumlive")
	admin := adminLogin(t, c.router)
	const path = "/admin/api/album"
	var cfg game.AlbumConfig
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path, admin, "", 200), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Bonds[0].Enabled = true
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	adminCall(t, c.router, "PUT", path, admin, string(data), 200)
	for _, id := range cfg.Bonds[0].Members {
		for i := 0; i < 4; i++ {
			if err := db.Exec("INSERT INTO game_cards(owner_id,version_id,card_level,locked) VALUES(1,?,1,?)", id, i == 3).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	srv := httptest.NewServer(c.router)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--headless", "--path", "../../../client", "--script", "res://tests/album_bonds_live.gd")
	cmd.Env = append(os.Environ(), "ALBUM_TEST_URL="+srv.URL+"/v1/", "ALBUM_TEST_TOKEN="+c.token)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "PASS: album live") || strings.Contains(string(out), "SCRIPT ERROR") {
		t.Fatalf("%v: %s", err, out)
	}
	c.login("albumlive")
	var v game.AlbumView
	c.call("album", `{}`, "", 200, &v)
	if len(v.Progress.Equipped) != 1 || v.Progress.Equipped[0] != "duo" {
		t.Fatal("重登后装备丢失")
	}
	var records struct {
		Receipts []game.AlbumReceipt `json:"receipts"`
	}
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path+"/records?owner=1", admin, "", 200), &records); err != nil || len(records.Receipts) != 1 || len(records.Receipts[0].Cards) != 6 {
		t.Fatal("收据异常", err)
	}
}
