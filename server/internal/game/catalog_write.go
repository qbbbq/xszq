package game

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"football/internal/cards"
	"github.com/go-sql-driver/mysql"
	"github.com/ncruces/go-sqlite3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var catalogCode = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func safeCatalogID(id uint64) bool { return id > 0 && id <= 9007199254740991 }

func validPlayerClub(club string) bool {
	return utf8.ValidString(club) && !strings.ContainsRune(club, 0) && utf8.RuneCountInString(club) <= 64
}

func normalizePlayerFields(p PlayerFields) (PlayerFields, error) {
	if p.BaseAttributes != nil {
		if !validAttributes(*p.BaseAttributes) {
			return p, ErrInvalid
		}
		summary := p.BaseAttributes.Summary()
		p.BaseStats = summary[:]
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Country = strings.TrimSpace(p.Country)
	p.Club = strings.TrimSpace(p.Club)
	p.Skill = strings.TrimSpace(p.Skill)
	if !validPlayerClub(p.Club) {
		return p, ErrInvalid
	}
	for _, value := range []string{p.Name, p.Country} {
		if !utf8.ValidString(value) || utf8.RuneCountInString(value) < 1 || utf8.RuneCountInString(value) > 64 {
			return p, ErrInvalid
		}
	}
	if p.Quality < 1 || p.Quality > 8 || !validPositions(p.Positions) || p.Rating < 1 || p.Rating > 999 || (p.Level != nil && (*p.Level < 1 || *p.Level > 999)) || (p.SkillLevel != nil && (*p.SkillLevel < 1 || *p.SkillLevel > 9)) || (p.Skill == "") != (p.SkillLevel == nil) || len(p.BaseStats) != 5 {
		return p, ErrInvalid
	}
	for _, text := range []string{p.Skill, p.Birthday, p.BirthdayNote, p.Bio, p.SkillDescription, p.PortraitFile} {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) || len(text) > 65535 {
			return p, ErrInvalid
		}
	}
	if utf8.RuneCountInString(p.Skill) > 64 || len(p.Birthday) > 32 || (p.PortraitFile != "" && !unifiedPortraitPattern.MatchString(p.PortraitFile)) {
		return p, ErrInvalid
	}
	for _, value := range p.BaseStats {
		if value < 0 || value > 9999 {
			return p, ErrInvalid
		}
	}
	p.Positions = append([]string{}, p.Positions...)
	p.BaseStats = append([]int{}, p.BaseStats...)
	return p, nil
}

func profileRow(id uint64, p PlayerFields) gameVersionProfile {
	return gameVersionProfile{VersionID: id, Positions: p.Positions, Rating: p.Rating, Level: p.Level, Country: p.Country, Club: p.Club, BaseStats: [5]int(p.BaseStats), Skill: p.Skill, SkillLevel: p.SkillLevel,
		Birthday: p.Birthday, BirthdayNote: p.BirthdayNote, Bio: p.Bio, PortraitFile: p.PortraitFile, PortraitDefault: p.PortraitDefault, SkillDescription: p.SkillDescription}
}

func catalogWriteError(err error) error {
	var my *mysql.MySQLError
	if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) || errors.Is(err, sqlite3.CONSTRAINT_PRIMARYKEY) || (errors.As(err, &my) && my.Number == 1062) {
		return ErrConflict
	}
	return publicError(err)
}

// Alternate versions may add a trailing edition label, but not change the person.
var editionSuffix = regexp.MustCompile(`(?:\s*[（(][^()（）]+[）)])+$`)

func checkCatalogIdentity(tx *gorm.DB, v gameVersion) error {
	var peers []gameVersion
	if err := tx.Select("id", "name").Where("player_id = ?", v.PlayerID).
		Clauses(clause.Locking{Strength: "UPDATE"}).Find(&peers).Error; err != nil {
		return err
	}
	base := func(name string) string {
		name = strings.TrimSpace(name)
		if b := editionSuffix.ReplaceAllString(name, ""); b != "" {
			return b
		}
		return name
	}
	for _, p := range peers {
		if p.ID != v.ID && base(p.Name) != base(v.Name) {
			return ErrConflict
		}
	}
	return nil
}

func (s *Service) CreateCatalogPlayer(input CreatePlayerInput) (CatalogPlayer, error) {
	var result CatalogPlayer
	fields, err := normalizePlayerFields(input.PlayerFields)
	// Permanent source IDs remain reserved even after a tombstone or damaged row.
	if err != nil || !safeCatalogID(input.ID) || reservedSourceVersion(input.ID) || japanCode(input.Code) || input.ID == drawCR || input.Code == drawCode || !safeCatalogID(input.PlayerID) || !catalogCode.MatchString(input.Code) {
		return result, ErrInvalid
	}
	v := gameVersion{ID: input.ID, PlayerID: input.PlayerID, Code: input.Code, Quality: cards.Quality(fields.Quality), Name: fields.Name, Position: legacyPosition(fields.Positions[0])}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if change := fields.PortraitChange; change != nil {
			if fields.PortraitDefault || change.Previous != "" || change.PreviousPairID != "" || change.PreviousDefault != nil {
				return ErrInvalid
			}
		} else if strings.HasPrefix(strings.ToLower(fields.PortraitFile), "sync_") {
			if fields.PortraitDefault {
				return ErrInvalid
			}
			if err := requirePortrait(tx, fields.PortraitFile); err != nil {
				return err
			}
		}
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		if err := checkCatalogIdentity(tx, v); err != nil {
			return err
		}
		if change := fields.PortraitChange; change != nil {
			if err := bindPortraitPair(tx, v.ID, fields.PortraitFile, *change, PortraitPair{}); err != nil {
				return err
			}
		}
		p := profileRow(v.ID, fields)
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		if err := saveAttributes(tx, p, fields.BaseAttributes, true); err != nil {
			return err
		}
		if err := applySkillChoice(tx, v, p, fields); err != nil {
			return err
		}
		var err error
		result, err = s.catalogRecord(tx, v)
		return err
	})
	return result, catalogWriteError(err)
}

// SQLite obtains the writer lock before any read. MySQL serializes on the version
// row. Recruitment locks its account first, then this row; catalog writes never
// acquire account locks, so there is no reverse account/version lock order.
func lockCatalogVersion(tx *gorm.DB, id uint64) (gameVersion, error) {
	var v gameVersion
	if tx.Dialector.Name() == "sqlite" {
		if err := tx.Model(&gameVersion{}).Where("id = ?", id).UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
			return v, err
		}
	}
	err := activeCatalogVersions(tx).Where("v.id = ?", id).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "v"}}).Take(&v).Error
	return v, catalogNotFound(err)
}

func (s *Service) UpdateCatalogPlayer(id uint64, input PlayerFields) (CatalogPlayer, error) {
	var result CatalogPlayer
	fields, err := normalizePlayerFields(input)
	if err != nil || !safeCatalogID(id) {
		return result, ErrInvalid
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		v, err := lockCatalogVersion(tx, id)
		if err != nil {
			return err
		}
		if fields.KeepPortrait {
			fields.PortraitFile = v.PortraitFile
			fields.PortraitDefault = v.PortraitDefault
			fields.PortraitChange = nil
		}
		// Check the snapshot under the same lock as the profile and portrait update.
		if change := fields.PortraitChange; change != nil {
			if change.Previous != v.PortraitFile || (change.PreviousDefault != nil && *change.PreviousDefault != v.PortraitDefault) {
				return ErrConflict
			}
			current, err := currentPortraitPair(tx, id, v.PortraitFile)
			if err != nil {
				return err
			}
			static := change.PreviousDefault != nil && change.PairID == "" && change.PreviousPairID == "" && !portraitName.MatchString(v.PortraitFile) && !strings.HasPrefix(strings.ToLower(fields.PortraitFile), "sync_")
			if !static && fields.PortraitDefault {
				return ErrInvalid
			}
			if !static {
				if err := bindPortraitPair(tx, id, fields.PortraitFile, *change, current); err != nil {
					return err
				}
			}
		} else if strings.HasPrefix(strings.ToLower(fields.PortraitFile), "sync_") || portraitName.MatchString(v.PortraitFile) {
			if fields.PortraitFile != v.PortraitFile || fields.PortraitDefault {
				return ErrConflict
			}
			if err := requirePortrait(tx, fields.PortraitFile); err != nil {
				return err
			}
		}
		var listed int64
		if err := tx.Model(&Listing{}).Where("version_id = ? AND status = 'active' AND expires_at > ?", id, time.Now().UnixMilli()).Count(&listed).Error; err != nil {
			return err
		}
		if listed != 0 {
			return ErrProtected
		}
		if referenced, err := s.shopReference(tx, id, true); err != nil {
			return err
		} else if referenced {
			return ErrProtected
		}
		if pending, err := drawReferenced(tx, id); err != nil {
			return err
		} else if pending {
			return ErrProtected
		}
		if pending, err := friendlyReferenced(tx, id); err != nil {
			return err
		} else if pending {
			return ErrProtected
		}
		if japanCode(v.Code) && fields.Name != v.Name {
			return ErrProtected
		}
		if err := prepareCatalogSkill(tx, v, &fields); err != nil {
			return err
		}
		if v.Name != fields.Name {
			v.Name = fields.Name
			if err := checkCatalogIdentity(tx, v); err != nil {
				return err
			}
		}
		v.Quality = cards.Quality(fields.Quality)
		if err := tx.Model(&gameVersion{}).Where("id = ?", id).Updates(map[string]any{"name": v.Name, "quality": v.Quality}).Error; err != nil {
			return err
		}
		p := profileRow(id, fields)
		if err := saveAttributes(tx, p, fields.BaseAttributes, false); err != nil {
			return err
		}
		write := tx
		if fields.PreserveClub {
			write = tx.Omit("Club")
		}
		if err := write.Save(&p).Error; err != nil {
			return err
		}
		if err := applySkillChoice(tx, v, p, fields); err != nil {
			return err
		}
		result, err = s.catalogRecord(tx, v)
		return err
	})
	return result, catalogWriteError(err)
}

func equalNullableLevel(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (s *Service) DeleteCatalogPlayer(id uint64) error {
	if !safeCatalogID(id) {
		return ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockCatalogVersion(tx, id); err != nil {
			return err
		}
		reason, err := s.catalogDeleteReason(tx, id)
		if err != nil {
			return err
		}
		if reason != "" {
			return ErrProtected
		}
		if err := tx.Model(&gameSourceBinding{}).Where("version_id = ?", id).Update("tombstoned", true).Error; err != nil {
			return err
		}
		return expectRows(tx.Model(&gameVersion{}).Where("id = ? AND tombstoned = ?", id, false).Update("tombstoned", true), 1)
	})
	return catalogWriteError(err)
}
