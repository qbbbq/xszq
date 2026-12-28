package game

import (
	"time"

	"gorm.io/gorm"
)

// Only opt in when creating a standard weekly season, never when loading an
// active or archived snapshot. Nonstandard legacy competitions keep their rules.
func (c LeagueConfig) forNewSeason() LeagueConfig {
	if c.Divisions == nil && c.GroupSize == 16 {
		c.Divisions = &leagueDivisions{Version: 1}
	}
	return c
}

// V1 stores the last group number for each division in the existing season
// snapshot. Equal boundaries mean an empty tier. Nil is a pre-division season.
type leagueDivisions struct {
	Version int    `json:"version"`
	Ends    [3]int `json:"ends"`
}

type leagueMovement struct {
	Current int `json:"current"`
	Next    int `json:"next"`
	Slots   int `json:"slots"`
}

func (c LeagueConfig) movement(group, place int) *leagueMovement {
	d := c.Divisions
	if d == nil || d.Version != 1 || group < 1 || place < 1 || place > c.GroupSize || d.Ends[0] < 0 || d.Ends[1] < d.Ends[0] || d.Ends[2] < d.Ends[1] {
		return nil
	}
	for i, last := range d.Ends {
		if group > last {
			continue
		}
		slots := min(2, c.GroupSize/4)
		level := i + 1
		m := leagueMovement{level, level, slots}
		if place <= slots && level < 3 {
			m.Next++
		} else if place > c.GroupSize-slots && level > 1 {
			m.Next--
		}
		return &m
	}
	return nil
}

// Last published participation only, even for returning managers. A bot never
// earns a seat in a later division. Do not allocate by current squad rating.
func leagueTiers(tx *gorm.DB, season *gameLeagueSeason, owners []uint64) (map[uint64]int, error) {
	levels := make(map[uint64]int, len(owners))
	cutoff := leagueTime(time.Unix(season.OpenAt, 0), "00:00").AddDate(0, 0, -1).Unix()
	for start := 0; start < len(owners); start += 400 {
		ids := owners[start:min(start+400, len(owners))]
		last := tx.Table("game_league_entries le").Joins("JOIN game_league_seasons ls ON ls.id = le.season_id").
			Where("le.owner_id IN ? AND le.bot = ? AND le.place > 0 AND ls.phase = ? AND ls.group_at < ? AND ls.id < ?", ids, false, "rest", cutoff, season.ID).
			Select("le.owner_id, MAX(le.season_id) AS prior").Group("le.owner_id")
		var rows []struct {
			OwnerID        uint64
			GroupNo, Place int
			Config         LeagueConfig `gorm:"serializer:json"`
		}
		if err := tx.Table("game_league_entries e").Joins("JOIN (?) prev ON prev.owner_id = e.owner_id AND prev.prior = e.season_id", last).
			Joins("JOIN game_league_seasons s ON s.id = e.season_id").Select("e.owner_id,e.group_no,e.place,s.config").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Config.Divisions == nil {
				continue
			}
			m := r.Config.movement(r.GroupNo, r.Place)
			if m == nil {
				return nil, ErrConflict
			}
			levels[r.OwnerID] = m.Next
		}
	}
	return levels, nil
}

func drawByTier(tx *gorm.DB, season *gameLeagueSeason, ids []uint64) ([][]uint64, error) {
	c := season.Config
	if c.Divisions == nil {
		return splitLeagueGroups(ids, c.GroupSize), nil
	}
	if c.Divisions.Version != 1 {
		return nil, ErrConflict
	}
	levels, err := leagueTiers(tx, season, ids)
	if err != nil {
		return nil, err
	}
	var tiers [3][]uint64
	for _, id := range ids {
		idx := max(1, levels[id]) - 1
		tiers[idx] = append(tiers[idx], id)
	}
	var groups [][]uint64
	for i, tier := range tiers {
		groups = append(groups, splitLeagueGroups(tier, c.GroupSize)...)
		c.Divisions.Ends[i] = len(groups)
	}
	return groups, nil
}

// Same-tier comparison is informational. Only the settled group place moves a team.
// Return at most eight rows and a personal rank, never a list of account IDs.
type leagueBoard struct {
	Top   []leagueRank `json:"top"`
	Rank  int          `json:"rank"`
	Total int64        `json:"total"`
}

func (s *Service) divisionBoard(season gameLeagueSeason, member gameLeagueEntry, level int) (*leagueBoard, error) {
	ends := season.Config.Divisions.Ends
	low, high := 1, ends[level-1]
	if level > 1 {
		low = ends[level-2] + 1
	}
	scope := func() *gorm.DB {
		return s.db.Model(&gameLeagueEntry{}).Where("season_id = ? AND group_no BETWEEN ? AND ? AND place > 0", season.ID, low, high)
	}
	var rows []gameLeagueEntry
	if err := scope().Order("points DESC, (goals - `against`) DESC, goals DESC, owner_id ASC").Limit(8).Find(&rows).Error; err != nil {
		return nil, err
	}
	b := &leagueBoard{}
	if err := scope().Count(&b.Total).Error; err != nil {
		return nil, err
	}
	for i, e := range rows {
		mine := e.OwnerID == member.OwnerID
		if mine {
			b.Rank = i + 1
		}
		b.Top = append(b.Top, leagueRank{i + 1, e.Club, e.Wins, e.Draws, e.Losses, e.Goals, e.Against, e.Points, mine})
	}
	if b.Rank == 0 {
		var ahead int64
		gd := member.Goals - member.Against
		if err := scope().Where("(points > ? OR (points = ? AND (goals - `against` > ? OR (goals - `against` = ? AND (goals > ? OR (goals = ? AND owner_id < ?))))))", member.Points, member.Points, gd, gd, member.Goals, member.Goals, member.OwnerID).Count(&ahead).Error; err != nil {
			return nil, err
		}
		b.Rank = int(ahead) + 1
	}
	return b, nil
}
