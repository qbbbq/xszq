package game

import (
	"time"

	"gorm.io/gorm"
)

const leagueHistorySize = 5

// Restrict every read (including counts) before pagination. GroupAt is Friday;
// the first eligible midnight is Sunday in Beijing, even if rest was set early.
func publishedMembership(db *gorm.DB, owner uint64, now time.Time) *gorm.DB {
	cutoff := leagueTime(now, "00:00").AddDate(0, 0, -1)
	return db.Model(&gameLeagueSeason{}).
		Joins("JOIN game_league_entries e ON e.season_id = game_league_seasons.id").
		Where("e.owner_id = ? AND game_league_seasons.phase = ? AND game_league_seasons.group_at < ?", owner, "rest", cutoff.Unix())
}

type LeagueHonors struct {
	Seasons   int `json:"seasons"`
	Champions int `json:"first"`
	RunnersUp int `json:"second"`
	Bronzes   int `json:"third"`
	Best      int `json:"best"`
	Wins      int `json:"wins"`
	Draws     int `json:"draws"`
	Losses    int `json:"losses"`
}
type leagueSeasonResult struct {
	Movement *leagueMovement `json:"movement,omitempty"`
	SeasonID uint64          `json:"season_id"`
	Name     string          `json:"name"`
	Group    int             `json:"group"`
	Size     int             `json:"size"`
	Place    int             `json:"place"`
	Points   int             `json:"points"`
	Wins     int             `json:"wins"`
	Draws    int             `json:"draws"`
	Losses   int             `json:"losses"`
	Goals    int             `json:"goals"`
	Against  int             `json:"against"`
}
type LeagueHistory struct {
	Honors LeagueHonors         `json:"honors"`
	Items  []leagueSeasonResult `json:"items"`
	Page   int                  `json:"page"`
	Pages  int                  `json:"pages"`
}

func (s *Service) LeagueHistory(owner uint64, page int) (LeagueHistory, error) {
	return s.leagueHistory(owner, page, time.Now())
}

// Read the settled places, never re-rank teams or decompress match reports.
func (s *Service) leagueHistory(owner uint64, page int, now time.Time) (LeagueHistory, error) {
	if page < 1 || owner == 0 {
		return LeagueHistory{}, ErrInvalid
	}
	out := LeagueHistory{Page: page, Items: []leagueSeasonResult{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		eligible := func() *gorm.DB { return publishedMembership(tx, owner, now).Where("e.place > 0") }
		if err := eligible().Select(`COUNT(*) AS seasons, COALESCE(MIN(e.place),0) AS best,
   COUNT(CASE WHEN e.place = 1 THEN 1 END) AS champions,
   COUNT(CASE WHEN e.place = 2 THEN 1 END) AS runners_up,
   COUNT(CASE WHEN e.place = 3 THEN 1 END) AS bronzes,
   COALESCE(SUM(e.wins),0) AS wins, COALESCE(SUM(e.draws),0) AS draws,
   COALESCE(SUM(e.losses),0) AS losses`).Scan(&out.Honors).Error; err != nil {
			return err
		}
		out.Pages = (out.Honors.Seasons + leagueHistorySize - 1) / leagueHistorySize
		if page > out.Pages {
			return nil
		}
		var rows []struct {
			SeasonID                                                    uint64
			Config                                                      LeagueConfig `gorm:"serializer:json"`
			GroupNo, Place, Points, Wins, Draws, Losses, Goals, Against int
		}
		if err := eligible().Select("e.season_id, game_league_seasons.config, e.group_no, e.place, e.points, e.wins, e.draws, e.losses, e.goals, e.`against`").
			Order("e.season_id DESC").Limit(leagueHistorySize).Offset((page - 1) * leagueHistorySize).Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			out.Items = append(out.Items, leagueSeasonResult{Movement: r.Config.movement(r.GroupNo, r.Place), SeasonID: r.SeasonID, Name: r.Config.Name, Group: r.GroupNo, Size: r.Config.GroupSize, Place: r.Place, Points: r.Points, Wins: r.Wins, Draws: r.Draws, Losses: r.Losses, Goals: r.Goals, Against: r.Against})
		}
		return nil
	})
	if err != nil {
		return LeagueHistory{}, err
	}
	return out, nil
}
