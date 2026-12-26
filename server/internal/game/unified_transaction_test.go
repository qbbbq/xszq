package game

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSQLiteCatalogTransactionCancellationCleanup(t *testing.T) {
	for _, tc := range []struct {
		name         string
		commit       bool
		failRollback bool
	}{
		{name: "work-error"},
		{name: "commit-canceled", commit: true},
		{name: "rollback-failure", failRollback: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "legacy.db")
			db, err := gorm.Open(gormlite.Open("file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(0)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			check(t, err)
			pool, err := db.DB()
			check(t, err)
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { pool.Close() })
			seedLegacyTestDatabase(t, db)
			legacyTestAccount(t, db, true)
			before := rawCatalogState(t, db)
			workErr := errors.New("abort partial catalog transaction")
			cleanupErr := errors.New("injected rollback failure")
			rollbackCalled := false
			check(t, db.Callback().Raw().Before("gorm:raw").Register("inspect-catalog-rollback", func(tx *gorm.DB) {
				if tx.Statement.SQL.String() != "ROLLBACK" {
					return
				}
				rollbackCalled = true
				if tx.Statement.Context.Err() != nil {
					t.Error("rollback inherited the canceled caller context")
				}
				deadline, bounded := tx.Statement.Context.Deadline()
				if !bounded || time.Until(deadline) <= 0 || time.Until(deadline) > 10*time.Second {
					t.Error("rollback did not receive a live bounded cleanup context")
				}
				if tc.failRollback {
					tx.AddError(cleanupErr)
				}
			}))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err = sqliteCatalogTransaction(db.WithContext(ctx), func(tx *gorm.DB) error {
				if err := rebuildUnifiedCatalogSchema(tx); err != nil {
					return err
				}
				for _, statement := range []string{
					`UPDATE game_versions SET name='partial replacement' WHERE id=201`,
					`UPDATE game_version_profiles SET rating=999 WHERE version_id=201`,
					`UPDATE game_accounts SET coins=0`,
					`UPDATE game_logs SET result_data='{"partial":true}'`,
				} {
					if err := tx.Exec(statement).Error; err != nil {
						return err
					}
				}
				cancel()
				if tc.commit {
					return nil
				}
				return workErr
			})
			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Fatal("did not reach cancellation after partial schema/data writes", err)
			}
			if err == nil || (!tc.commit && !errors.Is(err, workErr)) {
				t.Fatal("lost the transaction failure", err)
			}
			if !rollbackCalled {
				t.Error("failed transaction did not attempt rollback")
			}
			if tc.failRollback {
				if !errors.Is(err, cleanupErr) {
					t.Error("rollback failure was not reported", err)
				}
				if stats := pool.Stats(); stats.OpenConnections != 0 {
					t.Error("connection with failed rollback was returned to the pool", stats)
				}
			}
			check(t, db.Callback().Raw().Remove("inspect-catalog-rollback"))
			if !reflect.DeepEqual(before, rawCatalogState(t, db)) {
				t.Fatal("cancellation left partial schema, catalog, assets or raw logs")
			}
			check(t, sqliteCatalogTransaction(db, func(*gorm.DB) error { return nil }))
			report, err := UpgradeUnifiedCatalog(db)
			check(t, err)
			if !report.Applied || !report.Ready {
				t.Fatal("same pool could not upgrade immediately after cleanup", report)
			}
		})
	}
}
