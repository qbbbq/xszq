package game

import (
	"reflect"
	"testing"
)

func TestMixedKeeperExplicitOnly(t *testing.T) {
	positions := []string{"CWP", "GK"}
	for _, tc := range []struct {
		zone, code string
		want       int
	}{
		{"goalkeeper", "GK", 100}, {"back", "CWP", 100}, {"midfield", "CWP", 100},
		{"back", "CB", 0}, {"midfield", "CM", 0}, {"front", "CF", 0},
	} {
		slot := FormationSlot{Zone: tc.zone, AllowedPositions: []string{tc.code}}
		if got := positionPercent(positions, slot); got != tc.want {
			t.Errorf("%s/%s: got %d, want %d", tc.zone, tc.code, got, tc.want)
		}
	}
}

func TestAdminPositions(t *testing.T) {
	options := PositionOptions()
	if len(options) != 12 {
		t.Fatalf("位置数：%d", len(options))
	}
	for _, values := range [][]string{{"CF"}, {"CF", "LW", "RW"}, {"CWP", "GK"}} {
		if !validPositions(values) {
			t.Fatalf("合法位置被拒绝：%v", values)
		}
	}
	for _, values := range [][]string{nil, {}, {"CF", "CF"}, {"FW"}, {"cf"}, {"CF", "LW", "RW", "CAM"}} {
		if validPositions(values) {
			t.Fatalf("非法位置被接受：%v", values)
		}
	}
	for _, option := range options {
		if !validPositions([]string{option.Code}) || option.Name == "" || option.Group == "" {
			t.Fatal(option)
		}
	}
	if legacyPosition("CWP") != "DF" {
		t.Fatal("自由人映射错误")
	}
	if positionAbbreviation([]string{"RW", "CF"}) != "RW / CF" {
		t.Fatal("缩写顺序错误")
	}
	if !reflect.DeepEqual(positionNames([]string{"RW", "CF"}), []string{"右边锋", "前锋"}) {
		t.Fatal("位置名称错误")
	}
	for old, code := range map[string]string{"FW": "CF", "MF": "CM", "DF": "CB", "GK": "GK"} {
		if !reflect.DeepEqual(defaultPositions(old), []string{code}) {
			t.Fatal(old)
		}
	}
	options[0].Code = "invalid"
	if PositionOptions()[0].Code != "CF" {
		t.Fatal("字典被调用者修改")
	}
}
