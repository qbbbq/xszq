package game

import "testing"

func formationInput() FormationInput {
	return FormationInput{Description: "测试模板", Slots: []FormationSlot{
		{1, "goalkeeper", "mid_center", []string{"GK"}},
		{2, "back", "mid_center", []string{"CB", "CWP"}},
		{3, "midfield", "mid_wide_left", []string{"CM", "LW", "CF"}},
		{4, "midfield", "mid_left", []string{"CAM", "CM"}},
		{5, "midfield", "mid_right", []string{"CDM"}},
		{6, "midfield", "mid_wide_right", []string{"RW", "WM"}},
		{7, "front", "mid_center", []string{"CF", "LW", "RW"}},
	}, Bonuses: []FormationBonus{}, Counters: []FormationCounter{}}
}

func TestFormationRules(t *testing.T) {
	p := formationInput()
	counts, err := validateFormation(p)
	check(t, err)
	if counts != [3]int{1, 4, 1} {
		t.Fatal(counts)
	}
	p.Slots[6].Zone = "midfield"
	counts, err = validateFormation(p)
	check(t, err)
	if counts != [3]int{0, 5, 1} {
		t.Fatal(counts)
	}
	for name, change := range map[string]func(*FormationInput){
		"六人":    func(p *FormationInput) { p.Slots = p.Slots[:6] },
		"无门将":   func(p *FormationInput) { p.Slots[0].Zone = "back" },
		"两个门将":  func(p *FormationInput) { p.Slots[1].Zone = "goalkeeper"; p.Slots[1].AllowedPositions = []string{"GK"} },
		"无后场":   func(p *FormationInput) { p.Slots[1].Zone = "front"; p.Slots[1].Place = "mid_left" },
		"未知分区":  func(p *FormationInput) { p.Slots[1].Zone = "other" },
		"重复编号":  func(p *FormationInput) { p.Slots[1].SlotID = 1 },
		"未知位置":  func(p *FormationInput) { p.Slots[1].Place = "mid_other" },
		"门将偏离":  func(p *FormationInput) { p.Slots[0].Place = "mid_left" },
		"重叠":    func(p *FormationInput) { p.Slots[2].Place = p.Slots[3].Place },
		"外场门将":  func(p *FormationInput) { p.Slots[1].AllowedPositions = []string{"GK"} },
		"门将前锋":  func(p *FormationInput) { p.Slots[0].AllowedPositions = []string{"CF"} },
		"无类型":   func(p *FormationInput) { p.Slots[1].AllowedPositions = nil },
		"重复类型":  func(p *FormationInput) { p.Slots[1].AllowedPositions = []string{"CF", "CF"} },
		"未知类型":  func(p *FormationInput) { p.Slots[1].AllowedPositions = []string{"FW"} },
		"空位置":   func(p *FormationInput) { p.Slots[1].Place = "" },
		"无效百分比": func(p *FormationInput) { p.Bonuses = []FormationBonus{{"all", "attack", 101}} },
		"重复增益":  func(p *FormationInput) { p.Bonuses = []FormationBonus{{"all", "attack", 1}, {"all", "attack", 2}} },
		"重复克制": func(p *FormationInput) {
			p.Counters = []FormationCounter{{1, "all", "attack", 1}, {1, "all", "attack", 2}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := formationInput()
			change(&p)
			if _, err := validateFormation(p); err == nil {
				t.Fatal("非法模板被接受")
			}
		})
	}
	if !FormationSlotAccepts([]string{"CF", "RW"}, []string{"CAM", "RW"}) || FormationSlotAccepts([]string{"CB"}, []string{"CF"}) {
		t.Fatal("类型匹配错误")
	}
}

func TestFormationSuffix(t *testing.T) {
	for n, want := range map[uint64]string{1: "A", 2: "B", 26: "Z", 27: "AA", 52: "AZ", 53: "BA"} {
		if got := formationSuffix(n); got != want {
			t.Fatalf("%d: %s", n, got)
		}
	}
}

func TestFormationAttribute(t *testing.T) {
	for _, tc := range [][4]int{{100, 20, 10, 108}, {101, 5, 10, 95}, {100, 20, 130, 0}, {0, 20, 10, 0}} {
		if got := formationAttribute(tc[0], tc[1], tc[2]); got != tc[3] {
			t.Fatal(tc, got)
		}
	}
}
