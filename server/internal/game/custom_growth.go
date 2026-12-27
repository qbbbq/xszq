package game

import (
	"football/internal/cards"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameCustomGrowth struct {
	VersionID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Factor    int    `gorm:"not null;check:factor BETWEEN 1 AND 500"`
}

func migrateCustomGrowth(db *gorm.DB) error {
	return db.AutoMigrate(&gameCustomGrowth{})
}

func configurableGrowth(q cards.Quality) bool {
	return q == cards.Legend || q == cards.Red || q == cards.Supreme
}

func growthFactor(q cards.Quality, custom int) int {
	// An explicit version setting, including 1.00, always wins over defaults.
	if configurableGrowth(q) && custom >= 1 && custom <= 500 {
		return custom
	}
	// Hundredths of one percent per level. Quality IDs are not rank ordered.
	switch q {
	case cards.Blue:
		return 105
	case cards.Purple:
		return 110
	case cards.Orange, cards.Veteran:
		return 120
	case cards.Legend, cards.Red:
		return 124
	case cards.Supreme:
		return 128
	default:
		return 100
	}
}

func (s *Service) CustomGrowth(id uint64) (int, error) {
	if !safeCatalogID(id) {
		return 0, ErrInvalid
	}
	var row struct {
		Quality cards.Quality
		Factor  int
	}
	err := s.db.Table("game_versions v").Select("v.quality, g.factor").
		Joins("LEFT JOIN game_custom_growths g ON g.version_id = v.id").
		Where("v.id = ? AND v.tombstoned = ?", id, false).Take(&row).Error
	if err != nil {
		return 0, publicError(catalogNotFound(err))
	}
	if !configurableGrowth(row.Quality) {
		return 0, ErrInvalid
	}
	return growthFactor(row.Quality, row.Factor), nil
}

func (s *Service) SetCustomGrowth(id uint64, factor int) error {
	if !safeCatalogID(id) || factor < 1 || factor > 500 {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		v, err := lockCatalogVersion(tx, id)
		if err != nil {
			return err
		}
		if !configurableGrowth(v.Quality) {
			return ErrInvalid
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "version_id"}}, DoUpdates: clause.AssignmentColumns([]string{"factor"})}).Create(&gameCustomGrowth{VersionID: id, Factor: factor}).Error
	}))
}
