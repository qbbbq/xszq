package game

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"football/internal/match"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func previewDatabase(t *testing.T, noCase bool) *gorm.DB {
	t.Helper()
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "preview.db")) + "?_pragma=busy_timeout(5000)"
	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(4)
	t.Cleanup(func() { pool.Close() })
	if noCase {
		check(t, db.Exec(`CREATE TABLE game_accounts (id integer PRIMARY KEY AUTOINCREMENT, username text COLLATE NOCASE NOT NULL, password_hash text NOT NULL, manager text NOT NULL, club text NOT NULL, coins integer NOT NULL, films integer NOT NULL)`).Error)
	}
	check(t, Migrate(db))
	return db
}

func previewCount(t *testing.T, db *gorm.DB, owner uint64) int64 {
	t.Helper()
	if !db.Migrator().HasTable("game_preview_grants") {
		t.Fatal("missing SQLite preview grant ledger")
	}
	var n int64
	check(t, db.Table("game_preview_grants").Where("owner_id = ?", owner).Count(&n).Error)
	return n
}

func previewAccount(t *testing.T, s *Service, name string) uint64 {
	t.Helper()
	check(t, s.Register(name, "test-password", "manager", "club"))
	var a gameAccount
	check(t, s.db.Where("username = ?", name).Take(&a).Error)
	return a.ID
}

func assertPreviewCards(t *testing.T, s *Service, owner uint64, before Snapshot) {
	t.Helper()
	after := snapshot(t, s, owner)
	if len(after.Cards) != len(before.Cards)+2 || previewCount(t, s.db, owner) != 2 {
		t.Fatalf("expected two cards and two ledger entries, cards=%d before=%d", len(after.Cards), len(before.Cards))
	}
	for i, version := range []uint64{105, 301} {
		c := after.Cards[len(before.Cards)+i]
		if c.OwnerID != owner || c.VersionID != version || c.Level != 9 || c.PlayerID != nil || c.Locked {
			t.Fatalf("invalid +9 preview card: %+v", c)
		}
	}
	after.Cards = after.Cards[:len(before.Cards)]
	before.QuestReady = true // 登录任务可领，但不自动发奖。
	if !reflect.DeepEqual(before, after) {
		t.Fatal("preview grant changed existing cards, players, equipment or wallet")
	}
}

func TestCrownCatalog(t *testing.T) {
	s := New(database(t), true)
	x := snapshot(t, s, register(t, s, "catalog"))
	want := sourceTestVersion(t, 105)
	if len(x.Versions) != 934 || !slices.Contains(x.Versions, want) {
		t.Fatalf("missing crown version in %d catalog entries", len(x.Versions))
	}
	p := x.VersionProfiles[105]
	expectedProfile := sourceTestProfiles(t)[105]
	expectedProfile.SourceID = want.SourceID
	expectedProfile.GrowthFactor = 100 // 定制版本未单独配置时按 1.00 成长。
	if !reflect.DeepEqual(p.playerProfile, expectedProfile) || p.SkillStatus != "implemented" {
		t.Fatalf("crown profile: %+v", p)
	}
	wantRule := match.SkillRule{ID: "blue_white_crown", Trigger: "shot", Effect: "blue_white_crown", Dedicated: true, Cooldown: 300, OnTargetBonus: 15, GoalBonus: 13,
		Effects: &match.EffectSet{{Scope: "allies", Kind: "stat", Stat: 0, Percent: 4, Seconds: 900}}}
	if !reflect.DeepEqual(p.SkillRule, wantRule) {
		t.Fatalf("crown rule: %+v", p.SkillRule)
	}
	for _, id := range []uint64{101, 102, 103, 104, 301} {
		v := sourceTestVersion(t, id)
		if !slices.Contains(x.Versions, v) {
			t.Fatalf("approved replacement missing: %+v", v)
		}
	}
}

func TestCrownMigrationPreservesAssets(t *testing.T) {
	db := legacyTestDatabase(t, 105)
	owner := legacyTestAccount(t, db, false)
	check(t, migrateFormations(db))
	s := New(db, true)
	before, err := catalogAssetState(db)
	check(t, err)
	for range 2 {
		_, err := UpgradeUnifiedCatalog(db)
		check(t, err)
		check(t, Migrate(db))
		after := snapshot(t, s, owner)
		if len(after.Versions) != 934 || after.VersionProfiles[105].SkillLevel == nil || *after.VersionProfiles[105].SkillLevel != 9 || previewCount(t, db, owner) != 0 {
			t.Fatal("migration must add catalog/empty ledger only, not grant cards")
		}
		assets, err := catalogAssetState(db)
		check(t, err)
		if !reflect.DeepEqual(before, assets) {
			t.Fatal("migration changed legacy assets or versions")
		}
	}
}

func TestPreviewLoginFirstAndRepeated(t *testing.T) {
	s := New(previewDatabase(t, false), true)
	owner := previewAccount(t, s, "whysss")
	before := snapshot(t, s, owner)
	if len(before.Cards) != 13 || previewCount(t, s.db, owner) != 0 {
		t.Fatal("registration must retain the original inventory without previews")
	}
	for range 3 {
		token, err := s.Login("whysss", "test-password")
		check(t, err)
		id, err := s.Authenticate(token)
		check(t, err)
		if id != owner {
			t.Fatal("wrong login owner")
		}
		assertPreviewCards(t, s, owner, before)
	}
	if err := s.db.Table("game_preview_grants").Create(map[string]any{"owner_id": owner, "version_id": 105}).Error; err == nil {
		t.Fatal("ledger must enforce owner/version uniqueness")
	}
}

func TestPreviewLoginConcurrent(t *testing.T) {
	s := New(previewDatabase(t, false), true)
	owner := previewAccount(t, s, "whysss")
	before := snapshot(t, s, owner)
	const workers = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, workers)
	for range workers {
		wg.Go(func() {
			<-start
			token, err := s.Login("whysss", "test-password")
			if err == nil {
				var id uint64
				id, err = s.Authenticate(token)
				if err == nil && id != owner {
					err = fmt.Errorf("wrong concurrent owner %d", id)
				}
			}
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		check(t, err)
	}
	assertPreviewCards(t, s, owner, before)
}

func TestPreviewLoginGatesUseStoredUsername(t *testing.T) {
	for _, tc := range []struct {
		name, stored, input, password string
		demo, noCase, grant, denied   bool
	}{
		{"other", "other", "other", "test-password", true, false, false, false},
		{"suffix", "whysss-extra", "whysss-extra", "test-password", true, false, false, false},
		{"uppercase", "WHYSSS", "WHYSSS", "test-password", true, false, false, false},
		{"wrong-password", "whysss", "whysss", "wrong-password", true, false, false, true},
		{"production", "whysss", "whysss", "test-password", false, false, false, false},
		{"stored-not-input", "WHYSSS", "whysss", "test-password", true, true, false, false},
		{"stored-exact", "whysss", "WHYSSS", "test-password", true, true, true, false},
		{"trimmed-input", "whysss", " whysss ", "test-password", true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(previewDatabase(t, tc.noCase), tc.demo)
			owner := previewAccount(t, s, tc.stored)
			before := snapshot(t, s, owner)
			token, err := s.Login(tc.input, tc.password)
			if tc.denied {
				wantError(t, err, ErrUnauthorized)
				if token != "" {
					t.Fatal("failed login returned a token")
				}
			} else {
				check(t, err)
				_, err = s.Authenticate(token)
				check(t, err)
				before.QuestReady = true
			}
			if tc.grant {
				assertPreviewCards(t, s, owner, before)
			} else if !reflect.DeepEqual(before, snapshot(t, s, owner)) || previewCount(t, s.db, owner) != 0 {
				t.Fatal("ineligible login changed assets or ledger")
			}
		})
	}
}

func TestPreviewLoginDoesNotCreateAccount(t *testing.T) {
	s := New(previewDatabase(t, false), true)
	token, err := s.Login("whysss", "test-password")
	wantError(t, err, ErrUnauthorized)
	var count int64
	check(t, s.db.Model(&gameAccount{}).Count(&count).Error)
	if token != "" || count != 0 {
		t.Fatal("login created an account or issued a token")
	}
}

type nonSQLitePreviewDialect struct{ gorm.Dialector }

func (nonSQLitePreviewDialect) Name() string { return "mysql" }

func TestPreviewLoginRequiresSQLite(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := previewAccount(t, s, "whysss")
	before := snapshot(t, s, owner)
	check(t, db.Exec("DROP TABLE game_preview_grants").Error)
	// Keep all I/O in a private SQLite database while exercising the non-SQLite gate.
	db.Dialector = nonSQLitePreviewDialect{db.Dialector}
	token, err := s.Login("whysss", "test-password")
	check(t, err)
	id, err := s.Authenticate(token)
	check(t, err)
	before.QuestReady = true
	if id != owner || !reflect.DeepEqual(before, snapshot(t, s, owner)) || db.Migrator().HasTable("game_preview_grants") {
		t.Fatal("non-SQLite login accessed preview grants or changed assets")
	}
}

func TestPreviewLoginRollbackAndRetry(t *testing.T) {
	for _, failure := range []struct{ name, trigger string }{
		{"card-error", `CREATE TRIGGER fail_preview BEFORE INSERT ON game_cards WHEN NEW.version_id=301 BEGIN SELECT RAISE(ABORT,'private preview failure'); END`},
		{"card-skipped", `CREATE TRIGGER fail_preview BEFORE INSERT ON game_cards WHEN NEW.version_id=301 BEGIN SELECT RAISE(IGNORE); END`},
		{"session-error", `CREATE TRIGGER fail_preview BEFORE INSERT ON game_sessions BEGIN SELECT RAISE(ABORT,'private preview failure'); END`},
	} {
		t.Run(failure.name, func(t *testing.T) {
			s := New(previewDatabase(t, false), true)
			owner := previewAccount(t, s, "whysss")
			before := snapshot(t, s, owner)
			check(t, s.db.Exec(failure.trigger).Error)
			token, err := s.Login("whysss", "test-password")
			if err == nil || token != "" || strings.Contains(err.Error(), "private") {
				t.Fatalf("expected private failure without token: %q %v", token, err)
			}
			var sessions int64
			check(t, s.db.Model(&gameSession{}).Count(&sessions).Error)
			if !reflect.DeepEqual(before, snapshot(t, s, owner)) || previewCount(t, s.db, owner) != 0 || sessions != 0 {
				t.Fatal("failed login partially committed cards, ledger or session")
			}
			check(t, s.db.Exec("DROP TRIGGER fail_preview").Error)
			_, err = s.Login("whysss", "test-password")
			check(t, err)
			assertPreviewCards(t, s, owner, before)
		})
	}
}

func TestPreviewLoginDoesNotReplaceConsumedCards(t *testing.T) {
	s := New(previewDatabase(t, false), true)
	owner := register(t, s, "whysss")
	x := snapshot(t, s, owner)
	var removed int
	for _, c := range x.Cards {
		switch c.VersionID {
		case 105:
			check(t, expectRows(s.db.Delete(&c), 1))
			removed++
		case 301:
			_, err := s.Apply(owner, "dismantle-preview", Action{Kind: "dismantle", CardID: c.ID, ExpectedLevel: 9})
			check(t, err)
			removed++
		}
	}
	if removed != 2 {
		t.Fatal("missing +9 preview cards to consume")
	}
	before := snapshot(t, s, owner)
	check(t, Migrate(s.db))
	_, err := s.Login("whysss", "test-password")
	check(t, err)
	if previewCount(t, s.db, owner) != 2 || !reflect.DeepEqual(before, snapshot(t, s, owner)) || before.Wallet.Coins != 900 {
		t.Fatal("consumption or migration lost ledger or re-granted cards")
	}
}
