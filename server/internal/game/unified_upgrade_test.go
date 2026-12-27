package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func legacyTestDatabase(t *testing.T, excluded ...uint64) *gorm.DB {
	t.Helper()
	return seedLegacyTestDatabase(t, emptyUnifiedDB(t), excluded...)
}

func seedLegacyTestDatabase(t *testing.T, db *gorm.DB, excluded ...uint64) *gorm.DB {
	t.Helper()
	check(t, db.Exec(`CREATE TABLE game_versions (id integer PRIMARY KEY CHECK(id>0),player_id integer NOT NULL CHECK(player_id>0),code text NOT NULL CHECK(code<>''),quality integer NOT NULL CHECK(quality BETWEEN 1 AND 6),name text NOT NULL,position text NOT NULL)`).Error)
	check(t, db.Exec(`CREATE UNIQUE INDEX ux_game_player_code ON game_versions(player_id,code)`).Error)
	check(t, db.Exec(`CREATE UNIQUE INDEX ux_game_exclusive ON game_versions(player_id) WHERE quality BETWEEN 2 AND 4`).Error)
	check(t, db.Exec(`CREATE TABLE game_version_profiles (version_id integer PRIMARY KEY,positions text NOT NULL,rating integer NOT NULL,level integer NOT NULL,country text NOT NULL,club text NOT NULL,base_stats text NOT NULL,skill text NOT NULL,skill_level integer NOT NULL)`).Error)
	for _, m := range []any{&gameAccount{}, &gameSession{}, &gamePlayer{}, &gameCard{}, &gameGear{}, &gameLog{}, &gamePreviewGrant{}} {
		check(t, db.Migrator().CreateTable(m))
	}
	for _, v := range legacyVersions {
		skip := false
		for _, id := range excluded {
			skip = skip || id == v.ID
		}
		if skip {
			continue
		}
		check(t, db.Table("game_versions").Create(map[string]any{"id": v.ID, "player_id": v.PlayerID, "code": v.Code, "quality": v.Quality, "name": v.Name, "position": v.Position}).Error)
		p := legacyProfiles[v.ID]
		positions, err := json.Marshal(defaultPositions(v.Position))
		check(t, err)
		stats, err := json.Marshal(p.BaseStats)
		check(t, err)
		check(t, db.Table("game_version_profiles").Create(map[string]any{"version_id": v.ID, "positions": string(positions), "rating": p.Rating, "level": p.Level, "country": p.Country, "club": p.Club, "base_stats": string(stats), "skill": p.Skill, "skill_level": p.SkillLevel}).Error)
	}
	return db
}

func legacyTestAccount(t *testing.T, db *gorm.DB, lineup bool) uint64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	check(t, err)
	a := gameAccount{Username: fmt.Sprintf("legacy-%v", lineup), PasswordHash: string(hash), Manager: "old manager", Club: "old club", Coins: 12345, Films: 4}
	check(t, db.Create(&a).Error)
	squad := starters[:]
	if lineup {
		squad = lineupA[:]
	}
	players := []gamePlayer{}
	for i, v := range squad {
		p := gamePlayer{OwnerID: a.ID, VersionID: v.ID, Starter: i < 7}
		check(t, db.Create(&p).Error)
		players = append(players, p)
	}
	for i := range 13 {
		v := uint64(101)
		if i == 12 {
			v = 102
		}
		check(t, db.Create(&gameCard{OwnerID: a.ID, VersionID: v, Level: i%9 + 1, Locked: i == 2}).Error)
	}
	wearer := &players[1].ID
	if lineup {
		wearer = &players[0].ID
		check(t, db.Create(&gameCard{OwnerID: a.ID, VersionID: 201, Level: 8, PlayerID: wearer, Locked: true}).Error)
	}
	check(t, db.Create(&[]gameGear{
		{OwnerID: a.ID, Kind: "boots", PlayerID: wearer},
		{OwnerID: a.ID, Kind: "gloves"},
		{OwnerID: a.ID, Kind: "medal"},
	}).Error)
	check(t, db.Create(&gameSession{OwnerID: a.ID, Digest: digest(a.Username), ExpiresAt: 9999999999}).Error)
	check(t, db.Table("game_logs").Create(map[string]any{"owner_id": a.ID, "request_hash": digest("old request " + a.Username), "action_data": ` {"kind":"enhance", "card_id":101, "old_unknown":301} `, "result_data": `{"card_id":105, "success":true, "old_unknown":[201,301] }`, "created_at": 123}).Error)
	return a.ID
}

func TestUnifiedUpgradePreservesAllAssetsAndExtensions(t *testing.T) {
	db := legacyTestDatabase(t)
	owner := legacyTestAccount(t, db, true)
	check(t, db.Create(&gamePreviewGrant{OwnerID: owner, VersionID: 105}).Error)
	check(t, db.Create(&gamePreviewGrant{OwnerID: owner, VersionID: 301}).Error)
	// An empty/uninitialized account is legal, including valid unworn inventory.
	empty := gameAccount{Username: "empty", PasswordHash: "unchanged", Manager: "m", Club: "c"}
	check(t, db.Create(&empty).Error)
	check(t, db.Create(&gameCard{OwnerID: empty.ID, VersionID: 103, Level: 3, Locked: true}).Error)
	check(t, db.Create(&gameGear{OwnerID: empty.ID, Kind: "gloves"}).Error)
	check(t, migrateFormations(db))
	check(t, db.Table("game_formation_sequences").Create(map[string]any{"key": "custom", "sequence": 17}).Error)
	check(t, db.Exec(`INSERT INTO game_versions VALUES(9001,900,'admin',5,'管理员版本','FW')`).Error)
	check(t, db.Exec(`INSERT INTO game_version_profiles VALUES(9001,'["CF","RW"]',110,25,'自建国籍','自建俱乐部','[100,90,80,70,60]','自建技能',7)`).Error)
	before, err := catalogAssetState(db)
	check(t, err)
	report, err := PreflightUnifiedCatalog(db)
	check(t, err)
	if !report.Ready || report.SourceVersions != 926 || report.ExistingVersions != 25 || report.PreservedExtensions != 1 || report.ExpectedActiveVersions != 927 || len(report.Replacements) != 24 || report.SourceDigest != SourceDigest() || report.BindingDigest != BindingDigest() {
		t.Fatalf("preflight: %+v", report)
	}
	unchanged, err := catalogAssetState(db)
	check(t, err)
	if !reflect.DeepEqual(before, unchanged) {
		t.Fatal("preflight wrote assets")
	}
	wantError(t, Migrate(db), ErrCatalogUpgradeRequired)
	report, err = UpgradeUnifiedCatalog(db)
	check(t, err)
	if !report.Applied || !report.Ready {
		t.Fatal(report)
	}
	after, err := catalogAssetState(db)
	check(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("upgrade changed raw assets, logs, grants or formations")
	}
	s := New(db, true)
	x := snapshot(t, s, owner)
	if len(x.Versions) != 927 || len(x.Players) != 11 || len(x.Cards) != 14 || x.Players[0].Skill != "纽卡之子" || x.Players[0].SkillActive || x.Cards[13].Level != 8 || !x.Cards[13].Locked {
		t.Fatalf("upgraded account: %+v", x.Players[0])
	}
	admin, err := s.CatalogPlayer(9001)
	check(t, err)
	if admin.Name != "管理员版本" || admin.PlayerID != 900 || admin.Code != "admin" || admin.Quality != 5 || admin.Rating != 110 || admin.Level == nil || *admin.Level != 25 || admin.Country != "自建国籍" || admin.Club != "自建俱乐部" || !reflect.DeepEqual(admin.Positions, []string{"CF", "RW"}) || !reflect.DeepEqual(admin.BaseStats, []int{100, 90, 80, 70, 60}) || admin.Skill != "自建技能" || admin.SkillLevel == nil || *admin.SkillLevel != 7 || admin.SourceID != "" {
		t.Fatal(admin)
	}
	if db.Migrator().HasIndex(&gameVersion{}, "ux_game_exclusive") {
		t.Fatal("old physical exclusive index survived")
	}
	for _, q := range []int{2, 3, 4, 7, 8} {
		p := catalogInput()
		p.ID = uint64(9100 + q)
		p.PlayerID = p.ID
		p.Code = fmt.Sprint("q-", q)
		p.Quality = q
		p.Level = nil
		p.Skill = ""
		p.SkillLevel = nil
		_, err := s.CreateCatalogPlayer(p)
		check(t, err)
	}
	var nullable int64
	check(t, db.Model(&gameVersionProfile{}).Where("level IS NULL AND skill_level IS NULL").Count(&nullable).Error)
	if nullable < 7 {
		t.Fatal("NULL level/skill_level not stored", nullable)
	}
	check(t, Migrate(db))
	state, err := catalogAssetState(db)
	check(t, err)
	report, err = UpgradeUnifiedCatalog(db)
	check(t, err)
	if !report.AlreadyUnified || report.Applied {
		t.Fatal(report)
	}
	final, err := catalogAssetState(db)
	check(t, err)
	if !reflect.DeepEqual(state, final) {
		t.Fatal("repeated upgrade changed assets")
	}
}

func TestUnifiedUpgradeLegacyFormations(t *testing.T) {
	db := seedLegacyTestDatabase(t, seededLegacyFormationDB(t))
	before := rawCatalogState(t, db)
	if len(before["game_formation_bonus"]) != 1 {
		t.Error("formation bonus missing from asset check")
	}
	_, err := UpgradeUnifiedCatalogChecked(db, nil)
	check(t, err)
	after := rawCatalogState(t, db)
	if len(after["game_formations"]) != 16 {
		t.Errorf("expected two original formations and fourteen presets, got %d", len(after["game_formations"]))
	}
	want := seededLegacyFormationDB(t)
	check(t, migrateFormations(want))
	assets, err := catalogAssetState(want)
	check(t, err)
	got, err := catalogAssetState(db)
	check(t, err)
	if !reflect.DeepEqual(got, assets) {
		t.Error("assets differ from standalone layout conversion")
	}
	// The offline import is source-only. Include both runtime extensions
	// in the expected runtime state before checking a full restart.
	if len(after["game_versions"]) != 926 || len(after["game_version_profiles"]) != 926 {
		t.Fatal("unexpected offline catalog size")
	}
	check(t, migrateRuntimeCatalog(db))
	runtime := rawCatalogState(t, db)
	if len(runtime["game_versions"]) != 934 || len(runtime["game_version_profiles"]) != 934 {
		t.Fatal("unexpected runtime catalog size")
	}
	for table, rows := range after {
		current := runtime[table]
		switch table {
		case "game_versions", "game_version_profiles", "sqlite_master":
			if len(current) < len(rows) {
				t.Fatalf("nation installation removed rows from %s", table)
			}
			current = current[:len(rows)]
		}
		if !reflect.DeepEqual(current, rows) {
			t.Fatalf("nation installation changed existing %s", table)
		}
	}
	check(t, Migrate(db))
	if !reflect.DeepEqual(runtime, rawCatalogState(t, db)) {
		t.Fatal("restart changed upgraded snapshot")
	}
}

func TestUnifiedUpgradeLegacyFormationsRollback(t *testing.T) {
	db := seedLegacyTestDatabase(t, seededLegacyFormationDB(t))
	check(t, db.Exec(`CREATE TRIGGER fail_last BEFORE INSERT ON game_formations WHEN NEW.shape='3-1-2' BEGIN SELECT RAISE(ABORT,'preset failure'); END`).Error)
	before := rawCatalogState(t, db)
	r, err := UpgradeUnifiedCatalogChecked(db, nil)
	if err == nil || !strings.Contains(err.Error(), "preset failure") || r.Applied {
		t.Fatalf("expected preset failure, applied=%v err=%v", r.Applied, err)
	}
	if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
		t.Fatal("catalog or formation changes survived rollback")
	}
}

func TestUnifiedUpgradeMaldiniPositions(t *testing.T) {
	rows, err := UnifiedCatalog()
	check(t, err)
	var target gameVersionProfile
	for _, row := range rows {
		if row.VersionID == 301 {
			_, target = sourceRows(row)
		}
	}
	for _, mode := range []string{"CWP", "CB", "fresh"} {
		t.Run(mode, func(t *testing.T) {
			db := emptyUnifiedDB(t)
			want := target
			want.Positions = []string{"CB"}
			if mode == "fresh" {
				check(t, Migrate(db))
			} else {
				seedLegacyTestDatabase(t, db)
				if mode == "CWP" {
					check(t, db.Exec(`UPDATE game_version_profiles SET positions='["CWP"]' WHERE version_id=301`).Error)
					want.Positions = []string{"CWP"}
				}
				r, err := PreflightUnifiedCatalog(db)
				check(t, err)
				if !r.Ready {
					t.Fatal(r.Conflicts)
				}
				found := false
				for _, replacement := range r.Replacements {
					if replacement.VersionID == 301 {
						found = true
						for _, d := range replacement.Differences {
							if d.Field == "Positions" {
								t.Fatal(d)
							}
						}
					}
				}
				applied, err := UpgradeUnifiedCatalog(db)
				check(t, err)
				if !found || !applied.Applied || !reflect.DeepEqual(r.Replacements, applied.Replacements) {
					t.Fatal("upgrade did not match preflight")
				}
			}
			check(t, Migrate(db))
			again, err := UpgradeUnifiedCatalog(db)
			check(t, err)
			if !again.AlreadyUnified || again.Applied {
				t.Fatal("reapplied upgrade")
			}
			var got gameVersionProfile
			check(t, db.Where("version_id = ?", 301).Take(&got).Error)
			if diff := catalogDiff(got, want); len(diff) != 0 {
				t.Fatal(diff)
			}
		})
	}
}

func TestUnifiedPreflightRejectsUnknownChangesWithoutWrites(t *testing.T) {
	for name, change := range map[string]string{
		"other-cwp":                 `UPDATE game_version_profiles SET positions='["CWP"]' WHERE version_id=210`,
		"mixed-cwp":                 `UPDATE game_version_profiles SET positions='["CWP","CB"]' WHERE version_id=301`,
		"changed-cwp-profile":       `UPDATE game_version_profiles SET positions='["CWP"]', rating=999 WHERE version_id=301`,
		"changed-cwp-identity":      `UPDATE game_version_profiles SET positions='["CWP"]' WHERE version_id=301; UPDATE game_versions SET player_id=999 WHERE id=301`,
		"name":                      `UPDATE game_versions SET name='后台改名' WHERE id=201`,
		"quality":                   `UPDATE game_versions SET quality=5 WHERE id=201`,
		"position":                  `UPDATE game_versions SET position='DF' WHERE id=201`,
		"profile":                   `UPDATE game_version_profiles SET rating=999 WHERE version_id=201`,
		"profile-level":             `UPDATE game_version_profiles SET level=31 WHERE version_id=201`,
		"profile-country":           `UPDATE game_version_profiles SET country='custom' WHERE version_id=201`,
		"profile-club":              `UPDATE game_version_profiles SET club='custom' WHERE version_id=201`,
		"profile-stats":             `UPDATE game_version_profiles SET base_stats='[116,70,105,118,38]' WHERE version_id=201`,
		"profile-skill":             `UPDATE game_version_profiles SET skill='custom' WHERE version_id=201`,
		"profile-skill-level":       `UPDATE game_version_profiles SET skill_level=8 WHERE version_id=201`,
		"positions":                 `UPDATE game_version_profiles SET positions='["LW"]' WHERE version_id=201`,
		"missing-profile":           `DELETE FROM game_version_profiles WHERE version_id=201`,
		"new-target-code":           `UPDATE game_versions SET code='web-201' WHERE id=201`,
		"reserved-id":               `INSERT INTO game_versions VALUES(1000001,900,'custom',5,'自建','FW')`,
		"reserved-code":             `INSERT INTO game_versions VALUES(9001,201,'web-201',5,'自建','FW')`,
		"unknown-version-column":    `ALTER TABLE game_versions ADD COLUMN private_tag text`,
		"unknown-profile-column":    `ALTER TABLE game_version_profiles ADD COLUMN private_tag text`,
		"unknown-index":             `CREATE INDEX private_index ON game_versions(name)`,
		"disguised-index":           `DROP INDEX ux_game_player_code; CREATE UNIQUE INDEX ux_game_player_code ON game_versions(name,code)`,
		"nested-check":              `CREATE TABLE checked_versions(id integer PRIMARY KEY,player_id integer NOT NULL,code text NOT NULL,quality integer NOT NULL,name text NOT NULL CHECK(length(name)>1),position text NOT NULL); INSERT INTO checked_versions SELECT * FROM game_versions; DROP TABLE game_versions; ALTER TABLE checked_versions RENAME TO game_versions`,
		"missing-primary-key":       `CREATE TABLE changed_profiles(version_id integer,positions text NOT NULL,rating integer NOT NULL,level integer NOT NULL,country text NOT NULL,club text NOT NULL,base_stats text NOT NULL,skill text NOT NULL,skill_level integer NOT NULL); INSERT INTO changed_profiles SELECT * FROM game_version_profiles; DROP TABLE game_version_profiles; ALTER TABLE changed_profiles RENAME TO game_version_profiles`,
		"changed-nullability":       `CREATE TABLE changed_profiles(version_id integer PRIMARY KEY,positions text NOT NULL,rating integer,level integer NOT NULL,country text NOT NULL,club text NOT NULL,base_stats text NOT NULL,skill text NOT NULL,skill_level integer NOT NULL); INSERT INTO changed_profiles SELECT * FROM game_version_profiles; DROP TABLE game_version_profiles; ALTER TABLE changed_profiles RENAME TO game_version_profiles`,
		"changed-column-type":       `CREATE TABLE changed_profiles(version_id integer PRIMARY KEY,positions text NOT NULL,rating text NOT NULL,level integer NOT NULL,country text NOT NULL,club text NOT NULL,base_stats text NOT NULL,skill text NOT NULL,skill_level integer NOT NULL); INSERT INTO changed_profiles SELECT * FROM game_version_profiles; DROP TABLE game_version_profiles; ALTER TABLE changed_profiles RENAME TO game_version_profiles`,
		"unknown-conflict-policy":   `CREATE TABLE changed_profiles(version_id integer PRIMARY KEY ON CONFLICT REPLACE,positions text NOT NULL,rating integer NOT NULL,level integer NOT NULL,country text NOT NULL,club text NOT NULL,base_stats text NOT NULL,skill text NOT NULL,skill_level integer NOT NULL); INSERT INTO changed_profiles SELECT * FROM game_version_profiles; DROP TABLE game_version_profiles; ALTER TABLE changed_profiles RENAME TO game_version_profiles`,
		"unknown-autoincrement":     `CREATE TABLE changed_versions(id integer PRIMARY KEY AUTOINCREMENT,player_id integer NOT NULL,code text NOT NULL,quality integer NOT NULL,name text NOT NULL,position text NOT NULL); INSERT INTO changed_versions SELECT * FROM game_versions; DROP TABLE game_versions; ALTER TABLE changed_versions RENAME TO game_versions`,
		"unknown-trigger":           `CREATE TRIGGER custom_catalog_trigger AFTER DELETE ON game_versions BEGIN SELECT 1; END`,
		"external-catalog-trigger":  `CREATE TRIGGER custom_external_trigger AFTER INSERT ON game_cards BEGIN UPDATE game_versions SET name='custom' WHERE id=NEW.version_id; END`,
		"unknown-profile-index":     `CREATE INDEX custom_profile_index ON game_version_profiles(rating)`,
		"external-foreign-key":      `CREATE TABLE custom_catalog_reference(version_id integer REFERENCES game_versions(id))`,
		"unmarked-binding-schema":   `CREATE TABLE game_source_bindings(private_value text)`,
		"unmarked-migration-schema": `CREATE TABLE game_catalog_migrations(private_value text)`,
	} {
		t.Run(name, func(t *testing.T) {
			db := legacyTestDatabase(t)
			check(t, db.Exec(change).Error)
			before := rawCatalogState(t, db)
			r, err := PreflightUnifiedCatalog(db)
			check(t, err)
			if r.Ready || len(r.Conflicts) == 0 {
				t.Fatalf("did not reject: ready=%v conflicts=%v", r.Ready, r.Conflicts)
			}
			_, err = UpgradeUnifiedCatalog(db)
			wantError(t, err, ErrConflict)
			if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
				t.Fatal("conflict changed database")
			}
		})
	}
}

func TestUnifiedPreflightAfterUpgradeStillRejectsOrphans(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "orphan-after-upgrade")
	check(t, db.Create(&gameCard{OwnerID: owner, VersionID: 999, Level: 1}).Error)
	r, err := PreflightUnifiedCatalog(db)
	check(t, err)
	if r.Ready || len(r.Conflicts) == 0 {
		t.Fatal("completed marker hid orphan inventory", r)
	}
	_, err = UpgradeUnifiedCatalog(db)
	wantError(t, err, ErrConflict)
}

func TestUnifiedEmptyLegacySchemaInitializesSafely(t *testing.T) {
	db := legacyTestDatabase(t)
	check(t, db.Exec(`DELETE FROM game_versions`).Error)
	check(t, db.Exec(`DELETE FROM game_version_profiles`).Error)
	check(t, Migrate(db))
	var count int64
	check(t, db.Model(&gameVersion{}).Count(&count).Error)
	if count != 934 || db.Migrator().HasIndex(&gameVersion{}, "ux_game_exclusive") {
		t.Fatal("empty legacy schema not initialized safely", count)
	}
}

func TestUnifiedUpgradeRechecksAfterWriteLock(t *testing.T) {
	db := legacyTestDatabase(t)
	changed := false
	check(t, db.Callback().Raw().Before("gorm:raw").Register("race-before-lock", func(tx *gorm.DB) {
		if !changed && tx.Statement.SQL.String() == "BEGIN IMMEDIATE" {
			changed = true
			_, err := tx.Statement.ConnPool.ExecContext(tx.Statement.Context, `UPDATE game_versions SET name='concurrent administrator edit' WHERE id=201`)
			tx.AddError(err)
		}
	}))
	r, err := UpgradeUnifiedCatalog(db)
	wantError(t, err, ErrConflict)
	if !changed || r.Ready || len(r.Conflicts) == 0 {
		t.Fatal("did not recheck locked database", r)
	}
	var name string
	check(t, db.Table("game_versions").Select("name").Where("id=201").Scan(&name).Error)
	if name != "concurrent administrator edit" || db.Migrator().HasTable(&gameSourceBinding{}) {
		t.Fatal("racing edit was overwritten")
	}
}

func rawCatalogState(t *testing.T, db *gorm.DB) map[string][]map[string]any {
	t.Helper()
	state, err := catalogAssetState(db)
	check(t, err)
	for _, table := range []string{"sqlite_master", "game_versions", "game_version_profiles", "game_source_bindings", "game_catalog_migrations"} {
		if table != "sqlite_master" && !db.Migrator().HasTable(table) {
			continue
		}
		var rows []map[string]any
		check(t, db.Table(table).Order("rowid").Find(&rows).Error)
		if table == "sqlite_master" {
			// Wallet schema objects are an intentional upgrade increment; the
			// remaining catalog/asset objects must stay byte-for-byte equivalent.
			filtered := make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				if row["tbl_name"] == "game_wallet_entries" || row["name"] == "game_wallet_entries" {
					continue
				}
				filtered = append(filtered, row)
			}
			rows = filtered
		}
		state[table] = rows
	}
	return state
}

func oldWalletLegacyDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db := seedLegacyTestDatabase(t, emptyUnifiedDB(t))
	check(t, db.Exec(`ALTER TABLE game_accounts DROP COLUMN is_bot`).Error)
	check(t, db.Exec(`ALTER TABLE game_accounts DROP COLUMN vouchers`).Error)
	check(t, db.Exec(`INSERT INTO game_accounts(id,username,password_hash,manager,club,coins,films) VALUES(1,'legacy-wallet','hash','old manager','old club',12345,4)`).Error)
	return db
}

func TestUnifiedUpgradeRunsWalletMigration(t *testing.T) {
	db := oldWalletLegacyDatabase(t)
	r, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	if !r.Applied || !db.Migrator().HasTable(&gameWalletEntry{}) || !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatalf("upgrade did not install wallet schema: applied=%v table=%v column=%v", r.Applied, db.Migrator().HasTable(&gameWalletEntry{}), db.Migrator().HasColumn(&gameAccount{}, "Vouchers"))
	}
	var account gameAccount
	check(t, db.First(&account, 1).Error)
	if account.Coins != 12345 || account.Films != 4 || account.Vouchers != 0 {
		t.Fatalf("legacy account changed: %+v", account)
	}
	entries := walletEntries(t, db, 1)
	if len(entries) != 1 || entries[0].Currency != WalletCurrencyCoins || entries[0].Delta != 12345 ||
		entries[0].BalanceAfter != 12345 || entries[0].Source != WalletSourceOpening ||
		entries[0].Operator != "system" || entries[0].RequestKey == nil || *entries[0].RequestKey != "idem:opening:1:coins" {
		t.Fatalf("opening entry after upgrade: %+v", entries)
	}
	check(t, Migrate(db))
	if len(walletEntries(t, db, 1)) != 1 {
		t.Fatal("Migrate after upgrade duplicated opening entry")
	}
	check(t, db.First(&account, 1).Error)
	if account.Coins != 12345 || account.Films != 4 || account.Vouchers != 0 {
		t.Fatalf("Migrate after upgrade changed account: %+v", account)
	}
}

func TestUnifiedUpgradeWalletFailureRollsBack(t *testing.T) {
	db := oldWalletLegacyDatabase(t)
	before := rawCatalogState(t, db)
	check(t, db.Callback().Create().Before("gorm:create").Register("wallet-upgrade-fail", func(tx *gorm.DB) {
		if tx.Statement.Table == "game_wallet_entries" {
			tx.AddError(errors.New("injected wallet failure"))
		}
	}))
	_, err := UpgradeUnifiedCatalog(db)
	if err == nil || !strings.Contains(err.Error(), "injected wallet failure") {
		t.Fatalf("expected wallet failure, got %v", err)
	}
	if db.Migrator().HasTable(&gameWalletEntry{}) || db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("failed upgrade left wallet table or vouchers column")
	}
	var coins, films int64
	check(t, db.Raw("SELECT coins, films FROM game_accounts WHERE id=1").Row().Scan(&coins, &films))
	if coins != 12345 || films != 4 {
		t.Fatalf("failed upgrade changed account: %d %d", coins, films)
	}
	if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
		t.Fatal("failed wallet upgrade did not roll back schema and rows")
	}
	check(t, db.Callback().Create().Remove("wallet-upgrade-fail"))
	r, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	if !r.Applied || len(walletEntries(t, db, 1)) != 1 {
		t.Fatal("retry after wallet rollback did not succeed")
	}
}

func TestUnifiedPreflightRejectsInvalidAssets(t *testing.T) {
	for name, change := range map[string]string{
		"orphan-owner":       `UPDATE game_cards SET owner_id=999 WHERE id=1`,
		"orphan-version":     `UPDATE game_cards SET version_id=999 WHERE id=1`,
		"orphan-player":      `UPDATE game_cards SET player_id=999 WHERE id=1`,
		"wrong-worn-version": `UPDATE game_cards SET player_id=1 WHERE id=1`,
		"wrong-worn-owner":   `UPDATE game_gears SET owner_id=999 WHERE id=1`,
		"boots-on-gk":        `UPDATE game_gears SET player_id=1 WHERE kind='boots'`,
		"gloves-on-df":       `UPDATE game_gears SET player_id=2 WHERE kind='gloves'`,
		"starter-ratio":      `UPDATE game_players SET starter=0 WHERE id=1`,
		"orphan-grant":       `INSERT INTO game_preview_grants VALUES(1,999)`,
		"orphan-log":         `UPDATE game_logs SET owner_id=999`,
		"orphan-session":     `UPDATE game_sessions SET owner_id=999`,
	} {
		t.Run(name, func(t *testing.T) {
			db := legacyTestDatabase(t)
			legacyTestAccount(t, db, false)
			check(t, db.Exec(change).Error)
			before := rawCatalogState(t, db)
			r, err := PreflightUnifiedCatalog(db)
			check(t, err)
			if r.Ready || len(r.Conflicts) == 0 {
				t.Fatal("invalid assets accepted", r)
			}
			_, err = UpgradeUnifiedCatalog(db)
			wantError(t, err, ErrConflict)
			if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
				t.Fatal("invalid assets partially migrated")
			}
		})
	}
}

func TestUnifiedUpgradeRollsBackDDLAndRows(t *testing.T) {
	db := legacyTestDatabase(t)
	legacyTestAccount(t, db, true)
	before := rawCatalogState(t, db)
	check(t, db.Callback().Create().Before("gorm:create").Register("unified-fault", func(tx *gorm.DB) {
		if tx.Statement.Table == "game_version_profiles" {
			if p, ok := tx.Statement.Dest.(*gameVersionProfile); ok && p.VersionID == 301 {
				tx.AddError(errors.New("injected source import failure"))
			}
		}
	}))
	_, err := UpgradeUnifiedCatalog(db)
	if err == nil || !strings.Contains(err.Error(), "injected") {
		t.Fatal("fault not reached", err)
	}
	if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
		t.Fatal("failed import did not roll back schema and all rows")
	}
	check(t, db.Callback().Create().Remove("unified-fault"))
	_, err = UpgradeUnifiedCatalog(db)
	check(t, err)
}

func TestUnifiedUpgradeRollsBackSkippedProfileInsert(t *testing.T) {
	db := legacyTestDatabase(t)
	before := rawCatalogState(t, db)
	check(t, db.Callback().Create().Before("gorm:create").Register("skip-unified-profile", func(tx *gorm.DB) {
		if p, ok := tx.Statement.Dest.(*gameVersionProfile); ok && p.VersionID == 301 {
			_, err := tx.Statement.ConnPool.ExecContext(tx.Statement.Context, `CREATE TRIGGER skip_unified_profile BEFORE INSERT ON game_version_profiles WHEN NEW.version_id=301 BEGIN SELECT RAISE(IGNORE); END`)
			tx.AddError(err)
		}
	}))
	_, err := UpgradeUnifiedCatalog(db)
	if err == nil {
		t.Fatal("skipped source profile insert was committed")
	}
	if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
		t.Fatal("skipped insert did not roll back schema and directory")
	}
}

func TestUnifiedUpgradeOnIsolatedBackupCopy(t *testing.T) {
	dir := t.TempDir()
	open := func(path string) *gorm.DB {
		db, err := gorm.Open(gormlite.Open("file:"+filepath.ToSlash(path)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		check(t, err)
		pool, err := db.DB()
		check(t, err)
		pool.SetMaxOpenConns(1)
		t.Cleanup(func() { pool.Close() })
		return db
	}
	original := seedLegacyTestDatabase(t, open(filepath.Join(dir, "original.db")))
	legacyTestAccount(t, original, true)
	before := rawCatalogState(t, original)
	backupPath := filepath.Join(dir, "legacy-backup.db")
	check(t, original.Exec("VACUUM INTO ?", backupPath).Error)
	backup := open(backupPath)
	backupBefore := rawCatalogState(t, backup)
	if !reflect.DeepEqual(before["game_versions"], backupBefore["game_versions"]) || !reflect.DeepEqual(before["game_logs"], backupBefore["game_logs"]) {
		t.Fatal("backup changed catalog rows or raw logs")
	}
	copyPath := filepath.Join(dir, "upgrade-copy.db")
	check(t, backup.Exec("VACUUM INTO ?", copyPath).Error)
	copy := open(copyPath)
	r, err := UpgradeUnifiedCatalog(copy)
	check(t, err)
	if !r.Applied {
		t.Fatal(r)
	}
	check(t, Migrate(copy))
	if !reflect.DeepEqual(before, rawCatalogState(t, original)) || !reflect.DeepEqual(backupBefore, rawCatalogState(t, backup)) {
		t.Fatal("copy upgrade changed original or restorable legacy backup")
	}
	check(t, backup.Exec("PRAGMA query_only=ON").Error)
	r, err = PreflightUnifiedCatalog(backup)
	check(t, err)
	if !r.Ready || r.AlreadyUnified {
		t.Fatal("read-only backup cannot be preflighted/restored", r)
	}
	wantError(t, Migrate(backup), ErrCatalogUpgradeRequired)
}

func TestUnifiedUnsupportedMySQLIsExplicitAndReadOnly(t *testing.T) {
	db := legacyTestDatabase(t)
	before := rawCatalogState(t, db)
	db.Dialector = nonSQLitePreviewDialect{db.Dialector}
	r, err := UpgradeUnifiedCatalog(db)
	wantError(t, err, ErrUnsupportedCatalogUpgrade)
	if r.Ready || len(r.Conflicts) != 1 {
		t.Fatal(r)
	}
	wantError(t, Migrate(db), ErrCatalogUpgradeRequired)
	if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
		t.Fatal("unsupported dialect wrote data")
	}
}
