package game

import "gorm.io/gorm"

// UpgradeStarterOnly is the offline, additive upgrade for an existing item-v2
// database. MySQL commits DDL separately. Add the backward-compatible column
// first; leave the two permissions until the final checked transaction.
func UpgradeStarterOnly(db *gorm.DB) error {
	var versions []gameItemVersion
	if err := db.Find(&versions).Error; err != nil || len(versions) != 1 || versions[0].Version != 2 {
		return ErrItemUpgradeRequired
	}
	var rows []ItemPermission
	if err := db.Order("item").Find(&rows).Error; err != nil || (len(rows) != 9 && len(rows) != 11) {
		return ErrItemUpgradeRequired
	}
	for i, p := range rows {
		if p.Item != NormalItem+i {
			return ErrItemUpgradeRequired
		}
	}
	if _, err := readStarterKit(db, false); err != nil {
		return publicError(err)
	}
	if !db.Migrator().HasColumn(&gameStarterKit{}, "Vouchers") {
		if err := db.Migrator().AddColumn(&gameStarterKit{}, "Vouchers"); err != nil {
			return publicError(err)
		}
	}
	if _, err := readStarterKit(db, false); err != nil {
		return publicError(err)
	}
	current, err := guardItemSchema(db)
	if err != nil {
		return publicError(err)
	}
	if !current {
		return ErrItemUpgradeRequired
	}
	return nil
}
