package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"football/internal/api"
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func TestGodotShopDraw(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行抽卡联调")
	}
	dir := t.TempDir()
	db, err := openDemo(filepath.Join(dir, "draw.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	s := game.New(db, true)
	password, admin := rand.Text(), rand.Text()
	if err := s.Register("whysss", password, "林远", "海风竞技"); err != nil {
		t.Fatal(err)
	}
	var owner uint64
	if err := db.Table("game_accounts").Select("id").Where("username = ? AND is_bot = ?", "whysss", false).Scan(&owner).Error; err != nil || owner == 0 {
		t.Fatalf("临时账号查询失败: %v", err)
	}
	cfg, err := s.DrawConfig("orange")
	if err != nil || len(cfg.Specials) != 2 || !cfg.Enabled {
		t.Fatalf("临时橙池不可用: %v", err)
	}
	for i := range cfg.Bands {
		cfg.Bands[i].BP = 0
	}
	cfg.Specials[0].BP, cfg.Specials[1].BP = 10000, 0
	if _, err := s.PublishDraw("wallet-admin", cfg); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.ReleaseMode)
	srv := httptest.NewUnstartedServer(api.New(s, api.AdminOptions{Username: "wallet-admin", Password: admin}))
	defer srv.Close()
	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil || host != "127.0.0.1" || port == "8080" || port == "18080" {
		t.Fatal("需要独立的本机临时端口")
	}
	srv.Start()
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--path", "../../../client", "--windowed", "--resolution", "1280x720",
		"--max-fps", "60", "--log-file", filepath.Join(dir, "godot.log"), "--script", "res://tests/shop_draw_live.gd", "--", "--live")
	cmd.Env = append(os.Environ(), "CLUB_PORT="+port, "CLUB_TEST_PORT="+port, "CLUB_ADMIN_PASSWORD="+admin,
		"CLUB_TEST_PASSWORD="+password, "CLUB_SHOTS="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("PASS: live shop draw")) || bytes.Contains(out, []byte("ERROR:")) {
		for _, secret := range []string{password, admin} {
			out = bytes.ReplaceAll(out, []byte(secret), []byte("[redacted]"))
		}
		t.Fatalf("抽卡联调失败: %v\n%s", err, out)
	}
	w, err := s.Wallet(owner, "vouchers", "all", 1, 10)
	if err != nil || w.Total != 5 || len(w.Items) != 5 || w.Balances.Vouchers != 0 {
		t.Fatalf("点券流水或余额错误: %v", err)
	}
	for i, cost := range []int64{100, 1000, 1000, 2000} {
		entry := w.Items[3-i]
		var count int64
		err := db.Table("game_draw_rounds r").Joins("JOIN game_draw_awards a ON a.round_id = r.id").
			Joins("JOIN game_cards c ON c.id = a.card_id AND c.version_id = a.version_id AND c.owner_id = r.owner_id").
			Where("r.owner_id = ? AND r.wallet_entry_id = ? AND r.cost = ? AND r.status = ?", owner, entry.ID, cost, "shown").
			Distinct("a.card_id").Count(&count).Error
		if err != nil || entry.Source != "shop_draw" || entry.Delta != -cost || count != []int64{1, 10, 10, 10}[i] {
			t.Fatalf("流水 %d 对账失败，实发 %d: %v", entry.ID, count, err)
		}
	}
	t.Log("PASS: live shop draw")
}
