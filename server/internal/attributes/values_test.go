package attributes

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	base := [5]int{150, 74, 125, 138, 24}
	v := Split(base, "FW", "速度")
	if got := v.Summary(); got != base {
		t.Fatalf("summary: %v", got)
	}
	if v.Speed != 190 || v.Shooting != 150 || v.FreeKick != 110 {
		t.Fatal(v)
	}
	v = Split(base, "LW", "强力中锋")
	if v.Speed != 135 || v.Shooting != 200 || v.FreeKick != 115 {
		t.Fatal(v)
	}
	if Split(base, "?", "") != Uniform(base) || Split(base, "DF", "左路疾风").Speed != 190 ||
		Split(base, "MF", "波黑重炮").Shooting != 200 || Split(base, "", "曼彻斯特神扑").Reaction <= 24 {
		t.Fatal("fallback or skill priority")
	}
}

func TestSplitCap(t *testing.T) {
	v := Split([5]int{9000}, "LW", "")
	if v.groups()[0] != (triple{9999, 9808, 7193}) {
		t.Fatal(v)
	}
	if got := Split([5]int{0, 0, 0, 0, 9000}, "GK", "反应").groups()[4]; got != (triple{9999, 8501, 8500}) {
		t.Fatal(got)
	}
}

func TestConservation(t *testing.T) {
	tie := Split([5]int{0, 0, 0, 0, 5}, "GK", "反应")
	if tie.Reaction != 6 || tie.Positioning != 5 || tie.Handling != 4 {
		t.Fatal(tie)
	}
	for _, pos := range strings.Fields("FW MF DF GK CF LW RW CM WM CAM CDM CB LB RB CWP") {
		if Split([5]int{100, 100, 100, 100, 100}, pos, "") == Uniform([5]int{100, 100, 100, 100, 100}) {
			t.Fatal(pos)
		}
		for n := 0; n <= 9999; n++ {
			base := [5]int{n, n, n, n, n}
			v := Split(base, pos, "")
			for _, g := range v.groups() {
				if g[0]+g[1]+g[2] != 3*n || min(g[0], g[1], g[2]) < 0 || max(g[0], g[1], g[2]) > 9999 {
					t.Fatalf("%s %d: %+v", pos, n, v)
				}
			}
		}
	}
}

func TestUniformJSON(t *testing.T) {
	v := Uniform([5]int{1, 2, 3, 4, 5})
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]int
	if err := json.Unmarshal(data, &fields); err != nil || len(fields) != 15 {
		t.Fatal(string(data), err)
	}
	for i, key := range strings.Fields("speed shooting free_kick aggression interference tackling ball_control passing awareness control stamina strength reaction positioning handling") {
		if fields[key] != i/3+1 {
			t.Fatal(key, fields)
		}
	}
}

func TestArithmetic(t *testing.T) {
	if (Values{Speed: 24}).Growth(2, 1, 100).Speed != 24 {
		t.Fatal("0.24 and 0.48 must each round to zero")
	}
	base := Values{Shooting: 200, Speed: 50}
	shoe := Values{Shooting: 20, Strength: 5}
	if got := base.Growth(30, 9, 100).Add(shoe.Equipment(9)); got != (Values{Shooting: 332, Speed: 74, Strength: 10}) {
		t.Fatal(got)
	}
	v := Values{Control: 25, Passing: 2, Reaction: 1}
	if v.Growth(2, 1, 100).Control != 26 || v.Growth(0, 0, 100) != v || v.Equipment(0) != v || v.Add(base).Sub(base) != v {
		t.Fatal("independent bonuses or identity")
	}
	if v.Summary() != [5]int{0, 0, 1, 8, 0} || (Values{Speed: -5}).Percent(10).Speed != -1 {
		t.Fatal("rounding")
	}
}
func TestLevelGrowthFactor(t *testing.T) {
	v := Values{Speed: 100, Shooting: 50, FreeKick: 24}
	if v.Growth(1, 0, 120) != v || v.Growth(30, 0, 120).Speed != 135 || v.Growth(30, 9, 120).Speed != 153 {
		t.Fatal("level or enhancement scaled incorrectly")
	}
	if v.LevelBonus(11, 105).Speed != 11 || v.LevelBonus(30, 105).Shooting != 15 || v.Growth(2, 1, 120).FreeKick != 24 {
		t.Fatal("round each trait and enhancement independently")
	}
}
