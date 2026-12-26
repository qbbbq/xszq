package game

import (
	"maps"
	"math"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func resolveAlbumRewards(tx *gorm.DB, rewards []AlbumReward) ([]AlbumReward, error) {
	refs := albumConfigRefs{versions: map[uint64]bool{}, qualities: map[int]bool{}}
	if !refs.validRewards(rewards, true) {
		return nil, ErrPoolUnavailable
	}
	// The catalog may have changed since publication. Lock each pool once,
	// keeping shop-exclusive versions available only for explicit grants.
	lock := clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "v"}}
	if len(refs.versions) != 0 {
		var ids []uint64
		q := grantableVersions(tx).Where("v.id IN ?", slices.Collect(maps.Keys(refs.versions)))
		if err := q.Select("v.id").Order("v.id").Clauses(lock).Find(&ids).Error; err != nil {
			return nil, err
		}
		if len(ids) != len(refs.versions) {
			return nil, ErrPoolUnavailable
		}
	}
	pools := map[int][]uint64{}
	if len(refs.qualities) != 0 {
		var versions []struct {
			ID      uint64
			Quality int
		}
		q := legacyPool(grantableVersions(tx)).Where("v.quality IN ?", slices.Collect(maps.Keys(refs.qualities)))
		if err := q.Select("v.id, v.quality").Order("v.id").Clauses(lock).Find(&versions).Error; err != nil {
			return nil, err
		}
		for _, v := range versions {
			pools[v.Quality] = append(pools[v.Quality], v.ID)
		}
		if len(pools) != len(refs.qualities) {
			return nil, ErrPoolUnavailable
		}
	}

	// Resolve draws once, then use the same merged amounts for inventory and replay.
	type asset struct {
		kind  string
		id    uint64
		level int
	}
	indices := map[asset]int{}
	out := []AlbumReward{}
	add := func(kind string, id uint64, level int, amount int64) error {
		key := asset{kind, id, level}
		if i, ok := indices[key]; ok {
			if out[i].Amount > math.MaxInt64-amount {
				return ErrInvalid
			}
			out[i].Amount += amount
		} else {
			indices[key] = len(out)
			out = append(out, AlbumReward{Kind: kind, ID: id, Level: level, Amount: amount, ItemIDs: []uint64{}})
		}
		return nil
	}
	for _, r := range rewards {
		var pool []uint64
		switch r.Kind {
		case "random_card":
			r.Kind, pool = "card", pools[r.Quality]
		case "random_item":
			r.Kind, pool = "item", r.ItemIDs
		default:
			if err := add(r.Kind, r.ID, r.Level, r.Amount); err != nil {
				return nil, err
			}
			continue
		}
		for range r.Amount {
			i, err := questRandom(len(pool))
			if err != nil {
				return nil, err
			}
			if err := add(r.Kind, pool[i], r.Level, 1); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func grantAlbumRewards(tx *gorm.DB, account gameAccount, rewards []AlbumReward, now time.Time) ([]AlbumReward, error) {
	out, err := resolveAlbumRewards(tx, rewards)
	if err != nil {
		return nil, err
	}
	for _, r := range out {
		switch r.Kind {
		case WalletCurrencyVouchers:
			if account.Vouchers < 0 || r.Amount > walletMaxBalance-account.Vouchers {
				return nil, ErrWalletFull
			}
			balance, err := setLockedWalletBalance(tx, account.ID, r.Kind, account.Vouchers, account.Vouchers+r.Amount)
			if err != nil {
				return nil, err
			}
			if err := recordWalletChange(tx, &gameWalletEntry{
				OwnerID: account.ID, Currency: r.Kind, Delta: r.Amount, BalanceAfter: balance,
				Source: "album", Reason: "球员收藏奖励", CreatedAt: now.UnixMilli(),
			}); err != nil {
				return nil, err
			}
		case "item":
			if err := changeItem(tx, account.ID, int(r.ID), r.Amount); err != nil {
				return nil, err
			}
		case "card":
			for left := r.Amount; left > 0; left -= 100 {
				batch := make([]gameCard, min(100, left))
				for i := range batch {
					batch[i] = gameCard{OwnerID: account.ID, VersionID: r.ID, Level: r.Level}
				}
				if err := expectRows(tx.Create(&batch), len(batch)); err != nil {
					return nil, err
				}
			}
		default:
			return nil, ErrInvalid
		}
	}
	return out, nil
}
