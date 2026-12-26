package match

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The local viewer opts in explicitly. No service, player account or saved
// fixture is involved. Only create a new file, never replace an existing one.
func TestDefenseWindowReport(t *testing.T) {
	path := os.Getenv("CLUB_DEFENSE_WINDOW")
	if path == "" {
		t.Skip("仅供海风球场离线窗口")
	}
	p := detailedLineup()
	// Mirror the same mix of runners on each side. Decisions still use the
	// normal attribute engine, not a sequence of scripted outcomes.
	traits := [7][4]int{{80, 80, 80, 80}, {125, 90, 210, 255}, {95, 225, 150, 185}, {165, 185, 250, 145}, {115, 245, 165, 200}, {145, 135, 235, 150}, {175, 145, 100, 95}}
	for i := range p {
		v := &p[i].Attributes
		x := traits[i%7]
		v.Speed, v.Aggression, v.Tackling, v.Awareness = x[0], x[1], x[2], x[3]
		p[i].Stats = v.Summary()
		p[i].Name = fmt.Sprintf("%d 号", i%7+1)
		p[i].Skill = map[string]string{"pass": "妙传", "dribble": "突破", "shot": "劲射", "save": "扑救", "intercept": "抢断"}[p[i].SkillRule.Trigger]
	}
	r := simulateMatch([2]string{"赤岚", "蓝湾"}, p, 12, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: &defenseTrace{}})
	checkTrace(t, r)
	wire := traceJSON(t, r)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(wire)
	if closeErr := f.Close(); closeErr != nil || err != nil {
		t.Fatal(err, closeErr)
	}
	t.Logf("海风球场：%d 事件，%d 段，%d 次尝试", len(r.Events), len(r.Motion.Segments), len(r.Motion.Attempts))
}

// Validate the actual Go wire format without adding a live server or shipping
// a saved match as a test asset. This doesn't exercise rendering or playback.
func TestDefenseTraceGodot(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行防守战报跨端校验")
	}
	r := simulateMatch(clubs, detailedLineup(), 12, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: &defenseTrace{}})
	checkTrace(t, r)
	path := filepath.Join(t.TempDir(), "defense.json")
	if err := os.WriteFile(path, traceJSON(t, r), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--headless", "--audio-driver", "Dummy", "--path", "../../../client", "--script", "res://tests/defense_report.gd", "--", path)
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("PASS: 真实防守战报")) || bytes.Contains(out, []byte("ERROR:")) {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(string(out))
}
