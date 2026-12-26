package game

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFormationConcurrentImport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.db")
	start := make(chan struct{})
	results := make(chan error, 2)
	var dbs []*gorm.DB
	for i := 0; i < 2; i++ {
		db, err := gorm.Open(gormlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		check(t, err)
		pool, err := db.DB()
		check(t, err)
		pool.SetMaxOpenConns(1)
		t.Cleanup(func() { pool.Close() })
		check(t, db.Exec("PRAGMA busy_timeout = 5000").Error)
		dbs = append(dbs, db)
		go func() { <-start; results <- migrateFormations(db) }()
	}
	close(start)
	first, second := <-results, <-results
	check(t, first)
	check(t, second)
	for _, db := range dbs {
		opts, err := New(db, true).FormationOptions()
		check(t, err)
		if len(opts) != 14 {
			t.Fatal(opts)
		}
	}
}

func TestFormationSixBack(t *testing.T) {
	p := formationInput()
	for i, place := range []string{"high_left", "low_left", "high_center", "low_center", "high_right", "low_right"} {
		if formationRows[6][i] != place {
			t.Fatal(formationRows[6])
		}
		p.Slots[i+1].Zone = "back"
		p.Slots[i+1].Place = place
	}
	counts, err := validateFormation(p)
	check(t, err)
	if counts != [3]int{0, 0, 6} {
		t.Fatal(counts)
	}
}

func TestFormationPresets(t *testing.T) {
	db := database(t)
	s := New(db, true)
	page, err := s.ListFormations(FormationQuery{Page: 1, PageSize: 20})
	check(t, err)
	want := map[string]string{
		"2-3-1A": "CB CB CM CM CM CF",
		"2-3-1B": "CB CB WM CM WM CF",
		"2-3-1C": "CB CB CAM CAM CDM CF",
		"2-2-2A": "CB CB CM CM CF CF",
		"3-2-1A": "LB CB RB CDM CM CF",
		"3-1-2A": "LB CB RB CM CF CF",
		"1-3-2A": "CB CM CDM CM CF CF",
		"2-1-3A": "CB CB CM LW CF RW",
		"4-1-1A": "LB CB CB RB CM CF",
		"4-2-0A": "LB CB CB RB CAM CAM",
		"3-3-0A": "LB CB RB WM CAM WM",
		"1-2-3A": "CB CDM CM LW CF RW",
		"2-2-2B": "CB CB WM WM CF CF",
		"3-2-1B": "LB CB RB CAM CDM CF",
	}
	if page.Total != 14 || len(page.Items) != 14 {
		t.Fatal(page.Total)
	}
	for _, f := range page.Items {
		counts, err := validateFormation(f.FormationInput)
		check(t, err)
		if !f.Enabled || len(f.Bonuses) != 1 || len(f.Counters) != 1 || formationShape([3]int{counts[2], counts[1], counts[0]}) != f.Name[:5] {
			t.Fatal(f)
		}
		var roles []string
		for _, slot := range f.Slots[1:] {
			roles = append(roles, strings.Join(slot.AllowedPositions, ","))
		}
		if strings.Join(roles, " ") != want[f.Name] {
			t.Fatal(f)
		}
		for i, place := range map[string][]string{
			"2-3-1A": {"mid_left", "mid_center", "mid_right", "mid_center"},
			"2-3-1B": {"mid_wide_left", "mid_center", "mid_wide_right", "mid_center"},
			"2-3-1C": {"high_left", "high_right", "low_center", "mid_center"},
			"2-1-3A": {"mid_center", "mid_wide_left", "high_center", "mid_wide_right"},
		}[f.Name] {
			if f.Slots[i+3].Place != place {
				t.Fatal(f)
			}
		}
		delete(want, f.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	f := page.Items[0]
	target := f.Counters[0].TargetFormationID
	wantError(t, s.DeleteFormation(target), ErrConflict)
	f.Counters = []FormationCounter{}
	f.Bonuses = []FormationBonus{}
	f.Description = "edited"
	f.Enabled = false
	f, err = s.SaveFormation(f.ID, f.FormationInput)
	check(t, err)
	check(t, s.DeleteFormation(target))
	check(t, migrateFormations(db))
	got, err := s.Formation(f.ID)
	check(t, err)
	options, err := s.FormationOptions()
	check(t, err)
	if len(options) != 13 || !reflect.DeepEqual(f, got) {
		t.Fatal(options, got)
	}
}

func legacyFormationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	check(t, db.AutoMigrate(&gameFormation{}, &gameFormationBonus{}, &gameFormationCounter{}, &gameFormationSequence{}))
	check(t, db.Exec(`CREATE TABLE game_formation_slots (formation_id integer,slot_id integer,zone text NOT NULL,label text NOT NULL,x integer,y integer,allowed_positions text NOT NULL,PRIMARY KEY(formation_id,slot_id))`).Error)
	return db
}

func TestFormationLegacySixBackOrder(t *testing.T) {
	db := legacyFormationDB(t)
	check(t, db.Create(&gameFormation{ID: 41, Name: "0-0-6-A", Shape: "0-0-6"}).Error)
	check(t, db.Exec(`INSERT INTO game_formation_slots VALUES (41,1,'goalkeeper','old',60,300,'["GK"]')`).Error)
	for id := 2; id <= 7; id++ {
		check(t, db.Exec(`INSERT INTO game_formation_slots VALUES (41,?,'back','old',230,?,'["CB"]')`, id, (id-1)*80).Error)
	}
	check(t, migrateFormations(db))
	f, err := New(db, true).Formation(41)
	check(t, err)
	for i, want := range []string{"high_left", "low_left", "high_center", "low_center", "high_right", "low_right"} {
		slot := f.Slots[i+1]
		if slot.SlotID != i+2 || slot.Place != want {
			t.Errorf("slot %d: got %d at %s, want %s", i+2, slot.SlotID, slot.Place, want)
		}
	}
}

func seededLegacyFormationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := legacyFormationDB(t)
	for _, row := range []gameFormation{{41, "1-3-2-B", "1-3-2", true, "旧模板"}, {42, "2-3-1-A", "2-3-1", false, "反向"}} {
		check(t, db.Create(&row).Error)
		zones := []string{"goalkeeper", "back", "back", "midfield", "midfield", "midfield", "front"}
		if row.ID == 42 {
			zones[2] = "front"
		}
		for i, z := range zones {
			roles := `["CM","CF"]`
			if i == 0 {
				roles = `["GK"]`
			}
			check(t, db.Exec(`INSERT INTO game_formation_slots VALUES (?,?,?,'old',?,?,?)`, row.ID, i+1, z, 100*i, []int{300, 500, 100, 400, 100, 100, 300}[i], roles).Error)
		}
	}
	check(t, db.Create(&[]gameFormationSequence{{formationWriteKey, 0}, {"1-3-2", 26}, {"2-3-1", 3}, {"3-1-2", 5}}).Error)
	check(t, db.Create(&gameFormationBonus{41, "back", "attack", 8}).Error)
	check(t, db.Create(&gameFormationCounter{41, 42, "front", "attack", 9}).Error)
	return db
}

func TestFormationLegacyUpgrade(t *testing.T) {
	db := seededLegacyFormationDB(t)
	check(t, db.Exec(`CREATE TRIGGER fail_last BEFORE INSERT ON game_formations WHEN NEW.shape='3-1-2' BEGIN SELECT RAISE(ABORT,'failure'); END`).Error)
	if err := migrateFormations(db); err == nil || !strings.Contains(err.Error(), "failure") {
		t.Fatalf("expected import failure: %v", err)
	}
	s := New(db, true)
	opts, err := s.FormationOptions()
	check(t, err)
	if len(opts) != 2 || opts[1].Name != "1-3-2-B" || opts[0].Name != "2-3-1-A" {
		t.Fatal(opts)
	}
	check(t, db.Exec(`DROP TRIGGER fail_last`).Error)
	check(t, migrateFormations(db))
	check(t, migrateFormations(db))
	a, err := s.Formation(41)
	check(t, err)
	b, err := s.Formation(42)
	check(t, err)
	for i, place := range []string{"mid_center", "mid_right", "mid_left", "mid_right", "mid_left", "mid_center", "mid_center"} {
		slot := a.Slots[i]
		if slot.SlotID != i+1 || slot.Place != place || (i > 0 && !reflect.DeepEqual(slot.AllowedPositions, []string{"CM", "CF"})) {
			t.Fatal(slot)
		}
	}
	if a.Name != "2-3-1B" || !a.Enabled || a.Description != "旧模板" || b.Name != "1-3-2A" || b.Enabled || b.Description != "反向" || !reflect.DeepEqual(b.ReferencedBy, []FormationReference{{41, a.Name}}) || !reflect.DeepEqual(a.Bonuses, []FormationBonus{{"back", "attack", 8}}) || !reflect.DeepEqual(a.Counters, []FormationCounter{{42, "front", "attack", 9}}) {
		t.Fatal(a, b)
	}
	wantError(t, s.DeleteFormation(42), ErrConflict)
	opts, err = s.FormationOptions()
	check(t, err)
	names := map[string]bool{}
	for _, o := range opts {
		names[o.Name] = true
	}
	if len(opts) != 16 || !names["2-3-1AA"] || !names["2-3-1AC"] || !names["1-3-2D"] || !names["2-1-3F"] {
		t.Fatal(opts)
	}
	copy, err := s.CopyFormation(a.ID)
	check(t, err)
	if copy.Name != "2-3-1AD" || copy.Enabled {
		t.Fatal(copy)
	}
}
