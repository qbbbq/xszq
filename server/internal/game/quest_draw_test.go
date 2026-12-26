package game

import "testing"

func TestQuestDrawReservedPool(t *testing.T) {
	db := database(t)
	d := QuestDraw{Enabled: true, Count: 2, Rounds: 2, Level: 1, Quality: 3, Guarantees: 1, Weights: []int{1, 0, 99, 0, 0, 0, 0, 0}}
	for _, quality := range []int{1, 3} {
		var ids []uint64
		check(t, activeCatalogVersions(db).Where("v.quality = ?", quality).Select("v.id").Limit(2).Find(&ids).Error)
		d.Pool = append(d.Pool, ids...)
	}
	for _, mode := range []string{"independent", "tail", "fixed"} {
		d.Mode = mode
		if mode == "fixed" {
			d.Positions = []int{2}
		}
		cards, err := rollQuestCards(db, d)
		check(t, err)
		seen := map[uint64]bool{}
		for i, c := range cards {
			if seen[c.ID] || i%2 == 1 && c.Quality == cards[i-1].Quality {
				t.Fatal(mode, cards)
			}
			seen[c.ID] = true
		}
		if len(seen) != 4 {
			t.Fatal(cards)
		}
	}
}

func TestQuestDrawInvalidSave(t *testing.T) {
	db := database(t)
	check(t, migrateQuestConfig(db))
	s := New(db, false)
	for i, mutate := range []func(*QuestDraw){
		func(d *QuestDraw) { d.Count = 21 }, func(d *QuestDraw) { d.Rounds = 11 }, func(d *QuestDraw) { d.Level = 0 },
		func(d *QuestDraw) { d.Quality = 9 }, func(d *QuestDraw) { d.Guarantees = 6 }, func(d *QuestDraw) { d.Mode = "bad" },
		func(d *QuestDraw) { d.Mode = "fixed"; d.Guarantees = 2; d.Positions = []int{2, 2} },
		func(d *QuestDraw) { d.Weights = []int{100} }, func(d *QuestDraw) { d.Weights[0] = -1; d.Weights[1] = 91 },
		func(d *QuestDraw) { d.Pool = []uint64{105, 105} }, func(d *QuestDraw) { d.Pool = []uint64{9007199254740991} },
	} {
		c, err := s.QuestConfig()
		check(t, err)
		mutate(&c.Draw)
		if _, err = s.SaveQuestConfig(c); err != ErrInvalid {
			t.Fatalf("case %d: %v", i, err)
		}
	}
	c, err := s.QuestConfig()
	check(t, err)
	if c.Revision != 1 {
		t.Fatal(c.Revision)
	}
}

func TestQuestDrawModes(t *testing.T) {
	db := database(t)
	d := QuestDraw{Enabled: true, Count: 5, Rounds: 3, Level: 9, Mode: "fixed", Quality: 3, Guarantees: 2, Positions: []int{1, 4}, Repeat: true, Weights: []int{100, 0, 0, 0, 0, 0, 0, 0}}
	for _, mode := range []string{"fixed", "tail", "independent", "none"} {
		d.Mode = mode
		if mode != "fixed" {
			d.Positions = nil
		}
		if mode == "none" {
			d.Guarantees = 0
		}
		cards, err := rollQuestCards(db, d)
		check(t, err)
		if len(cards) != 15 {
			t.Fatal(len(cards))
		}
		for r := 0; r < 3; r++ {
			hits := 0
			for i, c := range cards[r*5 : r*5+5] {
				orange := c.Quality == 3
				if orange {
					hits++
				}
				if c.ID == 0 || c.Level != 9 || !orange && c.Quality != 1 || mode == "fixed" && orange != (i == 0 || i == 3) || mode == "tail" && orange != (i >= 3) {
					t.Fatal(mode, cards)
				}
			}
			if hits != d.Guarantees {
				t.Fatal(mode, cards)
			}
		}
	}
	var count int64
	check(t, db.Model(&gameCard{}).Count(&count).Error)
	if count != 0 {
		t.Fatal(count)
	}
}

func TestQuestDrawPool(t *testing.T) {
	db := database(t)
	var ids []uint64
	check(t, activeCatalogVersions(db).Where("v.quality = 3").Select("v.id").Limit(2).Find(&ids).Error)
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	d := QuestDraw{Enabled: true, Count: 1, Rounds: 2, Level: 1, Mode: "tail", Quality: 3, Guarantees: 1, Weights: []int{0, 0, 100, 0, 0, 0, 0, 0}, Pool: ids}
	cards, err := rollQuestCards(db, d)
	check(t, err)
	if len(cards) != 2 || cards[0].ID == cards[1].ID {
		t.Fatal(cards)
	}
	d.Pool = ids[:1]
	_, err = rollQuestCards(db, d)
	wantError(t, err, ErrPoolUnavailable)
	d.Repeat = true
	cards, err = rollQuestCards(db, d)
	check(t, err)
	if cards[0].ID != ids[0] || cards[1].ID != ids[0] {
		t.Fatal(cards)
	}
	d.Count = 2
	d.Weights = []int{100, 0, 0, 0, 0, 0, 0, 0}
	_, err = rollQuestCards(db, d)
	wantError(t, err, ErrPoolUnavailable)
	d.Mode = "fixed"
	d.Positions = []int{0}
	_, err = rollQuestCards(db, d)
	wantError(t, err, ErrInvalid)
	d.Positions = []int{1}
	d.Weights[0] = 99
	_, err = rollQuestCards(db, d)
	wantError(t, err, ErrInvalid)
}
