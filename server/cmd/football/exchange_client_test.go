package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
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

func TestGodotExchange(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行交易联调")
	}
	dir := t.TempDir()
	db, err := openDemo(filepath.Join(dir, "exchange.db"))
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
	seller, buyer, admin := rand.Text(), rand.Text(), rand.Text()
	var ids [2]uint64
	for i, a := range []struct{ name, pass, manager, club string }{
		{"coast", seller, "林远", "海风竞技"}, {"river", buyer, "江帆", "江城联队"},
	} {
		if err := s.Register(a.name, a.pass, a.manager, a.club); err != nil {
			t.Fatal(err)
		}
		if err := db.Table("game_accounts").Select("id").Where("username = ? AND is_bot = ?", a.name, false).Scan(&ids[i]).Error; err != nil || ids[i] == 0 {
			t.Fatalf("临时玩家查询失败: %v", err)
		}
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
		"--max-fps", "60", "--log-file", filepath.Join(dir, "godot.log"), "--script", "res://tests/exchange_live.gd", "--", "--live")
	cmd.Env = append(os.Environ(), "CLUB_PORT="+port, "CLUB_TEST_PORT="+port, "CLUB_ADMIN_PASSWORD="+admin,
		"CLUB_SELLER_PASSWORD="+seller, "CLUB_BUYER_PASSWORD="+buyer,
		fmt.Sprintf("CLUB_SELLER_ID=%d", ids[0]), fmt.Sprintf("CLUB_BUYER_ID=%d", ids[1]))
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("PASS: live exchange")) || bytes.Contains(out, []byte("ERROR:")) {
		for _, secret := range []string{seller, buyer, admin} {
			out = bytes.ReplaceAll(out, []byte(secret), []byte("[redacted]"))
		}
		t.Fatalf("交易联调失败: %v\n%s", err, out)
	}

	// 按发生顺序核对两方所有点券流水和独立未读通知，包括反向转售。
	for i, deltas := range [][]int64{{2280, 950, 190, -400, -600}, {20000, -2400, -1000, -200, -100, -1000, -100, 380, 570}} {
		w, err := s.Wallet(ids[i], "vouchers", "all", 1, 10)
		if err != nil || len(w.Items) != len(deltas) || w.Total != int64(len(deltas)) {
			t.Fatalf("玩家 %d 流水笔数 %d: %v", i, w.Total, err)
		}
		m, err := s.Messages(ids[i], 1)
		if err != nil || m.Total != w.Total || m.Unread != m.Total || len(m.Items) != len(deltas) {
			t.Fatalf("玩家 %d 通知数 %d 未读 %d: %v", i, m.Total, m.Unread, err)
		}
		var balance int64
		for j, delta := range deltas {
			balance += delta
			k := len(deltas) - 1 - j
			e, msg := w.Items[k], m.Items[k]
			source := "exchange_buy"
			switch {
			case i == 1 && j == 0:
				source = game.WalletSourceAdminGrant
			case i == 1 && j >= 4 && j <= 6:
				source = "shop_buy"
			case delta > 0:
				source = "exchange_sell"
			}
			if e.Source != source || e.Delta != delta || e.BalanceAfter != balance || msg.Category != "wallet" || msg.Read || msg.Body != fmt.Sprintf("%s：点券%+d，余额 %d。", e.Reason, delta, balance) {
				t.Fatalf("玩家 %d 第 %d 笔流水或消息错误: %+v %s", i, j+1, e, msg.Body)
			}
		}
		if w.Balances.Vouchers != balance {
			t.Fatalf("玩家 %d 余额错误: %d", i, w.Balances.Vouchers)
		}
	}
}
