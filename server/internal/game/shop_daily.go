package game

import (
	"math/rand/v2"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DailyTier struct {
	Quality     int     `json:"quality"`
	Count       int     `json:"count"`
	UnitPrice   int64   `json:"unit_price"`
	Stock       int64   `json:"stock"`
	Weights     []int64 `json:"weights,omitempty" optional:"true"`
	Multipliers []int64 `json:"multipliers,omitempty" optional:"true"`
}
type DailyConfig struct {
	Tiers []DailyTier `json:"tiers"`
}
type ShopBatch struct {
	ID        uint64 `json:"id"`
	ExpiresAt int64  `json:"expires_at"`
}
type shopState struct {
	ID     uint64      `gorm:"primaryKey;autoIncrement:false"`
	Batch  ShopBatch   `gorm:"embedded;embeddedPrefix:batch_"`
	Config DailyConfig `gorm:"serializer:json;type:text"`
}

func (shopState) TableName() string { return "game_shop_state" }

func seedShop(tx *gorm.DB) error {
	state := shopState{ID: 1}
	for i, q := range []int{8, 5, 6, 4, 3, 2, 0} {
		tier := DailyTier{Quality: q, Count: []int{1, 3, 3, 4, 4, 5, 4}[i], UnitPrice: []int64{5000, 2000, 1500, 800, 400, 100, 100}[i], Stock: 1}
		if q != 0 {
			tier.Weights = []int64{1, 0, 0, 0, 0, 0, 0, 0, 0}
			tier.Multipliers = []int64{100, 200, 300, 400, 500, 600, 700, 800, 900}
		}
		state.Config.Tiers = append(state.Config.Tiers, tier)
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&state).Error; err != nil {
		return err
	}
	return nil
}

func (c DailyConfig) valid() bool {
	allowed := map[int]bool{8: true, 5: true, 6: true, 4: true, 3: true, 2: true, 0: true}
	for _, t := range c.Tiers {
		if !allowed[t.Quality] || t.Count < 0 || t.Count > 100 || t.Stock < 1 || t.Stock > walletMaxAmount || t.UnitPrice < 1 || t.UnitPrice > walletMaxBalance {
			return false
		}
		delete(allowed, t.Quality)
		if t.Quality == 0 {
			if len(t.Weights)+len(t.Multipliers) != 0 {
				return false
			}
			continue
		}
		if len(t.Weights) != 9 || len(t.Multipliers) != 9 {
			return false
		}
		var sum int64
		for i, w := range t.Weights {
			m := t.Multipliers[i]
			if w < 0 || w > 1000000 || m < 1 || m > 1000000 || t.UnitPrice*m/100 < 1 || t.UnitPrice*m/100 > walletMaxBalance {
				return false
			}
			sum += w
		}
		if sum == 0 {
			return false
		}
	}
	return len(allowed) == 0
}

func (s *Service) DailyConfig() (DailyConfig, error) {
	var st shopState
	err := s.db.First(&st, 1).Error
	return st.Config, publicError(err)
}
func (s *Service) AdminSetDailyConfig(operator, key string, c DailyConfig) (DailyConfig, error) {
	if !c.valid() {
		return DailyConfig{}, ErrInvalid
	}
	return exchangeWrite(s, 0, operator, key, "admin_daily", c, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (DailyConfig, error) {
		return c, tx.Model(&shopState{ID: 1}).Select("Config").Updates(shopState{Config: c}).Error
	})
}
func (s *Service) AdminRefreshShop(operator, key string) (ShopBatch, error) {
	return exchangeWrite(s, 0, operator, key, "admin_refresh", struct{}{}, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (ShopBatch, error) {
		return dailyBatch(tx, s.shopNow(), true)
	})
}

func (t DailyTier) drawLevel() int {
	var sum int64
	for _, w := range t.Weights {
		sum += w
	}
	draw := rand.Int64N(sum)
	for i, w := range t.Weights {
		draw -= w
		if draw < 0 {
			return i + 1
		}
	}
	return 1
}

// Caller holds the exchange lock. Product IDs are never reused across batches.
func dailyBatch(tx *gorm.DB, now time.Time, force bool) (ShopBatch, error) {
	var st shopState
	if err := tx.First(&st, 1).Error; err != nil {
		return ShopBatch{}, err
	}
	if !force && st.Batch.ExpiresAt > now.UnixMilli() {
		return st.Batch, nil
	}
	if !st.Config.valid() {
		return ShopBatch{}, errInternal
	}
	local := now.In(time.FixedZone("CST", 8*3600))
	st.Batch.ID++
	st.Batch.ExpiresAt = time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location()).UnixMilli()
	var products []ShopProduct
	custom, err := loadGearAttributes(tx)
	if err != nil {
		return ShopBatch{}, err
	}
	for _, t := range st.Config.Tiers {
		if t.Count == 0 {
			continue
		}
		var ids []uint64
		var gear []string
		if t.Quality == 0 {
			for k := range gearProfiles {
				gear = append(gear, k)
			}
			rand.Shuffle(len(gear), func(i, j int) { gear[i], gear[j] = gear[j], gear[i] })
		} else {
			if err := legacyPool(activeCatalogVersions(tx)).Select("v.id").Where("v.quality = ?", t.Quality).Pluck("v.id", &ids).Error; err != nil {
				return ShopBatch{}, err
			}
			// Never substitute a different quality if the catalog is depleted.
			if len(ids) == 0 {
				continue
			}
			rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		}
		for i := 0; i < t.Count; i++ {
			p := ShopProduct{BatchID: st.Batch.ID, Stock: t.Stock, UnitPrice: t.UnitPrice, Enabled: true}
			if t.Quality == 0 {
				p.Product = gearProduct(gameGear{Kind: gear[i%len(gear)]}, custom)
			} else {
				level := t.drawLevel()
				card, err := cardProduct(tx, Asset{Kind: "card"}, ids[i%len(ids)], level, 0)
				if err != nil {
					return ShopBatch{}, err
				}
				if card.Quality != t.Quality {
					return ShopBatch{}, ErrConflict
				}
				p.Product = card
				p.UnitPrice = t.UnitPrice * t.Multipliers[level-1] / 100
			}
			products = append(products, p)
		}
	}
	if len(products) > 0 {
		if err := tx.CreateInBatches(&products, 40).Error; err != nil {
			return ShopBatch{}, err
		}
	}
	return st.Batch, expectRows(tx.Model(&st).Updates(map[string]any{"batch_id": st.Batch.ID, "batch_expires_at": st.Batch.ExpiresAt}), 1)
}
