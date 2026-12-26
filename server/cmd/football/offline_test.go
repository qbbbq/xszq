//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func mustOffline(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fixtureOffline(t *testing.T) (*gorm.DB, []string) {
	t.Helper()
	t.Chdir(t.TempDir())
	db, err := openDemo("local.db")
	mustOffline(t, err)
	pool, err := db.DB()
	mustOffline(t, err)
	t.Cleanup(func() { pool.Close() })
	for _, q := range []string{
		`PRAGMA journal_mode=WAL`, `PRAGMA wal_autocheckpoint=0`,
		`CREATE TABLE game_versions(id integer PRIMARY KEY,player_id integer NOT NULL,code text NOT NULL,quality integer NOT NULL,name text NOT NULL,position text NOT NULL)`,
		`INSERT INTO game_versions VALUES(1,1,'base',1,'林川','GK')`,
		`CREATE TABLE game_accounts(id integer PRIMARY KEY AUTOINCREMENT,username text NOT NULL UNIQUE,password_hash text NOT NULL,manager text NOT NULL,club text NOT NULL,coins integer NOT NULL,films integer NOT NULL)`,
		`INSERT INTO game_accounts(id,username,password_hash,manager,club,coins,films) VALUES(1,'legacy-wallet','hash','old manager','old club',12345,4)`,
	} {
		mustOffline(t, db.Exec(q).Error)
	}
	exe := []byte("old fixture")
	mustOffline(t, os.WriteFile("old.exe", exe, 0600))
	mustOffline(t, command([]string{"-catalog", "preflight", "-db", "local.db", "-report", "review.json"}))
	b, err := os.ReadFile("review.json")
	mustOffline(t, err)
	var review struct {
		Hash string `json:"input_sha256"`
	}
	mustOffline(t, json.Unmarshal(b, &review))
	if len(review.Hash) != 64 {
		t.Fatal("missing reviewed snapshot digest")
	}
	return db, []string{"-catalog", "upgrade", "-db", "local.db", "-report", "result.json", "-backup", "before.db", "-dry-run", "trial.db", "-old-exe", "old.exe", "-old-sha256", fmt.Sprintf("%x", sha256.Sum256(exe)), "-offline", "-input-sha256", review.Hash}
}

func TestOfflineCommand(t *testing.T) {
	db, args := fixtureOffline(t)
	for _, input := range []string{"missing.db", "mysql://host/db", "file:local.db?mode=rwc", `\\host\db`, ":memory:"} {
		if command([]string{"-catalog", "preflight", "-db", input, "-report", "check.json"}) == nil {
			t.Fatal(input)
		}
	}
	if _, err := os.Stat("missing.db"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	mustOffline(t, command([]string{"-catalog", "preflight", "-db", "local.db", "-report", "check.json"}))
	if db.Migrator().HasTable("game_catalog_migrations") {
		t.Fatal("preflight wrote")
	}
	if info, err := os.Stat("local.db-wal"); err != nil || info.Size() == 0 {
		t.Fatal("missing WAL", err)
	}
	mustOffline(t, command(args))
	// Only the rehearsal copy goes through normal startup after the import.
	for path, want := range map[string]int{"local.db": 926, "before.db": 1, "trial.db": 934} {
		d, err := openDemo(filepath.Clean(path))
		mustOffline(t, err)
		p, _ := d.DB()
		defer p.Close()
		var n int
		mustOffline(t, d.Raw("select count(*) from game_versions").Row().Scan(&n))
		if n != want {
			t.Fatalf("%s: got %d versions, want %d", path, n, want)
		}
		if path != "before.db" {
			var bindings int
			mustOffline(t, d.Raw("select count(*) from game_source_bindings").Row().Scan(&bindings))
			if bindings != 926 {
				t.Fatalf("%s: got %d source bindings, want 926", path, bindings)
			}
			var coins, films, vouchers int64
			mustOffline(t, d.Raw("select coins,films,vouchers from game_accounts where id=1").Row().Scan(&coins, &films, &vouchers))
			if coins != 12345 || films != 4 || vouchers != 0 {
				t.Fatalf("%s wallet upgrade changed legacy account: coins=%d films=%d vouchers=%d", path, coins, films, vouchers)
			}
			var openings int
			mustOffline(t, d.Raw("select count(*) from game_wallet_entries where owner_id=1 and currency='coins' and source='opening' and delta=12345 and balance_after=12345 and request_key='idem:opening:1:coins'").Row().Scan(&openings))
			if openings != 1 {
				t.Fatalf("%s opening count=%d", path, openings)
			}
		}
	}
	data, err := os.ReadFile("result.json")
	mustOffline(t, err)
	if !json.Valid(data) || !strings.Contains(string(data), args[13]) || !strings.Contains(string(data), `"applied":true`) {
		t.Fatal("missing proof")
	}
	b, err := os.ReadFile("before.db.exe")
	mustOffline(t, err)
	if string(b) != "old fixture" {
		t.Fatal("exe mismatch")
	}
}

func TestOfflineRefusal(t *testing.T) {
	for _, kind := range []string{"lock", "backup", "trial", "conflict", "hash", "online", "mixed", "sidecar", "dry-failure", "drift", "alias"} {
		t.Run(kind, func(t *testing.T) {
			db, args := fixtureOffline(t)
			switch kind {
			case "lock":
				mustOffline(t, db.Exec("BEGIN IMMEDIATE").Error)
				defer db.Exec("ROLLBACK")
			case "backup":
				mustOffline(t, os.WriteFile("before.db", []byte("keep"), 0600))
			case "trial":
				args[9] = "missing/trial.db"
			case "conflict":
				mustOffline(t, db.Exec("UPDATE game_versions SET name='custom'").Error)
				if command([]string{"-catalog", "preflight", "-db", "local.db", "-report", "conflict.json"}) == nil {
					t.Fatal("conflict accepted")
				}
				report, err := os.ReadFile("conflict.json")
				mustOffline(t, err)
				if !strings.Contains(string(report), `"ready":false`) || !strings.Contains(string(report), "modified_legacy") {
					t.Fatal("missing conflict details")
				}
			case "alias":
				mustOffline(t, os.Link("local.db", "alias.exe"))
				b, err := os.ReadFile("alias.exe")
				mustOffline(t, err)
				args[11], args[13] = "alias.exe", fmt.Sprintf("%x", sha256.Sum256(b))
			case "hash":
				args[13] = strings.Repeat("0", 64)
			case "online":
				args[14] = "-offline=false"
			case "drift":
				mustOffline(t, db.Exec("PRAGMA user_version=77").Error)
			case "mixed":
				args = append(args, "-demo")
			case "sidecar":
				args[7] = "local.db-journal"
			case "dry-failure":
				mustOffline(t, db.Exec("CREATE VIEW game_source_bindings AS SELECT 1 AS dummy").Error)
				mustOffline(t, command([]string{"-catalog", "preflight", "-db", "local.db", "-report", "new.json"}))
				b, err := os.ReadFile("new.json")
				mustOffline(t, err)
				var r map[string]any
				mustOffline(t, json.Unmarshal(b, &r))
				args[16] = r["input_sha256"].(string)
			}
			if err := command(args); err == nil {
				t.Fatal("accepted")
			} else if kind == "dry-failure" && !strings.Contains(err.Error(), "dry-run") {
				t.Fatal(err)
			}
			if _, err := os.Stat("result.json"); !os.IsNotExist(err) {
				t.Fatal("false success")
			}
			if db.Migrator().HasTable("game_catalog_migrations") {
				t.Fatal("source changed")
			}
			if kind == "lock" || kind == "drift" {
				if _, err := os.Stat("before.db"); !os.IsNotExist(err) {
					t.Fatal("backup before refusal")
				}
			}
			if kind == "backup" {
				b, _ := os.ReadFile("before.db")
				if string(b) != "keep" {
					t.Fatal("overwritten")
				}
			}
		})
	}
}
