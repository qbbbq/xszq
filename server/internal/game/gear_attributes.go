package game

import (
	"football/internal/attributes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type gameGearAttributes struct {
	Kind           string            `gorm:"primaryKey;size:16"`
	BaseAttributes attributes.Values `gorm:"serializer:json;type:text;not null"`
}

func loadGearAttributes(tx *gorm.DB) (map[string]attributes.Values, error) {
	var rows []gameGearAttributes
	if err := tx.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]attributes.Values{}
	for _, r := range rows {
		out[r.Kind] = r.BaseAttributes
	}
	return out, nil
}

func (s *Service) GearAttributes(kind string) (gearProfile, error) {
	if gearProfiles[kind].Name == "" {
		return gearProfile{}, ErrInvalid
	}
	custom, err := loadGearAttributes(s.db)
	return gameGear{Kind: kind}.profile(custom), publicError(err)
}

func (s *Service) SetGearAttributes(kind string, base attributes.Values) error {
	if gearProfiles[kind].Name == "" || !validAttributes(base) {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockExchange(tx); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Listing{}).Where("gear_kind = ? AND status = 'active' AND expires_at > ?", kind, time.Now().UnixMilli()).Count(&n).Error; err != nil {
			return err
		}
		if n != 0 {
			return ErrConflict
		}
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&gameGearAttributes{kind, base}).Error; err != nil {
			return err
		}
		// Refresh current shop quotes atomically. Completed trades remain immutable.
		current := tx.Model(&shopState{}).Select("batch_id").Where("batch_expires_at > ?", s.shopNow().UnixMilli())
		var products []ShopProduct
		if err := tx.Where("gear_kind = ? AND (batch_id = 0 OR batch_id IN (?))", kind, current).Find(&products).Error; err != nil {
			return err
		}
		for _, old := range products {
			next := old
			next.Attributes = base.Equipment(old.Level)
			next.Stats = next.Attributes.Summary()
			if next.Product == old.Product {
				continue
			}
			next.QuoteVersion++
			if err := saveShopChange(tx, old, next); err != nil {
				return err
			}
		}
		return nil
	}))
}
