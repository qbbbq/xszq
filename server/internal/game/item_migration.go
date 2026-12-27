package game

import (
	"errors"

	"gorm.io/gorm"
)

var ErrItemUpgradeRequired = errors.New("item schema mismatch: offline item conversion required")

type gameItemVersion struct {
	Version int `gorm:"primaryKey;autoIncrement:false"`
}

func itemSchemaCurrent(db *gorm.DB) (bool, error) {
	if !db.Migrator().HasTable(&gameItemVersion{}) {
		return false, nil
	}
	var versions []gameItemVersion
	if err := db.Find(&versions).Error; err != nil {
		return false, err
	}
	if len(versions) != 1 || versions[0].Version != 2 {
		return false, ErrItemUpgradeRequired
	}
	if _, err := itemPermissions(db); err != nil {
		return false, err
	}
	for _, q := range []*gorm.DB{
		db.Model(&gameItem{}),
		db.Model(&Listing{}).Where("kind = 'item' AND status = 'active'"),
		db.Model(&ShopProduct{}).Where("kind = 'item' AND enabled = ?", true),
	} {
		var n int64
		if err := q.Where("item NOT BETWEEN ? AND ?", NormalItem, VeteranPackItem).Count(&n).Error; err != nil {
			return false, err
		}
		if n != 0 {
			return false, ErrItemUpgradeRequired
		}
	}
	return true, nil
}

// CheckItemSchema also protects service starts that skip migrations.
func CheckItemSchema(db *gorm.DB) error {
	current, err := itemSchemaCurrent(db)
	if err != nil {
		return publicError(err)
	}
	if !current {
		return ErrItemUpgradeRequired
	}
	return nil
}

func guardItemSchema(db *gorm.DB) (bool, error) {
	// Only expand a complete legacy permission table. Never reset existing flags.
	if db.Migrator().HasTable(&gameItemVersion{}) && db.Migrator().HasTable(&ItemPermission{}) {
		var rows []ItemPermission
		if err := db.Order("item").Find(&rows).Error; err != nil {
			return false, err
		}
		if len(rows) == FragmentItem-NormalItem+1 {
			for i, p := range rows {
				if p.Item != NormalItem+i {
					return false, ErrItemUpgradeRequired
				}
			}
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(&[]ItemPermission{{OrangePackItem, true}, {VeteranPackItem, true}}).Error; err != nil {
					return err
				}
				_, err := itemSchemaCurrent(tx)
				return err
			})
			if err != nil {
				return false, err
			}
		}
	}
	current, err := itemSchemaCurrent(db)
	if err != nil || current {
		return current, err
	}
	for _, m := range []any{&gameItem{}, &Listing{}, &ShopProduct{}, &ItemPermission{}} {
		if db.Migrator().HasTable(m) {
			return false, ErrItemUpgradeRequired
		}
	}
	return false, nil
}

func initializeItems(tx *gorm.DB) error {
	if err := tx.Migrator().CreateTable(&ItemPermission{}, &gameItemVersion{}); err != nil {
		return err
	}
	for i := range itemCatalog {
		if err := tx.Create(&ItemPermission{Item: NormalItem + i, Tradable: true}).Error; err != nil {
			return err
		}
	}
	// Allocate fresh product IDs so that old quotes can never refer to new stock.
	for i, price := range []int64{100, 1000} {
		p := ShopProduct{Product: itemProduct(NormalItem + i), Stock: 10000, UnitPrice: price, Enabled: true}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
	}
	return tx.Create(&gameItemVersion{Version: 2}).Error
}

// ConvertLegacyItems is deliberately separate from startup and catalog upgrades.
func ConvertLegacyItems(db *gorm.DB) error {
	if db.Dialector.Name() != "sqlite" {
		return ErrInvalid
	}
	return sqliteCatalogTransaction(db, func(tx *gorm.DB) error {
		current, err := itemSchemaCurrent(tx)
		if err != nil || current {
			return err
		}
		for _, m := range []any{&gameAccount{}, &gameItem{}, &Listing{}, &ShopProduct{}, &Trade{}, &ExchangeRules{}} {
			if !tx.Migrator().HasTable(m) {
				return ErrInvalid
			}
		}
		for _, q := range []*gorm.DB{tx.Model(&gameItem{}), tx.Model(&Listing{}).Where("kind = 'item'"), tx.Model(&ShopProduct{}).Where("kind = 'item'")} {
			var n int64
			if err := q.Where("item NOT BETWEEN 1 AND 9").Count(&n).Error; err != nil {
				return err
			}
			if n != 0 {
				return ErrInvalid
			}
		}
		if err := ensureShopVersions(tx); err != nil {
			return err
		}
		// Listings reserve part of quantity; settled units have already been deducted.
		if err := tx.Model(&Listing{}).Where("kind = 'item' AND status = 'active'").Update("status", "forced").Error; err != nil {
			return err
		}
		if err := tx.Model(&ShopProduct{}).Where("kind = 'item' AND enabled = ?", true).Update("enabled", false).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO game_items(owner_id,item,quantity,locked)
 SELECT owner_id,CASE WHEN item=9 THEN 102 ELSE 101 END,SUM(quantity),MAX(locked)
 FROM game_items WHERE item BETWEEN 1 AND 9 GROUP BY owner_id,CASE WHEN item=9 THEN 102 ELSE 101 END`).Error; err != nil {
			return err
		}
		if err := tx.Where("item BETWEEN 1 AND 9").Delete(&gameItem{}).Error; err != nil {
			return err
		}
		return initializeItems(tx)
	})
}
