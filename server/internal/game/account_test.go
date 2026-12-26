package game

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"football/internal/cards"

	"github.com/ncruces/go-sqlite3/gormlite"
	_ "github.com/ncruces/go-sqlite3/vfs/memdb"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func database(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open("file:/"+t.Name()+"?vfs=memdb&_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(2)
	t.Cleanup(func() { pool.Close() })
	check(t, Migrate(db))
	check(t, migrateCustomGrowth(db))
	return db
}

func register(t *testing.T, s *Service, name string) uint64 {
	t.Helper()
	check(t, s.Register(name, "test-password", "manager", "club"))
	token, err := s.Login(name, "test-password")
	check(t, err)
	id, err := s.Authenticate(token)
	check(t, err)
	if id == 0 {
		t.Fatal("zero owner")
	}
	return id
}

func snapshot(t *testing.T, s *Service, owner uint64) Snapshot {
	t.Helper()
	x, err := s.Snapshot(owner)
	check(t, err)
	return x
}

func TestRedBlackMigrationPreservesAssets(t *testing.T) {
	db := legacyTestDatabase(t, 301)
	owner := legacyTestAccount(t, db, false)
	check(t, migrateFormations(db))
	s := New(db, true)
	before, err := catalogAssetState(db)
	check(t, err)
	var want Snapshot
	for pass := 1; pass <= 2; pass++ {
		_, err := UpgradeUnifiedCatalog(db)
		check(t, err)
		check(t, Migrate(db))
		got := snapshot(t, s, owner)
		if len(got.Versions) != 934 || got.VersionProfiles[301].Skill != "红黑之魂" {
			t.Fatalf("migration %d did not restore version 301", pass)
		}
		if pass == 1 {
			want = got
		}
		assets, err := catalogAssetState(db)
		check(t, err)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(before, assets) {
			t.Fatalf("migration %d changed account assets or catalog", pass)
		}
	}
}

func TestMigrationAndVersionConstraints(t *testing.T) {
	db := database(t)
	var before, after []gameVersion
	check(t, db.Order("id").Find(&before).Error)
	check(t, Migrate(db))
	check(t, db.Order("id").Find(&after).Error)
	if len(before) < 9 || !reflect.DeepEqual(before, after) {
		t.Fatal("unstable seeds")
	}
	insert := func(id, player uint64, code string, q cards.Quality) error {
		return db.Create(&gameVersion{ID: id, PlayerID: player, Code: code, Quality: q, Name: "test", Position: "FW"}).Error
	}
	check(t, insert(9001, 900, "a", cards.Orange))
	for i, q := range []cards.Quality{cards.Purple, cards.Orange, cards.Veteran, cards.Blue, cards.Supreme} {
		check(t, insert(uint64(9010+i), 900, fmt.Sprint("multi-", i), q))
	}
	check(t, insert(9002, 901, "a", cards.Veteran))
	if insert(9001, 902, "c", cards.Legend) == nil || insert(9003, 900, "a", cards.Red) == nil {
		t.Fatal("duplicate ID or player/code accepted")
	}
	check(t, insert(9003, 900, "c", cards.Legend))
	check(t, insert(9004, 900, "d", cards.Legend))
	check(t, insert(9005, 900, "e", cards.Red))
	check(t, insert(9006, 900, "f", cards.Red))
	if insert(0, 903, "g", cards.Green) == nil || insert(9007, 0, "h", cards.Green) == nil {
		t.Fatal("zero identity")
	}
}

func TestVersionProfilesSkipMissingConfiguration(t *testing.T) {
	x := Snapshot{Versions: []gameVersion{{ID: 9001, Position: "FW"}, {ID: 104}}}
	x.populateStats(map[uint64]playerProfile{})
	data, err := json.Marshal(x)
	check(t, err)
	var team struct {
		Profiles map[string]json.RawMessage `json:"version_profiles"`
	}
	check(t, json.Unmarshal(data, &team))
	if team.Profiles == nil || len(team.Profiles) != 0 {
		t.Fatalf("expected empty version_profiles object without profile or skill rule: %s", data)
	}
}

func TestLineupACatalog(t *testing.T) {
	db := database(t)
	check(t, Migrate(db))
	var versions []gameVersion
	check(t, db.Where("id BETWEEN 201 AND 211").Order("id").Find(&versions).Error)
	want := []struct {
		name, position string
		quality        cards.Quality
	}{
		{"希勒", "FW", cards.Veteran},
		{"维埃拉", "MF", cards.Veteran},
		{"罗伊·基恩", "MF", cards.Veteran},
		{"杰拉德", "MF", cards.Orange},
		{"巴雷西", "DF", cards.Legend},
		{"耶罗", "DF", cards.Veteran},
		{"格雷戈里·库佩", "GK", cards.Veteran},
		{"鲁伊·科斯塔", "MF", cards.Veteran},
		{"普拉蒂尼", "MF", cards.Legend},
		{"赞布罗塔", "DF", cards.Veteran},
		{"罗西", "FW", cards.Legend},
	}
	if len(versions) != len(want) {
		t.Fatalf("got %d lineup A versions, want %d", len(versions), len(want))
	}
	seen := map[uint64]bool{}
	for i, v := range versions {
		if v.ID != uint64(201+i) || v.Name != want[i].name || v.Position != want[i].position || v.Quality != want[i].quality || seen[v.PlayerID] {
			t.Fatalf("unexpected version at %d: %+v", i, v)
		}
		seen[v.PlayerID] = true
	}
	check(t, db.Model(&gameVersion{}).Where("id = 209").Update("name", "existing").Error)
	check(t, Migrate(db))
	var existing gameVersion
	check(t, db.First(&existing, 209).Error)
	if existing.Name != "existing" {
		t.Fatal("migration overwrote an existing version")
	}
	check(t, db.Model(&gameVersion{}).Where("id = 209").Update("code", "identity-changed").Error)
	wantError(t, Migrate(db), ErrConflict)
}

func TestAccountAndSession(t *testing.T) {
	db := database(t)
	s := New(db, false)
	wantError(t, s.Register(" ", "password", "manager", "club"), ErrInvalid)
	wantError(t, s.Register("abc", strings.Repeat("p", 73), "manager", "club"), ErrInvalid)
	owner := register(t, s, "alice")
	wantError(t, s.Register("alice", "different", "new", "new"), ErrConflict)
	var account gameAccount
	check(t, db.First(&account, owner).Error)
	check(t, bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte("test-password")))
	for _, name := range []string{"alice", "unknown"} {
		_, err := s.Login(name, "wrong-password")
		wantError(t, err, ErrUnauthorized)
	}
	before := snapshot(t, s, owner)
	token, err := s.Login("alice", "test-password")
	check(t, err)
	var sessions []gameSession
	check(t, db.Order("id").Find(&sessions).Error)
	sum := sha256.Sum256([]byte(token))
	if len(sessions) != 2 || sessions[0].Digest == sessions[1].Digest || sessions[1].Digest != hex.EncodeToString(sum[:]) || sessions[1].ExpiresAt <= time.Now().Unix() {
		t.Fatal("invalid session storage")
	}
	check(t, db.Model(&sessions[1]).Update("expires_at", time.Now().Unix()-1).Error)
	for _, bad := range []string{"", token, sessions[0].Digest} {
		id, err := s.Authenticate(bad)
		wantError(t, err, ErrUnauthorized)
		if id != 0 {
			t.Fatal("unauthorized owner returned")
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, s, owner)) {
		t.Fatal("re-login changed inventory")
	}
	for _, id := range []uint64{0, owner + 1} {
		_, err := s.Snapshot(id)
		wantError(t, err, ErrUnauthorized)
	}
}

func TestStartingSquadAndDemo(t *testing.T) {
	db := database(t)
	for _, demo := range []bool{false, true} {
		s := New(db, demo)
		name := "real-user"
		if demo {
			name = "demo-user"
		}
		x := snapshot(t, s, register(t, s, name))
		if x.Manager != "manager" || x.Club != "club" || len(x.Players) != 7 || x.Wallet.Coins != 0 {
			t.Fatalf("unexpected squad: %+v", x)
		}
		versions := map[uint64]gameVersion{}
		for _, v := range x.Versions {
			versions[v.ID] = v
		}
		positions := map[string]int{}
		for _, p := range x.Players {
			v := versions[p.VersionID]
			if p.ID == 0 || !p.Starter || v.Quality != cards.Green {
				t.Fatalf("bad starter: %+v", p)
			}
			positions[v.Position]++
		}
		if !reflect.DeepEqual(positions, map[string]int{"GK": 1, "DF": 2, "MF": 3, "FW": 1}) {
			t.Fatal(positions)
		}
		data, err := json.Marshal(x)
		check(t, err)
		for _, secret := range []string{name, "password", "token", "digest", "owner", "$2", "\"cards\":null"} {
			if strings.Contains(string(data), secret) {
				t.Fatalf("unexpected snapshot field: %s", secret)
			}
		}
		if !demo {
			if len(x.Cards) != 0 || x.Wallet.Films != 0 || !strings.Contains(string(data), `"equipment":[]`) {
				t.Fatal("demo assets in production")
			}
			continue
		}
		counts := map[uint64]int{}
		for _, c := range x.Cards {
			if c.ID == 0 || c.Level != 1 || versions[c.VersionID].Quality <= cards.Green {
				t.Fatal(c)
			}
			counts[c.VersionID]++
		}
		if len(counts) < 2 || counts[x.Cards[0].VersionID] < 10 || x.Wallet.Films < 1 {
			t.Fatal("not enough demo assets")
		}
	}
}

func TestSQLiteGearBackfill(t *testing.T) {
	s, owner, before := demoAccount(t)
	check(t, s.db.Exec("DELETE FROM game_gears").Error)
	check(t, Migrate(s.db))
	var total, worn int64
	check(t, s.db.Table("game_gears").Where("owner_id = ?", owner).Count(&total).Error)
	check(t, s.db.Table("game_gears").Where("player_id IS NOT NULL").Count(&worn).Error)
	if total != 0 || worn != 0 || !reflect.DeepEqual(before.Cards, snapshot(t, s, owner).Cards) {
		t.Fatal("unified startup must not grant gear or change cards")
	}
	after := snapshot(t, s, owner)
	check(t, Migrate(s.db))
	if !reflect.DeepEqual(after, snapshot(t, s, owner)) {
		t.Fatal("repeated initialization changed assets")
	}
}

func TestRegisterRollsBackOnGrantError(t *testing.T) {
	db := database(t)
	s := New(db, true)
	check(t, db.Exec(`CREATE TRIGGER no_grant BEFORE INSERT ON game_cards BEGIN SELECT RAISE(ABORT,'grant failure'); END`).Error)
	if err := s.Register("rollback", "test-password", "manager", "club"); err == nil || strings.Contains(err.Error(), "grant failure") {
		t.Fatalf("registration error: %v", err)
	}
	var count int64
	check(t, db.Model(&gamePlayer{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("partial grant")
	}
	check(t, db.Exec("DROP TRIGGER no_grant").Error)
	register(t, s, "rollback")
}

func TestRegisterRejectsIncompleteSquad(t *testing.T) {
	db := database(t)
	check(t, db.Exec(`CREATE TRIGGER skip_player BEFORE INSERT ON game_players WHEN NEW.version_id=3 BEGIN SELECT RAISE(IGNORE); END`).Error)
	s := New(db, false)
	if err := s.Register("short", "test-password", "manager", "club"); err == nil {
		t.Fatal("incomplete squad committed")
	}
	_, err := s.Login("short", "test-password")
	wantError(t, err, ErrUnauthorized)
}

func TestSeedErrorIsPrivateAndTransactional(t *testing.T) {
	db := database(t)
	check(t, db.Exec("DELETE FROM game_versions WHERE id <= 2").Error)
	check(t, db.Exec(`CREATE TRIGGER fail_seed BEFORE INSERT ON game_versions WHEN NEW.id=2 BEGIN SELECT RAISE(ABORT,'private SQL error'); END`).Error)
	err := Migrate(db)
	if err == nil || strings.Contains(err.Error(), "private SQL error") {
		t.Errorf("unexpected migration error: %v", err)
	}
	var count int64
	check(t, db.Model(&gameVersion{}).Where("id <= 2").Count(&count).Error)
	if count != 0 {
		t.Fatal("partial seed committed")
	}
}
