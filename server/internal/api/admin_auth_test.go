package api

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAdminSessions(t *testing.T) {
	a := newAdminAuth(AdminOptions{Username: "operator", Password: "test-only-password"})
	now := time.Unix(1000, 0)
	a.now = func() time.Time { return now }
	if _, err := a.login("operator", "bad"); err == nil {
		t.Fatal("错误密码被接受")
	}
	token, err := a.login("operator", "test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 64 || !a.authenticate(token) {
		t.Fatal("令牌无效")
	}
	sum := sha256.Sum256([]byte(token))
	if _, ok := a.sessions[sum]; !ok {
		t.Fatal("未存储摘要")
	}
	if newAdminAuth(AdminOptions{Username: "operator", Password: "test-only-password"}).authenticate(token) {
		t.Fatal("重启未撤销会话")
	}
	now = now.Add(8 * time.Hour)
	if a.authenticate(token) {
		t.Fatal("过期会话有效")
	}
	token, err = a.login("operator", "test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	a.logout(token)
	if a.authenticate(token) {
		t.Fatal("退出后会话有效")
	}
	if _, err := newAdminAuth(AdminOptions{}).login("", ""); err == nil {
		t.Fatal("未配置管理功能仍可登录")
	}
}

func TestAdminAuthRejectsInvalidConfiguredUsername(t *testing.T) {
	for _, username := range []string{
		"   ", "\t", "bad\x00name", "bad\nname", "operator\x7f",
		strings.Repeat("a", 65), strings.Repeat("测", 65), string([]byte{0xff}),
	} {
		auth := newAdminAuth(AdminOptions{Username: username, Password: "test-only-password"})
		if auth.enabled {
			t.Fatalf("invalid configured username %q enabled admin", username)
		}
		if _, err := auth.login(username, "test-only-password"); !errors.Is(err, errAdminDisabled) {
			t.Fatalf("login with invalid configured username %q: %v", username, err)
		}
		if auth.authenticate(strings.Repeat("a", 64)) {
			t.Fatalf("invalid configured username %q authenticated", username)
		}
	}
	valid := newAdminAuth(AdminOptions{Username: "operator", Password: "test-only-password"})
	if !valid.enabled {
		t.Fatal("valid configured username disabled admin")
	}
	if _, err := valid.login("operator", "test-only-password"); err != nil {
		t.Fatalf("valid configured username login: %v", err)
	}
	if _, err := newAdminAuth(AdminOptions{Username: "operator", Password: "test-only-password"}).
		login(" operator ", "test-only-password"); err == nil {
		t.Fatal("configured username must not be silently trimmed")
	}
}
