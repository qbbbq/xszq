package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioFramePolicy(t *testing.T) {
	_, s := adminFixture(t)
	dir := t.TempDir()
	web := t.TempDir()
	t.Setenv("SKILL_WEB_DIR", web)
	for _, root := range []string{dir, web} {
		if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<!doctype html>"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := New(s, AdminOptions{Username: "operator", Password: "test-only-password", WebDir: dir})
	for _, tc := range []struct{ path, xfo, ancestors string }{
		{"/admin/", "DENY", "frame-ancestors 'none'"},
		{"/admin/studio/index.html?skill_studio=1", "SAMEORIGIN", "frame-ancestors 'self'"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || w.Header().Get("X-Frame-Options") != tc.xfo || !strings.Contains(csp, tc.ancestors) || (tc.xfo == "SAMEORIGIN" && csp != tc.ancestors) {
			t.Fatalf("%s: unexpected frame policy: %d %v", tc.path, w.Code, w.Header())
		}
	}
}

func TestAdminStatic(t *testing.T) {
	c, s := adminFixture(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>后台测试</title>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log('test')"), 0600); err != nil {
		t.Fatal(err)
	}
	c.router = New(s, AdminOptions{Username: "operator", Password: "test-only-password", WebDir: dir})
	for path, want := range map[string]int{"/admin": 301, "/admin/": 200, "/admin/assets/app.js": 200, "/admin/assets/": 404, "/admin/assets/missing.js": 404, "/admin/assets/../index.html": 404, "/admin/assets/%2e%2e/index.html": 404, "/admin/assets/..%5cindex.html": 404, "/admin/assets/C:%5cWindows%5cwin.ini": 404, "/admin/api/missing": 404} {
		w := httptest.NewRecorder()
		c.router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("%s: %d want %d", path, w.Code, want)
		}
		if strings.Contains(path, "/assets/") && want == 404 && strings.Contains(w.Body.String(), "后台测试") {
			t.Fatal("穿越读到了首页")
		}
		if path == "/admin/api/missing" && (!strings.Contains(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("未知接口返回了页面")
		}
	}
	w := httptest.NewRecorder()
	New(s).ServeHTTP(w, httptest.NewRequest("GET", "/admin/", nil))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "构建") {
		t.Fatal("缺少构建时提示不正确", w.Code, w.Body.String())
	}
}
