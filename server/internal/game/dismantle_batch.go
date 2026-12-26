package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DismantleBatchItem struct {
	CardID        uint64 `json:"card_id"`
	ExpectedLevel int    `json:"expected_level"`
}

type DismantleBatchDone struct {
	CardID      uint64 `json:"card_id"`
	Level       int    `json:"level"`
	CoinsGained int64  `json:"coins_gained"`
}

type DismantleBatchSkip struct {
	CardID  uint64 `json:"card_id"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type DismantleBatchResult struct {
	Kind        string               `json:"kind"`
	Processed   []DismantleBatchDone `json:"processed"`
	Skipped     []DismantleBatchSkip `json:"skipped"`
	CoinsGained int64                `json:"coins_gained"`
	Balance     int64                `json:"balance"`
}

type gameDismantleBatch struct {
	OwnerID     uint64 `gorm:"primaryKey;autoIncrement:false"`
	RequestHash string `gorm:"primaryKey;size:64"`
	PayloadHash string `gorm:"size:64;not null"`
	Result      []byte `gorm:"type:longblob;not null"`
}

func migrateDismantleBatch(tx *gorm.DB) error {
	return tx.AutoMigrate(&gameDismantleBatch{})
}

func batchSkipMessage(reason string) string {
	switch reason {
	case "missing":
		return "卡片不存在"
	case "locked":
		return "卡片已锁定"
	case "equipped":
		return "卡片佩戴中"
	case "listed":
		return "卡片已上架"
	case "level_changed":
		return "卡片强化等级已变化"
	default:
		return "卡片当前不可分解"
	}
}

func batchCardListed(tx *gorm.DB, owner, cardID uint64) (bool, error) {
	var n int64
	err := activeListings(tx, owner).Where("kind = ? AND instance_id = ? AND item = ?", "card", cardID, 0).Count(&n).Error
	return n != 0, err
}

func (s *Service) DismantleBatchReceipt(owner uint64, key string) (DismantleBatchResult, error) {
	if owner == 0 {
		return DismantleBatchResult{}, ErrUnauthorized
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return DismantleBatchResult{}, ErrInvalid
	}
	var row gameDismantleBatch
	err := s.db.Where("owner_id = ? AND request_hash = ?", owner, digest(key)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DismantleBatchResult{}, ErrNotFound
	}
	if err != nil {
		return DismantleBatchResult{}, publicError(err)
	}
	var result DismantleBatchResult
	if err := json.Unmarshal(row.Result, &result); err != nil {
		return DismantleBatchResult{}, errInternal
	}
	return result, nil
}

func (s *Service) DismantleBatch(owner uint64, key string, items []DismantleBatchItem) (DismantleBatchResult, error) {
	if owner == 0 {
		return DismantleBatchResult{}, ErrUnauthorized
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return DismantleBatchResult{}, ErrInvalid
	}
	if len(items) < 1 || len(items) > 1000 {
		return DismantleBatchResult{}, ErrInvalid
	}
	sorted := make([]DismantleBatchItem, len(items))
	copy(sorted, items)
	seen := make(map[uint64]bool, len(sorted))
	for _, item := range sorted {
		if !safeCatalogID(item.CardID) || item.ExpectedLevel < 1 || item.ExpectedLevel > 9 || seen[item.CardID] {
			return DismantleBatchResult{}, ErrInvalid
		}
		seen[item.CardID] = true
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].CardID < sorted[j].CardID })
	payload, err := json.Marshal(sorted)
	if err != nil {
		return DismantleBatchResult{}, errInternal
	}
	payloadHash := digest(string(payload))
	requestHash := digest(key)

	var result DismantleBatchResult
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// SQLite ignores FOR UPDATE. Acquire its writer lock before reading a snapshot.
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Model(&gameAccount{}).Where("id = ?", owner).UpdateColumn("coins", gorm.Expr("coins")).Error; err != nil {
				return err
			}
		}
		account, err := loadAccount(tx.Clauses(clause.Locking{Strength: "UPDATE"}), owner)
		if err != nil {
			return err
		}
		var prior gameDismantleBatch
		err = tx.Where("owner_id = ? AND request_hash = ?", owner, requestHash).Take(&prior).Error
		if err == nil {
			if prior.PayloadHash != payloadHash {
				return ErrConflict
			}
			if err := json.Unmarshal(prior.Result, &result); err != nil {
				return errInternal
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		result = DismantleBatchResult{Kind: "dismantle_batch", Processed: []DismantleBatchDone{}, Skipped: []DismantleBatchSkip{}}
		type plannedCard struct {
			id    uint64
			level int
			coins int64
		}
		var valid []plannedCard
		var total int64
		for _, item := range sorted {
			var c gameCard
			err := tx.Where("owner_id = ? AND id = ?", owner, item.CardID).Take(&c).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				result.Skipped = append(result.Skipped, DismantleBatchSkip{CardID: item.CardID, Reason: "missing", Message: batchSkipMessage("missing")})
				continue
			}
			if err != nil {
				return err
			}
			reason := ""
			switch {
			case c.Locked:
				reason = "locked"
			case c.PlayerID != nil:
				reason = "equipped"
			default:
				listed, err := batchCardListed(tx, owner, c.ID)
				if err != nil {
					return err
				}
				switch {
				case listed:
					reason = "listed"
				case c.Level != item.ExpectedLevel:
					reason = "level_changed"
				case !cards.CanEquip(owner, c.VersionID, c.ruleCard()):
					reason = "unavailable"
				}
			}
			if reason != "" {
				result.Skipped = append(result.Skipped, DismantleBatchSkip{CardID: item.CardID, Reason: reason, Message: batchSkipMessage(reason)})
				continue
			}
			gain := dismantlePerLevel * int64(c.Level)
			total += gain
			valid = append(valid, plannedCard{id: c.ID, level: c.Level, coins: gain})
		}
		if total > 0 && (account.Coins < 0 || total > walletMaxBalance || account.Coins > walletMaxBalance-total) {
			return ErrWalletFull
		}
		balance := account.Coins
		if len(valid) > 0 {
			for _, p := range valid {
				if err := expectRows(tx.Where("owner_id = ? AND id = ?", owner, p.id).Delete(&gameCard{}), 1); err != nil {
					return err
				}
			}
			balance, err = setLockedWalletBalance(tx, owner, WalletCurrencyCoins, account.Coins, account.Coins+total)
			if err != nil {
				return err
			}
			entry := gameWalletEntry{
				OwnerID: owner, Currency: WalletCurrencyCoins, Delta: total, BalanceAfter: balance,
				Source: WalletSourceDismantle, Reason: fmt.Sprintf("批量分解 %d 张球员卡", len(valid)), Operator: "",
				CreatedAt: time.Now().UnixMilli(),
			}
			if err := recordWalletChange(tx, &entry); err != nil {
				return err
			}
			for _, p := range valid {
				result.Processed = append(result.Processed, DismantleBatchDone{CardID: p.id, Level: p.level, CoinsGained: p.coins})
			}
			result.CoinsGained = total
			if err := questEvent(tx, owner, "dismantle", len(valid), time.UnixMilli(entry.CreatedAt)); err != nil {
				return err
			}
		}
		result.Balance = balance
		raw, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return expectRows(tx.Create(&gameDismantleBatch{OwnerID: owner, RequestHash: requestHash, PayloadHash: payloadHash, Result: raw}), 1)
	})
	if err != nil {
		return DismantleBatchResult{}, publicError(err)
	}
	return result, nil
}
