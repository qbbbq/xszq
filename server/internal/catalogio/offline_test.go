//go:build windows

package catalogio

import (
	"errors"
	"football/internal/game"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"os"
	"testing"
)

func TestOfflineDrift(t *testing.T) {
	t.Chdir(t.TempDir())
	db, err := gorm.Open(gormlite.Open("a.db"))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := db.DB()
	defer p.Close()
	for _, q := range []string{"CREATE TABLE notes(value text)", "INSERT INTO notes VALUES('before')"} {
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	before, err := snapshot("a.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE notes SET value='after'").Error; err != nil {
		t.Fatal(err)
	}
	if err := verifySnapshot("a.db", digest(before)); err == nil {
		t.Fatal("undetected same count update")
	}
}

func TestOfflineLockedRollbackAndRestore(t *testing.T) {
	t.Chdir(t.TempDir())
	db, err := gorm.Open(gormlite.Open("source.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	if err := db.Exec(`CREATE TABLE game_versions(id integer PRIMARY KEY,player_id integer NOT NULL,code text NOT NULL,quality integer NOT NULL,name text NOT NULL,position text NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	original, err := snapshot("source.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("saved.db", original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("PRAGMA user_version=5").Error; err != nil {
		t.Fatal(err)
	}
	path, err := local("source.db")
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	_, err = game.UpgradeUnifiedCatalogChecked(db, func() error {
		checked = true
		if err := database(path, "rw", func(writer *gorm.DB) error { return writer.Exec("BEGIN IMMEDIATE").Error }); err == nil {
			t.Fatal("check ran outside writer lock")
		}
		return verifySnapshot(path, digest(original))
	})
	if !checked || err == nil {
		t.Fatal("drift accepted", err)
	}
	before, err := snapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("import failure")
	if err := db.Callback().Create().Before("gorm:create").Register("fail-import", func(tx *gorm.DB) {
		if tx.Statement.Table == "game_version_profiles" {
			tx.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err = game.UpgradeUnifiedCatalogChecked(db, func() error { return verifySnapshot(path, digest(before)) })
	if !errors.Is(err, fault) {
		t.Fatal("import fault not reached", err)
	}
	if err := verifySnapshot(path, digest(before)); err != nil {
		t.Fatal("rollback", err)
	}
	saved, err := checkedRead("saved.db", digest(original))
	if err != nil {
		t.Fatal(err)
	}
	restored, err := local("restore.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := store(restored, saved); err != nil {
		t.Fatal(err)
	}
	r, err := inspect(restored)
	if err != nil || !r.Ready || r.AlreadyUnified {
		t.Fatal("restore", err, r.Conflicts)
	}
}
