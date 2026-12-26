package game

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

type TeamQuery struct {
	Page, Low, High int
	Kind, Keyword   string
	FormationID     uint64
}

type TeamSummary struct {
	ID         uint64 `json:"id"`
	Club       string `json:"club"`
	Manager    string `json:"manager"`
	IsBot      bool   `json:"is_bot"`
	AvatarSeed uint64 `json:"avatar_seed"`
	Formation  string `json:"formation"`
	Score      int    `json:"score"`
}

type TeamPage struct {
	Items []TeamSummary `json:"items"`
	Total int64         `json:"total"`
}

func (s *Service) ListTeams(q TeamQuery) (TeamPage, error) {
	return s.Opponents(0, q, false)
}

func (s *Service) Managers(owner uint64, n int) (TeamPage, error) {
	page := TeamPage{Items: []TeamSummary{}}
	if !safeCatalogID(owner) || n < 1 || n > 10000000 {
		return page, ErrInvalid
	}
	q := s.db.Model(&gameAccount{}).Where("id <> ?", owner)
	if err := q.Count(&page.Total).Error; err != nil {
		return page, errInternal
	}
	err := q.Select("id, manager, club, is_bot, COALESCE(NULLIF(avatar_seed, 0), id) AS avatar_seed").Order("is_bot ASC, id ASC").Offset((n - 1) * 6).Limit(6).Scan(&page.Items).Error
	return page, publicError(err)
}

func (s *Service) Opponents(exclude uint64, q TeamQuery, desc bool) (TeamPage, error) {
	page := TeamPage{Items: []TeamSummary{}}
	if q.Page < 1 || q.Page > 10000000 || q.Low < 0 || q.High < q.Low || q.High > 6993 || utf8.RuneCountInString(q.Keyword) > 64 || q.Kind != "" && q.Kind != "bot" && q.Kind != "human" {
		return page, ErrInvalid
	}
	query := s.db.Table("game_accounts a").Joins("LEFT JOIN game_lineups l ON l.owner_id = a.id")
	limit := 20
	if exclude != 0 {
		query = query.Where("a.id <> ?", exclude)
		limit = 7
	}
	if q.Kind != "" {
		query = query.Where("a.is_bot = ?", q.Kind == "bot")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		id, _ := strconv.ParseUint(kw, 10, 64)
		like := literalLike(kw)
		if exclude != 0 {
			query = query.Where("a.club LIKE ? ESCAPE '!'", like)
		} else {
			query = query.Where("(a.id = ? OR a.club LIKE ? ESCAPE '!' OR a.manager LIKE ? ESCAPE '!')", id, like, like)
		}
	}
	var fallback uint64
	if err := s.db.Model(&gameFormation{}).Where("enabled = ?", true).Order("id").Limit(1).Pluck("id", &fallback).Error; err != nil {
		return page, errInternal
	}
	if q.FormationID != 0 {
		query = query.Where("COALESCE(l.formation_id, ?) = ?", fallback, q.FormationID)
	}
	// Only the unfiltered admin ordering is independent of the live score.
	paged := exclude == 0 && q.Low == 0 && q.High == 6993
	if paged {
		if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
			return page, errInternal
		}
		query = query.Limit(limit).Offset(limit * (q.Page - 1))
	}
	err := scanTeamScores(s.db, query, fallback, func(c TeamSummary) {
		if c.Score >= q.Low && c.Score <= q.High && (exclude == 0 || c.Score > 0) {
			page.Items = append(page.Items, c)
		}
	})
	if err != nil || paged {
		return page, publicError(err)
	}
	if exclude != 0 {
		slices.SortFunc(page.Items, func(a, b TeamSummary) int {
			if a.IsBot != b.IsBot {
				if a.IsBot {
					return 1
				}
				return -1
			}
			if a.Score == b.Score {
				return cmp.Compare(a.ID, b.ID)
			}
			if desc {
				return cmp.Compare(b.Score, a.Score)
			}
			return cmp.Compare(a.Score, b.Score)
		})
	}
	page.Total = int64(len(page.Items))
	start := min(limit*(q.Page-1), len(page.Items))
	page.Items = page.Items[start:min(start+limit, len(page.Items))]
	return page, nil
}

func scanTeamScores(tx, query *gorm.DB, fallback uint64, visit func(TeamSummary)) error {
	const batch = 128
	forms := map[uint64]Formation{0: {}}
	// Identical legacy squads differ only in instance IDs. Cache scores, never slots.
	legacy := make(map[[7]uint64]int)
	query = query.Select("a.id, a.manager, a.club, a.is_bot, COALESCE(NULLIF(a.avatar_seed, 0), a.id) AS avatar_seed, l.formation_id, l.slots").Order("a.id DESC")
	var cursor uint64
	for {
		var candidates []struct {
			TeamSummary `gorm:"embedded"`
			FormationID uint64
			Slots       [7]uint64 `gorm:"serializer:json"`
		}
		chunk := query.Session(&gorm.Session{})
		if cursor != 0 {
			chunk = chunk.Where("a.id < ?", cursor)
		}
		if _, limited := chunk.Statement.Clauses["LIMIT"]; !limited {
			chunk = chunk.Limit(batch)
		}
		if err := chunk.Find(&candidates).Error; err != nil {
			return err
		}
		if len(candidates) == 0 {
			return nil
		}
		owners := make([]uint64, len(candidates))
		for i, c := range candidates {
			owners[i] = c.ID
		}
		var rows []struct {
			OwnerID, VersionID uint64
			LineupPlayer       `gorm:"embedded"`
		}
		if err := lineupPlayers(tx).Select("p.owner_id, p.version_id, p.id, p.starter, v.player_id AS identity, profile.positions, "+lineupRating).Where("p.starter = ? AND p.owner_id IN ?", true, owners).Find(&rows).Error; err != nil {
			return err
		}
		type squad struct {
			players  []LineupPlayer
			versions [7]uint64
		}
		byOwner := make(map[uint64]*squad, len(owners))
		for _, r := range rows {
			s := byOwner[r.OwnerID]
			if s == nil {
				s = &squad{players: make([]LineupPlayer, 0, 7)}
				byOwner[r.OwnerID] = s
			}
			if len(s.players) < 7 {
				s.versions[len(s.players)] = r.VersionID
			}
			s.players = append(s.players, r.LineupPlayer)
		}
		for _, c := range candidates {
			id := c.FormationID
			if id == 0 {
				id = fallback
			}
			f, ok := forms[id]
			if !ok {
				var err error
				f, err = loadFormation(tx, id)
				if err != nil {
					return err
				}
				forms[id] = f
			}
			c.Formation = f.Name
			if s := byOwner[c.ID]; s != nil && len(s.players) == 7 && f.Enabled {
				if c.FormationID == 0 {
					score, ok := legacy[s.versions]
					if !ok {
						choice := bestLineup(f, s.players, true)
						if len(choice.Missing) == 0 {
							score = choice.Score
						}
						legacy[s.versions] = score
					}
					c.Score = score
				} else {
					score, err := scoreSlots(gameLineup{FormationID: id, Slots: c.Slots}, f, s.players)
					if err != nil && !errors.Is(err, ErrInvalid) {
						return err
					}
					c.Score = score
				}
			}
			visit(c.TeamSummary)
		}
		if len(candidates) < batch {
			return nil
		}
		cursor = owners[len(owners)-1]
	}
}
