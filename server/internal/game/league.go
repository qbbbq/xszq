package game

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameLeagueSeason struct {
	ID      uint64
	Active  *bool        `gorm:"uniqueIndex"` // true while current, NULL for archived seasons
	Config  LeagueConfig `gorm:"serializer:json;type:text;not null"`
	Phase   string       `gorm:"size:16"`
	Paused  bool
	OpenAt  int64
	CloseAt int64
	GroupAt int64
	Groups  int
}

type gameLeagueEntry struct {
	SeasonID uint64 `gorm:"primaryKey;autoIncrement:false;index:league_group"`
	OwnerID  uint64 `gorm:"primaryKey;autoIncrement:false"`
	GroupNo  int    `gorm:"index:league_group"`
	Seat     int
	Bot      bool
	Score    int
	Wins     int
	Draws    int
	Losses   int
	Goals    int
	Against  int
	Points   int
	Place    int
	Club     string `gorm:"size:128"`
}

// Registration and grouping need only the validated roster rating. Skills,
// equipment and private plans are read at kickoff, not for each candidate.
func leagueScore(tx *gorm.DB, owner uint64) (int, error) {
	line, err := currentLineup(tx, owner)
	if err != nil {
		return 0, err
	}
	if line == nil || !line.Valid {
		return 0, formationError(ErrInvalid, "球队阵容无效，请先在阵型设置中保存七名首发")
	}
	return line.Score, nil
}

// Called inside the formation edit transaction. Legacy teams without a saved
// lineup may still qualify through another enabled template.
func protectLeagueLineups(tx *gorm.DB, formation uint64) error {
	if !tx.Migrator().HasTable(&gameLeagueEntry{}) {
		return nil
	}
	var owners []uint64
	err := tx.Table("game_league_entries e").Joins("JOIN game_league_seasons s ON s.id = e.season_id").
		Joins("LEFT JOIN game_lineups l ON l.owner_id = e.owner_id").
		Where("s.active = ? AND s.phase <> ? AND (l.formation_id = ? OR l.owner_id IS NULL)", true, "rest", formation).
		Pluck("e.owner_id", &owners).Error
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if _, err := leagueScore(tx, owner); err != nil {
			if errors.Is(err, ErrInvalid) {
				return formationError(ErrConflict, "该修改会使已报名联赛的球队 #%d 阵容失效", owner)
			}
			return err
		}
	}
	return nil
}

func (s *Service) openLeague(c LeagueConfig, now time.Time) (gameLeagueSeason, error) {
	if err := c.validate(); err != nil {
		return gameLeagueSeason{}, err
	}
	if c.Divisions != nil {
		if c.Divisions.Version != 1 || c.GroupSize < 4 {
			return gameLeagueSeason{}, ErrInvalid
		}
		c.Divisions = &leagueDivisions{Version: 1}
	}
	closeAt, groupAt := c.deadlines(now)
	if !now.Before(closeAt) {
		return gameLeagueSeason{}, formationError(ErrConflict, "本周报名时间已过")
	}
	active := true
	season := gameLeagueSeason{Config: c, Phase: "signup", Active: &active, OpenAt: now.Unix(), CloseAt: closeAt.Unix(), GroupAt: groupAt.Unix()}
	err := s.db.Create(&season).Error
	if err != nil {
		var n int64
		if s.db.Model(&gameLeagueSeason{}).Where("active = ?", true).Count(&n).Error == nil && n > 0 {
			return gameLeagueSeason{}, ErrConflict
		}
	}
	return season, err
}

// SQLite has no SELECT FOR UPDATE. Acquire its writer lock before reading phase.
func (s *Service) leagueWrite(id uint64, fn func(*gorm.DB, *gameLeagueSeason) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Exec("UPDATE game_league_seasons SET paused = paused WHERE id = ?", id).Error; err != nil {
				return err
			}
		}
		var season gameLeagueSeason
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND active = ?", id, true).Take(&season).Error; err != nil {
			return catalogNotFound(err)
		}
		if season.Paused {
			return ErrConflict
		}
		return fn(tx, &season)
	})
}

func enterLeague(tx *gorm.DB, e gameLeagueEntry) error {
	if err := tx.Create(&e).Error; err != nil {
		return err
	}
	return tx.Create(&gameTeamReference{OwnerID: e.OwnerID, Source: fmt.Sprintf("league:%d", e.SeasonID)}).Error
}

func (s *Service) joinLeague(id, owner uint64, now time.Time) error {
	return s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "signup" || now.Unix() < season.OpenAt || now.Unix() >= season.CloseAt {
			return ErrConflict
		}
		var a gameAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", owner).Take(&a).Error; err != nil {
			return catalogNotFound(err)
		}
		if a.IsBot || owner == 0 {
			return ErrInvalid
		}
		var n int64
		if err := tx.Model(&gameLeagueEntry{}).Where("season_id = ? AND owner_id = ?", id, owner).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return formationError(ErrConflict, "本赛季已经报名")
		}
		if err := lockFormations(tx); err != nil {
			return err
		}
		score, err := leagueScore(tx, owner)
		if err != nil {
			return err
		}
		return enterLeague(tx, gameLeagueEntry{SeasonID: id, OwnerID: owner, Score: score})
	})
}

func (s *Service) closeLeague(id uint64) error {
	return s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "signup" {
			return ErrConflict
		}
		return tx.Model(season).Update("phase", "closed").Error
	})
}

func drawLeague(tx *gorm.DB, season *gameLeagueSeason) error {
	var ids []uint64
	if err := tx.Model(&gameLeagueEntry{}).Where("season_id = ?", season.ID).Order("owner_id").Pluck("owner_id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return formationError(ErrConflict, "没有真实玩家报名，不能分组")
	}
	c := season.Config
	groups, err := drawByTier(tx, season, ids)
	if err != nil {
		return err
	}
	if !c.Fill && len(ids) != len(groups)*c.GroupSize {
		return formationError(ErrConflict, "未开启电脑补位，还缺 %d 队", len(groups)*c.GroupSize-len(ids))
	}
	for i, group := range groups {
		for j, owner := range group {
			score, err := leagueScore(tx, owner)
			if err != nil {
				return err
			}
			if err := tx.Model(&gameLeagueEntry{}).Where("season_id = ? AND owner_id = ?", season.ID, owner).
				Updates(map[string]any{"group_no": i + 1, "seat": j + 1, "score": score}).Error; err != nil {
				return err
			}
		}
	}
	season.Groups, season.Phase = len(groups), "drawn"
	return tx.Model(season).Select("Groups", "Phase", "Config").Updates(season).Error
}

func fillLeagueGroup(tx *gorm.DB, season *gameLeagueSeason, group int) (int, error) {
	var entries []gameLeagueEntry
	if err := tx.Where("season_id = ? AND group_no = ?", season.ID, group).Find(&entries).Error; err != nil {
		return 0, err
	}
	c := season.Config
	if len(entries) == c.GroupSize {
		return 0, nil
	}
	sum, count := 0, 0
	for _, e := range entries {
		if !e.Bot {
			sum += e.Score
			count++
		}
	}
	if count == 0 || !c.Fill {
		return 0, ErrConflict
	}
	lo, hi := leagueBounds(sum, count, c.Spread)
	var candidates []uint64
	used := tx.Model(&gameLeagueEntry{}).Select("owner_id").Where("season_id = ?", season.ID)
	if err := tx.Model(&gameAccount{}).Where("is_bot = ? AND id NOT IN (?)", true, used).Order("id").Pluck("id", &candidates).Error; err != nil {
		return 0, err
	}
	seat := len(entries)
	add := func(owner uint64, score int) error {
		seat++
		return enterLeague(tx, gameLeagueEntry{SeasonID: season.ID, OwnerID: owner, GroupNo: group, Seat: seat, Bot: true, Score: score})
	}
	for _, owner := range candidates {
		var a gameAccount
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_bot = ?", owner, true).Take(&a).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return 0, err
		}
		score, err := leagueScore(tx, owner)
		if errors.Is(err, ErrInvalid) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if score >= lo && score <= hi {
			if err := add(owner, score); err != nil {
				return 0, err
			}
			if seat == c.GroupSize {
				return 0, nil
			}
		}
	}
	if !c.Generate {
		return c.GroupSize - seat, nil
	}
	pool, err := loadBotPool(tx)
	if err != nil {
		return 0, err
	}
	for seat < c.GroupSize {
		draft, err := pool.pick(max(7, lo), min(6993, hi), hi-lo, "", 0)
		if errors.Is(err, ErrInvalid) {
			break
		}
		if err != nil {
			return 0, err
		}
		owner, err := createBotTeam(tx, draft)
		if err != nil {
			return 0, err
		}
		if err := add(owner, draft.Score); err != nil {
			return 0, err
		}
	}
	return c.GroupSize - seat, nil
}

func (s *Service) groupLeague(id uint64, at time.Time) error {
	var groups int
	err := s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase == "closed" {
			if err := drawLeague(tx, season); err != nil {
				return err
			}
		}
		if season.Phase != "drawn" {
			return ErrConflict
		}
		groups = season.Groups
		return nil
	})
	if err != nil {
		return err
	}
	// Commit successful seats even when the pool cannot fill the entire group.
	for g := 1; g <= groups; g++ {
		var missing int
		err := s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
			if season.Phase != "drawn" {
				return ErrConflict
			}
			var err error
			missing, err = fillLeagueGroup(tx, season, g)
			return err
		})
		if err != nil {
			return err
		}
		if missing > 0 {
			return formationError(ErrConflict, "第 %d 组还缺 %d 支电脑队，已保留分组，请补充后重试", g, missing)
		}
	}
	return s.leagueWrite(id, func(tx *gorm.DB, season *gameLeagueSeason) error {
		if season.Phase != "drawn" {
			return ErrConflict
		}
		for g := 1; g <= groups; g++ {
			var ids []uint64
			if err := tx.Model(&gameLeagueEntry{}).Where("season_id = ? AND group_no = ?", id, g).Order("seat").Pluck("owner_id", &ids).Error; err != nil {
				return err
			}
			if len(ids) != season.Config.GroupSize {
				return ErrConflict
			}
			games := leagueSchedule(id, g, ids, season.Config, time.Unix(season.GroupAt, 0))
			if err := tx.CreateInBatches(&games, 100).Error; err != nil {
				return err
			}
		}
		return tx.Model(season).Update("phase", "playing").Error
	})
}
