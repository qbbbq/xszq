package game

import (
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
)

// Split before multiplying to keep even a MaxInt64 cumulative sale in range.
func cumulativeFee(total, bps int64) int64 { return total/10000*bps + total%10000*bps/10000 }

func transferProduct(tx *gorm.DB, l Listing, buyer uint64, n int64) error {
	q := tx.Where("id = ? AND owner_id = ? AND player_id IS NULL AND locked = ?", l.InstanceID, l.SellerID, false)
	switch l.Kind {
	case "item":
		if err := checkTradable(tx, l.Item); err != nil {
			return err
		}
		if err := changeItem(tx, l.SellerID, l.Item, -n); err != nil {
			return err
		}
		return changeItem(tx, buyer, l.Item, n)
	case "card":
		if n != 1 || l.Quantity != 1 {
			return ErrConflict
		}
		return expectRows(q.Model(&gameCard{}).Where("version_id = ? AND card_level = ?", l.VersionID, l.Level).Update("owner_id", buyer), 1)
	case "gear":
		if n != 1 || l.Quantity != 1 {
			return ErrConflict
		}
		return expectRows(q.Model(&gameGear{}).Where("kind = ? AND gear_level = ?", l.GearKind, l.Level).Update("owner_id", buyer), 1)
	}
	return ErrInvalid
}

func tradeWallet(tx *gorm.DB, a gameAccount, t Trade, delta int64, source, verb string) error {
	if a.Vouchers < 0 || a.Vouchers > walletMaxBalance {
		return ErrWalletFull
	}
	if delta < -a.Vouchers {
		return ErrInsufficientBalance
	}
	if delta > walletMaxBalance-a.Vouchers {
		return ErrWalletFull
	}
	balance := a.Vouchers
	if delta != 0 {
		var err error
		balance, err = setLockedWalletBalance(tx, a.ID, WalletCurrencyVouchers, a.Vouchers, a.Vouchers+delta)
		if err != nil {
			return err
		}
	}
	key := fmt.Sprintf("%s:%d", source, t.ID)
	reason := fmt.Sprintf("%s%s ×%d #%d", verb, t.Name, t.Quantity, t.ID)
	if a.ID == t.SellerID {
		reason += fmt.Sprintf(" 手续费%d", t.Fee)
	}
	if len([]rune(reason)) > 100 {
		reason = string([]rune(reason)[:100])
	}
	return recordWalletChange(tx, &gameWalletEntry{OwnerID: a.ID, Currency: WalletCurrencyVouchers, Delta: delta, BalanceAfter: balance, Source: source, Reason: reason, CreatedAt: t.CreatedAt, RequestKey: &key, RequestHash: digest(key)})
}

func (s *Service) BuyListing(owner uint64, key string, in Purchase) (Trade, error) {
	return exchangeWrite(s, owner, "", key, "buy", in, func(tx *gorm.DB, _ ExchangeRules, buyer gameAccount) (Trade, error) {
		var t Trade
		if in.Quantity < 1 || in.UnitPrice < 1 || in.Quantity > math.MaxInt64/in.UnitPrice {
			return t, ErrInvalid
		}
		l, err := lockedListing(tx, in.ListingID)
		if err != nil {
			return t, err
		}
		if l.SellerID == owner {
			return t, ErrInvalid
		}
		if in.UnitPrice != l.UnitPrice || in.Quantity > l.Remaining || l.Remaining > l.Quantity || l.Quantity > math.MaxInt64/l.UnitPrice || l.FeeBPS < 0 || l.FeeBPS > 10000 {
			return t, ErrConflict
		}
		seller, err := loadAccount(lockedWalletAccountQuery(tx, l.SellerID), l.SellerID)
		if err != nil {
			return t, err
		}
		total := in.Quantity * l.UnitPrice
		if buyer.Vouchers < total {
			return t, ErrInsufficientBalance
		}
		sold := (l.Quantity - l.Remaining) * l.UnitPrice
		fee := cumulativeFee(sold+total, l.FeeBPS) - cumulativeFee(sold, l.FeeBPS)
		now := time.Now().UnixMilli()
		if l.ExpiresAt <= now {
			return t, ErrConflict
		}
		t = Trade{Source: "player", ListingID: l.ID, SellerID: seller.ID, BuyerID: owner, Product: l.Product, Quantity: in.Quantity, UnitPrice: l.UnitPrice, Total: total, Fee: fee, Net: total - fee, Remaining: l.Remaining - in.Quantity, CreatedAt: now, Direction: "buy", Delta: -total}
		status := "active"
		if t.Remaining == 0 {
			status = "sold"
		}
		if err := expectRows(tx.Model(&l).Where("status = ? AND remaining = ? AND expires_at > ?", "active", l.Remaining, now).Updates(map[string]any{"remaining": t.Remaining, "status": status}), 1); err != nil {
			return t, err
		}
		if err := transferProduct(tx, l, owner, in.Quantity); err != nil {
			return t, err
		}
		if err := expectRows(tx.Create(&t), 1); err != nil {
			return t, err
		}
		if err := tradeWallet(tx, buyer, t, -total, "exchange_buy", "买入"); err != nil {
			return t, err
		}
		if err := tradeWallet(tx, seller, t, t.Net, "exchange_sell", "卖出"); err != nil {
			return t, err
		}
		at := time.UnixMilli(now)
		if err := questEvent(tx, buyer.ID, "trade", 1, at); err != nil {
			return t, err
		}
		return t, questEvent(tx, seller.ID, "trade", 1, at)
	})
}
