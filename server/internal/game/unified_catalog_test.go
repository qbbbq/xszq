package game

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func emptyUnifiedDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open("file:/unified-"+t.Name()+"?vfs=memdb&_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(2)
	t.Cleanup(func() { pool.Close() })
	return db
}

func intLevel(n int) *int { return &n }

func sourceTestProfiles(t *testing.T) map[uint64]playerProfile {
	t.Helper()
	rows, err := UnifiedCatalog()
	check(t, err)
	profiles := map[uint64]playerProfile{}
	for _, r := range rows {
		_, p := sourceRows(r)
		profile := p.profile()
		profile.BaseAttributes = estimateAttributes(p).Attributes
		profile.AttributeSource = "estimated"
		profiles[r.VersionID] = profile
	}
	return profiles
}

func sourceTestVersion(t *testing.T, id uint64) gameVersion {
	t.Helper()
	rows, err := UnifiedCatalog()
	check(t, err)
	for _, r := range rows {
		if r.VersionID == id {
			v, _ := sourceRows(r)
			v.SourceID = r.SourceID
			v.PortraitFile = r.PortraitFile
			v.PortraitDefault = r.PortraitDefault
			return v
		}
	}
	t.Fatalf("missing source %d", id)
	return gameVersion{}
}

func TestUnifiedFreshCatalog(t *testing.T) {
	db := database(t)
	var count int64
	check(t, db.Model(&gameVersion{}).Count(&count).Error)
	if count != 934 {
		t.Fatalf("single active catalog: got %d, want 934", count)
	}
	var groups []struct {
		Quality int
		Count   int64
	}
	check(t, db.Model(&gameVersion{}).Select("quality, count(*) AS count").Group("quality").Order("quality").Scan(&groups).Error)
	counts := map[int]int64{}
	for _, g := range groups {
		counts[g.Quality] = g.Count
	}
	if !reflect.DeepEqual(counts, map[int]int64{1: 130, 2: 89, 3: 91, 4: 78, 5: 307, 6: 99, 7: 110, 8: 30}) {
		t.Fatal("database quality counts", counts)
	}
	check(t, db.Model(&gameSourceBinding{}).Count(&count).Error)
	if count != 926 {
		t.Fatal("permanent binding count", count)
	}
	s := New(db, true)
	x := snapshot(t, s, register(t, s, "unified-fresh"))
	if len(x.Versions) != 934 || len(x.VersionProfiles) != 934 || len(x.Cards) != 13 || len(x.Players) != 7 {
		t.Fatalf("catalog/profiles/cards/players=%d/%d/%d/%d", len(x.Versions), len(x.VersionProfiles), len(x.Cards), len(x.Players))
	}
	data, err := json.Marshal(x)
	check(t, err)
	var wire struct {
		Players  []map[string]any          `json:"players"`
		Profiles map[string]map[string]any `json:"version_profiles"`
	}
	check(t, json.Unmarshal(data, &wire))
	if wire.Players[0]["id"] == nil || wire.Players[0]["version_id"] == nil || wire.Players[0]["level"] != nil || wire.Players[0]["skill_level"] != nil || wire.Profiles["1"]["skill_status"] != "none" {
		t.Fatalf("nullable profile must not swallow instance fields: %s", data)
	}
	for _, v := range x.Versions {
		p := x.VersionProfiles[v.ID]
		if (v.SourceID == "") != (japanCode(v.Code) || v.ID == drawCR && v.Code == drawCode) || v.PortraitFile == "" || p.SourceID != v.SourceID || p.PortraitFile != v.PortraitFile || p.Level != nil {
			t.Fatal("incomplete team resource/profile binding", v.ID)
		}
		_, supported := defaultSkill(v, p.playerProfile)
		if (p.SkillStatus == "implemented") != supported || (p.LiveDescription != "") != supported {
			t.Fatal("实战状态与版本绑定不一致", v.ID)
		}
		if v.ID != 105 && v.ID != 301 && (p.SkillRule.ID != "" || p.PreviewKey != "") {
			t.Fatal("invented execution capability", v.ID, p)
		}
	}
}

func TestUnifiedStartupRefusesLegacyWithoutWrites(t *testing.T) {
	db := emptyUnifiedDB(t)
	check(t, db.Exec(`CREATE TABLE game_versions (id integer PRIMARY KEY, player_id integer NOT NULL, code text NOT NULL, quality integer NOT NULL CHECK(quality BETWEEN 1 AND 6), name text NOT NULL, position text NOT NULL)`).Error)
	check(t, db.Exec(`INSERT INTO game_versions VALUES(1,1,'base',1,'林川','GK')`).Error)
	var before, after []struct{ Type, Name, SQL string }
	check(t, db.Raw(`SELECT type,name,sql FROM sqlite_master ORDER BY type,name`).Scan(&before).Error)
	err := Migrate(db)
	if err == nil || !strings.Contains(err.Error(), "catalog upgrade required") {
		t.Fatalf("want explicit upgrade required, got %v", err)
	}
	check(t, db.Raw(`SELECT type,name,sql FROM sqlite_master ORDER BY type,name`).Scan(&after).Error)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("startup modified legacy schema before refusing")
	}
}

func TestUnifiedCatalogNullableCRUDAndPersistentTombstones(t *testing.T) {
	db := database(t)
	s := New(db, true)
	p := catalogInput()
	p.Quality = 8
	p.Level = nil
	p.Skill = ""
	p.SkillLevel = nil
	p.PortraitFile = "admin-face.png"
	p.Bio = "管理员简介"
	p.SkillDescription = ""
	created, err := s.CreateCatalogPlayer(p)
	check(t, err)
	if created.Quality != 8 || created.Level != nil || created.SkillLevel != nil || created.SkillStatus != "none" || created.SourceID != "" || created.PreviewKey != "" {
		t.Fatal(created)
	}
	p.Quality = 7
	p.Name = "后台已修改"
	p.Birthday = "1990.01.02"
	p.BirthdayNote = "手动确认"
	p.Skill = "未实现测试技能"
	p.SkillLevel = intLevel(5)
	p.SkillDescription = "不可自动赋予位置技能"
	updated, err := s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	if updated.SkillStatus != "described" || updated.PreviewKey != "" {
		t.Fatal(updated)
	}
	owner := register(t, s, "nullable-admin")
	x := snapshot(t, s, owner)
	check(t, Migrate(db))
	got, err := New(db, true).CatalogPlayer(p.ID)
	check(t, err)
	if !reflect.DeepEqual(got, updated) {
		t.Fatal("restart overwrote admin fields", got)
	}
	check(t, s.DeleteCatalogPlayer(p.ID))
	_, err = s.CreateCatalogPlayer(p)
	wantError(t, err, ErrConflict)
	// Source versions not referenced by registration, grants or assets are deletable.
	const sourceID = 1000001
	check(t, s.DeleteCatalogPlayer(sourceID))
	for range 2 {
		check(t, Migrate(db))
		_, err = UpgradeUnifiedCatalog(db)
		check(t, err)
	}
	for _, id := range []uint64{p.ID, sourceID} {
		_, err = s.CatalogPlayer(id)
		wantError(t, err, ErrNotFound)
	}
	var b gameSourceBinding
	check(t, db.First(&b, "version_id = ?", sourceID).Error)
	if b.SourceID == "" || !b.Tombstoned {
		t.Fatal("lost reserved source identity", b)
	}
	p.ID = sourceID
	_, err = s.CreateCatalogPlayer(p)
	wantError(t, err, ErrInvalid)
	after := snapshot(t, s, owner)
	if len(after.Versions) != 933 || !reflect.DeepEqual(after.Cards, x.Cards) || !reflect.DeepEqual(after.Players, x.Players) {
		t.Fatal("tombstone revived or changed player assets")
	}
	for _, v := range after.Versions {
		if v.ID == sourceID || v.ID == 9001 {
			t.Fatal("deleted version still active")
		}
	}
	page, err := s.ListCatalogPlayers(CatalogQuery{Page: 1, PageSize: 10})
	check(t, err)
	if page.Total != 933 {
		t.Fatal("list includes tombstones", page.Total)
	}
}

func TestUnifiedBoundSkillsAreReadOnlyAndCannotBeForged(t *testing.T) {
	db := database(t)
	s := New(db, true)
	for _, id := range []uint64{105, 301} {
		p, err := s.CatalogPlayer(id)
		check(t, err)
		p.SkillLevel = intLevel(7)
		_, err = s.UpdateCatalogPlayer(id, p.PlayerFields)
		wantError(t, err, ErrProtected)
		p, err = s.CatalogPlayer(id)
		check(t, err)
		p.Skill = "任意新技能"
		_, err = s.UpdateCatalogPlayer(id, p.PlayerFields)
		wantError(t, err, ErrProtected)
		p, err = s.CatalogPlayer(id)
		check(t, err)
		p.Name += "(合法公共资料修改)"
		p.Rating++
		_, err = s.UpdateCatalogPlayer(id, p.PlayerFields)
		check(t, err)
	}
	// Even a previously corrupted profile must not unlock ordinary PUT access to
	// capability identity. It needs a separately reviewed repair, not a new skill.
	check(t, db.Model(&gameVersionProfile{}).Where("version_id=105").Update("skill", "out-of-band edit").Error)
	p, err := s.CatalogPlayer(105)
	check(t, err)
	p.Skill = "another edit"
	_, err = s.UpdateCatalogPlayer(105, p.PlayerFields)
	wantError(t, err, ErrProtected)
	v := sourceTestVersion(t, 105)
	profile := sourceTestProfiles(t)[105]
	for _, forge := range []func(*gameVersion){
		func(v *gameVersion) { v.ID = 9001 }, func(v *gameVersion) { v.SourceID = "" }, func(v *gameVersion) { v.SourceID = "梅西" }, func(v *gameVersion) { v.Code = "fake" }, func(v *gameVersion) { v.PlayerID = 900 },
	} {
		fake := v
		forge(&fake)
		r, status, key := boundSkill(fake, profile)
		if r.ID != "" || status != "described" || key != "" {
			t.Fatal("forged rule binding", fake)
		}
	}
}

func TestUnifiedGrantDeleteProtectionIsDialectIndependent(t *testing.T) {
	db := database(t)
	s := New(db, true)
	p := catalogInput()
	_, err := s.CreateCatalogPlayer(p)
	check(t, err)
	a := gameAccount{Username: "grant-only-owner", PasswordHash: "unchanged", Manager: "m", Club: "c"}
	check(t, db.Create(&a).Error)
	check(t, db.Create(&gamePreviewGrant{OwnerID: a.ID, VersionID: p.ID}).Error)
	for _, mysql := range []bool{false, true} {
		if mysql {
			db.Dialector = nonSQLitePreviewDialect{db.Dialector}
		}
		reason, err := s.catalogDeleteReason(db, p.ID)
		check(t, err)
		if reason == "" {
			t.Fatalf("grant reference did not protect version (mysql=%v)", mysql)
		}
	}
}

func TestUnifiedTombstonedVersionCannotBeRecruited(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "tombstone-recruit")
	const id = 1000001
	check(t, s.DeleteCatalogPlayer(id))
	// Out-of-band stale inventory must not bypass the active-catalog lookup.
	c := gameCard{OwnerID: owner, VersionID: id, Level: 1}
	check(t, db.Create(&c).Error)
	_, err := s.Apply(owner, "use-tombstone", Action{Kind: "use", CardID: c.ID})
	wantError(t, err, ErrInvalid)
	var count int64
	check(t, db.Model(&gameCard{}).Where("id = ?", c.ID).Count(&count).Error)
	if count != 1 {
		t.Fatal("rejected recruitment consumed stale inventory")
	}
	check(t, db.Model(&gamePlayer{}).Where("version_id = ?", id).Count(&count).Error)
	if count != 0 {
		t.Fatal("recruited a tombstoned version")
	}
}
