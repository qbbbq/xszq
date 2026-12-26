package game

import (
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func walletMySQLDryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "wallet_dry_run:unused@tcp(127.0.0.1:1)/wallet_dry_run",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun:                 true,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		Logger:                 logger.Default.LogMode(logger.Silent),
	})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	t.Cleanup(func() { check(t, pool.Close()) })
	return db
}

type walletCapturedSQL struct {
	sql  string
	vars []any
}

func TestWalletMySQLMigrationSQL(t *testing.T) {
	db := walletMySQLDryRunDB(t)
	var statements []string
	capture := func(tx *gorm.DB) {
		sql := tx.Statement.SQL.String()
		if sql != "" {
			statements = append(statements, sql)
		}
	}
	check(t, db.Callback().Raw().After("gorm:raw").Register("test:wallet_ddl_raw", capture))
	check(t, db.Callback().Create().After("gorm:create").Register("test:wallet_ddl_create", capture))

	// Mirrors the DDL portion of migrateWallet on MySQL (HasTable/HasColumn
	// introspection cannot run against a dry-run connection).
	check(t, db.Migrator().AddColumn(&gameAccount{}, "Vouchers"))
	check(t, db.Migrator().CreateTable(&gameWalletEntry{}))
	joined := strings.Join(statements, "\n")
	t.Logf("MySQL wallet DDL:\n%s", joined)
	if !strings.Contains(joined, "ALTER TABLE `game_accounts` ADD `vouchers`") || !strings.Contains(joined, "DEFAULT 0") {
		t.Fatalf("missing vouchers column DDL: %s", joined)
	}
	if !strings.Contains(joined, "CREATE TABLE `game_wallet_entries`") {
		t.Fatalf("missing wallet entries table DDL: %s", joined)
	}
	if !strings.Contains(joined, "`request_key` varbinary(133)") {
		t.Fatalf("request_key must use prefixed cross-dialect binary column: %s", joined)
	}
	if !strings.Contains(joined, "UNIQUE INDEX `idx_game_wallet_entries_request_key` (`request_key`)") {
		t.Fatalf("missing unique request_key index DDL: %s", joined)
	}
}

func walletSQLVarString(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case *string:
		if v == nil {
			return "", false
		}
		return *v, true
	case []byte:
		return string(v), true
	}
	return "", false
}

func TestWalletMySQLInsertRequestKeySQL(t *testing.T) {
	db := walletMySQLDryRunDB(t)
	var statements []walletCapturedSQL
	capture := func(tx *gorm.DB) {
		if tx.Statement.SQL.Len() == 0 {
			return
		}
		statements = append(statements, walletCapturedSQL{
			sql:  tx.Statement.SQL.String(),
			vars: append([]any(nil), tx.Statement.Vars...),
		})
	}
	check(t, db.Callback().Create().After("gorm:create").Register("test:wallet_insert_sql", capture))
	rawKey := "00123"
	encodedKey := "idem:" + rawKey
	entry := gameWalletEntry{
		OwnerID: 7, Currency: WalletCurrencyCoins, Delta: 1, BalanceAfter: 11,
		Source: WalletSourceAdminGrant, Reason: "写入键", Operator: "admin", CreatedAt: 123,
		RequestKey: &encodedKey, RequestHash: strings.Repeat("a", 64),
	}
	check(t, db.Create(&entry).Error)
	if len(statements) != 1 {
		t.Fatalf("insert statements=%d", len(statements))
	}
	insert := statements[0]
	t.Logf("MySQL wallet insert SQL: %s; vars: %v", insert.sql, insert.vars)
	if !strings.Contains(insert.sql, "INSERT INTO `game_wallet_entries`") || !strings.Contains(insert.sql, "`request_key`") {
		t.Fatalf("wallet insert SQL: %s", insert.sql)
	}
	foundEncoded := false
	for _, value := range insert.vars {
		resolved, ok := walletSQLVarString(value)
		if !ok {
			continue
		}
		if resolved == rawKey {
			t.Fatalf("raw unprefixed request_key was bound: %v", insert.vars)
		}
		if resolved == encodedKey {
			foundEncoded = true
		}
	}
	if !foundEncoded {
		t.Fatalf("encoded request_key not bound: %v", insert.vars)
	}
}

func TestWalletMySQLQuerySQL(t *testing.T) {
	db := walletMySQLDryRunDB(t)
	var queries []walletCapturedSQL
	capture := func(tx *gorm.DB) {
		if tx.Statement.SQL.Len() == 0 {
			return
		}
		queries = append(queries, walletCapturedSQL{
			sql:  tx.Statement.SQL.String(),
			vars: append([]any(nil), tx.Statement.Vars...),
		})
	}
	check(t, db.Callback().Query().After("gorm:query").Register("test:wallet_query_sql", capture))
	check(t, db.Callback().Update().After("gorm:update").Register("test:wallet_update_sql", capture))

	var entries []gameWalletEntry
	check(t, walletLedgerQuery(db, 7, WalletCurrencyCoins, "income").Order("id DESC").Offset(10).Limit(10).Find(&entries).Error)
	if len(queries) != 1 {
		t.Fatalf("income ledger query statements=%d", len(queries))
	}
	income := queries[0]
	t.Logf("MySQL income ledger SQL: %s; vars: %v", income.sql, income.vars)
	for _, want := range []string{"owner_id = ?", "currency = ?", "delta > 0", "ORDER BY id DESC", "LIMIT"} {
		if !strings.Contains(income.sql, want) {
			t.Fatalf("income ledger SQL missing %q: %s", want, income.sql)
		}
	}
	if len(income.vars) < 2 || income.vars[0] != uint64(7) || income.vars[1] != WalletCurrencyCoins {
		t.Fatalf("income ledger filter vars: %v", income.vars)
	}

	queries = nil
	check(t, walletLedgerQuery(db, 8, WalletCurrencyVouchers, "expense").Order("id DESC").Offset(0).Limit(50).Find(&entries).Error)
	if len(queries) != 1 {
		t.Fatalf("expense ledger query statements=%d", len(queries))
	}
	expense := queries[0]
	t.Logf("MySQL expense ledger SQL: %s; vars: %v", expense.sql, expense.vars)
	if !strings.Contains(expense.sql, "delta < 0") || !strings.Contains(expense.sql, "LIMIT") {
		t.Fatalf("expense ledger SQL: %s", expense.sql)
	}
	if len(expense.vars) < 2 || expense.vars[0] != uint64(8) || expense.vars[1] != WalletCurrencyVouchers {
		t.Fatalf("expense ledger filter vars: %v", expense.vars)
	}

	queries = nil
	update := walletBalanceCAS(db, 7, WalletCurrencyCoins, 100, 107)
	check(t, update.Error)
	if len(queries) != 1 {
		t.Fatalf("CAS update statements=%d", len(queries))
	}
	cas := queries[0]
	t.Logf("MySQL CAS update SQL: %s; vars: %v", cas.sql, cas.vars)
	if !strings.Contains(cas.sql, "UPDATE `game_accounts` SET `coins`=?") ||
		!strings.Contains(cas.sql, "WHERE id = ? AND coins = ?") {
		t.Fatalf("CAS update SQL: %s", cas.sql)
	}
	if len(cas.vars) != 3 || cas.vars[0] != int64(107) || cas.vars[1] != uint64(7) || cas.vars[2] != int64(100) {
		t.Fatalf("CAS update vars: %v", cas.vars)
	}
	queries = nil
	voucherUpdate := walletBalanceCAS(db, 9, WalletCurrencyVouchers, 5, 8)
	check(t, voucherUpdate.Error)
	if len(queries) != 1 || !strings.Contains(queries[0].sql, "SET `vouchers`=?") ||
		!strings.Contains(queries[0].sql, "WHERE id = ? AND vouchers = ?") {
		t.Fatalf("voucher CAS update SQL: %+v", queries)
	}

	queries = nil
	var account gameAccount
	check(t, lockedWalletAccountQuery(db, 7).Take(&account).Error)
	if len(queries) != 1 {
		t.Fatalf("account lock statements=%d", len(queries))
	}
	lock := queries[0]
	t.Logf("MySQL account lock SQL: %s; vars: %v", lock.sql, lock.vars)
	if !strings.HasSuffix(lock.sql, " FOR UPDATE") || !strings.Contains(lock.sql, "is_bot = ?") {
		t.Fatalf("account lock SQL: %s", lock.sql)
	}
	if len(lock.vars) < 2 || lock.vars[0] != uint64(7) || lock.vars[1] != false {
		t.Fatalf("account lock vars: %v", lock.vars)
	}
}
