package game

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PlayerAuditRow struct {
	ID        uint64   `json:"id"`
	PlayerID  uint64   `json:"player_id"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Country   string   `json:"country"`
	Quality   int      `json:"quality"`
	Rating    int      `json:"rating"`
	Suggested int      `json:"suggested"`
	Fixed     int      `json:"fixed"`
	Editable  bool     `json:"editable"`
	Issues    []string `json:"issues"`
}

type PlayerAuditChange struct {
	ID         uint64 `json:"id"`
	PlayerID   uint64 `json:"player_id"`
	Code       string `json:"code"`
	OldQuality int    `json:"old_quality"`
	OldRating  int    `json:"old_rating"`
	Quality    int    `json:"quality"`
	Rating     int    `json:"rating"`
}

var auditRanges = map[int][2]int{
	int(cards.Green): {1, 59}, int(cards.Blue): {60, 69}, int(cards.Purple): {70, 80},
	int(cards.Orange): {80, 99}, int(cards.Veteran): {85, 99},
}

func auditRecommendation(q, r int) (suggested, fixed int, valid bool) {
	bounds, ok := auditRanges[q]
	if !ok {
		return 0, 0, false
	}
	fixed = min(max(r, bounds[0]), bounds[1])
	valid = r == fixed
	// At 80 either is valid; orange has priority only for recommendations.
	for _, target := range []cards.Quality{cards.Orange, cards.Purple, cards.Blue, cards.Green, cards.Veteran} {
		if (q == int(cards.Veteran)) != (target == cards.Veteran) {
			continue
		}
		b := auditRanges[int(target)]
		if r >= b[0] && r <= b[1] {
			suggested = int(target)
			break
		}
	}
	return
}

func auditIdentity(v gameVersion, retiredBindings []uint64) bool {
	if !safeCatalogID(v.ID) || !safeCatalogID(v.PlayerID) || !catalogCode.MatchString(v.Code) {
		return false
	}
	// Source names, ratings, qualities and profile fields are editable, unlike the binding.
	src, bound := skillSources()[v.ID]
	if !bound {
		return v.SourceID == "" && !reservedSourceVersion(v.ID)
	}
	return src.PlayerID == v.PlayerID && src.Code == v.Code && src.SourceID == v.SourceID && !slices.Contains(retiredBindings, v.ID)
}

func auditTombstones(tx *gorm.DB) ([]uint64, error) {
	var ids []uint64
	err := tx.Model(&gameSourceBinding{}).Where("tombstoned = ?", true).Pluck("version_id", &ids).Error
	return ids, err
}

func (s *Service) PlayerAudit() ([]PlayerAuditRow, error) {
	rows := []PlayerAuditRow{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var versions []gameVersion
		if err := activeCatalogVersions(tx).Order("v.id").Scan(&versions).Error; err != nil {
			return err
		}
		retiredBindings, err := auditTombstones(tx)
		if err != nil {
			return err
		}
		var profiles []gameVersionProfile
		if err := tx.Find(&profiles).Error; err != nil {
			return err
		}
		byID := map[uint64]playerProfile{}
		for _, p := range profiles {
			byID[p.VersionID] = p.profile()
		}
		skills, err := skillRows(tx, versions, byID)
		if err != nil {
			return err
		}
		liveSkills := map[uint64]bool{}
		for _, skill := range skills {
			liveSkills[skill.ID] = skill.Enabled
		}
		var attrs []gameVersionAttributes
		if err := tx.Find(&attrs).Error; err != nil {
			return err
		}
		values := map[uint64]gameVersionAttributes{}
		for _, a := range attrs {
			values[a.VersionID] = a
		}
		for _, v := range versions {
			p, found := byID[v.ID]
			q := int(v.Quality)
			suggested, fixed, valid := auditRecommendation(q, p.Rating)
			identity := auditIdentity(v, retiredBindings)
			row := PlayerAuditRow{ID: v.ID, PlayerID: v.PlayerID, Code: v.Code, Name: v.Name, Country: p.Country, Quality: q, Rating: p.Rating, Suggested: suggested, Fixed: fixed, Editable: identity && found && fixed != 0, Issues: []string{}}
			if !identity {
				row.Issues = append(row.Issues, "身份版本冲突")
			}
			if !found {
				row.Issues = append(row.Issues, "缺少版本资料")
			}
			if found && fixed != 0 && !valid {
				row.Issues = append(row.Issues, "品质与评分不符")
			}
			if strings.TrimSpace(p.Country) == "" {
				row.Issues = append(row.Issues, "缺失国籍")
			}
			if !validPositions(p.Positions) || len(defaultPositions(v.Position)) == 0 {
				row.Issues = append(row.Issues, "位置异常")
			}
			if !liveSkills[v.ID] {
				row.Issues = append(row.Issues, "技能不可用")
			}
			if p.PortraitDefault || p.PortraitFile == "face_default.png" || !unifiedPortraitPattern.MatchString(p.PortraitFile) {
				row.Issues = append(row.Issues, "头像缺失或异常")
			}
			a, ok := values[v.ID]
			if !ok || !validAttributes(a.Attributes) || a.Attributes.Summary() == [5]int{} || a.Attributes.Summary() != p.BaseStats {
				row.Issues = append(row.Issues, "属性异常")
			}
			rows = append(rows, row)
		}
		return nil
	})
	return rows, publicError(err)
}

func (s *Service) ApplyPlayerAudit(changes []PlayerAuditChange) error {
	return s.writePlayerAudit(changes, false)
}

// RollbackPlayerAudit receives the original batch only after receipt verification.
func (s *Service) RollbackPlayerAudit(changes []PlayerAuditChange) error {
	return s.writePlayerAudit(changes, true)
}

func (s *Service) writePlayerAudit(changes []PlayerAuditChange, undo bool) error {
	if len(changes) == 0 || len(changes) > 100 {
		return ErrInvalid
	}
	changes = slices.Clone(changes)
	slices.SortFunc(changes, func(a, b PlayerAuditChange) int { return cmp.Compare(a.ID, b.ID) })
	for i, c := range changes {
		if !safeCatalogID(c.ID) || !safeCatalogID(c.PlayerID) || !catalogCode.MatchString(c.Code) || i > 0 && changes[i-1].ID == c.ID || c.OldQuality == c.Quality && c.OldRating == c.Rating {
			return ErrInvalid
		}
		if _, ok := auditRanges[c.OldQuality]; !ok || (c.OldQuality == int(cards.Veteran)) != (c.Quality == int(cards.Veteran)) {
			return ErrProtected
		}
		if _, _, valid := auditRecommendation(c.Quality, c.Rating); !valid {
			return ErrInvalid
		}
	}
	return catalogWriteError(s.db.Transaction(func(tx *gorm.DB) error {
		var retiredBindings []uint64
		for i, c := range changes {
			if undo {
				c.OldQuality, c.Quality = c.Quality, c.OldQuality
				c.OldRating, c.Rating = c.Rating, c.OldRating
			}
			v, err := lockCatalogVersion(tx, c.ID)
			if err != nil {
				return err
			}
			if i == 0 {
				retiredBindings, err = auditTombstones(tx)
				if err != nil {
					return err
				}
			}
			if !auditIdentity(v, retiredBindings) || v.PlayerID != c.PlayerID || v.Code != c.Code || int(v.Quality) != c.OldQuality {
				return ErrConflict
			}
			var p gameVersionProfile
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("rating").Take(&p, "version_id = ?", c.ID).Error; err != nil {
				return catalogNotFound(err)
			}
			if p.Rating != c.OldRating {
				return ErrConflict
			}
			// Match catalog trade guards without rewriting the source profile or attributes.
			var listed int64
			if err := tx.Model(&Listing{}).Where("version_id = ? AND status = 'active' AND expires_at > ?", c.ID, time.Now().UnixMilli()).Count(&listed).Error; err != nil {
				return err
			}
			if listed > 0 {
				return ErrProtected
			}
			if used, err := s.shopReference(tx, c.ID, true); err != nil {
				return err
			} else if used {
				return ErrProtected
			}
			if used, err := drawReferenced(tx, c.ID); err != nil {
				return err
			} else if used {
				return ErrProtected
			}
			if used, err := friendlyReferenced(tx, c.ID); err != nil {
				return err
			} else if used {
				return ErrProtected
			}
			if c.OldQuality != c.Quality {
				if err := expectRows(tx.Model(&gameVersion{}).Where("id = ? AND quality = ?", c.ID, c.OldQuality).UpdateColumn("quality", c.Quality), 1); err != nil {
					return err
				}
			}
			if c.OldRating != c.Rating {
				if err := expectRows(tx.Model(&gameVersionProfile{}).Where("version_id = ? AND rating = ?", c.ID, c.OldRating).UpdateColumn("rating", c.Rating), 1); err != nil {
					return err
				}
			}
		}
		return nil
	}))
}
