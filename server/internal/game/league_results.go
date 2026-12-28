package game

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"time"
)

type leagueRank struct {
	Place   int    `json:"place"`
	Club    string `json:"club"`
	Wins    int    `json:"wins"`
	Draws   int    `json:"draws"`
	Losses  int    `json:"losses"`
	Goals   int    `json:"goals"`
	Against int    `json:"against"`
	Points  int    `json:"points"`
	Mine    bool   `json:"mine"`
}

type leagueGame struct {
	Round    int    `json:"round"`
	Home     string `json:"home"`
	Away     string `json:"away"`
	Score    [2]int `json:"score"`
	AwaySide bool   `json:"away_side,omitempty"`
}

type LeagueResults struct {
	Board    *leagueBoard    `json:"board,omitempty"`
	Movement *leagueMovement `json:"movement,omitempty"`
	SeasonID uint64          `json:"season_id"`
	Name     string          `json:"name"`
	Group    int             `json:"group"`
	Ranks    []leagueRank    `json:"ranks"`
	Games    []leagueGame    `json:"games"`
	Scoring  [3]int          `json:"scoring"`
}

// Filter by membership and publication before selecting a season, including
// direct replay lookups. A current, unpublished season never masks history.
func (s *Service) publishedLeague(owner, id uint64, now time.Time) (gameLeagueSeason, error) {
	var season gameLeagueSeason
	q := publishedMembership(s.db, owner, now).Select("game_league_seasons.*")
	if id != 0 {
		q = q.Where("e.season_id = ?", id)
	}
	if err := q.Order("e.season_id DESC").Take(&season).Error; err != nil {
		return season, catalogNotFound(err)
	}
	if !season.published(now) {
		return season, ErrNotFound
	}
	return season, nil
}

func (s *Service) LeagueResults(owner, id uint64) (LeagueResults, error) {
	return s.leagueResults(owner, id, time.Now())
}

func (s *Service) leagueResults(owner, id uint64, now time.Time) (LeagueResults, error) {
	var out LeagueResults
	season, err := s.publishedLeague(owner, id, now)
	if err != nil {
		return out, err
	}
	out.SeasonID, out.Name = season.ID, season.Config.Name
	var member gameLeagueEntry
	if err := s.db.Where("season_id = ? AND owner_id = ?", season.ID, owner).Take(&member).Error; err != nil {
		return out, catalogNotFound(err)
	}
	out.Group = member.GroupNo
	out.Movement = season.Config.movement(member.GroupNo, member.Place)
	if out.Movement != nil {
		out.Board, err = s.divisionBoard(season, member, out.Movement.Current)
		if err != nil {
			return LeagueResults{}, err
		}
	}
	out.Scoring = [3]int{season.Config.Win, season.Config.Draw, season.Config.Loss}
	var entries []gameLeagueEntry
	if err := s.db.Where("season_id = ? AND group_no = ?", season.ID, out.Group).Order("place").Find(&entries).Error; err != nil {
		return out, err
	}
	for _, e := range entries {
		out.Ranks = append(out.Ranks, leagueRank{e.Place, e.Club, e.Wins, e.Draws, e.Losses, e.Goals, e.Against, e.Points, e.OwnerID == owner})
	}
	var matches []gameLeagueMatch
	if err := s.db.Select("summary, away").Where("season_id = ? AND (home = ? OR away = ?)", season.ID, owner, owner).Order("`round`").Find(&matches).Error; err != nil {
		return out, err
	}
	for _, m := range matches {
		var game leagueGame
		if err := json.Unmarshal(m.Summary, &game); err != nil {
			return out, err
		}
		game.AwaySide = m.Away == owner
		out.Games = append(out.Games, game)
	}
	return out, nil
}

func (s *Service) LeagueReplay(owner, id uint64, round int) ([]byte, error) {
	return s.leagueReplay(owner, id, round, time.Now())
}

func (s *Service) leagueReplay(owner, id uint64, round int, now time.Time) ([]byte, error) {
	if id == 0 || round <= 0 {
		return nil, ErrInvalid
	}
	if _, err := s.publishedLeague(owner, id, now); err != nil {
		return nil, err
	}
	var row gameLeagueMatch
	err := s.db.Select("report").Where("season_id = ? AND `round` = ? AND (home = ? OR away = ?)", id, round, owner, owner).Take(&row).Error
	if err != nil {
		return nil, catalogNotFound(err)
	}
	if !bytes.HasPrefix(row.Report, []byte{0x1f, 0x8b}) {
		return row.Report, nil
	}
	z, err := gzip.NewReader(bytes.NewReader(row.Report))
	if err != nil {
		return nil, errInternal
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil {
		return nil, errInternal
	}
	return raw, nil
}
