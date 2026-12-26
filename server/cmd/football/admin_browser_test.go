package main

import (
	"football/internal/api"
	"football/internal/game"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Opt-in fixture: never opens football-demo.db or binds the player's 8080 port.
func TestAdminBrowser(t *testing.T) {
	state, password := os.Getenv("ADMIN_BROWSER_STATE"), os.Getenv("ADMIN_BROWSER_PASSWORD")
	if state == "" || password == "" {
		t.Skip("仅显式启用隔离浏览器联调时启动")
	}
	parent := filepath.Dir(state)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		t.Fatal("联调状态目录不存在")
	}
	db, err := openDemo(filepath.Join(t.TempDir(), "admin-browser.db"))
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
	webDir := os.Getenv("ADMIN_BROWSER_WEB_DIR")
	if webDir == "" {
		webDir = "../../../admin/dist"
	}
	dir, err := filepath.Abs(webDir)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.ReleaseMode)
	service := game.New(db, true)
	if os.Getenv("ADMIN_BROWSER_FIXTURE") == "wallet" {
		seedAdminBrowserWallet(t, db, service)
	}
	srv := httptest.NewServer(api.New(service, api.AdminOptions{Username: "browser-test", Password: password, WebDir: dir}))
	defer srv.Close()
	if err := os.WriteFile(state, []byte(srv.URL+"/admin/"), 0600); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ticker.C:
			if _, err := os.Stat(state + ".stop"); err == nil {
				return
			}
		case <-timer.C:
			t.Fatal("隔离浏览器联调超时")
		}
	}
}

func seedAdminBrowserWallet(t *testing.T, db *gorm.DB, service *game.Service) {
	t.Helper()
	if err := service.RegisterWithLineup("linchuan", "browser-only-password", "金牌教练", "海港联队", true); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterWithLineup("yunfan", "browser-only-password", "青训教头", "北城竞技", false); err != nil {
		t.Fatal(err)
	}
	ids := map[string]uint64{}
	var rows []struct {
		ID       uint64
		Username string
	}
	if err := db.Table("game_accounts").Select("id,username").Where("username IN ?", []string{"linchuan", "yunfan"}).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		ids[row.Username] = row.ID
	}
	for _, step := range []struct {
		username, key, currency, direction, reason string
		amount                                     int64
	}{
		{"linchuan", "browser-linchuan-vouchers-1", game.WalletCurrencyVouchers, "grant", "新赛季点券发放", 200},
		{"linchuan", "browser-linchuan-vouchers-2", game.WalletCurrencyVouchers, "grant", "联调发放点券", 120},
		{"linchuan", "browser-linchuan-coins-1", game.WalletCurrencyCoins, "grant", "赛季活动金币发放", 1200},
		{"linchuan", "browser-linchuan-coins-2", game.WalletCurrencyCoins, "deduct", "异常交易扣减", 150},
		{"linchuan", "browser-linchuan-vouchers-3", game.WalletCurrencyVouchers, "deduct", "误操作扣减", 40},
		{"yunfan", "browser-yunfan-coins-1", game.WalletCurrencyCoins, "grant", "新手俱乐部奖励", 860},
		{"yunfan", "browser-yunfan-vouchers-1", game.WalletCurrencyVouchers, "grant", "赛事参与点券", 100},
	} {
		id, ok := ids[step.username]
		if !ok {
			t.Fatalf("missing fixture account %s", step.username)
		}
		if _, err := service.AdjustWallet(id, "browser-test", step.key, game.WalletAdjustment{Currency: step.currency, Direction: step.direction, Amount: step.amount, Reason: step.reason}); err != nil {
			t.Fatal(err)
		}
	}
}
