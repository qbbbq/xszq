package game

import (
	"slices"
	"testing"

	"football/internal/cards"
)

func TestPlayerAuditRanges(t *testing.T) {
	for _, tc := range []struct {
		q, rating, suggested, fixed int
		valid                       bool
	}{
		{2, 80, 3, 80, true}, {3, 80, 3, 80, true}, {4, 70, 0, 85, false}, {4, 99, 4, 99, true},
		{1, 60, 7, 59, false}, {7, 69, 7, 69, true}, {7, 70, 2, 69, false}, {3, 100, 0, 99, false},
	} {
		suggested, fixed, valid := auditRecommendation(tc.q, tc.rating)
		if suggested != tc.suggested || fixed != tc.fixed || valid != tc.valid {
			t.Fatalf("%+v: %d %d %v", tc, suggested, fixed, valid)
		}
	}
}

func TestPlayerAuditSourceBinding(t *testing.T) {
	db := database(t)
	s := New(db, false)
	var v gameVersion
	check(t, activeCatalogVersions(db).Where("b.source_id IS NOT NULL AND v.quality IN ?", []int{1, 2, 3, 7}).Order("v.id").Take(&v).Error)
	check(t, db.Model(&gameVersion{}).Where("id = ?", v.ID).Updates(map[string]any{"name": "edited", "quality": cards.Blue}).Error)
	check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", v.ID).Updates(map[string]any{"rating": 80, "country": " "}).Error)
	check(t, db.Delete(&gameVersionAttributes{}, "version_id = ?", v.ID).Error)
	audit := func() PlayerAuditRow {
		rows, err := s.PlayerAudit()
		check(t, err)
		for _, row := range rows {
			if row.ID == v.ID {
				return row
			}
		}
		t.Fatal("missing source")
		return PlayerAuditRow{}
	}
	row := audit()
	if !row.Editable || row.Name != "edited" || row.Rating != 80 || row.Quality != 7 || !slices.Contains(row.Issues, "缺失国籍") || !slices.Contains(row.Issues, "属性异常") {
		t.Fatal(row)
	}
	check(t, db.Model(&gameSourceBinding{}).Where("version_id = ?", v.ID).UpdateColumn("tombstoned", true).Error)
	if row = audit(); row.Editable || !slices.Contains(row.Issues, "身份版本冲突") {
		t.Fatal(row)
	}
	wantError(t, s.ApplyPlayerAudit([]PlayerAuditChange{{ID: v.ID, PlayerID: v.PlayerID, Code: v.Code, OldQuality: 7, OldRating: 80, Quality: 3, Rating: 80}}), ErrConflict)
}

func TestPlayerAuditTransaction(t *testing.T) {
	db := database(t)
	s := New(db, false)
	changes := []PlayerAuditChange{}
	for i, q := range []int{1, 4, 5, 6, 8} {
		id := uint64(80001 + i)
		_, err := s.CreateCatalogPlayer(CreatePlayerInput{ID: id, PlayerID: id, Code: "audit", PlayerFields: PlayerFields{Name: "audit", Quality: q, Rating: 70, Country: "CN", Club: "club", Positions: []string{"CF"}, BaseStats: []int{1, 2, 3, 4, 5}}})
		check(t, err)
		changes = append(changes, PlayerAuditChange{ID: id, PlayerID: id, Code: "audit", OldQuality: q, OldRating: 70, Quality: 2, Rating: 70})
	}
	rows, err := s.PlayerAudit()
	check(t, err)
	i := slices.IndexFunc(rows, func(r PlayerAuditRow) bool { return r.ID == 80001 })
	if i < 0 || !slices.Contains(rows[i].Issues, "品质与评分不符") || !slices.Contains(rows[i].Issues, "技能不可用") {
		t.Fatal(i)
	}
	for _, c := range changes[1:] {
		if s.ApplyPlayerAudit([]PlayerAuditChange{c}) == nil {
			t.Fatal(c)
		}
	}
	changes = changes[:2]
	changes[1].Quality = 4
	changes[1].Rating = 85
	changes[1].OldRating = 71
	wantError(t, s.ApplyPlayerAudit(changes), ErrConflict)
	var v gameVersion
	check(t, db.First(&v, 80001).Error)
	if v.Quality != cards.Green {
		t.Fatal("partial write")
	}
	changes[1].OldRating = 70
	check(t, s.ApplyPlayerAudit(changes))
	wantError(t, s.ApplyPlayerAudit(changes), ErrConflict)
	p, err := s.CatalogPlayer(80002)
	check(t, err)
	if p.Quality != 4 || p.Rating != 85 {
		t.Fatal(p)
	}
}
