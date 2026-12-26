package api

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGodotClubGuide(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("未指定 Godot")
	}
	for _, empty := range []string{"0", "1"} {
		t.Run("empty"+empty, func(t *testing.T) {
			c, _ := adminFixture(t)
			if empty == "1" {
				adminCall(t, c.router, "PUT", "/admin/api/starter-kit", adminLogin(t, c.router), `{"revision":1,"items":[],"cards":[],"gear":[]}`, 200)
			}
			srv := httptest.NewServer(c.router)
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "--headless", "--path", "../../../client", "--quit-after", "2400", "--script", "res://tests/club_guide.gd")
			cmd.Env = append(os.Environ(), "CLUB_CHECK=1", "GUIDE_TEST_URL="+srv.URL+"/v1/", "GUIDE_EMPTY="+empty)
			out, err := cmd.CombinedOutput()
			t.Log(string(out))
			if err != nil || !strings.Contains(string(out), "PASS: guide live") || strings.Contains(string(out), "SCRIPT ERROR") {
				t.Fatalf("引导联调失败 %v", err)
			}
		})
	}
}
