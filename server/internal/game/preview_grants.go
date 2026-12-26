package game

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Grants outlive cards so consuming a preview never makes it eligible again.
type gamePreviewGrant struct {
	OwnerID   uint64 `gorm:"not null;uniqueIndex:ux_game_preview_owner_version"`
	VersionID uint64 `gorm:"not null;uniqueIndex:ux_game_preview_owner_version"`
}

func grantPreviews(tx *gorm.DB, owner uint64) error {
	for _, version := range []uint64{105, 301} {
		grant := gamePreviewGrant{OwnerID: owner, VersionID: version}
		write := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&grant)
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected == 1 {
			if err := expectRows(tx.Create(&gameCard{OwnerID: owner, VersionID: version, Level: 9}), 1); err != nil {
				return err
			}
		}
	}
	return nil
}
