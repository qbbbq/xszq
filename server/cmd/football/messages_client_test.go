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

func TestGodotMessages(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行消息联调")
	}
	dir := t.TempDir()
	db, err := openDemo(filepath.Join(dir, "messages.db"))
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
	player, admin := rand.Text(), rand.Text()
	var owners [2]uint64
	for i, account := range []struct{ name, password, manager, club string }{
		{"whysss", player, "林远", "海风竞技"},
		{"riverside", rand.Text(), "江帆", "江城联队"},
	} {
		if err := s.RegisterWithLineup(account.name, account.password, account.manager, account.club, true); err != nil {
			t.Fatal(err)
		}
		if err := db.Table("game_accounts").Select("id").Where("username = ?", account.name).Scan(&owners[i]).Error; err != nil || owners[i] == 0 {
			t.Fatalf("临时账号查询失败: %v", err)
		}
	}
	gin.SetMode(gin.ReleaseMode)
	srv := httptest.NewServer(api.New(s, api.AdminOptions{Username: "wallet-admin", Password: admin}))
	defer srv.Close()
	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil || host != "127.0.0.1" || port == "8080" || port == defaultPort {
		t.Fatal("需要独立的本机临时端口")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--path", "../../../client", "--windowed", "--resolution", "1280x720",
		"--max-fps", "60", "--log-file", filepath.Join(dir, "godot.log"), "--script", "res://tests/messages_live.gd", "--", "--live")
	cmd.Env = append(os.Environ(), "CLUB_PORT="+port, "CLUB_TEST_PORT="+port,
		"CLUB_TEST_PASSWORD="+player, "CLUB_ADMIN_PASSWORD="+admin)
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("PASS: live inbox")) || bytes.Contains(out, []byte("ERROR:")) {
		for _, password := range []string{player, admin} {
			out = bytes.ReplaceAll(out, []byte(password), []byte("[redacted]"))
		}
		t.Fatalf("消息联调失败: %v\n%s", err, out)
	}
	a, err := s.Messages(owners[0], 1)
	if err != nil || a.Total != 0 || len(a.Items) != 0 || a.Unread != 0 {
		t.Fatalf("批量删除后收件箱未清空: %v", err)
	}
	for page, size := range []int{10, 2} {
		b, err := s.Messages(owners[1], page+1)
		if err != nil || b.Total != 12 || len(b.Items) != size || b.Unread != 12 {
			t.Fatalf("另一账号的公告统计异常: %v", err)
		}
		for _, item := range b.Items {
			if item.Category != "announcement" || item.Read || item.ReadAt != nil {
				t.Fatal("另一账号应仅有独立未读公告")
			}
		}
	}
}
