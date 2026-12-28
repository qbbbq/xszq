package game

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

type LeagueAdminView struct {
	ID        uint64       `json:"id"`
	Phase     string       `json:"phase"`
	Paused    bool         `json:"paused"`
	Config    LeagueConfig `json:"config"`
	Humans    int64        `json:"humans"`
	Total     int64        `json:"total"`
	Done      int64        `json:"done"`
	NextRound int          `json:"next_round"`
}

func (s *Service) LeagueAdmin() (LeagueAdminView, error) {
	var season gameLeagueSeason
	err := s.db.Where("active = ?", true).Take(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return LeagueAdminView{Phase: "idle", Config: defaultLeagueConfig().forNewSeason()}, nil
	}
	v := LeagueAdminView{ID: season.ID, Phase: season.Phase, Paused: season.Paused, Config: season.Config}
	if err != nil {
		return v, err
	}
	if err := s.db.Model(&gameLeagueEntry{}).Where("season_id = ? AND bot = ?", v.ID, false).Count(&v.Humans).Error; err != nil {
		return v, err
	}
	if err := s.db.Model(&gameLeagueMatch{}).Where("season_id = ?", v.ID).Count(&v.Total).Error; err != nil {
		return v, err
	}
	if err := s.db.Model(&gameLeagueMatch{}).Where("season_id = ? AND done = ?", v.ID, true).Count(&v.Done).Error; err != nil {
		return v, err
	}
	err = s.db.Model(&gameLeagueMatch{}).Where("season_id = ? AND done = ?", v.ID, false).
		Select("COALESCE(MIN(`round`), 0)").Scan(&v.NextRound).Error
	return v, err
}

func (s *Service) ControlLeague(action string, id uint64, round int) error {
	return s.controlLeague(action, id, round, time.Now())
}

func (s *Service) controlLeague(action string, id uint64, round int, now time.Time) error {
	if (id == 0) != (action == "open") || (round != 0) != (action == "round") {
		return ErrInvalid
	}
	switch action {
	case "open":
		_, err := s.openLeague(defaultLeagueConfig().forNewSeason(), now)
		return err
	case "close":
		return s.closeLeague(id)
	case "group":
		return s.groupLeague(id, now)
	case "pause", "resume":
		return s.pauseLeague(id, action == "pause")
	case "round":
		var first gameLeagueMatch
		if err := pendingLeague(s.db, id).Select("`round`, due_at").Take(&first).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrConflict
			}
			return err
		}
		if first.Round != round {
			return ErrConflict
		}
		return s.runDue(id, now, first.DueAt)
	case "settle":
		return s.settleLeague(id, now)
	case "next":
		return s.nextLeague(id, now)
	default:
		return ErrInvalid
	}
}
