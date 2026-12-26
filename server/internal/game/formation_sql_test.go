package game

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFormationSQLKeyQuoting(t *testing.T) {
	unquotedKey := regexp.MustCompile("(^|[^`[:alnum:]_])key\\s*=")
	for _, dialect := range []struct {
		name string
		open func() gorm.Dialector
	}{
		{"mysql", func() gorm.Dialector {
			return mysql.New(mysql.Config{
				DSN:                       "formation_dry_run:unused@tcp(127.0.0.1:1)/formation_dry_run",
				SkipInitializeWithVersion: true,
			})
		}},
		{"sqlite", func() gorm.Dialector { return gormlite.Open(":memory:") }},
	} {
		for _, operation := range []string{"lock", "allocate"} {
			t.Run(dialect.name+"/"+operation, func(t *testing.T) {
				// These flags prevent version queries, pings, SQL execution and BEGIN.
				db, err := gorm.Open(dialect.open(), &gorm.Config{
					DryRun:                 true,
					DisableAutomaticPing:   true,
					SkipDefaultTransaction: true,
					Logger:                 logger.Default.LogMode(logger.Silent),
				})
				check(t, err)
				pool, err := db.DB()
				check(t, err)
				t.Cleanup(func() { check(t, pool.Close()) })
				key := formationWriteKey
				if operation == "allocate" {
					key = "1-4-1"
				}
				statements := 0
				capture := func(tx *gorm.DB) {
					statements++
					sql := tx.Statement.SQL.String()
					t.Logf("SQL: %s; vars: %v", sql, tx.Statement.Vars)
					if unquotedKey.MatchString(sql) || !strings.Contains(sql, "`key` = ?") {
						t.Errorf("key predicate must be quoted and parameterized: %s", sql)
					}
					bound := false
					for _, value := range tx.Statement.Vars {
						if value == key {
							bound = true
						}
					}
					if !bound || strings.Contains(sql, key) {
						t.Errorf("key %q must be a bound value: %s; vars: %v", key, sql, tx.Statement.Vars)
					}
					if dialect.name == "mysql" && operation == "lock" && !strings.HasSuffix(sql, " FOR UPDATE") {
						t.Errorf("MySQL lock must retain FOR UPDATE: %s", sql)
					}
				}
				check(t, db.Callback().Query().After("gorm:query").Register("test:formation_key_sql", capture))
				check(t, db.Callback().Update().After("gorm:update").Register("test:formation_key_sql", capture))
				if operation == "lock" {
					check(t, lockFormations(db))
				} else {
					name, err := allocateFormationName(db, key)
					check(t, err)
					if name != "1-4-1A" {
						t.Fatalf("allocated name %q, want 1-4-1A", name)
					}
				}
				wantStatements := 2
				if dialect.name == "mysql" && operation == "lock" {
					wantStatements = 1
				}
				if statements != wantStatements {
					t.Fatalf("captured %d statements, want %d", statements, wantStatements)
				}
			})
		}
	}
}
