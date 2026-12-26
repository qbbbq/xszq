package game

import (
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFormationStoreNaming(t *testing.T) {
	db := database(t)
	s := New(db, true)
	page, err := s.ListFormations(FormationQuery{Page: 1, PageSize: 20})
	check(t, err)
	if page.Total != 14 || len(page.Items) != 14 {
		t.Fatal(page)
	}
	a, err := s.SaveFormation(0, formationInput())
	check(t, err)
	if a.Name != "1-4-1A" || a.Enabled {
		t.Fatal(a.Name)
	}
	b, err := s.CopyFormation(a.ID)
	check(t, err)
	if b.Name != "1-4-1B" || b.Enabled {
		t.Fatal(b)
	}
	check(t, s.DeleteFormation(b.ID))
	c, err := s.SaveFormation(0, formationInput())
	check(t, err)
	if c.Name != "1-4-1C" {
		t.Fatal("删除后复用名称", c.Name)
	}
	p := a.FormationInput
	p.Slots[2].AllowedPositions = []string{"CF"}
	a, err = s.SaveFormation(a.ID, p)
	check(t, err)
	if a.Name != "1-4-1A" || a.Slots[2].Place != "mid_wide_left" {
		t.Fatal("允许类型改变了名称")
	}
	p.Slots[2].Place = "high_right"
	a, err = s.SaveFormation(a.ID, p)
	check(t, err)
	if a.Name != "1-4-1A" || a.Slots[2].Place != "high_right" {
		t.Fatal(a)
	}
	p.Slots[6].Zone = "midfield"
	a, err = s.SaveFormation(a.ID, p)
	check(t, err)
	if a.Name != "1-5-0A" || a.FrontCount != 0 {
		t.Fatal(a.Name)
	}
	p.Slots[6].Zone = "front"
	a, err = s.SaveFormation(a.ID, p)
	check(t, err)
	if a.Name != "1-4-1D" {
		t.Fatal("回到旧组合复用了名称", a.Name)
	}
	check(t, Migrate(db))
	got, err := s.Formation(a.ID)
	check(t, err)
	if !reflect.DeepEqual(got, a) {
		t.Fatal("迁移覆盖模板")
	}
	check(t, db.Model(&gameFormationSequence{}).Where("key = ?", "1-4-1").Update("sequence", 26).Error)
	aa, err := s.SaveFormation(0, formationInput())
	check(t, err)
	if aa.Name != "1-4-1AA" {
		t.Fatal(aa.Name)
	}
	page, err = s.ListFormations(FormationQuery{Keyword: "1-4-1A", Page: 1, PageSize: 10})
	check(t, err)
	if page.Total != 1 {
		t.Fatal(page.Total)
	}
}

func TestFormationStoreListSearch(t *testing.T) {
	s := New(database(t), true)
	options, err := s.FormationOptions()
	check(t, err)
	var enabledIDs []uint64
	for _, o := range options {
		enabledIDs = append(enabledIDs, o.ID)
	}
	var records []Formation
	for _, fixture := range []struct {
		enabled     bool
		description string
	}{
		{true, "中文控球推进，成功率50%，战术A_B，注意!"},
		{false, "中文控球推进，成功率50%，战术A_B，注意!"},
		{true, "中文快速反击，成功率500，战术ACB"},
		{false, "普通防守模板"},
	} {
		p := formationInput()
		p.Enabled = fixture.enabled
		p.Description = fixture.description
		saved, err := s.SaveFormation(0, p)
		check(t, err)
		records = append(records, saved)
	}
	enabled, disabled := true, false
	matches := []uint64{records[1].ID, records[0].ID}
	for _, tc := range []struct {
		name, keyword string
		enabled       *bool
		want          []uint64
	}{
		{"chinese_description", "控球", nil, matches},
		{"trimmed_description", "  控球  ", nil, matches},
		{"description_enabled", "控球", &enabled, []uint64{records[0].ID}},
		{"description_disabled", "控球", &disabled, []uint64{records[1].ID}},
		{"literal_percent", "%", nil, matches},
		{"literal_percent_enabled", "%", &enabled, []uint64{records[0].ID}},
		{"literal_percent_disabled", "%", &disabled, []uint64{records[1].ID}},
		{"literal_underscore", "_", nil, matches},
		{"literal_underscore_enabled", "_", &enabled, []uint64{records[0].ID}},
		{"literal_underscore_disabled", "_", &disabled, []uint64{records[1].ID}},
		{"literal_escape", "!", nil, matches},
		{"name", "1-4-1", nil, []uint64{records[3].ID, records[2].ID, records[1].ID, records[0].ID}},
		{"name_enabled", "1-4-1", &enabled, []uint64{records[2].ID, records[0].ID}},
		{"name_disabled", "1-4-1", &disabled, []uint64{records[3].ID, records[1].ID}},
		{"enabled_only", "", &enabled, append([]uint64{records[2].ID, records[0].ID}, enabledIDs...)},
		{"disabled_only", "", &disabled, []uint64{records[3].ID, records[1].ID}},
		{"no_match", "不存在", nil, []uint64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.ListFormations(FormationQuery{Keyword: tc.keyword, Enabled: tc.enabled, Page: 1, PageSize: 20})
			check(t, err)
			got := make([]uint64, 0, len(page.Items))
			for _, item := range page.Items {
				got = append(got, item.ID)
			}
			if page.Total != int64(len(tc.want)) || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("keyword %q, enabled %v: total=%d IDs=%v, want total=%d IDs=%v", tc.keyword, tc.enabled, page.Total, got, len(tc.want), tc.want)
			}
		})
	}
}

func TestFormationStoreReferences(t *testing.T) {
	s := New(database(t), true)
	a, err := s.SaveFormation(0, formationInput())
	check(t, err)
	b, err := s.CopyFormation(a.ID)
	check(t, err)
	p := a.FormationInput
	p.Counters = []FormationCounter{{b.ID, "front", "attack", 10}}
	a, err = s.SaveFormation(a.ID, p)
	check(t, err)
	b, err = s.Formation(b.ID)
	check(t, err)
	if len(b.ReferencedBy) != 1 || b.ReferencedBy[0].ID != a.ID {
		t.Fatal(b)
	}
	wantError(t, s.DeleteFormation(b.ID), ErrConflict)
	p.Counters[0].TargetFormationID = a.ID
	_, err = s.SaveFormation(a.ID, p)
	wantError(t, err, ErrInvalid)
	p.Counters[0].TargetFormationID = 99999
	_, err = s.SaveFormation(a.ID, p)
	wantError(t, err, ErrNotFound)
	p.Counters = []FormationCounter{}
	_, err = s.SaveFormation(a.ID, p)
	check(t, err)
	check(t, s.DeleteFormation(b.ID))
}

func TestFormationStoreRollbackAndConcurrent(t *testing.T) {
	db := database(t)
	s := New(db, true)
	check(t, db.Exec(`CREATE TRIGGER fail_slot BEFORE INSERT ON game_formation_slots BEGIN SELECT RAISE(ABORT,'private SQL'); END`).Error)
	_, err := s.SaveFormation(0, formationInput())
	if err == nil || err.Error() == "private SQL" {
		t.Fatal(err)
	}
	check(t, db.Exec("DROP TRIGGER fail_slot").Error)
	var wg sync.WaitGroup
	names := make([]string, 6)
	errs := make([]error, 6)
	for i := range names {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p, e := New(db, true).SaveFormation(0, formationInput())
			names[i] = p.Name
			errs[i] = e
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		check(t, err)
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"1-4-1A", "1-4-1B", "1-4-1C", "1-4-1D", "1-4-1E", "1-4-1F"}) {
		t.Fatal(names)
	}
}

func TestFormationStorePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "formations.db")
	var want Formation
	for pass := 0; pass < 2; pass++ {
		db, err := gorm.Open(gormlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		check(t, err)
		pool, err := db.DB()
		check(t, err)
		pool.SetMaxOpenConns(1)
		check(t, Migrate(db))
		s := New(db, true)
		if pass == 0 {
			want, err = s.SaveFormation(0, formationInput())
			check(t, err)
		} else {
			got, err := s.Formation(want.ID)
			check(t, err)
			if !reflect.DeepEqual(want, got) {
				t.Fatal(got)
			}
		}
		check(t, pool.Close())
	}
}

func TestFormationStoreConcurrentReferenceDelete(t *testing.T) {
	db := database(t)
	s := New(db, true)
	a, err := s.SaveFormation(0, formationInput())
	check(t, err)
	b, err := s.CopyFormation(a.ID)
	check(t, err)
	p := a.FormationInput
	p.Counters = []FormationCounter{{b.ID, "all", "attack", 10}}
	var saveErr, deleteErr error
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; _, saveErr = New(db, true).SaveFormation(a.ID, p) }()
	go func() { defer wg.Done(); <-start; deleteErr = New(db, true).DeleteFormation(b.ID) }()
	close(start)
	wg.Wait()
	if saveErr == nil {
		wantError(t, deleteErr, ErrConflict)
	} else {
		check(t, deleteErr)
		if !errors.Is(saveErr, ErrNotFound) {
			t.Fatal(saveErr)
		}
	}
	var dangling int64
	check(t, db.Table("game_formation_counters c").Joins("LEFT JOIN game_formations f ON f.id = c.target_formation_id").Where("f.id IS NULL").Count(&dangling).Error)
	if dangling != 0 {
		t.Fatal("悬空克制引用")
	}
}
