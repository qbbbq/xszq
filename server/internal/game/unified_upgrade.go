package game

import (
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"
)

var legacyCheckPattern = regexp.MustCompile(`(?i)check\s*\(([^()]*)\)`)

func checkLegacyCatalogSchema(db *gorm.DB, r *UnifiedCatalogReport) error {
	for table, allowed := range map[string]string{
		"game_versions":         "id player_id code quality name position",
		"game_version_profiles": "version_id positions rating level country club base_stats skill skill_level",
	} {
		if !db.Migrator().HasTable(table) {
			continue
		}
		var columns []struct {
			Name, Type          string
			Hidden, PK, Notnull int
			DfltValue           *string
		}
		if err := db.Raw("SELECT name,type,hidden,pk,\"notnull\",dflt_value FROM pragma_table_xinfo(?)", table).Scan(&columns).Error; err != nil {
			return err
		}
		known := map[string]bool{}
		for _, name := range strings.Fields(allowed) {
			known[name] = true
		}
		for _, c := range columns {
			if !known[c.Name] || c.Hidden != 0 {
				r.conflict("unknown_schema", table, 0, c.Name, "unknown/generated column; refusing a lossy rebuild")
			}
			pk, notnull := 0, 1
			if c.Name == "id" || c.Name == "version_id" {
				pk, notnull = 1, 0
			}
			if c.PK != pk || c.Notnull != notnull {
				r.conflict("unknown_schema", table, 0, c.Name, "unexpected legacy primary-key/nullability constraint")
			}
			if c.DfltValue != nil {
				r.conflict("unknown_schema", table, 0, c.Name, "unexpected column default")
			}
			wantType := "text"
			switch c.Name {
			case "id", "version_id", "player_id", "quality", "rating", "level", "skill_level":
				wantType = "integer"
			}
			if !strings.EqualFold(c.Type, wantType) {
				r.conflict("unknown_schema", table, 0, c.Name, "unexpected legacy column type: "+c.Type)
			}
			delete(known, c.Name)
		}
		for name := range known {
			r.conflict("unknown_schema", table, 0, name, "required legacy column missing")
		}
		var objects []struct{ Type, Name, SQL string }
		if err := db.Raw("SELECT type,name,coalesce(sql,'') AS sql FROM sqlite_master WHERE tbl_name=? AND type IN ('index','trigger') ORDER BY name", table).Scan(&objects).Error; err != nil {
			return err
		}
		for _, o := range objects {
			if o.Type == "index" && table == "game_versions" {
				indexSQL := strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "", "`", "", "\"", "", "'", "", "ifnotexists", "").Replace(strings.ToLower(o.SQL))
				if indexSQL == "createuniqueindexux_game_player_codeongame_versions(player_id,code)" || indexSQL == "createuniqueindexux_game_exclusiveongame_versions(player_id)wherequalitybetween2and4" {
					continue
				}
			}
			r.conflict("unknown_schema", table, 0, o.Name, "unknown index/trigger; refusing to discard it")
		}
		var sql string
		if err := db.Raw("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&sql).Error; err != nil {
			return err
		}
		compact := strings.NewReplacer(" ", "", "\n", "", "\t", "", "\r", "", "`", "", "\"", "").Replace(strings.ToLower(sql))
		if strings.Contains(compact, "collate") || strings.Contains(compact, "withoutrowid") || strings.Contains(compact, ")strict") || strings.Contains(compact, "autoincrement") {
			r.conflict("unknown_schema", table, 0, "table_options", "unknown collation/table options")
		}
		if strings.Contains(compact, "onconflict") {
			r.conflict("unknown_schema", table, 0, "conflict_policy", "unknown constraint conflict policy")
		}
		checks := legacyCheckPattern.FindAllStringSubmatch(compact, -1)
		if len(checks) != strings.Count(compact, "check(") {
			r.conflict("unknown_schema", table, 0, "check", "unrecognized nested CHECK expression")
		}
		for _, check := range checks {
			if table != "game_versions" || (check[1] != "id>0" && check[1] != "player_id>0" && check[1] != "code<>''" && check[1] != "qualitybetween1and6") {
				r.conflict("unknown_schema", table, 0, "check", check[1])
			}
		}
	}
	for _, table := range []string{"__unified_versions", "__unified_profiles"} {
		if db.Migrator().HasTable(table) {
			r.conflict("unknown_schema", table, 0, "", "reserved rebuild table already exists")
		}
	}
	// A prior incomplete import is not a known legacy seed, even if its IDs fit.
	for _, table := range []string{"game_source_bindings", "game_catalog_migrations"} {
		if db.Migrator().HasTable(table) {
			r.conflict("partial_import", table, 0, "", "unmarked binding/migration schema requires operator review, even when empty")
		}
	}
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return err
	}
	for _, table := range tables {
		var fks []struct{ Table string }
		if err := db.Raw("SELECT \"table\" FROM pragma_foreign_key_list(?)", table).Scan(&fks).Error; err != nil {
			return err
		}
		for _, fk := range fks {
			if table == "game_versions" || table == "game_version_profiles" || fk.Table == "game_versions" || fk.Table == "game_version_profiles" {
				r.conflict("unknown_schema", table, 0, "foreign_key", "catalog rebuild requires explicit foreign-key migration")
			}
		}
	}
	var dependencies []struct{ Type, Name, SQL string }
	if err := db.Raw("SELECT type,name,sql FROM sqlite_master WHERE type IN ('view','trigger')").Scan(&dependencies).Error; err != nil {
		return err
	}
	for _, v := range dependencies {
		if strings.Contains(strings.ToLower(v.SQL), "game_versions") || strings.Contains(strings.ToLower(v.SQL), "game_version_profiles") {
			r.conflict("unknown_schema", v.Name, 0, v.Type, "catalog dependency requires explicit migration")
		}
	}
	return nil
}

func rebuildUnifiedCatalogSchema(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE __unified_versions (
id integer PRIMARY KEY CHECK(id > 0), player_id integer NOT NULL CHECK(player_id > 0),
code text NOT NULL CHECK(code <> ''), quality integer NOT NULL CHECK(quality BETWEEN 1 AND 8),
name text NOT NULL, position text NOT NULL, tombstoned numeric NOT NULL DEFAULT 0)`).Error; err != nil {
		return err
	}
	if tx.Migrator().HasTable("game_versions") {
		if err := tx.Exec(`INSERT INTO __unified_versions(id,player_id,code,quality,name,position) SELECT id,player_id,code,quality,name,position FROM game_versions`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DROP TABLE game_versions`).Error; err != nil {
			return err
		}
	}
	if err := tx.Exec(`ALTER TABLE __unified_versions RENAME TO game_versions`).Error; err != nil {
		return err
	}
	if err := tx.Exec(`CREATE UNIQUE INDEX ux_game_player_code ON game_versions(player_id,code)`).Error; err != nil {
		return err
	}
	if err := tx.Exec(`CREATE TABLE __unified_profiles (
version_id integer PRIMARY KEY, positions text NOT NULL, rating integer NOT NULL, level integer,
country text NOT NULL, club text NOT NULL, base_stats text NOT NULL, skill text NOT NULL, skill_level integer,
birthday text NOT NULL DEFAULT '', birthday_note text NOT NULL DEFAULT '', bio text NOT NULL DEFAULT '',
portrait_file text NOT NULL DEFAULT '', portrait_default numeric NOT NULL DEFAULT 0, skill_description text NOT NULL DEFAULT '')`).Error; err != nil {
		return err
	}
	if tx.Migrator().HasTable("game_version_profiles") {
		if err := tx.Exec(`INSERT INTO __unified_profiles(version_id,positions,rating,level,country,club,base_stats,skill,skill_level)
SELECT version_id,positions,rating,level,country,club,base_stats,skill,skill_level FROM game_version_profiles`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DROP TABLE game_version_profiles`).Error; err != nil {
			return err
		}
	}
	return tx.Exec(`ALTER TABLE __unified_profiles RENAME TO game_version_profiles`).Error
}

func validateLegacyAssets(db *gorm.DB, versions map[uint64]gameVersion, r *UnifiedCatalogReport) error {
	var accounts []gameAccount
	var players []gamePlayer
	var cards []gameCard
	var gears []gameGear
	var grants []gamePreviewGrant
	var sessions []gameSession
	var logs []struct{ ID, OwnerID uint64 }
	for _, read := range []struct {
		table string
		dest  any
	}{
		{"game_accounts", &accounts}, {"game_players", &players}, {"game_cards", &cards}, {"game_gears", &gears},
		{"game_preview_grants", &grants}, {"game_sessions", &sessions}, {"game_logs", &logs},
	} {
		if !db.Migrator().HasTable(read.table) {
			r.Statistics[read.table] = 0
			continue
		}
		if err := db.Table(read.table).Find(read.dest).Error; err != nil {
			return err
		}
		var n int64
		if err := db.Table(read.table).Count(&n).Error; err != nil {
			return err
		}
		r.Statistics[read.table] = n
	}
	owners := map[uint64]bool{}
	for _, a := range accounts {
		owners[a.ID] = true
	}
	ownerOK := func(table string, id, owner uint64) {
		if !owners[owner] {
			r.conflict("orphan_owner", table, id, "owner_id", fmt.Sprintf("missing account %d", owner))
		}
	}
	versionOK := func(table string, id, version uint64) {
		v, ok := versions[version]
		if !ok {
			r.conflict("orphan_version", table, id, "version_id", fmt.Sprintf("missing version %d", version))
		} else if v.Tombstoned {
			r.conflict("tombstoned_reference", table, id, "version_id", fmt.Sprintf("references tombstoned version %d", version))
		}
	}
	byPlayer := map[uint64]gamePlayer{}
	counts := map[uint64]int{}
	starterRoles := map[uint64]map[string]int{}
	for _, p := range players {
		ownerOK("game_players", p.ID, p.OwnerID)
		versionOK("game_players", p.ID, p.VersionID)
		byPlayer[p.ID] = p
		counts[p.OwnerID]++
		if p.Starter {
			if starterRoles[p.OwnerID] == nil {
				starterRoles[p.OwnerID] = map[string]int{}
			}
			starterRoles[p.OwnerID][versions[p.VersionID].Position]++
		}
	}
	for owner, n := range counts {
		roles := starterRoles[owner]
		if n < 7 || roles["GK"] != 1 || roles["DF"] != 2 || roles["MF"] != 3 || roles["FW"] != 1 || len(roles) != 4 {
			r.conflict("starter_shape", "game_accounts", owner, "starter", "nonempty squads require exactly 1GK/2DF/3MF/1FW starters")
		}
	}
	// Accounts with zero player instances are deliberately permitted (uninitialized
	// squads); every inventory item must still have a valid owner/version/wearer.
	wornCards := map[uint64]bool{}
	for _, c := range cards {
		ownerOK("game_cards", c.ID, c.OwnerID)
		versionOK("game_cards", c.ID, c.VersionID)
		if c.Level < 1 || c.Level > 9 {
			r.conflict("card_level", "game_cards", c.ID, "card_level", "outside 1..9")
		}
		if c.PlayerID != nil {
			p, ok := byPlayer[*c.PlayerID]
			if !ok || p.OwnerID != c.OwnerID || p.VersionID != c.VersionID || wornCards[*c.PlayerID] {
				r.conflict("invalid_worn_card", "game_cards", c.ID, "player_id", "wearer missing, wrong owner/version, or multiple worn cards")
			}
			wornCards[*c.PlayerID] = true
		}
	}
	gearSlots := map[string]bool{}
	for _, g := range gears {
		ownerOK("game_gears", g.ID, g.OwnerID)
		if _, ok := gearProfiles[g.Kind]; !ok {
			r.conflict("gear_kind", "game_gears", g.ID, "kind", "unknown gear kind")
		}
		if g.PlayerID == nil {
			continue
		}
		p, ok := byPlayer[*g.PlayerID]
		if !ok || p.OwnerID != g.OwnerID {
			r.conflict("invalid_worn_gear", "game_gears", g.ID, "player_id", "wearer missing or wrong owner")
		}
		position := versions[p.VersionID].Position
		if g.Kind == "gloves" && position != "GK" || g.Kind == "boots" && position == "GK" {
			r.conflict("gear_position", "game_gears", g.ID, "kind", "gear not legal for wearer position")
		}
		slot := g.Kind
		if slot == "boots" || slot == "gloves" {
			slot = "hands_or_feet"
		}
		key := fmt.Sprintf("%d/%s", *g.PlayerID, slot)
		if gearSlots[key] {
			r.conflict("gear_slot", "game_gears", g.ID, "player_id", "multiple gears occupy the same slot")
		}
		gearSlots[key] = true
	}
	seenGrants := map[string]bool{}
	for _, g := range grants {
		ownerOK("game_preview_grants", g.VersionID, g.OwnerID)
		versionOK("game_preview_grants", g.OwnerID, g.VersionID)
		key := fmt.Sprintf("%d/%d", g.OwnerID, g.VersionID)
		if seenGrants[key] {
			r.conflict("duplicate_grant", "game_preview_grants", g.OwnerID, "version_id", key)
		}
		seenGrants[key] = true
	}
	for _, s := range sessions {
		ownerOK("game_sessions", s.ID, s.OwnerID)
	}
	for _, l := range logs {
		ownerOK("game_logs", l.ID, l.OwnerID)
	}
	return nil
}
