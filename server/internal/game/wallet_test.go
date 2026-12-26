package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func walletEntries(t *testing.T, db *gorm.DB, owner uint64) []gameWalletEntry {
	t.Helper()
	var entries []gameWalletEntry
	check(t, db.Where("owner_id = ?", owner).Order("id ASC").Find(&entries).Error)
	return entries
}

func walletAssetRows(t *testing.T, db *gorm.DB) map[string][]map[string]any {
	t.Helper()
	tables := []string{
		"game_players", "game_cards", "game_gears", "game_lineups", "game_formations", "game_formation_slots",
		"game_formation_bonus", "game_formation_counters", "game_formation_sequences", "game_logs",
		"game_preview_grants", "game_sessions",
	}
	state := map[string][]map[string]any{}
	for _, table := range tables {
		if !db.Migrator().HasTable(table) {
			continue
		}
		var rows []map[string]any
		check(t, db.Table(table).Order("rowid").Find(&rows).Error)
		if len(rows) > 0 {
			state[table] = rows
		}
	}
	return state
}

func walletFileDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "wallet.db")) + "?_pragma=busy_timeout(10000)"
	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	pool, err := db.DB()
	check(t, err)
	pool.SetMaxOpenConns(10)
	t.Cleanup(func() { pool.Close() })
	check(t, Migrate(db))
	return db
}

func TestWalletLegacyMigrationOpeningAndAdminList(t *testing.T) {
	db := legacyTestDatabase(t)
	if !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("legacy fixture should start with vouchers before simulating raw old table")
	}
	check(t, db.Exec(`ALTER TABLE game_accounts DROP COLUMN vouchers`).Error)
	check(t, db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films) VALUES (1,0,'legacy-wallet','hash','old manager','old club',12345,4)`).Error)
	check(t, db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films) VALUES (2,0,'zero-wallet','hash','zero manager','zero club',0,0)`).Error)
	check(t, db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films) VALUES (3,1,'robot-wallet','hash','bot manager','bot club',999,0)`).Error)
	_, err := UpgradeUnifiedCatalog(db)
	check(t, err)

	check(t, Migrate(db))
	if !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("migration did not add vouchers column")
	}
	var legacy gameAccount
	check(t, db.First(&legacy, 1).Error)
	if legacy.Coins != 12345 || legacy.Films != 4 || legacy.Vouchers != 0 {
		t.Fatalf("legacy account changed: %+v", legacy)
	}
	entries := walletEntries(t, db, 1)
	if len(entries) != 1 {
		t.Fatalf("want one opening entry, got %d", len(entries))
	}
	e := entries[0]
	if e.Currency != WalletCurrencyCoins || e.Delta != 12345 || e.BalanceAfter != 12345 ||
		e.Source != WalletSourceOpening || e.Reason != "期初余额" || e.Operator != "system" ||
		e.CreatedAt <= 0 || e.RequestKey == nil || *e.RequestKey != "idem:opening:1:coins" || len(e.RequestHash) != 64 {
		t.Fatalf("unexpected opening entry: %+v", e)
	}
	if len(walletEntries(t, db, 2)) != 0 || len(walletEntries(t, db, 3)) != 0 {
		t.Fatal("zero-balance or bot account received opening entry")
	}
	x := snapshot(t, New(db, true), 1)
	if x.Wallet.Coins != 12345 || x.Wallet.Vouchers != 0 || x.Wallet.Films != 4 {
		t.Fatalf("legacy snapshot wallet: %+v", x.Wallet)
	}

	check(t, Migrate(db))
	check(t, Migrate(db))
	if len(walletEntries(t, db, 1)) != 1 {
		t.Fatal("repeated migration duplicated opening entry")
	}

	playerPage, err := New(db, true).Wallet(1, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(playerPage.Items) != 1 || playerPage.Items[0].Operator != "" {
		t.Fatalf("player wallet leaked operator: %+v", playerPage.Items)
	}
	playerJSON, err := json.Marshal(playerPage)
	check(t, err)
	if strings.Contains(string(playerJSON), "system") || strings.Contains(string(playerJSON), `"operator"`) {
		t.Fatalf("player wallet JSON leaked operator: %s", playerJSON)
	}

	s := New(db, true)
	list, err := s.AdminListWallets("", 1, 10)
	check(t, err)
	if list.Total != 2 || len(list.Items) != 2 || list.Items[0].ID != 2 || list.Items[1].ID != 1 {
		t.Fatalf("admin wallet list included bot or wrong order: %+v", list)
	}
	for _, item := range list.Items {
		if item.ID == 3 || item.Username == "robot-wallet" {
			t.Fatal("bot listed")
		}
	}
	listJSON, err := json.Marshal(list)
	check(t, err)
	for _, secret := range []string{"password", "hash", "is_bot", "robot-wallet"} {
		if strings.Contains(string(listJSON), secret) {
			t.Fatalf("admin wallet list leaked %q: %s", secret, listJSON)
		}
	}
	botSearch, err := s.AdminListWallets("robot-wallet", 1, 10)
	check(t, err)
	if botSearch.Total != 0 || botSearch.Items == nil || len(botSearch.Items) != 0 {
		t.Fatalf("bot search result: %+v", botSearch)
	}
	ledger, err := s.AdminWalletLedger(1, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(ledger.Items) != 1 || ledger.Items[0].Operator != "system" || ledger.Account.ID != 1 {
		t.Fatalf("admin opening ledger: %+v", ledger)
	}
}

func TestWalletFreshInitializeSchema(t *testing.T) {
	db := emptyUnifiedDB(t)
	check(t, Migrate(db))
	if !db.Migrator().HasTable(&gameWalletEntry{}) || !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("fresh initialization missing wallet schema")
	}
	var columns []struct {
		Name string
		Type string
	}
	check(t, db.Raw("PRAGMA table_info(game_wallet_entries)").Scan(&columns).Error)
	requestKeyType := ""
	for _, column := range columns {
		if column.Name == "request_key" {
			requestKeyType = strings.ToLower(column.Type)
		}
	}
	if !strings.Contains(requestKeyType, "varbinary(133)") {
		t.Fatalf("request_key type=%q, want prefixed cross-dialect binary column", requestKeyType)
	}
	check(t, Migrate(db))
	r, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	if !r.AlreadyUnified || r.Applied {
		t.Fatalf("fresh database should already be unified: %+v", r)
	}
	if !db.Migrator().HasTable(&gameWalletEntry{}) || !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("repeated initialization lost wallet schema")
	}
}

func TestWalletRegisterDefaultsAndSnapshot(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "wallet-register")
	x := snapshot(t, s, owner)
	if x.Wallet.Coins != 0 || x.Wallet.Vouchers != 0 || x.Wallet.Films != 10 {
		t.Fatalf("new demo wallet defaults: %+v", x.Wallet)
	}
	data, err := json.Marshal(x)
	check(t, err)
	if !strings.Contains(string(data), `"wallet":{"coins":0,"vouchers":0,"films":10}`) {
		t.Fatalf("snapshot wallet JSON: %s", data)
	}
	if len(walletEntries(t, db, owner)) != 0 {
		t.Fatal("registration created wallet entries")
	}
	check(t, Migrate(db))
	if len(walletEntries(t, db, owner)) != 0 {
		t.Fatal("migration added entries to new zero-balance account")
	}
	prod := New(db, false)
	prodOwner := register(t, prod, "wallet-register-prod")
	if snapshot(t, prod, prodOwner).Wallet != (Snapshot{}).Wallet {
		t.Fatal("production wallet should default to zero")
	}
}

func TestWalletAdminListSearchPaginationAndValidation(t *testing.T) {
	db := database(t)
	s := New(db, true)
	create := func(name, manager, club string) uint64 {
		check(t, s.Register(name, "test-password", manager, club))
		var a gameAccount
		check(t, db.Where("username = ?", name).Take(&a).Error)
		return a.ID
	}
	alpha := create("WalletAlpha", "Alpha Manager", "Red Club")
	beta := create("wallet_beta", "Beta Manager", "Blue Club")
	gamma := create("gamma", "经理%星", "特殊_club")
	delta := create("delta", "Delta Manager", "Green Club")
	bot := gameAccount{Username: "robot_wallet", PasswordHash: "x", Manager: "Bot Manager", Club: "Bot Club", Coins: 77, Vouchers: 88, IsBot: true}
	check(t, db.Create(&bot).Error)

	all, err := s.AdminListWallets("", 1, 20)
	check(t, err)
	if all.Total != 4 || len(all.Items) != 4 {
		t.Fatalf("admin list total: %+v", all)
	}
	seen := map[uint64]bool{}
	for i, item := range all.Items {
		seen[item.ID] = true
		if i > 0 && all.Items[i-1].ID <= item.ID {
			t.Fatal("admin list not ordered by id desc")
		}
		if item.ID == bot.ID || item.Username == bot.Username {
			t.Fatal("bot included in admin list")
		}
	}
	for _, id := range []uint64{alpha, beta, gamma, delta} {
		if !seen[id] {
			t.Fatalf("missing account %d", id)
		}
	}
	for _, tc := range []struct {
		keyword string
		want    uint64
	}{
		{fmt.Sprint(alpha), alpha},
		{"walletalpha", alpha},
		{"  WalletAlpha  ", alpha},
		{"beta manager", beta},
		{"blue club", beta},
		{"经理%星", gamma},
		{"%", gamma},
	} {
		page, err := s.AdminListWallets(tc.keyword, 1, 20)
		check(t, err)
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != tc.want {
			t.Fatalf("keyword %q: %+v", tc.keyword, page)
		}
	}
	for _, keyword := range []string{fmt.Sprint(bot.ID), "robot", "bot manager", "bot club"} {
		page, err := s.AdminListWallets(keyword, 1, 20)
		check(t, err)
		if page.Total != 0 || page.Items == nil || len(page.Items) != 0 {
			t.Fatalf("bot keyword %q: %+v", keyword, page)
		}
	}

	page1, err := s.AdminListWallets("", 1, 2)
	check(t, err)
	page2, err := s.AdminListWallets("", 2, 2)
	check(t, err)
	page3, err := s.AdminListWallets("", 3, 2)
	check(t, err)
	if page1.Total != 4 || len(page1.Items) != 2 || page2.Total != 4 || len(page2.Items) != 2 || page3.Total != 4 || page3.Items == nil || len(page3.Items) != 0 {
		t.Fatalf("admin pagination: %+v %+v %+v", page1, page2, page3)
	}
	if page1.Items[1].ID <= page2.Items[0].ID {
		t.Fatal("admin pagination not descending")
	}

	for _, bad := range []struct {
		keyword string
		page    int
		size    int
	}{
		{"", 0, 20},
		{"", 1, 0},
		{"", 1, 51},
		{strings.Repeat("a", 65), 1, 20},
		{strings.Repeat("测", 65), 1, 20},
		{string([]byte{0xff}), 1, 20},
	} {
		_, err := s.AdminListWallets(bad.keyword, bad.page, bad.size)
		wantError(t, err, ErrInvalid)
	}
	page, err := s.AdminListWallets(strings.Repeat("测", 64), 1, 20)
	check(t, err)
	if page.Total != 0 || page.Items == nil {
		t.Fatalf("64 rune keyword: %+v", page)
	}
}

func TestWalletAdjustGrantDeductIdempotencyAndValidation(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := register(t, s, "wallet-adjust")
	other := register(t, s, "wallet-adjust-other")

	first, err := s.AdjustWallet(owner, " admin ", "  grant-coins-1  ", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 500, Reason: "  测试发放  ",
	})
	check(t, err)
	if first.Replayed || first.Entry.ID == 0 || first.Entry.Currency != WalletCurrencyCoins ||
		first.Entry.Direction != "income" || first.Entry.Delta != 500 || first.Entry.BalanceAfter != 500 ||
		first.Entry.Source != WalletSourceAdminGrant || first.Entry.Reason != "测试发放" ||
		first.Entry.Operator != "admin" || first.Entry.CreatedAt <= 0 ||
		first.Balances != (WalletBalances{Coins: 500, Vouchers: 0}) {
		t.Fatalf("first grant: %+v", first)
	}
	firstJSON, err := json.Marshal(first)
	check(t, err)
	if !strings.Contains(string(firstJSON), `"operator":"admin"`) {
		t.Fatalf("admin entry JSON missing operator: %s", firstJSON)
	}
	stored := walletEntries(t, db, owner)
	if len(stored) != 1 || stored[0].RequestKey == nil || *stored[0].RequestKey != "idem:grant-coins-1" || len(stored[0].RequestHash) != 64 {
		t.Fatalf("stored request key/hash: %+v", stored)
	}

	second, err := s.AdjustWallet(owner, "admin2", "grant-vouchers-1", WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "grant", Amount: 300, Reason: "点券发放",
	})
	check(t, err)
	if second.Replayed || second.Entry.Direction != "income" || second.Entry.Delta != 300 ||
		second.Entry.BalanceAfter != 300 || second.Entry.Source != WalletSourceAdminGrant ||
		second.Entry.Operator != "admin2" || second.Balances != (WalletBalances{Coins: 500, Vouchers: 300}) {
		t.Fatalf("voucher grant: %+v", second)
	}
	third, err := s.AdjustWallet(owner, "admin", "deduct-vouchers-1", WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "deduct", Amount: 100, Reason: "扣减点券",
	})
	check(t, err)
	if third.Entry.Direction != "expense" || third.Entry.Delta != -100 || third.Entry.BalanceAfter != 200 ||
		third.Entry.Source != WalletSourceAdminDeduct || third.Balances != (WalletBalances{Coins: 500, Vouchers: 200}) {
		t.Fatalf("voucher deduct: %+v", third)
	}
	fourth, err := s.AdjustWallet(owner, "admin", "deduct-coins-1", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 50, Reason: "扣减金币",
	})
	check(t, err)
	if fourth.Entry.Direction != "expense" || fourth.Entry.Delta != -50 || fourth.Entry.BalanceAfter != 450 ||
		fourth.Entry.Source != WalletSourceAdminDeduct || fourth.Balances != (WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("coin deduct: %+v", fourth)
	}

	replay, err := s.AdjustWallet(owner, "another-admin", "grant-coins-1", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 500, Reason: "测试发放",
	})
	check(t, err)
	if !replay.Replayed || replay.Entry.ID != first.Entry.ID || replay.Entry.Delta != 500 ||
		replay.Entry.BalanceAfter != 500 || replay.Entry.Operator != "admin" ||
		replay.Balances != (WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("replay result: %+v", replay)
	}
	if len(walletEntries(t, db, owner)) != 4 {
		t.Fatal("replay duplicated entry")
	}
	var account gameAccount
	check(t, db.First(&account, owner).Error)
	if account.Coins != 450 || account.Vouchers != 200 {
		t.Fatalf("replay changed balance: %+v", account)
	}
	for _, conflictInput := range []struct {
		owner uint64
		key   string
		input WalletAdjustment
	}{
		{owner, "grant-coins-1", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 600, Reason: "测试发放"}},
		{owner, "grant-coins-1", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 500, Reason: "不同原因"}},
		{owner, "grant-coins-1", WalletAdjustment{Currency: WalletCurrencyVouchers, Direction: "grant", Amount: 500, Reason: "测试发放"}},
		{other, "grant-coins-1", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 500, Reason: "测试发放"}},
	} {
		_, err := s.AdjustWallet(conflictInput.owner, "admin", conflictInput.key, conflictInput.input)
		wantError(t, err, ErrConflict)
	}
	if len(walletEntries(t, db, other)) != 0 || len(walletEntries(t, db, owner)) != 4 {
		t.Fatal("conflict wrote wallet entry")
	}

	_, err = s.AdjustWallet(owner, "admin", "over-deduct", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 451, Reason: "超额扣减",
	})
	wantError(t, err, ErrInsufficientBalance)
	_, err = s.AdjustWallet(owner, "admin", "over-voucher-deduct", WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "deduct", Amount: 201, Reason: "超额扣减",
	})
	wantError(t, err, ErrInsufficientBalance)
	check(t, db.First(&account, owner).Error)
	if account.Coins != 450 || account.Vouchers != 200 || len(walletEntries(t, db, owner)) != 4 {
		t.Fatal("insufficient deduct changed balance or ledger")
	}

	check(t, db.Model(&gameAccount{}).Where("id = ?", owner).Update("coins", walletMaxBalance-100).Error)
	_, err = s.AdjustWallet(owner, "admin", "overflow-grant", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 101, Reason: "超上限",
	})
	wantError(t, err, ErrWalletFull)
	check(t, db.First(&account, owner).Error)
	if account.Coins != walletMaxBalance-100 || len(walletEntries(t, db, owner)) != 4 {
		t.Fatal("wallet full grant changed balance or ledger")
	}
	atLimit, err := s.AdjustWallet(owner, "admin", "at-limit-grant", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "到上限",
	})
	check(t, err)
	if atLimit.Entry.BalanceAfter != walletMaxBalance || atLimit.Balances.Coins != walletMaxBalance {
		t.Fatalf("boundary grant: %+v", atLimit)
	}
	_, err = s.AdjustWallet(owner, "admin", "over-limit-grant", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "超上限",
	})
	wantError(t, err, ErrWalletFull)
	if len(walletEntries(t, db, owner)) != 5 {
		t.Fatal("wallet full boundary wrote unexpected entry")
	}

	fresh := register(t, s, "wallet-adjust-validation")
	badInputs := []WalletAdjustment{
		{Currency: "", Direction: "grant", Amount: 1, Reason: "ok"},
		{Currency: "gold", Direction: "grant", Amount: 1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "add", Amount: 1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "", Amount: 1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 0, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: -1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: walletMaxAmount + 1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "deduct", Amount: walletMaxAmount + 1, Reason: "ok"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: ""},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "   "},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "bad\x00reason"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "bad\nreason"},
		{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: strings.Repeat("测", 101)},
	}
	for i, input := range badInputs {
		_, err := s.AdjustWallet(fresh, "admin", fmt.Sprintf("bad-input-%d", i), input)
		wantError(t, err, ErrInvalid)
	}
	validKey := WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "ok"}
	for _, bad := range []struct {
		operator string
		key      string
	}{
		{"", "bad-op-a"}, {"   ", "bad-op-b"},
		{"admin", ""}, {"admin", "   "}, {"admin", strings.Repeat("k", 129)},
	} {
		_, err := s.AdjustWallet(fresh, bad.operator, bad.key, validKey)
		wantError(t, err, ErrInvalid)
	}
	if len(walletEntries(t, db, fresh)) != 0 {
		t.Fatal("invalid adjustment wrote entries")
	}

	longReason := strings.Repeat("测", 100)
	accepted, err := s.AdjustWallet(fresh, "admin", strings.Repeat("k", 128), WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "grant", Amount: 2, Reason: longReason,
	})
	check(t, err)
	if accepted.Entry.Reason != longReason || accepted.Balances.Vouchers != 2 {
		t.Fatalf("valid boundaries rejected or trimmed: %+v", accepted)
	}
	maxAccepted, err := s.AdjustWallet(fresh, "admin", "max-amount", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: walletMaxAmount, Reason: "最大单笔",
	})
	check(t, err)
	if maxAccepted.Entry.Delta != walletMaxAmount || maxAccepted.Balances.Coins != walletMaxAmount {
		t.Fatalf("max amount adjustment: %+v", maxAccepted)
	}

	_, err = s.AdjustWallet(999999, "admin", "unknown-owner", validKey)
	wantError(t, err, ErrNotFound)
	_, err = s.AdjustWallet(0, "admin", "zero-owner", validKey)
	wantError(t, err, ErrNotFound)
	bot := gameAccount{Username: "wallet-adjust-bot", PasswordHash: "x", Manager: "m", Club: "c", Coins: 10, Vouchers: 5, IsBot: true}
	check(t, db.Create(&bot).Error)
	_, err = s.AdjustWallet(bot.ID, "admin", "bot-owner", validKey)
	wantError(t, err, ErrNotFound)
	var botAfter gameAccount
	check(t, db.First(&botAfter, bot.ID).Error)
	if botAfter.Coins != 10 || botAfter.Vouchers != 5 || len(walletEntries(t, db, bot.ID)) != 0 {
		t.Fatal("bot adjustment changed balance or ledger")
	}
}

func TestWalletConcurrentAdjustmentsReconcile(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, false)
	owner := register(t, s, "wallet-concurrent")
	initial, err := s.AdjustWallet(owner, "admin", "phase-init", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "期初",
	})
	check(t, err)
	if initial.Balances.Coins != 100 {
		t.Fatalf("initial balance: %+v", initial.Balances)
	}

	type op struct {
		key       string
		direction string
		amount    int64
	}
	firstPhase := make([]op, 0, 14)
	for i := range 10 {
		firstPhase = append(firstPhase, op{fmt.Sprintf("phase-a-grant-%d", i), "grant", 7})
	}
	for i := range 4 {
		firstPhase = append(firstPhase, op{fmt.Sprintf("phase-a-deduct-%d", i), "deduct", 5})
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, len(firstPhase))
	for _, item := range firstPhase {
		item := item
		wg.Go(func() {
			<-start
			res, err := s.AdjustWallet(owner, "ops", item.key, WalletAdjustment{
				Currency: WalletCurrencyCoins, Direction: item.direction, Amount: item.amount, Reason: "并发测试",
			})
			if err != nil {
				errs <- fmt.Errorf("%s: %w", item.key, err)
				return
			}
			if res.Replayed {
				errs <- fmt.Errorf("%s replayed unexpectedly", item.key)
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	const sameWorkers = 8
	sameResults := make(chan WalletAdjustResult, sameWorkers)
	sameErrs := make(chan error, sameWorkers)
	start = make(chan struct{})
	for range sameWorkers {
		wg.Go(func() {
			<-start
			res, err := s.AdjustWallet(owner, "ops", "phase-b-same-key", WalletAdjustment{
				Currency: WalletCurrencyCoins, Direction: "grant", Amount: 11, Reason: "同键并发",
			})
			if err != nil {
				sameErrs <- err
				return
			}
			sameResults <- res
		})
	}
	close(start)
	wg.Wait()
	close(sameResults)
	close(sameErrs)
	for err := range sameErrs {
		check(t, err)
	}
	replayedCount, originalCount := 0, 0
	var sameID uint64
	for res := range sameResults {
		if res.Replayed {
			replayedCount++
		} else {
			originalCount++
		}
		if sameID == 0 {
			sameID = res.Entry.ID
		}
		if res.Entry.ID != sameID || res.Entry.Delta != 11 {
			t.Fatalf("same-key concurrent entry mismatch: %+v", res.Entry)
		}
	}
	if originalCount != 1 || replayedCount != sameWorkers-1 {
		t.Fatalf("same-key concurrent replay counts: original=%d replayed=%d", originalCount, replayedCount)
	}

	const deductWorkers = 6
	deductErrs := make(chan error, deductWorkers)
	start = make(chan struct{})
	for i := range deductWorkers {
		i := i
		wg.Go(func() {
			<-start
			_, err := s.AdjustWallet(owner, "ops", fmt.Sprintf("phase-c-deduct-%d", i), WalletAdjustment{
				Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 40, Reason: "并发扣减",
			})
			deductErrs <- err
		})
	}
	close(start)
	wg.Wait()
	close(deductErrs)
	successes, insufficient := 0, 0
	for err := range deductErrs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrInsufficientBalance):
			insufficient++
		default:
			t.Fatal(err)
		}
	}
	if successes != 4 || insufficient != 2 {
		t.Fatalf("concurrent deduct outcomes: success=%d insufficient=%d", successes, insufficient)
	}

	entries := walletEntries(t, db, owner)
	if len(entries) != 20 {
		t.Fatalf("want 20 ledger entries, got %d", len(entries))
	}
	var running int64
	for _, e := range entries {
		if e.Currency != WalletCurrencyCoins || e.Delta == 0 {
			t.Fatalf("invalid concurrent entry: %+v", e)
		}
		running += e.Delta
		if e.BalanceAfter != running {
			t.Fatalf("ledger not reconciled at id %d: delta=%d balance_after=%d running=%d", e.ID, e.Delta, e.BalanceAfter, running)
		}
		if e.BalanceAfter < 0 || e.BalanceAfter > walletMaxBalance {
			t.Fatalf("out-of-range balance after: %+v", e)
		}
	}
	if running != 1 {
		t.Fatalf("final ledger balance=%d, want 1", running)
	}
	x := snapshot(t, s, owner)
	if x.Wallet.Coins != 1 || x.Wallet.Vouchers != 0 {
		t.Fatalf("final snapshot wallet: %+v", x.Wallet)
	}
}

func TestWalletQueriesAndAdminLedger(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := register(t, s, "wallet-query")
	other := register(t, s, "wallet-query-other")
	empty := register(t, s, "wallet-query-empty")
	var coinGrant, coinDeduct, coinGrant2, voucherGrant, voucherDeduct WalletAdjustResult
	for _, step := range []struct {
		key    string
		input  WalletAdjustment
		target *WalletAdjustResult
	}{
		{"q-coin-grant", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "金币收入"}, &coinGrant},
		{"q-coin-deduct", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 30, Reason: "金币支出"}, &coinDeduct},
		{"q-coin-grant2", WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 50, Reason: "金币再收入"}, &coinGrant2},
		{"q-voucher-grant", WalletAdjustment{Currency: WalletCurrencyVouchers, Direction: "grant", Amount: 20, Reason: "点券收入"}, &voucherGrant},
		{"q-voucher-deduct", WalletAdjustment{Currency: WalletCurrencyVouchers, Direction: "deduct", Amount: 5, Reason: "点券支出"}, &voucherDeduct},
	} {
		res, err := s.AdjustWallet(owner, "root", step.key, step.input)
		check(t, err)
		*step.target = res
	}
	_, err := s.AdjustWallet(other, "root", "q-other", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 999, Reason: "其他账号",
	})
	check(t, err)

	page, err := s.Wallet(owner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if page.Balances != (WalletBalances{Coins: 120, Vouchers: 15}) || page.Currency != WalletCurrencyCoins ||
		page.Type != "all" || page.Page != 1 || page.PageSize != 10 || page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("player wallet page: %+v", page)
	}
	if page.Items[0].ID != coinGrant2.Entry.ID || page.Items[1].ID != coinDeduct.Entry.ID || page.Items[2].ID != coinGrant.Entry.ID {
		t.Fatalf("player wallet order: %+v", page.Items)
	}
	for _, item := range page.Items {
		if item.Operator != "" || item.Currency != WalletCurrencyCoins {
			t.Fatalf("player wallet item leaked operator or currency: %+v", item)
		}
	}
	if page.Items[0].Direction != "income" || page.Items[1].Direction != "expense" || page.Items[1].Delta != -30 || page.Items[1].BalanceAfter != 70 {
		t.Fatalf("player wallet item fields: %+v", page.Items)
	}
	walletJSON, err := json.Marshal(page)
	check(t, err)
	if strings.Contains(string(walletJSON), `"operator"`) || strings.Contains(string(walletJSON), "root") {
		t.Fatalf("player wallet JSON leaked operator: %s", walletJSON)
	}

	income, err := s.Wallet(owner, WalletCurrencyCoins, "income", 1, 1)
	check(t, err)
	if income.Total != 2 || len(income.Items) != 1 || income.Items[0].ID != coinGrant2.Entry.ID {
		t.Fatalf("income filter page1: %+v", income)
	}
	income2, err := s.Wallet(owner, WalletCurrencyCoins, "income", 2, 1)
	check(t, err)
	if income2.Total != 2 || len(income2.Items) != 1 || income2.Items[0].ID != coinGrant.Entry.ID {
		t.Fatalf("income filter page2: %+v", income2)
	}
	expense, err := s.Wallet(owner, WalletCurrencyCoins, "expense", 1, 10)
	check(t, err)
	if expense.Total != 1 || len(expense.Items) != 1 || expense.Items[0].ID != coinDeduct.Entry.ID {
		t.Fatalf("expense filter: %+v", expense)
	}
	vouchers, err := s.Wallet(owner, WalletCurrencyVouchers, "all", 1, 10)
	check(t, err)
	if vouchers.Total != 2 || len(vouchers.Items) != 2 || vouchers.Items[0].ID != voucherDeduct.Entry.ID || vouchers.Items[1].ID != voucherGrant.Entry.ID {
		t.Fatalf("voucher wallet: %+v", vouchers)
	}
	otherPage, err := s.Wallet(other, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if otherPage.Total != 1 || len(otherPage.Items) != 1 || otherPage.Items[0].Delta != 999 || otherPage.Balances.Coins != 999 {
		t.Fatalf("other account wallet: %+v", otherPage)
	}
	emptyPage, err := s.Wallet(empty, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if emptyPage.Total != 0 || emptyPage.Items == nil || len(emptyPage.Items) != 0 || emptyPage.Balances != (WalletBalances{}) {
		t.Fatalf("empty wallet: %+v", emptyPage)
	}
	emptyJSON, err := json.Marshal(emptyPage)
	check(t, err)
	if !strings.Contains(string(emptyJSON), `"items":[]`) {
		t.Fatalf("empty wallet items must encode as []: %s", emptyJSON)
	}

	for _, bad := range []struct {
		owner    uint64
		currency string
		filter   string
		page     int
		size     int
		want     error
	}{
		{0, WalletCurrencyCoins, "all", 1, 10, ErrInvalid},
		{owner, "", "all", 1, 10, ErrInvalid},
		{owner, "gold", "all", 1, 10, ErrInvalid},
		{owner, WalletCurrencyCoins, "", 1, 10, ErrInvalid},
		{owner, WalletCurrencyCoins, "bonus", 1, 10, ErrInvalid},
		{owner, WalletCurrencyCoins, "all", 0, 10, ErrInvalid},
		{owner, WalletCurrencyCoins, "all", 1, 0, ErrInvalid},
		{owner, WalletCurrencyCoins, "all", 1, 51, ErrInvalid},
		{999999, WalletCurrencyCoins, "all", 1, 10, ErrNotFound},
	} {
		_, err := s.Wallet(bad.owner, bad.currency, bad.filter, bad.page, bad.size)
		wantError(t, err, bad.want)
	}

	ledger, err := s.AdminWalletLedger(owner, WalletCurrencyCoins, "all", 1, 2)
	check(t, err)
	if ledger.Account.ID != owner || ledger.Account.Username != "wallet-query" || ledger.Account.Manager != "manager" || ledger.Account.Club != "club" ||
		ledger.Balances != (WalletBalances{Coins: 120, Vouchers: 15}) || ledger.Currency != WalletCurrencyCoins ||
		ledger.Type != "all" || ledger.Page != 1 || ledger.PageSize != 2 || ledger.Total != 3 || len(ledger.Items) != 2 {
		t.Fatalf("admin wallet ledger: %+v", ledger)
	}
	if ledger.Items[0].ID != coinGrant2.Entry.ID || ledger.Items[0].Operator != "root" ||
		ledger.Items[1].ID != coinDeduct.Entry.ID || ledger.Items[1].Operator != "root" {
		t.Fatalf("admin ledger order/operator: %+v", ledger.Items)
	}
	ledgerJSON, err := json.Marshal(ledger)
	check(t, err)
	if !strings.Contains(string(ledgerJSON), `"operator":"root"`) {
		t.Fatalf("admin ledger JSON missing operator: %s", ledgerJSON)
	}
	for _, secret := range []string{"password", "hash", "is_bot"} {
		if strings.Contains(string(ledgerJSON), secret) {
			t.Fatalf("admin ledger leaked %q: %s", secret, ledgerJSON)
		}
	}
	ledger2, err := s.AdminWalletLedger(owner, WalletCurrencyCoins, "all", 2, 2)
	check(t, err)
	if ledger2.Total != 3 || len(ledger2.Items) != 1 || ledger2.Items[0].ID != coinGrant.Entry.ID {
		t.Fatalf("admin ledger page2: %+v", ledger2)
	}
	ledgerExpense, err := s.AdminWalletLedger(owner, WalletCurrencyCoins, "expense", 1, 10)
	check(t, err)
	if ledgerExpense.Total != 1 || len(ledgerExpense.Items) != 1 || ledgerExpense.Items[0].ID != coinDeduct.Entry.ID {
		t.Fatalf("admin ledger expense filter: %+v", ledgerExpense)
	}
	ledgerVoucher, err := s.AdminWalletLedger(owner, WalletCurrencyVouchers, "income", 1, 10)
	check(t, err)
	if ledgerVoucher.Total != 1 || len(ledgerVoucher.Items) != 1 || ledgerVoucher.Items[0].ID != voucherGrant.Entry.ID {
		t.Fatalf("admin voucher ledger: %+v", ledgerVoucher)
	}
	emptyLedger, err := s.AdminWalletLedger(empty, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if emptyLedger.Total != 0 || emptyLedger.Items == nil || len(emptyLedger.Items) != 0 {
		t.Fatalf("empty admin ledger: %+v", emptyLedger)
	}

	bot := gameAccount{Username: "wallet-query-bot", PasswordHash: "x", Manager: "m", Club: "c", Coins: 50, Vouchers: 60, IsBot: true}
	check(t, db.Create(&bot).Error)
	_, err = s.AdminWalletLedger(999999, WalletCurrencyCoins, "all", 1, 10)
	wantError(t, err, ErrNotFound)
	_, err = s.AdminWalletLedger(0, WalletCurrencyCoins, "all", 1, 10)
	wantError(t, err, ErrNotFound)
	_, err = s.AdminWalletLedger(bot.ID, WalletCurrencyCoins, "all", 1, 10)
	wantError(t, err, ErrNotFound)
	for _, bad := range []struct {
		currency string
		filter   string
		page     int
		size     int
	}{
		{"", "all", 1, 10}, {"gold", "all", 1, 10}, {WalletCurrencyCoins, "bonus", 1, 10},
		{WalletCurrencyCoins, "all", 0, 10}, {WalletCurrencyCoins, "all", 1, 0}, {WalletCurrencyCoins, "all", 1, 51},
	} {
		_, err := s.AdminWalletLedger(owner, bad.currency, bad.filter, bad.page, bad.size)
		wantError(t, err, ErrInvalid)
	}
}

func TestWalletRequestKeyBinaryCaseAndOperatorMapping(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := register(t, s, "wallet-key-case")
	upper, err := s.AdjustWallet(owner, "admin", "Key-Case-Test", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 10, Reason: "大小写",
	})
	check(t, err)
	lower, err := s.AdjustWallet(owner, "admin", "key-case-test", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 10, Reason: "大小写",
	})
	check(t, err)
	if upper.Replayed || lower.Replayed || upper.Entry.ID == lower.Entry.ID || len(walletEntries(t, db, owner)) != 2 {
		t.Fatalf("request_key must compare binary across dialects: upper=%+v lower=%+v", upper, lower)
	}
	replay, err := s.AdjustWallet(owner, "admin", "Key-Case-Test", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 10, Reason: "大小写",
	})
	check(t, err)
	if !replay.Replayed || replay.Entry.ID != upper.Entry.ID {
		t.Fatalf("case-sensitive replay failed: %+v", replay)
	}
	numeric, err := s.AdjustWallet(owner, "admin", "12345", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "数字键",
	})
	check(t, err)
	numericReplay, err := s.AdjustWallet(owner, "admin", "12345", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "数字键",
	})
	check(t, err)
	if numeric.Replayed || !numericReplay.Replayed || numericReplay.Entry.ID != numeric.Entry.ID {
		t.Fatalf("numeric request_key replay failed: first=%+v replay=%+v", numeric, numericReplay)
	}

	demo, demoOwner, x := demoAccount(t)
	card := x.Cards[0]
	_, err = demo.Apply(demoOwner, "wallet-player-operator", Action{Kind: "dismantle", CardID: card.ID, ExpectedLevel: card.Level})
	check(t, err)
	playerPage, err := demo.Wallet(demoOwner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(playerPage.Items) != 1 || playerPage.Items[0].Operator != "" {
		t.Fatalf("player wallet leaked operator: %+v", playerPage.Items)
	}
	adminPage, err := demo.AdminWalletLedger(demoOwner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(adminPage.Items) != 1 || adminPage.Items[0].Operator != "player" {
		t.Fatalf("admin dismantle operator mapping: %+v", adminPage.Items)
	}
	adminJSON, err := json.Marshal(adminPage)
	check(t, err)
	if !strings.Contains(string(adminJSON), `"operator":"player"`) {
		t.Fatalf("admin ledger missing player operator: %s", adminJSON)
	}
	playerJSON, err := json.Marshal(playerPage)
	check(t, err)
	if strings.Contains(string(playerJSON), `"operator"`) {
		t.Fatalf("player ledger JSON leaked operator: %s", playerJSON)
	}
}

func TestWalletRequestKeyNumericPairsSameAccount(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := register(t, s, "wallet-key-numeric")
	pairs := [][2]string{{"00123", "123"}, {"1e3", "1000"}, {"1.0", "1"}}
	expectedKeys := map[string]bool{}
	ids := map[uint64]bool{}
	for _, pair := range pairs {
		for i, key := range pair {
			amount := int64(i + 1)
			input := WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: amount, Reason: "数字键"}
			result, err := s.AdjustWallet(owner, "admin", key, input)
			check(t, err)
			if result.Replayed || ids[result.Entry.ID] {
				t.Fatalf("numeric-like key %q collided or replayed: %+v", key, result)
			}
			ids[result.Entry.ID] = true
			expectedKeys["idem:"+key] = true
			replay, err := s.AdjustWallet(owner, "admin", key, input)
			check(t, err)
			if !replay.Replayed || replay.Entry.ID != result.Entry.ID || replay.Entry.Delta != amount {
				t.Fatalf("numeric-like key %q replay failed: first=%+v replay=%+v", key, result, replay)
			}
		}
	}
	entries := walletEntries(t, db, owner)
	if len(entries) != len(expectedKeys) {
		t.Fatalf("want %d distinct entries, got %d", len(expectedKeys), len(entries))
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.RequestKey == nil {
			t.Fatal("missing stored request key")
		}
		stored := *entry.RequestKey
		if !strings.HasPrefix(stored, "idem:") || !expectedKeys[stored] || seen[stored] {
			t.Fatalf("unexpected stored request key %q", stored)
		}
		seen[stored] = true
	}
}

func TestWalletRequestKeyNumericPairsCrossAccount(t *testing.T) {
	db := database(t)
	s := New(db, false)
	first := register(t, s, "wallet-key-cross-first")
	second := register(t, s, "wallet-key-cross-second")
	firstKeys := []string{"00123", "1e3", "1.0"}
	secondKeys := []string{"123", "1000", "1"}
	ids := map[uint64]bool{}
	for i := range firstKeys {
		a, err := s.AdjustWallet(first, "admin", firstKeys[i], WalletAdjustment{
			Currency: WalletCurrencyCoins, Direction: "grant", Amount: int64(i + 1), Reason: "跨账号键",
		})
		check(t, err)
		b, err := s.AdjustWallet(second, "admin", secondKeys[i], WalletAdjustment{
			Currency: WalletCurrencyCoins, Direction: "grant", Amount: int64(i + 10), Reason: "跨账号键",
		})
		check(t, err)
		if a.Replayed || b.Replayed || a.Entry.ID == b.Entry.ID || ids[a.Entry.ID] || ids[b.Entry.ID] {
			t.Fatalf("cross-account distinct encoded keys collided: %q=%+v %q=%+v", firstKeys[i], a, secondKeys[i], b)
		}
		ids[a.Entry.ID], ids[b.Entry.ID] = true, true
	}
	firstEntries, secondEntries := walletEntries(t, db, first), walletEntries(t, db, second)
	if len(firstEntries) != 3 || len(secondEntries) != 3 {
		t.Fatalf("entry counts: %d/%d", len(firstEntries), len(secondEntries))
	}
	for i, entry := range firstEntries {
		if entry.RequestKey == nil || *entry.RequestKey != "idem:"+firstKeys[i] {
			t.Fatalf("first account stored key: %+v", entry)
		}
	}
	for i, entry := range secondEntries {
		if entry.RequestKey == nil || *entry.RequestKey != "idem:"+secondKeys[i] {
			t.Fatalf("second account stored key: %+v", entry)
		}
	}
}

func TestWalletRequestKeyUTF8LengthBoundary(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := register(t, s, "wallet-key-utf8-length")
	key128 := strings.Repeat("测", 42) + "ab"
	if len(key128) != 128 {
		t.Fatalf("fixture key bytes=%d", len(key128))
	}
	input := WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "长度边界"}
	first, err := s.AdjustWallet(owner, "admin", key128, input)
	check(t, err)
	if first.Replayed {
		t.Fatal("first 128-byte key adjustment replayed")
	}
	stored := "idem:" + key128
	if len(stored) != 133 {
		t.Fatalf("encoded key bytes=%d, want 133", len(stored))
	}
	entries := walletEntries(t, db, owner)
	if len(entries) != 1 || entries[0].RequestKey == nil || *entries[0].RequestKey != stored {
		t.Fatalf("stored 128-byte UTF-8 key: %+v", entries)
	}
	replay, err := s.AdjustWallet(owner, "admin", key128, input)
	check(t, err)
	if !replay.Replayed || replay.Entry.ID != first.Entry.ID {
		t.Fatalf("128-byte key replay: %+v", replay)
	}
	tooLong := strings.Repeat("测", 43)
	if len(tooLong) != 129 {
		t.Fatalf("fixture tooLong bytes=%d", len(tooLong))
	}
	_, err = s.AdjustWallet(owner, "admin", tooLong, input)
	wantError(t, err, ErrInvalid)
}

func TestWalletReplayAdjustmentDirect(t *testing.T) {
	db := database(t)
	s := New(db, false)
	owner := gameAccount{Username: "replay-direct", PasswordHash: "hash", Manager: "m", Club: "c"}
	check(t, db.Create(&owner).Error)
	input := WalletAdjustment{Currency: WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "直接重放"}
	first, err := s.AdjustWallet(owner.ID, "admin", "direct-replay", input)
	check(t, err)
	_, err = s.AdjustWallet(owner.ID, "admin", "direct-replay-extra", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 30, Reason: "后续变动",
	})
	check(t, err)
	hash := walletAdjustmentHash(owner.ID, input.Currency, input.Direction, input.Amount, strings.TrimSpace(input.Reason))
	replay, err := s.replayWalletAdjustment(owner.ID, "direct-replay", hash)
	check(t, err)
	if !replay.Replayed || replay.Entry.ID != first.Entry.ID || replay.Entry.Delta != 100 ||
		replay.Balances.Coins != 70 {
		t.Fatalf("direct replay: %+v", replay)
	}

	other := gameAccount{Username: "replay-direct-other", PasswordHash: "hash", Manager: "m", Club: "c"}
	check(t, db.Create(&other).Error)
	_, err = s.replayWalletAdjustment(other.ID, "direct-replay", hash)
	wantError(t, err, ErrConflict)
	_, err = s.replayWalletAdjustment(owner.ID, "direct-replay",
		walletAdjustmentHash(owner.ID, input.Currency, input.Direction, input.Amount+1, strings.TrimSpace(input.Reason)))
	wantError(t, err, ErrConflict)

	orphan := gameAccount{Username: "replay-direct-orphan", PasswordHash: "hash", Manager: "m", Club: "c"}
	check(t, db.Create(&orphan).Error)
	_, err = s.AdjustWallet(orphan.ID, "admin", "orphan-replay-key", input)
	check(t, err)
	orphanHash := walletAdjustmentHash(orphan.ID, input.Currency, input.Direction, input.Amount, strings.TrimSpace(input.Reason))
	check(t, db.Delete(&gameAccount{}, orphan.ID).Error)
	_, err = s.replayWalletAdjustment(orphan.ID, "orphan-replay-key", orphanHash)
	wantError(t, err, ErrNotFound)
}

func TestWalletMarkedUnifiedMissingSchemaRepairsOnMigrate(t *testing.T) {
	db := database(t)
	check(t, db.Migrator().DropTable(&gameWalletEntry{}))
	check(t, db.Exec(`ALTER TABLE game_accounts DROP COLUMN vouchers`).Error)
	check(t, db.Exec(`INSERT INTO game_accounts(id,is_bot,username,password_hash,manager,club,coins,films) VALUES(1,0,'marked-legacy','hash','m','c',500,3)`).Error)
	if db.Migrator().HasTable(&gameWalletEntry{}) || db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("fixture should be missing wallet schema")
	}
	check(t, Migrate(db))
	if !db.Migrator().HasTable(&gameWalletEntry{}) || !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		t.Fatal("normal Migrate did not repair marked-unified wallet schema")
	}
	var account gameAccount
	check(t, db.First(&account, 1).Error)
	if account.Coins != 500 || account.Films != 3 || account.Vouchers != 0 {
		t.Fatalf("repaired account: %+v", account)
	}
	entries := walletEntries(t, db, 1)
	if len(entries) != 1 || entries[0].Currency != WalletCurrencyCoins || entries[0].Delta != 500 ||
		entries[0].BalanceAfter != 500 || entries[0].Source != WalletSourceOpening ||
		entries[0].RequestKey == nil || *entries[0].RequestKey != "idem:opening:1:coins" {
		t.Fatalf("repaired opening entries: %+v", entries)
	}
	check(t, Migrate(db))
	if len(walletEntries(t, db, 1)) != 1 {
		t.Fatal("repeated Migrate duplicated repaired opening entry")
	}
	check(t, db.First(&account, 1).Error)
	if account.Coins != 500 || account.Films != 3 || account.Vouchers != 0 {
		t.Fatalf("repeated Migrate changed repaired account: %+v", account)
	}
}

func TestWalletBackfillBothCurrenciesAndExistingEntry(t *testing.T) {
	db := database(t)
	both := gameAccount{Username: "backfill-both", PasswordHash: "hash", Manager: "m", Club: "c", Coins: 300, Vouchers: 200}
	check(t, db.Create(&both).Error)
	existing := gameAccount{Username: "backfill-existing", PasswordHash: "hash", Manager: "m", Club: "c", Coins: 50, Vouchers: 60}
	check(t, db.Create(&existing).Error)
	s := New(db, false)
	_, err := s.AdjustWallet(existing.ID, "admin", "backfill-existing-seed", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 1, Reason: "已有流水",
	})
	check(t, err)

	check(t, Migrate(db))
	bothEntries := walletEntries(t, db, both.ID)
	if len(bothEntries) != 2 {
		t.Fatalf("want coins and vouchers openings, got %+v", bothEntries)
	}
	byCurrency := map[string]gameWalletEntry{}
	for _, entry := range bothEntries {
		byCurrency[entry.Currency] = entry
	}
	for _, want := range []struct {
		currency string
		amount   int64
		key      string
	}{
		{WalletCurrencyCoins, 300, fmt.Sprintf("idem:opening:%d:coins", both.ID)},
		{WalletCurrencyVouchers, 200, fmt.Sprintf("idem:opening:%d:vouchers", both.ID)},
	} {
		entry, ok := byCurrency[want.currency]
		if !ok || entry.Delta != want.amount || entry.BalanceAfter != want.amount ||
			entry.Source != WalletSourceOpening || entry.Operator != "system" ||
			entry.RequestKey == nil || *entry.RequestKey != want.key || entry.CreatedAt <= 0 {
			t.Fatalf("opening %s: %+v", want.currency, entry)
		}
	}
	existingEntries := walletEntries(t, db, existing.ID)
	if len(existingEntries) != 1 || existingEntries[0].Source != WalletSourceAdminGrant {
		t.Fatalf("existing ledger should suppress both openings: %+v", existingEntries)
	}
	check(t, Migrate(db))
	if len(walletEntries(t, db, both.ID)) != 2 || len(walletEntries(t, db, existing.ID)) != 1 {
		t.Fatal("repeated Migrate changed backfilled openings")
	}
}

func TestWalletAdjustPreservesOtherAssets(t *testing.T) {
	s, owner, x := demoAccount(t)
	state, err := s.Lineup(owner)
	check(t, err)
	slots := make([]uint64, len(state.Slots))
	copy(slots, state.Slots[:])
	score, err := s.SaveLineup(owner, LineupInput{
		FormationID: state.FormationID, Revision: state.Revision, Slots: slots, Fingerprint: state.Fingerprint,
	})
	check(t, err)
	if score <= 0 || len(snapshot(t, s, owner).Players) != len(x.Players) {
		t.Fatalf("failed to create nonempty lineup for asset test: score=%d", score)
	}
	before := snapshot(t, s, owner)
	beforeRows := walletAssetRows(t, s.db)
	_, err = s.AdjustWallet(owner, "admin", "assets-grant-coins", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 123, Reason: "资产测试",
	})
	check(t, err)
	_, err = s.AdjustWallet(owner, "admin", "assets-deduct-coins", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "deduct", Amount: 23, Reason: "资产测试",
	})
	check(t, err)
	_, err = s.AdjustWallet(owner, "admin", "assets-grant-vouchers", WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "grant", Amount: 45, Reason: "资产测试",
	})
	check(t, err)
	_, err = s.AdjustWallet(owner, "admin", "assets-deduct-vouchers", WalletAdjustment{
		Currency: WalletCurrencyVouchers, Direction: "deduct", Amount: 5, Reason: "资产测试",
	})
	check(t, err)
	after := snapshot(t, s, owner)
	if after.Wallet.Coins != 100 || after.Wallet.Vouchers != 40 || after.Wallet.Films != before.Wallet.Films {
		t.Fatalf("unexpected adjusted wallet: before=%+v after=%+v", before.Wallet, after.Wallet)
	}
	after.Wallet.Coins = before.Wallet.Coins
	after.Wallet.Vouchers = before.Wallet.Vouchers
	before.UnreadMessages += 4 // One notification for each committed adjustment.
	if !reflect.DeepEqual(before, after) {
		t.Fatal("AdjustWallet changed non-wallet snapshot assets")
	}
	afterRows := walletAssetRows(t, s.db)
	if !reflect.DeepEqual(beforeRows, afterRows) {
		t.Fatal("AdjustWallet changed raw player/card/gear/lineup/formation/log rows")
	}
}

func TestWalletMigrateBackfillTransactionRollsBack(t *testing.T) {
	db := database(t)
	owner := gameAccount{Username: "wallet-backfill-tx", PasswordHash: "hash", Manager: "m", Club: "c", Coins: 11, Vouchers: 22}
	check(t, db.Create(&owner).Error)
	if len(walletEntries(t, db, owner.ID)) != 0 {
		t.Fatal("unexpected pre-existing entries")
	}
	check(t, db.Callback().Create().Before("gorm:create").Register("wallet-backfill-fail", func(tx *gorm.DB) {
		if tx.Statement.Table == "game_wallet_entries" {
			if entry, ok := tx.Statement.Dest.(*gameWalletEntry); ok && entry.Currency == WalletCurrencyVouchers {
				tx.AddError(errors.New("injected second opening failure"))
			}
		}
	}))
	// Force the non-SQLite migration branch (MySQL wraps opening backfill in a
	// transaction while SQLite relies on its outer catalog write transaction).
	db.Dialector = nonSQLitePreviewDialect{db.Dialector}
	err := migrateWallet(db)
	if err == nil || !strings.Contains(err.Error(), "injected second opening failure") {
		t.Fatalf("expected injected opening failure, got %v", err)
	}
	if entries := walletEntries(t, db, owner.ID); len(entries) != 0 {
		t.Fatalf("partial multi-currency opening survived rollback: %+v", entries)
	}
}

func TestWalletDismantleAndOtherActions(t *testing.T) {
	s, owner, x := demoAccount(t)
	card := x.Cards[0]
	before := snapshot(t, s, owner)
	action := Action{Kind: "dismantle", CardID: card.ID, ExpectedLevel: card.Level}
	result, err := s.Apply(owner, "wallet-dismantle-1", action)
	check(t, err)
	if result.CoinsGained != dismantlePerLevel*int64(card.Level) {
		t.Fatalf("dismantle result: %+v", result)
	}
	after := snapshot(t, s, owner)
	if after.Wallet.Coins != before.Wallet.Coins+result.CoinsGained || after.Wallet.Vouchers != before.Wallet.Vouchers {
		t.Fatalf("dismantle wallet: before=%+v after=%+v", before.Wallet, after.Wallet)
	}
	entries := walletEntries(t, s.db, owner)
	if len(entries) != 1 {
		t.Fatalf("want one dismantle entry, got %d", len(entries))
	}
	entry := entries[0]
	if entry.Currency != WalletCurrencyCoins || entry.Delta != result.CoinsGained ||
		entry.BalanceAfter != after.Wallet.Coins || entry.Source != WalletSourceDismantle ||
		entry.Reason != fmt.Sprintf("分解球员卡 #%d", card.ID) || entry.Operator != "" ||
		entry.CreatedAt <= 0 || entry.RequestKey != nil || entry.RequestHash != "" {
		t.Fatalf("unexpected dismantle entry: %+v", entry)
	}
	playerWallet, err := s.Wallet(owner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(playerWallet.Items) != 1 || playerWallet.Items[0].Operator != "" {
		t.Fatalf("player dismantle wallet leaked operator: %+v", playerWallet.Items)
	}
	adminWallet, err := s.AdminWalletLedger(owner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(adminWallet.Items) != 1 || adminWallet.Items[0].Operator != "player" {
		t.Fatalf("admin dismantle operator should map to player: %+v", adminWallet.Items)
	}

	replay, err := New(s.db, false).Apply(owner, "wallet-dismantle-1", action)
	check(t, err)
	if replay != result || len(walletEntries(t, s.db, owner)) != 1 || snapshot(t, s, owner).Wallet.Coins != after.Wallet.Coins {
		t.Fatal("dismantle replay duplicated wallet entry or balance")
	}
	var logCount int64
	check(t, s.db.Model(&gameLog{}).Count(&logCount).Error)
	replayEntries := len(walletEntries(t, s.db, owner))
	failedCard := x.Cards[1]
	_, err = s.Apply(owner, "wallet-dismantle-bad-level", Action{Kind: "dismantle", CardID: failedCard.ID, ExpectedLevel: failedCard.Level + 1})
	wantError(t, err, ErrConflict)
	check(t, s.db.Model(&gameCard{}).Where("id = ?", failedCard.ID).Update("locked", true).Error)
	_, err = s.Apply(owner, "wallet-dismantle-locked", Action{Kind: "dismantle", CardID: failedCard.ID, ExpectedLevel: failedCard.Level})
	wantError(t, err, ErrInvalid)
	if len(walletEntries(t, s.db, owner)) != replayEntries || snapshot(t, s, owner).Wallet.Coins != after.Wallet.Coins {
		t.Fatal("failed dismantle wrote wallet entry")
	}

	fullCard := x.Cards[2]
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", owner).Update("coins", walletMaxBalance-dismantlePerLevel+1).Error)
	_, err = s.Apply(owner, "wallet-dismantle-full", Action{Kind: "dismantle", CardID: fullCard.ID, ExpectedLevel: fullCard.Level})
	wantError(t, err, ErrWalletFull)
	var cardCount int64
	check(t, s.db.Model(&gameCard{}).Where("id = ?", fullCard.ID).Count(&cardCount).Error)
	if cardCount != 1 {
		t.Fatal("wallet full dismantle deleted the card")
	}
	var accountAfter gameAccount
	check(t, s.db.First(&accountAfter, owner).Error)
	if accountAfter.Coins != walletMaxBalance-dismantlePerLevel+1 || len(walletEntries(t, s.db, owner)) != replayEntries {
		t.Fatal("wallet full dismantle changed balance or ledger")
	}
	var logsAfter int64
	check(t, s.db.Model(&gameLog{}).Count(&logsAfter).Error)
	if logsAfter != logCount {
		t.Fatal("wallet full dismantle wrote action log")
	}

	s.roll = func() (int, error) { return 9999, nil }
	enhanceCard := x.Cards[3]
	enhanceMaterial := x.Cards[4]
	_, err = s.Apply(owner, "wallet-enhance-no-entry", Action{Kind: "enhance", CardID: enhanceCard.ID, MaterialID: enhanceMaterial.ID, ExpectedLevel: enhanceCard.Level})
	check(t, err)
	if len(walletEntries(t, s.db, owner)) != replayEntries {
		t.Fatal("enhance wrote a wallet entry")
	}
}
