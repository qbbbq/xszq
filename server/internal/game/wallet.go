package game

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/ncruces/go-sqlite3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type WalletEntry struct {
	ID           uint64 `json:"id"`
	Currency     string `json:"currency"`
	Direction    string `json:"direction"`
	Delta        int64  `json:"delta"`
	BalanceAfter int64  `json:"balance_after"`
	Source       string `json:"source"`
	Reason       string `json:"reason"`
	CreatedAt    int64  `json:"created_at"`
	Operator     string `json:"operator,omitempty"`
}

type WalletBalances struct {
	Coins    int64 `json:"coins"`
	Vouchers int64 `json:"vouchers"`
}

type WalletPage struct {
	Balances WalletBalances `json:"balances"`
	Currency string         `json:"currency"`
	Type     string         `json:"type"`
	Items    []WalletEntry  `json:"items"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
	Total    int64          `json:"total"`
}

type WalletAccount struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Manager  string `json:"manager"`
	Club     string `json:"club"`
	Coins    int64  `json:"coins"`
	Vouchers int64  `json:"vouchers"`
}

type WalletAccountPage struct {
	Items    []WalletAccount `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

type AdminWalletAccount struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Manager  string `json:"manager"`
	Club     string `json:"club"`
}

type AdminWalletPage struct {
	Account  AdminWalletAccount `json:"account"`
	Balances WalletBalances     `json:"balances"`
	Currency string             `json:"currency"`
	Type     string             `json:"type"`
	Items    []WalletEntry      `json:"items"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
	Total    int64              `json:"total"`
}

type WalletAdjustment struct {
	Currency  string `json:"currency"`
	Direction string `json:"direction"`
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
}

type WalletAdjustResult struct {
	Entry    WalletEntry    `json:"entry"`
	Balances WalletBalances `json:"balances"`
	Replayed bool           `json:"replayed"`
}

const walletRequestKeyPrefix = "idem:"

// encodeWalletRequestKey stores a fixed non-numeric ASCII prefix with every
// idempotency key. Without it SQLite's NUMERIC affinity for varbinary(...)
// would treat keys such as "00123", "1e3" and "1.0" as numbers and collide.
func encodeWalletRequestKey(key string) string {
	return walletRequestKeyPrefix + key
}

func migrateWallet(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&gameAccount{}, "Vouchers") {
		if err := db.Migrator().AddColumn(&gameAccount{}, "Vouchers"); err != nil {
			return err
		}
	}
	if err := db.AutoMigrate(&gameWalletEntry{}); err != nil {
		return err
	}
	if db.Dialector.Name() == "sqlite" {
		// Migrate and offline upgrade already hold sqliteCatalogTransaction's
		// write transaction, which also covers the wallet schema DDL above.
		return backfillWalletOpenings(db)
	}
	// MySQL DDL commits implicitly; make the multi-currency opening rows for one
	// migration all-or-nothing so a mid-loop failure cannot drop a second currency.
	return db.Transaction(backfillWalletOpenings)
}

func backfillWalletOpenings(db *gorm.DB) error {
	var accounts []gameAccount
	if err := db.Select("id", "coins", "vouchers").Where("is_bot = ?", false).Order("id ASC").Find(&accounts).Error; err != nil {
		return err
	}
	for _, account := range accounts {
		var count int64
		if err := db.Model(&gameWalletEntry{}).Where("owner_id = ?", account.ID).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			// Existing ledger activity suppresses opening backfill for the account.
			continue
		}
		now := time.Now().UnixMilli()
		for _, balance := range []struct {
			currency string
			amount   int64
		}{
			{WalletCurrencyCoins, account.Coins},
			{WalletCurrencyVouchers, account.Vouchers},
		} {
			if balance.amount <= 0 {
				continue
			}
			// Deterministic unique key makes repeated or concurrent migration idempotent.
			rawKey := fmt.Sprintf("opening:%d:%s", account.ID, balance.currency)
			storedKey := encodeWalletRequestKey(rawKey)
			entry := gameWalletEntry{
				OwnerID: account.ID, Currency: balance.currency, Delta: balance.amount, BalanceAfter: balance.amount,
				Source: WalletSourceOpening, Reason: "期初余额", Operator: "system",
				CreatedAt: now, RequestKey: &storedKey, RequestHash: digest(rawKey),
			}
			if err := expectRows(db.Create(&entry), 1); err != nil {
				return err
			}
		}
	}
	return nil
}

func walletEntryView(entry gameWalletEntry, includeOperator bool) WalletEntry {
	direction := "income"
	if entry.Delta < 0 {
		direction = "expense"
	}
	view := WalletEntry{
		ID: entry.ID, Currency: entry.Currency, Direction: direction, Delta: entry.Delta,
		BalanceAfter: entry.BalanceAfter, Source: entry.Source, Reason: entry.Reason, CreatedAt: entry.CreatedAt,
	}
	if includeOperator {
		view.Operator = entry.Operator
		if view.Operator == "" {
			// Gameplay-originated entries (dismantle) have no administrator actor;
			// admin views label them as the player while player views omit operator.
			view.Operator = "player"
		}
	}
	return view
}

func validWalletCurrency(currency string) bool {
	return currency == WalletCurrencyCoins || currency == WalletCurrencyVouchers
}

func validWalletFilter(filter string) bool {
	return filter == "all" || filter == "income" || filter == "expense"
}

func validWalletPage(page, pageSize int) bool {
	return page >= 1 && pageSize >= 1 && pageSize <= 50 && page <= math.MaxInt/pageSize
}

func walletLedgerQuery(tx *gorm.DB, owner uint64, currency, filter string) *gorm.DB {
	query := tx.Model(&gameWalletEntry{}).Where("owner_id = ? AND currency = ?", owner, currency)
	switch filter {
	case "income":
		query = query.Where("delta > 0")
	case "expense":
		query = query.Where("delta < 0")
	}
	return query
}

func (s *Service) Wallet(owner uint64, currency, filter string, page, pageSize int) (WalletPage, error) {
	result := WalletPage{Currency: currency, Type: filter, Items: []WalletEntry{}, Page: page, PageSize: pageSize}
	if owner == 0 || !validWalletCurrency(currency) || !validWalletFilter(filter) || !validWalletPage(page, pageSize) {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var account gameAccount
		err := tx.Select("id", "coins", "vouchers").Where("id = ?", owner).Take(&account).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		result.Balances = WalletBalances{Coins: account.Coins, Vouchers: account.Vouchers}
		if err := walletLedgerQuery(tx, owner, currency, filter).Count(&result.Total).Error; err != nil {
			return err
		}
		var entries []gameWalletEntry
		if err := walletLedgerQuery(tx, owner, currency, filter).Order("id DESC").
			Offset((page - 1) * pageSize).Limit(pageSize).Find(&entries).Error; err != nil {
			return err
		}
		for _, entry := range entries {
			result.Items = append(result.Items, walletEntryView(entry, false))
		}
		return nil
	})
	if err != nil {
		return result, publicError(err)
	}
	return result, nil
}

func (s *Service) AdminListWallets(keyword string, page, pageSize int) (WalletAccountPage, error) {
	result := WalletAccountPage{Items: []WalletAccount{}, Page: page, PageSize: pageSize}
	keyword = strings.TrimSpace(keyword)
	if !validWalletPage(page, pageSize) || !utf8.ValidString(keyword) || utf8.RuneCountInString(keyword) > 64 {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		build := func() *gorm.DB {
			query := tx.Model(&gameAccount{}).Where("is_bot = ?", false)
			if keyword != "" {
				pattern := literalLike(keyword)
				condition := "(username LIKE ? ESCAPE '!' OR manager LIKE ? ESCAPE '!' OR club LIKE ? ESCAPE '!')"
				args := []any{pattern, pattern, pattern}
				if id, err := strconv.ParseUint(keyword, 10, 64); err == nil {
					condition = "(id = ? OR " + condition + ")"
					args = append([]any{id}, args...)
				}
				query = query.Where(condition, args...)
			}
			return query
		}
		if err := build().Count(&result.Total).Error; err != nil {
			return err
		}
		var accounts []gameAccount
		if err := build().Select("id", "username", "manager", "club", "coins", "vouchers").
			Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&accounts).Error; err != nil {
			return err
		}
		for _, account := range accounts {
			result.Items = append(result.Items, WalletAccount{
				ID: account.ID, Username: account.Username, Manager: account.Manager,
				Club: account.Club, Coins: account.Coins, Vouchers: account.Vouchers,
			})
		}
		return nil
	})
	if err != nil {
		return result, publicError(err)
	}
	return result, nil
}

func (s *Service) AdminWalletLedger(owner uint64, currency, filter string, page, pageSize int) (AdminWalletPage, error) {
	result := AdminWalletPage{Currency: currency, Type: filter, Items: []WalletEntry{}, Page: page, PageSize: pageSize}
	if !validWalletCurrency(currency) || !validWalletFilter(filter) || !validWalletPage(page, pageSize) {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var account gameAccount
		err := tx.Select("id", "username", "manager", "club", "coins", "vouchers").
			Where("id = ? AND is_bot = ?", owner, false).Take(&account).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		result.Account = AdminWalletAccount{ID: account.ID, Username: account.Username, Manager: account.Manager, Club: account.Club}
		result.Balances = WalletBalances{Coins: account.Coins, Vouchers: account.Vouchers}
		if err := walletLedgerQuery(tx, owner, currency, filter).Count(&result.Total).Error; err != nil {
			return err
		}
		var entries []gameWalletEntry
		if err := walletLedgerQuery(tx, owner, currency, filter).Order("id DESC").
			Offset((page - 1) * pageSize).Limit(pageSize).Find(&entries).Error; err != nil {
			return err
		}
		for _, entry := range entries {
			result.Items = append(result.Items, walletEntryView(entry, true))
		}
		return nil
	})
	if err != nil {
		return result, publicError(err)
	}
	return result, nil
}

func walletAdjustmentHash(owner uint64, currency, direction string, amount int64, reason string) string {
	return digest(fmt.Sprintf("%d\x00%s\x00%s\x00%d\x00%s", owner, currency, direction, amount, reason))
}

func validateWalletAdjustment(operator, key string, input WalletAdjustment) (string, string, string, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" || !utf8.ValidString(operator) || utf8.RuneCountInString(operator) > 64 {
		return "", "", "", ErrInvalid
	}
	key = strings.TrimSpace(key)
	if len(key) < 1 || len(key) > 128 || !utf8.ValidString(key) {
		return "", "", "", ErrInvalid
	}
	if !validWalletCurrency(input.Currency) {
		return "", "", "", ErrInvalid
	}
	if input.Direction != "grant" && input.Direction != "deduct" {
		return "", "", "", ErrInvalid
	}
	if input.Amount < 1 || input.Amount > walletMaxAmount {
		return "", "", "", ErrInvalid
	}
	reason := strings.TrimSpace(input.Reason)
	if !utf8.ValidString(reason) {
		return "", "", "", ErrInvalid
	}
	count := utf8.RuneCountInString(reason)
	if count < 1 || count > 100 {
		return "", "", "", ErrInvalid
	}
	for _, r := range reason {
		if unicode.IsControl(r) {
			return "", "", "", ErrInvalid
		}
	}
	return operator, key, reason, nil
}

func walletBalanceCAS(tx *gorm.DB, owner uint64, currency string, expected, next int64) *gorm.DB {
	column := "coins"
	if currency == WalletCurrencyVouchers {
		column = "vouchers"
	}
	return tx.Model(&gameAccount{}).Where("id = ? AND "+column+" = ?", owner, expected).UpdateColumn(column, next)
}

func lockedWalletAccountQuery(tx *gorm.DB, owner uint64) *gorm.DB {
	// MySQL locks the account row; SQLite ignores FOR UPDATE and relies on its
	// writer lock acquired at the start of the adjustment transaction.
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_bot = ?", owner, false)
}

func setLockedWalletBalance(tx *gorm.DB, owner uint64, currency string, expected, next int64) (int64, error) {
	// Compare-and-set on the previously read balance; then read the value back in
	// this transaction so BalanceAfter reflects the committed row, not a stale copy.
	if err := expectRows(walletBalanceCAS(tx, owner, currency, expected, next), 1); err != nil {
		return 0, err
	}
	column := "coins"
	if currency == WalletCurrencyVouchers {
		column = "vouchers"
	}
	var latest []int64
	if err := tx.Model(&gameAccount{}).Where("id = ?", owner).Pluck(column, &latest).Error; err != nil {
		return 0, err
	}
	if len(latest) != 1 {
		return 0, errInternal
	}
	return latest[0], nil
}

func chargeCardMax(tx *gorm.DB, account gameAccount, cardID uint64, cost int64) error {
	if account.Coins < cost {
		return ErrInsufficientBalance
	}
	balance, err := setLockedWalletBalance(tx, account.ID, WalletCurrencyCoins, account.Coins, account.Coins-cost)
	if err != nil {
		return err
	}
	return recordWalletChange(tx, &gameWalletEntry{
		OwnerID: account.ID, Currency: WalletCurrencyCoins, Delta: -cost, BalanceAfter: balance,
		Source: WalletSourceCardMax, Reason: fmt.Sprintf("球员卡 #%d 一键升级", cardID), CreatedAt: time.Now().UnixMilli(),
	})
}

func chargeFriendlyExtra(tx *gorm.DB, account gameAccount, contest uint64) (int64, error) {
	const price = 10
	if account.Vouchers < price {
		return 0, ErrInsufficientBalance
	}
	balance, err := setLockedWalletBalance(tx, account.ID, WalletCurrencyVouchers, account.Vouchers, account.Vouchers-price)
	if err != nil {
		return 0, err
	}
	// Admin keys always begin with idem:, including caller-supplied business IDs.
	key := fmt.Sprintf("friendly_extra:%d:%d", account.ID, contest)
	entry := gameWalletEntry{
		OwnerID: account.ID, Currency: WalletCurrencyVouchers, Delta: -price, BalanceAfter: balance,
		Source: WalletSourceFriendlyExtra, Reason: "友谊赛额外抽取", CreatedAt: time.Now().UnixMilli(),
		RequestKey: &key, RequestHash: digest(key),
	}
	return balance, recordWalletChange(tx, &entry)
}

func isWalletDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) ||
		(errors.As(err, &mysqlErr) && mysqlErr.Number == 1062)
}

func (s *Service) replayWalletAdjustment(owner uint64, key, hash string) (WalletAdjustResult, error) {
	var result WalletAdjustResult
	storedKey := encodeWalletRequestKey(key)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existing gameWalletEntry
		err := tx.Where("request_key = ?", storedKey).Take(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInternal
		}
		if err != nil {
			return err
		}
		if existing.OwnerID != owner || existing.RequestHash != hash {
			return ErrConflict
		}
		var account gameAccount
		err = tx.Select("id", "coins", "vouchers").Where("id = ? AND is_bot = ?", owner, false).Take(&account).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		result = WalletAdjustResult{
			Entry: walletEntryView(existing, true), Replayed: true,
			Balances: WalletBalances{Coins: account.Coins, Vouchers: account.Vouchers},
		}
		return nil
	})
	if err != nil {
		return WalletAdjustResult{}, publicError(err)
	}
	return result, nil
}

func (s *Service) AdjustWallet(owner uint64, operator, idempotencyKey string, input WalletAdjustment) (WalletAdjustResult, error) {
	operator, key, reason, err := validateWalletAdjustment(operator, idempotencyKey, input)
	if err != nil {
		return WalletAdjustResult{}, err
	}
	storedKey := encodeWalletRequestKey(key)
	hash := walletAdjustmentHash(owner, input.Currency, input.Direction, input.Amount, reason)
	var result WalletAdjustResult
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "sqlite" {
			// SQLite ignores FOR UPDATE. Acquire its writer lock with a no-op update
			// before reading balances or request keys so concurrent writers serialize.
			if err := tx.Model(&gameAccount{}).Where("id = ?", owner).
				UpdateColumn("coins", gorm.Expr("coins")).Error; err != nil {
				return err
			}
		}
		var account gameAccount
		err := lockedWalletAccountQuery(tx, owner).Take(&account).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var existing gameWalletEntry
		err = tx.Where("request_key = ?", storedKey).Take(&existing).Error
		if err == nil {
			if existing.OwnerID != owner || existing.RequestHash != hash {
				return ErrConflict
			}
			result = WalletAdjustResult{
				Entry: walletEntryView(existing, true), Replayed: true,
				Balances: WalletBalances{Coins: account.Coins, Vouchers: account.Vouchers},
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		var current int64
		if input.Currency == WalletCurrencyCoins {
			current = account.Coins
		} else {
			current = account.Vouchers
		}
		source := WalletSourceAdminGrant
		var delta int64
		if input.Direction == "grant" {
			if current < 0 || input.Amount > walletMaxBalance-current {
				return ErrWalletFull
			}
			delta = input.Amount
		} else {
			if input.Amount > current {
				return ErrInsufficientBalance
			}
			delta = -input.Amount
			source = WalletSourceAdminDeduct
		}
		next := current + delta
		if next < 0 {
			return ErrInsufficientBalance
		}
		if next > walletMaxBalance {
			return ErrWalletFull
		}
		balance, err := setLockedWalletBalance(tx, owner, input.Currency, current, next)
		if err != nil {
			return err
		}
		entry := gameWalletEntry{
			OwnerID: owner, Currency: input.Currency, Delta: delta, BalanceAfter: balance,
			Source: source, Reason: reason, Operator: operator, CreatedAt: time.Now().UnixMilli(),
			RequestKey: &storedKey, RequestHash: hash,
		}
		if err := recordWalletChange(tx, &entry); err != nil {
			return err
		}
		balances := WalletBalances{Coins: account.Coins, Vouchers: account.Vouchers}
		if input.Currency == WalletCurrencyCoins {
			balances.Coins = balance
		} else {
			balances.Vouchers = balance
		}
		result = WalletAdjustResult{Entry: walletEntryView(entry, true), Balances: balances, Replayed: false}
		return nil
	})
	if err != nil {
		if isWalletDuplicateKey(err) {
			// A concurrent transaction committed the same globally unique request_key,
			// which rolled this transaction back. Resolve the committed winner in a
			// fresh transaction and either replay it or report a content conflict.
			return s.replayWalletAdjustment(owner, key, hash)
		}
		return WalletAdjustResult{}, publicError(err)
	}
	return result, nil
}
