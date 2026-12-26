// Package catalogio runs offline SQLite catalog upgrades without starting the service.
package catalogio

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"football/internal/game"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/ext/serdes"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Options struct {
	Mode, DB, Report, Backup, Trial, Exe, Hash, InputHash string
	Offline                                               bool
}

type manifest struct {
	Backup       string `json:"backup"`
	DatabaseHash string `json:"database_sha256"`
	OldExe       string `json:"old_exe"`
	ExeHash      string `json:"exe_sha256"`
}

type result struct {
	game.UnifiedCatalogReport
	Mode      string    `json:"mode"`
	Input     string    `json:"input"`
	InputHash string    `json:"input_sha256"`
	Trial     string    `json:"dry_run,omitempty"`
	Recovery  *manifest `json:"recovery,omitempty"`
}

func local(path string) (string, error) {
	if path == "" || strings.HasPrefix(strings.ReplaceAll(path, `\`, "/"), "//") || strings.ContainsAny(path[len(filepath.VolumeName(path)):], ":?*") || strings.HasSuffix(path, ".") || strings.HasSuffix(path, " ") {
		return "", errors.New("expected local file path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err := checkVolume(abs); err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	if err := checkVolume(dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

func (o *Options) validate() error {
	paths := []*string{&o.DB, &o.Report}
	switch o.Mode {
	case "preflight":
		if o.Offline || o.Backup != "" || o.Trial != "" || o.Exe != "" || o.Hash != "" || o.InputHash != "" {
			return errors.New("preflight only accepts -db and -report")
		}
	case "upgrade":
		if !o.Offline || len(o.Hash) != 64 || len(o.InputHash) != 64 {
			return errors.New("upgrade requires -offline, -input-sha256 and -old-sha256")
		}
		paths = append(paths, &o.Exe, &o.Backup, &o.Trial)
	default:
		return errors.New("choose -catalog preflight or upgrade")
	}
	for _, p := range paths {
		s, err := local(*p)
		if err != nil {
			return err
		}
		*p = s
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if strings.HasSuffix(strings.ToLower(s), suffix) {
				return errors.New("SQLite sidecar path refused")
			}
		}
	}
	var source os.FileInfo
	for _, path := range []string{o.DB, o.Exe} {
		if path != "" {
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("expected nonempty regular file: %s", path)
			}
			if source != nil && os.SameFile(source, info) {
				return errors.New("old executable cannot be the database")
			}
			source = info
		}
	}
	for _, p := range []string{o.Backup, o.Trial} {
		if p != "" {
			for _, suffix := range []string{"-wal", "-shm", "-journal"} {
				if _, err := os.Lstat(p + suffix); !os.IsNotExist(err) {
					return fmt.Errorf("unsafe sidecar: %s", p+suffix)
				}
			}
		}
	}
	return nil
}

func database(path, mode string, work func(*gorm.DB) error) error {
	name := filepath.ToSlash(path)
	uri := "file:" + (&url.URL{Path: name}).EscapedPath() + "?mode=" + mode + "&_pragma=busy_timeout(0)"
	db, err := gorm.Open(gormlite.Open(uri), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	pool.SetMaxOpenConns(1)
	defer pool.Close()
	return work(db)
}

func integrity(db *gorm.DB) error {
	var status string
	if err := db.Raw("PRAGMA integrity_check").Row().Scan(&status); err != nil {
		return err
	}
	if status != "ok" {
		return fmt.Errorf("integrity_check: %s", status)
	}
	return nil
}

func inspect(path string) (r game.UnifiedCatalogReport, err error) {
	err = database(path, "ro", func(db *gorm.DB) error {
		if err := integrity(db); err != nil {
			return err
		}
		if !db.Migrator().HasTable("game_versions") {
			return errors.New("not a game catalog")
		}
		var e error
		r, e = game.PreflightUnifiedCatalog(db)
		return e
	})
	return
}

// SQLite's backup API reads committed pages, including those still in the WAL.
func snapshot(path string) ([]byte, error) {
	c, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return serdes.Serialize(c, "main")
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func verifySnapshot(path, expected string) error {
	data, err := snapshot(path)
	if err != nil {
		return err
	}
	if digest(data) != expected {
		return errors.New("source changed since snapshot")
	}
	return nil
}

func exclusive(path string, write func(*os.File) error) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	if err = write(f); err != nil {
		return err
	}
	return f.Sync()
}

func store(path string, data []byte) error {
	return exclusive(path, func(f *os.File) error { _, err := f.Write(data); return err })
}

func checkedRead(path, hash string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(digest(data), hash) {
		return nil, fmt.Errorf("SHA-256 mismatch: %s", path)
	}
	return data, nil
}

func (o Options) rehearse(m manifest) error {
	data, err := checkedRead(m.Backup, m.DatabaseHash)
	if err != nil {
		return err
	}
	if err := store(o.Trial, data); err != nil {
		return err
	}
	restored, err := inspect(o.Trial)
	if err != nil {
		return err
	}
	if !restored.Ready || restored.AlreadyUnified {
		return game.ErrConflict
	}
	if err := database(o.Trial, "rw", func(db *gorm.DB) error {
		r, err := game.UpgradeUnifiedCatalog(db)
		if err != nil {
			return err
		}
		if !r.Applied {
			return game.ErrConflict
		}
		return integrity(db)
	}); err != nil {
		return err
	}
	// Verify the source conversion separately from runtime catalog additions.
	converted, err := inspect(o.Trial)
	if err != nil {
		return err
	}
	if !converted.Ready || !converted.AlreadyUnified || converted.ExpectedActiveVersions != restored.ExpectedActiveVersions {
		return game.ErrConflict
	}
	if err := database(o.Trial, "rw", game.Migrate); err != nil {
		return err
	}
	installed, err := inspect(o.Trial)
	if err != nil {
		return err
	}
	// Only the trial receives the runtime migration. A second startup must be inert.
	upgraded, err := snapshot(o.Trial)
	if err != nil {
		return err
	}
	if err := database(o.Trial, "rw", game.Migrate); err != nil {
		return err
	}
	if err := verifySnapshot(o.Trial, digest(upgraded)); err != nil {
		return fmt.Errorf("restart: %w", err)
	}
	after, err := inspect(o.Trial)
	if err != nil {
		return err
	}
	if !after.Ready || !after.AlreadyUnified || after.ExpectedActiveVersions != installed.ExpectedActiveVersions {
		return game.ErrConflict
	}
	return nil
}

func (o Options) upgrade(out *result) error {
	exe, err := checkedRead(o.Exe, o.Hash)
	if err != nil {
		return err
	}
	var data []byte
	err = database(o.DB, "rw", func(db *gorm.DB) error {
		return db.Connection(func(conn *gorm.DB) error {
			if err := conn.Exec("BEGIN IMMEDIATE").Error; err != nil {
				return err
			}
			image, readErr := snapshot(o.DB)
			if err := errors.Join(readErr, conn.Exec("ROLLBACK").Error); err != nil {
				return err
			}
			if digest(image) != out.InputHash {
				return errors.New("source changed before backup")
			}
			data = image
			return nil
		})
	})
	if err != nil {
		return err
	}
	m := manifest{o.Backup, digest(data), o.Backup + ".exe", digest(exe)}
	if err := store(m.Backup, data); err != nil {
		return err
	}
	if err := store(m.OldExe, exe); err != nil {
		return err
	}
	backup, err := inspect(m.Backup)
	if err != nil {
		return err
	}
	if !backup.Ready || backup.AlreadyUnified {
		return game.ErrConflict
	}
	if _, err := checkedRead(m.OldExe, m.ExeHash); err != nil {
		return err
	}
	if err := exclusive(m.Backup+".json", func(f *os.File) error { return json.NewEncoder(f).Encode(m) }); err != nil {
		return err
	}
	if err := o.rehearse(m); err != nil {
		return fmt.Errorf("dry-run: %w", err)
	}
	out.Recovery = &m
	return database(o.DB, "rw", func(db *gorm.DB) error {
		// A separate reader sees the last committed image while BEGIN IMMEDIATE
		// excludes writers. SQLite backup cannot read its own write transaction.
		r, err := game.UpgradeUnifiedCatalogChecked(db, func() error {
			if _, err := checkedRead(m.Backup, m.DatabaseHash); err != nil {
				return err
			}
			if _, err := checkedRead(m.OldExe, m.ExeHash); err != nil {
				return err
			}
			return verifySnapshot(o.DB, m.DatabaseHash)
		})
		if err != nil {
			return err
		}
		if !r.Applied {
			return game.ErrConflict
		}
		out.UnifiedCatalogReport = r
		return nil
	})
}

func Run(o Options) error {
	if err := o.validate(); err != nil {
		return err
	}
	out := result{Mode: o.Mode, Input: o.DB, Trial: o.Trial}
	err := exclusive(o.Report, func(f *os.File) error {
		image, err := snapshot(o.DB)
		if err != nil {
			return err
		}
		out.InputHash = digest(image)
		if o.Mode == "upgrade" && !strings.EqualFold(out.InputHash, o.InputHash) {
			return errors.New("source changed since reviewed preflight")
		}
		r, err := inspect(o.DB)
		if err != nil {
			return err
		}
		out.UnifiedCatalogReport = r
		if o.Mode == "upgrade" {
			if !r.Ready || r.AlreadyUnified {
				return game.ErrConflict
			}
			if err := o.upgrade(&out); err != nil {
				return err
			}
		} else if err := verifySnapshot(o.DB, out.InputHash); err != nil {
			return err
		}
		return json.NewEncoder(f).Encode(out)
	})
	if err != nil && out.Applied {
		return fmt.Errorf("upgrade committed; report failed, keep offline: %w", err)
	}
	if err == nil && !out.Ready {
		return game.ErrConflict
	}
	return err
}
