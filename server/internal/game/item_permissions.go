package game

import (
	"time"

	"gorm.io/gorm"
)

type ItemPermission struct {
	Item     int  `json:"item" gorm:"primaryKey;autoIncrement:false"`
	Tradable bool `json:"tradable" gorm:"not null"`
}

func (ItemPermission) TableName() string { return "game_item_permissions" }

type ItemInfo struct {
	ItemPermission
	Name  string `json:"name"`
	Usage string `json:"usage"`
}

func itemPermissions(tx *gorm.DB) ([]ItemInfo, error) {
	var rows []ItemPermission
	if err := tx.Order("item").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != len(itemCatalog) {
		return nil, errInternal
	}
	out := make([]ItemInfo, len(rows))
	for i, p := range rows {
		if p.Item != NormalItem+i {
			return nil, errInternal
		}
		out[i] = ItemInfo{p, itemCatalog[i].Name, itemCatalog[i].Usage}
	}
	return out, nil
}

func (s *Service) AdminItemPermissions() ([]ItemInfo, error) {
	items, err := itemPermissions(s.db)
	return items, publicError(err)
}

func checkTradable(tx *gorm.DB, item int) error {
	if !validItem(item) {
		return ErrInvalid
	}
	var p ItemPermission
	if err := tx.First(&p, item).Error; err != nil {
		return err
	}
	if !p.Tradable {
		return ErrInvalid
	}
	return nil
}

func (s *Service) AdminSetItemPermission(operator, key string, in ItemPermission) (ItemInfo, error) {
	if !validItem(in.Item) {
		return ItemInfo{}, ErrInvalid
	}
	return exchangeWrite(s, 0, operator, key, "admin_item_permission", in, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (ItemInfo, error) {
		if err := tx.Model(&in).Update("tradable", in.Tradable).Error; err != nil {
			return ItemInfo{}, err
		}
		if !in.Tradable {
			if err := tx.Model(&Listing{}).Where("kind = 'item' AND item = ? AND status = 'active' AND expires_at > ?", in.Item, time.Now().UnixMilli()).Update("status", "forced").Error; err != nil {
				return ItemInfo{}, err
			}
		}
		items, err := itemPermissions(tx)
		if err != nil {
			return ItemInfo{}, err
		}
		return items[in.Item-NormalItem], nil
	})
}
