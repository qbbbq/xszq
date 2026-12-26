package game

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"football/internal/cards"
	"gorm.io/gorm"
)

var ErrCatalogUpgradeRequired = errors.New("catalog upgrade required: run explicit offline preflight and upgrade before startup")
var ErrUnsupportedCatalogUpgrade = errors.New("unsupported catalog upgrade: nonempty MySQL requires a separately verified offline operation; DDL is not transactionally rollback-safe")

const unifiedCatalogVersion = 1

// Binary keys retain exact source identity on MySQL as well as SQLite.
type gameSourceBinding struct {
	SourceID   string `gorm:"type:varbinary(768);primaryKey;autoIncrement:false"`
	VersionID  uint64 `gorm:"not null;uniqueIndex"`
	Tombstoned bool   `gorm:"not null;default:false"`
}

type gameCatalogMigration struct {
	Version       int    `gorm:"primaryKey;autoIncrement:false"`
	SourceDigest  string `gorm:"size:64;not null"`
	BindingDigest string `gorm:"size:64;not null"`
}

type CatalogDifference struct {
	Field  string `json:"field"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

type UnifiedReplacement struct {
	VersionID   uint64              `json:"version_id"`
	SourceID    string              `json:"source_id"`
	Differences []CatalogDifference `json:"differences"`
}

type UnifiedConflict struct {
	Kind   string `json:"kind"`
	Table  string `json:"table"`
	ID     uint64 `json:"id,omitempty"`
	Field  string `json:"field,omitempty"`
	Detail string `json:"detail"`
}

type UnifiedCatalogReport struct {
	Version                int                  `json:"version"`
	Dialect                string               `json:"dialect"`
	SourceDigest           string               `json:"source_digest"`
	BindingDigest          string               `json:"binding_digest"`
	AlreadyUnified         bool                 `json:"already_unified"`
	PreserveMaldiniCWP     bool                 `json:"preserve_maldini_cwp,omitempty"`
	Ready                  bool                 `json:"ready"`
	Applied                bool                 `json:"applied"`
	ExistingVersions       int                  `json:"existing_versions"`
	SourceVersions         int                  `json:"source_versions"`
	PreservedExtensions    int                  `json:"preserved_extensions"`
	ExpectedActiveVersions int                  `json:"expected_active_versions"`
	Statistics             map[string]int64     `json:"statistics"`
	Replacements           []UnifiedReplacement `json:"replacements"`
	Conflicts              []UnifiedConflict    `json:"conflicts"`
}

func (r *UnifiedCatalogReport) conflict(kind, table string, id uint64, field, detail string) {
	r.Conflicts = append(r.Conflicts, UnifiedConflict{kind, table, id, field, detail})
}

func sourceRows(r UnifiedSourceRecord) (gameVersion, gameVersionProfile) {
	v := gameVersion{ID: r.VersionID, PlayerID: r.PlayerID, Code: r.Code, Quality: cards.Quality(r.Quality), Name: r.Name, Position: r.Position}
	p := gameVersionProfile{VersionID: r.VersionID, Positions: defaultPositions(r.Position), Rating: r.Rating, Country: r.Country, Club: r.Club,
		BaseStats: [5]int(r.BaseStats), Skill: r.Skill, SkillLevel: r.SkillLevel, Birthday: r.Birthday, BirthdayNote: r.BirthdayNote,
		Bio: r.Bio, PortraitFile: r.PortraitFile, PortraitDefault: r.PortraitDefault, SkillDescription: r.SkillDescription}
	return v, p
}

func activeCatalogVersions(db *gorm.DB) *gorm.DB {
	return db.Table("game_versions v").Select("v.*, b.source_id, p.portrait_file, p.portrait_default").
		Joins("LEFT JOIN game_source_bindings b ON b.version_id=v.id").
		Joins("LEFT JOIN game_version_profiles p ON p.version_id=v.id").Where("v.tombstoned = ?", false)
}

func catalogMarked(db *gorm.DB) (bool, error) {
	if !db.Migrator().HasTable(&gameCatalogMigration{}) {
		return false, nil
	}
	var rows []gameCatalogMigration
	if err := db.Find(&rows).Error; err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	if len(rows) != 1 || rows[0].Version != unifiedCatalogVersion || rows[0].SourceDigest != SourceDigest() || rows[0].BindingDigest != BindingDigest() {
		return false, ErrConflict
	}
	return true, nil
}

func databaseEmpty(db *gorm.DB) (bool, error) {
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return false, err
	}
	for _, table := range tables {
		if strings.HasPrefix(table, "sqlite_") {
			continue
		}
		var n int64
		if err := db.Table(table).Limit(1).Count(&n).Error; err != nil {
			return false, err
		}
		if n != 0 {
			return false, nil
		}
	}
	return true, nil
}

// All SQLite writes (including DDL) share one pinned BEGIN IMMEDIATE connection.
func sqliteCatalogTransaction(db *gorm.DB, work func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		sqlConn := conn.Statement.ConnPool.(*sql.Conn)
		tx := conn.Session(&gorm.Session{SkipDefaultTransaction: true})
		if err := tx.Exec("BEGIN IMMEDIATE").Error; err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				// The caller may already be canceled; cleanup must still release the writer lock.
				ctx, cancel := context.WithTimeout(context.WithoutCancel(tx.Statement.Context), 5*time.Second)
				defer cancel()
				if rollbackErr := tx.WithContext(ctx).Exec("ROLLBACK").Error; rollbackErr != nil {
					err = errors.Join(err, fmt.Errorf("rollback catalog transaction: %w", rollbackErr))
					// ErrBadConn discards the physical connection instead of pooling unknown state.
					_ = sqlConn.Raw(func(any) error { return driver.ErrBadConn })
				}
			}
		}()
		if err := work(tx); err != nil {
			return err
		}
		if err := tx.Exec("COMMIT").Error; err != nil {
			return err
		}
		committed = true
		return nil
	})
}

func migrateUnifiedCatalog(db *gorm.DB) error {
	if db.Dialector.Name() != "sqlite" && db.Dialector.Name() != "mysql" {
		return ErrInvalid
	}
	marked, err := catalogMarked(db)
	if err != nil {
		return err
	}
	if marked {
		if err := validateUnifiedBindings(db); err != nil {
			return err
		}
		return migrateFormations(db)
	}
	empty, err := databaseEmpty(db)
	if err != nil {
		return err
	}
	if !empty {
		return ErrCatalogUpgradeRequired
	}
	if db.Dialector.Name() == "mysql" {
		// Empty-schema initialization only. MySQL DDL has implicit commits; failure
		// requires discarding/reviewing the partial schema, not a rollback claim.
		tables, err := db.Migrator().GetTables()
		if err != nil {
			return err
		}
		if len(tables) != 0 {
			return ErrUnsupportedCatalogUpgrade
		}
		return initializeUnifiedCatalog(db)
	}
	return sqliteCatalogTransaction(db, func(tx *gorm.DB) error {
		marked, err := catalogMarked(tx)
		if err != nil {
			return err
		}
		if marked {
			return validateUnifiedBindings(tx)
		}
		empty, err := databaseEmpty(tx)
		if err != nil {
			return err
		}
		if !empty {
			return ErrCatalogUpgradeRequired
		}
		if tx.Migrator().HasTable(&gameVersion{}) || tx.Migrator().HasTable(&gameVersionProfile{}) {
			report := UnifiedCatalogReport{Conflicts: []UnifiedConflict{}}
			if err := checkLegacyCatalogSchema(tx, &report); err != nil {
				return err
			}
			if len(report.Conflicts) != 0 {
				return ErrConflict
			}
			if err := rebuildUnifiedCatalogSchema(tx); err != nil {
				return err
			}
		}
		return initializeUnifiedCatalog(tx)
	})
}

func createMissingGameTables(db *gorm.DB) error {
	for _, model := range []any{&gameAccount{}, &gameSession{}, &gameVersion{}, &gamePlayer{}, &gameCard{}, &gameGear{}, &gameLog{}, &gameVersionProfile{}, &gamePreviewGrant{}, &gameSourceBinding{}, &gameCatalogMigration{}, &gameWalletEntry{}} {
		if !db.Migrator().HasTable(model) {
			if err := db.Migrator().CreateTable(model); err != nil {
				return err
			}
		}
	}
	return nil
}

func initializeUnifiedCatalog(db *gorm.DB) error {
	if err := createMissingGameTables(db); err != nil {
		return err
	}
	if err := migrateFormations(db); err != nil {
		return err
	}
	return importUnifiedRows(db, nil)
}

func importUnifiedRows(tx *gorm.DB, upgrade *UnifiedCatalogReport) error {
	rows, err := UnifiedCatalog()
	if err != nil {
		return err
	}
	for _, r := range rows {
		v, p := sourceRows(r)
		if upgrade != nil {
			if upgrade.PreserveMaldiniCWP && v.ID == 301 {
				p.Positions = []string{"CWP"}
			}
			if err := tx.Where("id = ?", v.ID).Delete(&gameVersion{}).Error; err != nil {
				return err
			}
			if err := tx.Where("version_id = ?", v.ID).Delete(&gameVersionProfile{}).Error; err != nil {
				return err
			}
		}
		if err := expectRows(tx.Create(&v), 1); err != nil {
			return err
		}
		if err := expectRows(tx.Create(&p), 1); err != nil {
			return err
		}
		if err := expectRows(tx.Create(&gameSourceBinding{SourceID: r.SourceID, VersionID: r.VersionID}), 1); err != nil {
			return err
		}
	}
	return expectRows(tx.Create(&gameCatalogMigration{Version: unifiedCatalogVersion, SourceDigest: SourceDigest(), BindingDigest: BindingDigest()}), 1)
}

func validateUnifiedBindings(db *gorm.DB) error {
	rows, err := UnifiedCatalog()
	if err != nil {
		return err
	}
	var bindings []gameSourceBinding
	if err := db.Find(&bindings).Error; err != nil {
		return err
	}
	if len(bindings) != len(rows) {
		return ErrConflict
	}
	byID := map[uint64]gameSourceBinding{}
	for _, b := range bindings {
		byID[b.VersionID] = b
	}
	var versions []gameVersion
	if err := db.Find(&versions).Error; err != nil {
		return err
	}
	byVersion := map[uint64]gameVersion{}
	for _, v := range versions {
		byVersion[v.ID] = v
	}
	for _, r := range rows {
		b, bound := byID[r.VersionID]
		v, found := byVersion[r.VersionID]
		if !bound || !found || b.SourceID != r.SourceID || v.PlayerID != r.PlayerID || v.Code != r.Code || b.Tombstoned != v.Tombstoned {
			return ErrConflict
		}
	}
	return nil
}

// PreflightUnifiedCatalog is read-only, including when conflicts are found.
// Logical conflicts live in the report (Ready=false); I/O failures return error.
func PreflightUnifiedCatalog(db *gorm.DB) (UnifiedCatalogReport, error) {
	var report UnifiedCatalogReport
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		report, err = preflightUnifiedCatalog(tx)
		return err
	})
	return report, err
}

func preflightUnifiedCatalog(db *gorm.DB) (UnifiedCatalogReport, error) {
	r := UnifiedCatalogReport{Version: unifiedCatalogVersion, Dialect: db.Dialector.Name(), SourceDigest: SourceDigest(), BindingDigest: BindingDigest(), Statistics: map[string]int64{}, Replacements: []UnifiedReplacement{}, Conflicts: []UnifiedConflict{}}
	source, err := UnifiedCatalog()
	if err != nil {
		return r, err
	}
	r.SourceVersions = len(source)
	if r.Dialect != "sqlite" {
		r.conflict("unsupported", "", 0, "", ErrUnsupportedCatalogUpgrade.Error())
		return r, nil
	}
	marked, err := catalogMarked(db)
	if err != nil {
		if errors.Is(err, ErrConflict) {
			r.conflict("migration_record", "game_catalog_migrations", 0, "digest", err.Error())
			return r, nil
		}
		return r, err
	}
	r.AlreadyUnified = marked
	if marked {
		if err := validateUnifiedBindings(db); err != nil {
			r.conflict("binding", "game_source_bindings", 0, "", err.Error())
		}
		var versions []gameVersion
		if err := db.Order("id").Find(&versions).Error; err != nil {
			return r, err
		}
		byID := map[uint64]gameVersion{}
		for _, v := range versions {
			byID[v.ID] = v
			if !v.Tombstoned {
				r.ExpectedActiveVersions++
				if !reservedSourceVersion(v.ID) {
					r.PreservedExtensions++
				}
			}
		}
		r.ExistingVersions = len(versions)
		if err := validateLegacyAssets(db, byID, &r); err != nil {
			return r, err
		}
		var missing []uint64
		if err := db.Table("game_versions v").Joins("LEFT JOIN game_version_profiles p ON p.version_id=v.id").Where("v.tombstoned = ? AND p.version_id IS NULL", false).Pluck("v.id", &missing).Error; err != nil {
			return r, err
		}
		for _, id := range missing {
			r.conflict("missing_profile", "game_version_profiles", id, "", "active catalog profile missing")
		}
		r.Ready = len(r.Conflicts) == 0
		return r, nil
	}
	if err := checkLegacyCatalogSchema(db, &r); err != nil {
		return r, err
	}
	if len(r.Conflicts) > 0 {
		return r, nil
	}
	var versions []gameVersion
	if db.Migrator().HasTable(&gameVersion{}) {
		if err := db.Select("id,player_id,code,quality,name,position").Order("id").Find(&versions).Error; err != nil {
			return r, err
		}
	}
	r.ExistingVersions = len(versions)
	profiles := map[uint64]gameVersionProfile{}
	hasProfiles := db.Migrator().HasTable(&gameVersionProfile{})
	if hasProfiles {
		var rows []gameVersionProfile
		if err := db.Find(&rows).Error; err != nil {
			return r, err
		}
		for _, p := range rows {
			profiles[p.VersionID] = p
		}
	}
	baseline := map[uint64]legacyVersion{}
	for _, v := range legacyVersions {
		baseline[v.ID] = v
	}
	targets := map[uint64]UnifiedSourceRecord{}
	targetCodes := map[string]uint64{}
	for _, s := range source {
		targets[s.VersionID] = s
		targetCodes[fmt.Sprintf("%d/%s", s.PlayerID, s.Code)] = s.VersionID
	}
	byID := map[uint64]gameVersion{}
	for _, v := range versions {
		byID[v.ID] = v
		if old, ok := baseline[v.ID]; ok {
			actual := legacyVersion{v.ID, v.PlayerID, v.Code, int(v.Quality), v.Name, v.Position}
			for _, d := range catalogDiff(actual, old) {
				r.conflict("modified_legacy", "game_versions", v.ID, d.Field, fmt.Sprintf("actual=%v; baseline=%v", d.Before, d.After))
			}
			p, found := profiles[v.ID]
			if hasProfiles && !found {
				r.conflict("missing_profile", "game_version_profiles", v.ID, "", "legacy profile missing")
			}
			if found {
				want := legacyProfileRow(v.ID, old.Position)
				// Only this approved legacy role survives replacement. All other
				// fields and the complete version identity still have to match.
				if v.ID == 301 && actual == old && reflect.DeepEqual(p.Positions, []string{"CWP"}) {
					want.Positions = p.Positions
					r.PreserveMaldiniCWP = true
				}
				for _, d := range catalogDiff(p, want) {
					r.conflict("modified_legacy", "game_version_profiles", v.ID, d.Field, fmt.Sprintf("actual=%v; baseline=%v", d.Before, d.After))
				}
			}
			target := targets[v.ID]
			newV, newP := sourceRows(target)
			if v.ID == 301 && r.PreserveMaldiniCWP {
				newP.Positions = p.Positions
			}
			diffs := catalogDiff(actual, legacyVersion{newV.ID, newV.PlayerID, newV.Code, int(newV.Quality), newV.Name, newV.Position})
			if !found {
				p = legacyProfileRow(v.ID, old.Position)
			}
			diffs = append(diffs, catalogDiff(p, newP)...)
			r.Replacements = append(r.Replacements, UnifiedReplacement{v.ID, target.SourceID, diffs})
		} else {
			r.PreservedExtensions++
			if _, reserved := targets[v.ID]; reserved {
				r.conflict("reserved_id", "game_versions", v.ID, "id", "administrator version occupies permanent source ID")
			}
			if !hasProfiles {
				r.conflict("missing_profile", "game_version_profiles", v.ID, "", "administrator version requires explicit profile")
			}
		}
		if targetID := targetCodes[fmt.Sprintf("%d/%s", v.PlayerID, v.Code)]; targetID != 0 {
			r.conflict("target_code", "game_versions", v.ID, "code", fmt.Sprintf("occupies source target for version %d without completed migration record", targetID))
		}
		if v.ID == 0 || v.PlayerID == 0 || v.Code == "" || v.Quality < 1 || v.Quality > 8 || len(defaultPositions(v.Position)) == 0 {
			r.conflict("invalid_version", "game_versions", v.ID, "", "invalid version identity/quality/position")
		}
		if p, ok := profiles[v.ID]; ok {
			if !validPositions(p.Positions) {
				r.conflict("invalid_positions", "game_version_profiles", v.ID, "positions", "invalid positions")
			}
		} else if _, old := baseline[v.ID]; !old {
			r.conflict("missing_profile", "game_version_profiles", v.ID, "", "administrator profile missing")
		}
	}
	for id := range profiles {
		if _, ok := byID[id]; !ok {
			r.conflict("orphan_profile", "game_version_profiles", id, "version_id", "missing version")
		}
	}
	r.ExpectedActiveVersions = len(source) + r.PreservedExtensions
	if err := validateLegacyAssets(db, byID, &r); err != nil {
		return r, err
	}
	r.Ready = len(r.Conflicts) == 0
	return r, nil
}

func legacyProfileRow(id uint64, position string) gameVersionProfile {
	p := legacyProfiles[id]
	return gameVersionProfile{VersionID: id, Positions: defaultPositions(position), Rating: p.Rating, Level: &p.Level, Country: p.Country, Club: p.Club, BaseStats: p.BaseStats, Skill: p.Skill, SkillLevel: &p.SkillLevel}
}

func catalogDiff(before, after any) []CatalogDifference {
	a, b := reflect.ValueOf(before), reflect.ValueOf(after)
	result := []CatalogDifference{}
	for i := 0; i < a.NumField(); i++ {
		if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
			values := [2]any{}
			for j, v := range []reflect.Value{a.Field(i), b.Field(i)} {
				if v.Kind() == reflect.Pointer {
					if v.IsNil() {
						continue
					}
					v = v.Elem()
				}
				values[j] = v.Interface()
			}
			result = append(result, CatalogDifference{a.Type().Field(i).Name, values[0], values[1]})
		}
	}
	return result
}

// UpgradeUnifiedCatalog never opens a database. Callers must stop writers and
// provide a verified offline SQLite copy/backup before explicitly invoking it.
func UpgradeUnifiedCatalog(db *gorm.DB) (UnifiedCatalogReport, error) {
	return UpgradeUnifiedCatalogChecked(db, nil)
}

// UpgradeUnifiedCatalogChecked runs check under BEGIN IMMEDIATE before any DDL.
func UpgradeUnifiedCatalogChecked(db *gorm.DB, check func() error) (UnifiedCatalogReport, error) {
	r, err := PreflightUnifiedCatalog(db)
	if err != nil {
		return r, err
	}
	if r.Dialect != "sqlite" {
		return r, ErrUnsupportedCatalogUpgrade
	}
	if !r.Ready {
		return r, ErrConflict
	}
	err = sqliteCatalogTransaction(db, func(tx *gorm.DB) error {
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		}
		// Re-evaluate the entire report after acquiring SQLite's writer lock.
		var err error
		r, err = preflightUnifiedCatalog(tx)
		if err != nil {
			return err
		}
		if !r.Ready {
			return ErrConflict
		}
		if r.AlreadyUnified {
			if err := migrateExchange(tx); err != nil {
				return err
			}
			return migrateDismantleBatch(tx)
		}
		before, err := catalogAssetState(tx)
		if err != nil {
			return err
		}
		if err := rebuildUnifiedCatalogSchema(tx); err != nil {
			return err
		}
		if err := createMissingGameTables(tx); err != nil {
			return err
		}
		if err := importUnifiedRows(tx, &r); err != nil {
			return err
		}
		after, err := catalogAssetState(tx)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(before, after) {
			return fmt.Errorf("asset preservation check failed")
		}
		// Existing tables can predate fixed layouts. Only migrate after checking raw assets.
		if err := migrateFormations(tx); err != nil {
			return err
		}
		if err := migrateTeams(tx); err != nil {
			return err
		}
		if err := migrateWallet(tx); err != nil {
			return err
		}
		if err := migrateStamina(tx); err != nil {
			return err
		}
		if err := migrateExchange(tx); err != nil {
			return err
		}
		if err := migrateDismantleBatch(tx); err != nil {
			return err
		}
		return validateUnifiedBindings(tx)
	})
	r.Applied = err == nil && !r.AlreadyUnified
	return r, err
}

func catalogAssetState(db *gorm.DB) (map[string][]map[string]any, error) {
	tables := []string{"game_accounts", "game_sessions", "game_players", "game_cards", "game_gears", "game_logs", "game_preview_grants", "game_formations", "game_formation_slots", "game_formation_bonus", "game_formation_counters", "game_formation_sequences"}
	state := map[string][]map[string]any{}
	for _, table := range tables {
		var rows []map[string]any
		if db.Migrator().HasTable(table) {
			if err := db.Table(table).Order("rowid").Find(&rows).Error; err != nil {
				return nil, err
			}
		}
		if len(rows) > 0 {
			state[table] = rows
		}
	}
	return state, nil
}
