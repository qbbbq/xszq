package game

import (
	"slices"

	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameTactics struct {
	OwnerID uint64          `gorm:"primaryKey;autoIncrement:false"`
	Plan    match.SetPieces `gorm:"serializer:json;type:text;not null"`
}

func tacticSlots(p *match.SetPieces) [8]*uint64 {
	return [8]*uint64{&p.Penalty[0], &p.Penalty[1], &p.Direct[0], &p.Direct[1], &p.Indirect, &p.LeftCorner, &p.RightCorner, &p.ThrowIn}
}

// Substitutes remain eligible for future lineups; returned players do not.
func ownedTactics(tx *gorm.DB, owner uint64, plan match.SetPieces) (match.SetPieces, error) {
	slots := tacticSlots(&plan)
	var ids []uint64
	for _, id := range slots {
		if *id != 0 {
			ids = append(ids, *id)
		}
	}
	if len(ids) == 0 {
		return plan, nil
	}
	var owned []uint64
	if err := tx.Model(&gamePlayer{}).Where("owner_id = ? AND id IN ?", owner, ids).Pluck("id", &owned).Error; err != nil {
		return plan, err
	}
	for _, id := range slots {
		if !slices.Contains(owned, *id) {
			*id = 0
		}
	}
	return plan, nil
}

func (s *Service) Tactics(owner uint64) (match.SetPieces, error) {
	return loadTactics(s.db, owner)
}

func loadTactics(tx *gorm.DB, owner uint64) (match.SetPieces, error) {
	var row gameTactics
	if !safeCatalogID(owner) {
		return row.Plan, ErrUnauthorized
	}
	if err := tx.Where("owner_id = ?", owner).Limit(1).Find(&row).Error; err != nil {
		return match.SetPieces{}, publicError(err)
	}
	plan, err := ownedTactics(tx, owner, row.Plan)
	return plan, publicError(err)
}

func (s *Service) SaveTactics(owner uint64, p match.SetPieces) error {
	if !safeCatalogID(owner) {
		return ErrUnauthorized
	}
	if !slices.Contains([]string{"", "auto", "near", "far", "center", "short", "edge"}, p.CornerPlan) {
		return ErrInvalid
	}
	for _, pair := range [][2]uint64{p.Penalty, p.Direct} {
		if pair[0] != 0 && pair[0] == pair[1] {
			return ErrInvalid
		}
	}
	for _, id := range tacticSlots(&p) {
		if *id != 0 && !safeCatalogID(*id) {
			return ErrInvalid
		}
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Model(&gameAccount{}).Where("id = ?", owner).UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
				return err
			}
		}
		var a gameAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND is_bot = ?", owner, false).Take(&a).Error; err != nil {
			return catalogNotFound(err)
		}
		valid, err := ownedTactics(tx, owner, p)
		if err != nil {
			return err
		}
		if valid != p {
			return ErrInvalid
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&gameTactics{owner, p}).Error
	}))
}
