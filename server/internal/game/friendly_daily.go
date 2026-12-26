package game

import (
	"time"

	"gorm.io/gorm"
)

type FriendlyDaily struct {
	Played  int64 `json:"played"`
	Limit   int64 `json:"limit"`
	ResetIn int64 `json:"reset_in"`
	Pending bool  `json:"pending"`
}

// A legacy frozen kickoff counts on its original date, even before recovery.
func dailyStarts(tx *gorm.DB, owner uint64, now time.Time) (FriendlyDaily, error) {
	d := now.In(questZone)
	start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, questZone)
	end := start.AddDate(0, 0, 1).Unix()
	q := FriendlyDaily{Limit: 500, ResetIn: end - now.Unix()}
	err := tx.Model(&gameContest{}).
		Where("owner_id = ? AND kind = ? AND started_at >= ? AND started_at < ?", owner, "friendly", start.Unix(), end).
		Count(&q.Played).Error
	return q, err
}

func (s *Service) FriendlyDaily(owner uint64) (FriendlyDaily, error) {
	var q FriendlyDaily
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		q, err = dailyStarts(tx, owner, s.contestNow())
		if err != nil {
			return err
		}
		var count int64
		err = tx.Model(&gameFriendlyCurrent{}).Where("owner_id = ?", owner).Count(&count).Error
		q.Pending = count > 0
		return err
	})
	return q, formationStoreError(err)
}
