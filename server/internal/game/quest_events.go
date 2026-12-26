package game

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func questMatchEvents(tx *gorm.DB, home, away uint64, kind string, score [2]int) error {
	// Publishing the report runs in a different transaction from kickoff.
	// Lock both human accounts in a stable order before updating progress or XP.
	var accounts []gameAccount
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
		Where("id IN ? AND is_bot = ?", []uint64{home, away}, false).Order("id").Find(&accounts).Error; err != nil {
		return err
	}
	now := time.Now()
	for _, account := range accounts {
		owner := account.ID
		side := 0
		if owner == away {
			side = 1
		}
		if err := questEvent(tx, owner, "match", 1, now); err != nil {
			return err
		}
		if kind == "friendly" {
			if err := questEvent(tx, owner, "friendly", 1, now); err != nil {
				return err
			}
		}
		if score[side] > score[1-side] {
			if err := questEvent(tx, owner, "win", 1, now); err != nil {
				return err
			}
		}
		if score[side] > 0 {
			if err := questEvent(tx, owner, "goal", score[side], now); err != nil {
				return err
			}
		}
	}
	return nil
}
