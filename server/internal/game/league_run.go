package game

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) pauseLeague(id uint64, pause bool) error {
	write := s.db.Model(&gameLeagueSeason{}).Where("id = ? AND active = ? AND paused = ?", id, true, !pause).Update("paused", pause)
	if write.Error == nil && write.RowsAffected != 1 {
		return ErrConflict
	}
	return write.Error
}

func pendingLeague(tx *gorm.DB, id uint64) *gorm.DB {
	return tx.Model(&gameLeagueMatch{}).Where("season_id = ? AND done = ?", id, false).Order("due_at, group_no, ordinal")
}

// Persist the lineup and seed before simulation. A failed result transaction
// must replay this snapshot, not the teams' new lineups.
func (s *Service) freezeNext(id uint64, now time.Time, limit int64) (gameLeagueMatch, error) {
	var row gameLeagueMatch
	err := s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "playing" {
			return ErrConflict
		}
		err := pendingLeague(tx, id).Where("due_at <= ?", limit).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil || len(row.Snapshot) != 0 {
			return err
		}
		var accounts []gameAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id IN ?", []uint64{row.Home, row.Away}).Order("id").Find(&accounts).Error; err != nil {
			return err
		}
		if len(accounts) != 2 {
			return ErrConflict
		}
		if err := lockFormations(tx); err != nil {
			return err
		}
		var teams [2]fixtureTeam
		for i, owner := range []uint64{row.Home, row.Away} {
			teams[i], _, err = competitionTeam(tx, owner)
			if err != nil {
				return err
			}
		}
		row.Snapshot, err = freezeCurrentFixture(tx, "league", now.Unix(), rand.Uint32(), teams)
		if err != nil {
			return err
		}
		return expectRows(tx.Model(&row).Update("snapshot", row.Snapshot), 1)
	})
	return row, err
}

func (s *Service) scoreLeague(row gameLeagueMatch) error {
	report, err := playFixture(row.Snapshot)
	if err != nil {
		return err
	}
	// Compress outside the standings transaction. Keep every trajectory frame.
	var raw bytes.Buffer
	z, err := gzip.NewWriterLevel(&raw, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(z).Encode(report); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	summary, err := json.Marshal(leagueGame{Round: row.Round, Home: report.Clubs[0], Away: report.Clubs[1], Score: report.Score})
	if err != nil {
		return err
	}
	return s.leagueWrite(row.SeasonID, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "playing" {
			return ErrConflict
		}
		write := tx.Model(&row).Where("done = ?", false).Updates(map[string]any{"done": true, "report": raw.Bytes(), "summary": summary})
		if write.Error != nil || write.RowsAffected == 0 {
			return write.Error
		}
		for i, owner := range []uint64{row.Home, row.Away} {
			goals, against := report.Score[i], report.Score[1-i]
			result, points := "draws", season.Config.Draw
			if goals > against {
				result, points = "wins", season.Config.Win
			} else if goals < against {
				result, points = "losses", season.Config.Loss
			}
			update := tx.Model(&gameLeagueEntry{}).Where("season_id = ? AND group_no = ? AND owner_id = ?", row.SeasonID, row.GroupNo, owner).
				Updates(map[string]any{
					result:    gorm.Expr(result + " + 1"),
					"club":    report.Clubs[i],
					"points":  gorm.Expr("points + ?", points),
					"goals":   gorm.Expr("goals + ?", goals),
					"against": gorm.Expr("`against` + ?", against),
				})
			if err := expectRows(update, 1); err != nil {
				return err
			}
		}
		return finishMatch(tx, row.Home, row.Away, "league", report)
	})
}

func (s *Service) settleLeague(id uint64, now time.Time) error {
	return s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "playing" || now.Before(season.releaseTime()) || season.Groups < 1 {
			return ErrConflict
		}
		c := season.Config
		games := c.GroupSize - 1
		if c.Double {
			games *= 2
		}
		for g := 1; g <= season.Groups; g++ {
			var done int64
			if err := tx.Model(&gameLeagueMatch{}).Where("season_id = ? AND group_no = ? AND done = ?", id, g, true).Count(&done).Error; err != nil {
				return err
			}
			var entries []gameLeagueEntry
			if err := tx.Where("season_id = ? AND group_no = ?", id, g).Order("points DESC, (goals - `against`) DESC, goals DESC, owner_id ASC").Find(&entries).Error; err != nil {
				return err
			}
			if len(entries) != c.GroupSize || done != int64(games*c.GroupSize/2) {
				return ErrConflict
			}
			for i, e := range entries {
				if e.Wins+e.Draws+e.Losses != games {
					return ErrConflict
				}
				if err := expectRows(tx.Model(&e).Update("place", i+1), 1); err != nil {
					return err
				}
			}
		}
		return tx.Model(season).Update("phase", "rest").Error
	})
}

func (s *Service) nextLeague(id uint64, now time.Time) error {
	return s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "rest" || now.Before(season.releaseTime().AddDate(0, 0, 1)) {
			return ErrConflict
		}
		c := season.Config
		closeAt, _ := c.deadlines(now)
		if !now.Before(closeAt) {
			return nil // Don't invent missed weeks with no opportunity to sign up.
		}
		if err := tx.Model(season).Update("active", nil).Error; err != nil {
			return err
		}
		if c.Name == fmt.Sprintf("第%d赛季联赛", id) {
			c.Name = fmt.Sprintf("第%d赛季联赛", id+1)
		}
		_, err := New(tx, s.demo).openLeague(c.forNewSeason(), leagueTime(closeAt, "00:00").AddDate(0, 0, -4))
		return err
	})
}

// TickLeague also runs on startup. All transitions are derived from committed
// state; there is no in-memory cursor to lose or advance twice.
func (s *Service) TickLeague(now time.Time) error {
	var season gameLeagueSeason
	err := s.db.Where("active = ?", true).Take(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil || season.Paused {
		return err
	}
	id := season.ID
	if season.Phase == "rest" {
		if season.Config.AutoNext && !now.Before(season.releaseTime().AddDate(0, 0, 1)) {
			return s.nextLeague(id, now)
		}
		return nil
	}
	if season.Phase == "signup" && now.Unix() >= season.CloseAt {
		if err := s.closeLeague(id); err != nil {
			return err
		}
		season.Phase = "closed"
	}
	if (season.Phase == "closed" || season.Phase == "drawn") && now.Unix() >= season.GroupAt {
		if err := s.groupLeague(id, now); err != nil {
			return err
		}
		season.Phase = "playing"
	}
	if season.Phase != "playing" {
		return nil
	}
	if err := s.runDue(id, now, now.Unix()); err != nil {
		return err
	}
	if !now.Before(season.releaseTime()) {
		return s.settleLeague(id, now)
	}
	return nil
}

func (s *Service) runDue(id uint64, now time.Time, limit int64) error {
	for {
		row, err := s.freezeNext(id, now, limit)
		if err != nil {
			return err
		}
		if row.SeasonID == 0 {
			break
		}
		if err := s.scoreLeague(row); err != nil {
			return err
		}
	}
	return nil
}
