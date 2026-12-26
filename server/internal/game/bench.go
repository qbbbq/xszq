package game

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrBenchFull = errors.New("bench full")

type BenchRules struct {
	Initial  int    `json:"initial"`
	Step     int    `json:"step"`
	Price    int64  `json:"price"`
	Maximum  int    `json:"maximum"`
	Revision uint64 `json:"revision"`
}

type gameBenchRule struct {
	ID         int `gorm:"primaryKey;autoIncrement:false"`
	BenchRules `gorm:"embedded"`
}

// Keep purchased increments separate so increasing the free quota never absorbs them.
type gameBenchSeat struct {
	OwnerID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	Base      int    `gorm:"not null"`
	Purchased int    `gorm:"not null;default:0"`
}

type BenchCapacity struct {
	BenchRules
	Used     int `json:"used"`
	Capacity int `json:"capacity"`
}

func migrateBench(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&gameBenchRule{}, &gameBenchSeat{}); err != nil {
		return err
	}
	defaults := gameBenchRule{ID: 1, BenchRules: BenchRules{Initial: 10, Step: 1, Price: 200, Maximum: 50, Revision: 1}}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&defaults).Error; err != nil {
		return err
	}
	// Only backfill missing accounts. Restarting must not turn paid seats into free seats.
	return tx.Exec(`INSERT INTO game_bench_seats(owner_id,base,purchased)
 SELECT a.id, CASE WHEN COUNT(p.id)>r.initial THEN COUNT(p.id) ELSE r.initial END,0
 FROM game_accounts a JOIN game_bench_rules r ON r.id=1
 LEFT JOIN game_players p ON p.owner_id=a.id AND p.starter=?
 LEFT JOIN game_bench_seats b ON b.owner_id=a.id
 WHERE b.owner_id IS NULL AND a.is_bot=? GROUP BY a.id,r.initial`, false, false).Error
}

func readBenchRules(tx *gorm.DB, lock bool) (BenchRules, error) {
	var row gameBenchRule
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err := tx.First(&row, 1).Error
	return row.BenchRules, err
}

func (s *Service) BenchRules() (BenchRules, error) {
	rules, err := readBenchRules(s.db, false)
	return rules, publicError(err)
}

func (s *Service) SaveBenchRules(in BenchRules) (BenchRules, error) {
	if in.Initial < 1 || in.Maximum > 1000 || in.Step < 1 || in.Initial >= in.Maximum || in.Step > in.Maximum-in.Initial || in.Price < 1 || in.Price > 100000000 || in.Revision == 0 {
		return BenchRules{}, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		old := in.Revision
		in.Revision++
		w := tx.Model(&gameBenchRule{}).Where("id=1 AND revision=?", old).Updates(in)
		if w.Error != nil {
			return w.Error
		}
		if w.RowsAffected != 1 {
			return ErrConflict
		}
		return tx.Model(&gameBenchSeat{}).Where("base < ?", in.Initial).UpdateColumn("base", in.Initial).Error
	})
	return in, publicError(err)
}

func benchQuote(tx *gorm.DB, owner uint64, used int, lock bool) (BenchCapacity, error) {
	rules, err := readBenchRules(tx, lock)
	if err != nil {
		return BenchCapacity{}, err
	}
	var seat gameBenchSeat
	q := tx.Where("owner_id=?", owner)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Take(&seat).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return BenchCapacity{}, err
	}
	return BenchCapacity{BenchRules: rules, Used: used, Capacity: max(seat.Base, rules.Initial) + seat.Purchased}, nil
}

func checkBenchLimit(tx *gorm.DB, owner uint64, used int) error {
	q, err := benchQuote(tx, owner, used, true)
	if err != nil {
		return err
	}
	if used > q.Capacity {
		return ErrBenchFull
	}
	return nil
}

func expandBench(tx *gorm.DB, account gameAccount, a Action) error {
	if a != (Action{Kind: a.Kind, Capacity: a.Capacity, Revision: a.Revision}) || a.Capacity < 1 || a.Revision == 0 {
		return ErrInvalid
	}
	q, err := benchQuote(tx, account.ID, 0, true)
	if err != nil {
		return err
	}
	if q.Revision != a.Revision || q.Capacity != a.Capacity {
		return ErrConflict
	}
	if q.Capacity+q.Step > q.Maximum {
		return ErrInvalid
	}
	if account.Vouchers < q.Price {
		return ErrInsufficientBalance
	}
	balance, err := setLockedWalletBalance(tx, account.ID, WalletCurrencyVouchers, account.Vouchers, account.Vouchers-q.Price)
	if err != nil {
		return err
	}
	if err := expectRows(tx.Model(&gameBenchSeat{}).Where("owner_id=?", account.ID).UpdateColumn("purchased", gorm.Expr("purchased + ?", q.Step)), 1); err != nil {
		return err
	}
	return recordWalletChange(tx, &gameWalletEntry{OwnerID: account.ID, Currency: WalletCurrencyVouchers, Delta: -q.Price, BalanceAfter: balance, Source: "bench_expand", Reason: fmt.Sprintf("扩充替补席位 %d 个", q.Step), CreatedAt: time.Now().UnixMilli()})
}
