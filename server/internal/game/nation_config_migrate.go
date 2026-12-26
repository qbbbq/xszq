package game

import "gorm.io/gorm"

func migrateNations(db *gorm.DB) error {
	if err := migrateNationConfig(db); err != nil {
		return err
	}
	return migrateNationPlay(db)
}
