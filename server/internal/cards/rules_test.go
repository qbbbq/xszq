package cards

import "testing"

func TestCanEquipLevel(t *testing.T) {
	for _, tc := range []struct {
		level int
		want  bool
	}{
		{0, false},
		{1, true},
		{9, true},
		{10, false},
	} {
		card := Card{ID: 1, Owner: 42, Version: 100, Level: tc.level}
		if got := CanEquip(42, 100, card); got != tc.want {
			t.Errorf("CanEquip at level %d = %t, want %t", tc.level, got, tc.want)
		}
	}
}

func TestCardEligibility(t *testing.T) {
	a := Version{100, 7, "A", Legend}
	b := Version{101, 7, "B", Legend}
	valid := Card{ID: 1, Owner: 42, Version: a.ID, Level: 1}
	if !CanEquip(42, a.ID, valid) {
		t.Fatal("matching card should be equippable")
	}
	for _, tc := range []struct {
		name string
		card Card
	}{
		{"zero ID", Card{Owner: 42, Version: a.ID, Level: 1}},
		{"zero owner", Card{ID: 2, Version: a.ID, Level: 1}},
		{"other owner", Card{ID: 2, Owner: 43, Version: a.ID, Level: 1}},
		{"zero version", Card{ID: 2, Owner: 42, Level: 1}},
		{"same player and quality but different version", Card{ID: 2, Owner: 42, Version: b.ID, Level: 1}},
		{"locked", Card{ID: 2, Owner: 42, Version: a.ID, Level: 1, Locked: true}},
		{"equipped", Card{ID: 2, Owner: 42, Version: a.ID, Level: 1, Equipped: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if CanEquip(42, a.ID, tc.card) {
				t.Error("CanEquip accepted invalid card")
			}
			for _, pair := range [][2]Card{{valid, tc.card}, {tc.card, valid}} {
				if got, ok := Enhance(42, pair[0], pair[1], false, 0, 5000, 0); ok || got != (Change{}) {
					t.Errorf("Enhance(%+v) = (%+v, %t), want zero change and false", pair, got, ok)
				}
			}
		})
	}
}

func TestInvalidEnhancement(t *testing.T) {
	main := Card{ID: 1, Owner: 42, Version: 100, Level: 1}
	material := Card{ID: 2, Owner: 42, Version: 100, Level: 1}
	for _, tc := range []struct {
		name string
		edit func(*Card, *Card)
	}{
		{"same instance", func(m, c *Card) { c.ID = m.ID }},
		{"main below minimum", func(m, c *Card) { m.Level = 0 }},
		{"main at cap", func(m, c *Card) { m.Level = 9 }},
		{"material below minimum", func(m, c *Card) { c.Level = 0 }},
		{"material above minimum", func(m, c *Card) { c.Level = 2 }},
	} {
		m, c := main, material
		tc.edit(&m, &c)
		if got, ok := Enhance(42, m, c, true, 1, 5000, 0); ok || got != (Change{}) {
			t.Errorf("%s: got (%+v, %t), want zero change and false", tc.name, got, ok)
		}
	}
}

func TestMatchingInvalidIdentity(t *testing.T) {
	for _, tc := range []struct{ owner, version, caller uint64 }{
		{0, 100, 0},
		{42, 0, 42},
		{42, 100, 43},
	} {
		main := Card{ID: 1, Owner: tc.owner, Version: tc.version, Level: 1}
		material := Card{ID: 2, Owner: tc.owner, Version: tc.version, Level: 1}
		if CanEquip(tc.caller, tc.version, main) {
			t.Errorf("CanEquip accepted %+v", tc)
		}
		if got, ok := Enhance(tc.caller, main, material, false, 0, 5000, 0); ok || got != (Change{}) {
			t.Errorf("%+v: got (%+v, %t), want zero change and false", tc, got, ok)
		}
	}
}

func TestEnhance(t *testing.T) {
	main := Card{ID: 1, Owner: 42, Version: 100, Level: 5}
	material := Card{ID: 2, Owner: 42, Version: 100, Level: 1}
	for _, tc := range []struct {
		name                string
		film                bool
		stock, chance, roll int
		want                Change
		ok                  bool
	}{
		{"success", false, 0, 5000, 4999, Change{Level: 6, ConsumeMaterial: true}, true},
		{"failure at threshold", false, 1, 5000, 5000, Change{Level: 5, ConsumeMaterial: true}, true},
		{"success with film", true, 1, 10000, 9999, Change{Level: 6, ConsumeMaterial: true}, true},
		{"failure with film", true, 1, 0, 0, Change{Level: 5, ConsumeFilm: true}, true},
		{"no film in stock", true, 0, 10000, 0, Change{}, false},
		{"negative film stock", true, -1, 0, 0, Change{}, false},
		{"negative chance", false, 0, -1, 0, Change{}, false},
		{"chance above maximum", false, 0, 10001, 0, Change{}, false},
		{"negative roll", false, 0, 5000, -1, Change{}, false},
		{"roll above maximum", false, 0, 5000, 10000, Change{}, false},
	} {
		got, ok := Enhance(42, main, material, tc.film, tc.stock, tc.chance, tc.roll)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got (%+v, %t), want (%+v, %t)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNineCardsReachLevelNine(t *testing.T) {
	main := Card{ID: 1, Owner: 42, Version: 100, Level: 1}
	for level := 2; level <= 9; level++ {
		material := Card{ID: uint64(level), Owner: 42, Version: 100, Level: 1}
		got, ok := Enhance(42, main, material, false, 0, 10000, 9999)
		if !ok || got != (Change{Level: level, ConsumeMaterial: true}) {
			t.Fatalf("target +%d: got (%+v, %t)", level, got, ok)
		}
		main.Level = got.Level
	}
}
