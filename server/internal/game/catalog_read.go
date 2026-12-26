package game

import (
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"football/internal/cards"
	"gorm.io/gorm"
)

func literalLike(value string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value) + "%"
}

func (s *Service) CatalogClubs() ([]string, error) {
	var values []string
	if err := activeCatalogVersions(s.db).Select("DISTINCT p.club").Where("p.club <> ''").Scan(&values).Error; err != nil {
		return nil, publicError(err)
	}
	// Match the editor's Unicode whitespace handling, including older profiles.
	clubs := make([]string, 0, len(values))
	for _, value := range values {
		if club := strings.TrimSpace(value); club != "" {
			clubs = append(clubs, club)
		}
	}
	slices.Sort(clubs)
	return slices.Compact(clubs), nil
}

func (s *Service) CatalogCountries() ([]string, uint64, error) {
	items := []string{}
	if err := activeCatalogVersions(s.db).Select("DISTINCT TRIM(p.country) AS country").
		Where("TRIM(p.country) <> ''").Order("country").Scan(&items).Error; err != nil {
		return nil, 0, publicError(err)
	}
	// Deleted versions still own their IDs. Creation enforces uniqueness if two editors race.
	var last uint64
	if err := s.db.Model(&gameVersion{}).Select("COALESCE(MAX(id), 0)").Scan(&last).Error; err != nil {
		return nil, 0, publicError(err)
	}
	next := last + 1
	for reservedSourceVersion(next) || next == drawCR {
		next++
	}
	if !safeCatalogID(next) {
		next = 0
	}
	return items, next, nil
}

var catalogPlayerTypes = map[string][]cards.Quality{
	"active":  {cards.Green, cards.Blue, cards.Purple, cards.Orange},
	"retired": {cards.Veteran},
	"custom":  {cards.Legend, cards.Red, cards.Supreme},
}

func (s *Service) ListCatalogPlayers(q CatalogQuery) (CatalogPage, error) {
	result := CatalogPage{Items: []CatalogPlayer{}, Page: q.Page, PageSize: q.PageSize}
	qualities, known := catalogPlayerTypes[q.PlayerType]
	if (q.PlayerType != "" && !known) || !utf8.ValidString(q.Country) || utf8.RuneCountInString(q.Country) > 64 {
		return result, ErrInvalid
	}
	if q.Page < 1 || (q.PageSize != 10 && q.PageSize != 20 && q.PageSize != 50) || q.Page > math.MaxInt/q.PageSize || q.Quality < 0 || q.Quality > 8 || (q.Position != "" && legacyPosition(q.Position) == "") || !utf8.ValidString(q.Keyword) || utf8.RuneCountInString(q.Keyword) > 64 {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		query := activeCatalogVersions(tx)
		if q.MissingPortrait {
			query = query.Where("(p.portrait_default = ? OR p.portrait_file IN ?)", true, []string{"", "face_default.png"})
		}
		if country := strings.TrimSpace(q.Country); country != "" {
			query = query.Where("TRIM(p.country) = ?", country)
		}
		if known {
			query = query.Where("v.quality IN ?", qualities)
		}
		if q.Keyword != "" {
			pattern := literalLike(strings.TrimSpace(q.Keyword))
			query = query.Where("(v.name LIKE ? ESCAPE '!' OR v.code LIKE ? ESCAPE '!')", pattern, pattern)
		}
		if q.Quality != 0 {
			query = query.Where("v.quality = ?", q.Quality)
		}
		if q.Position != "" {
			query = query.Where("p.positions LIKE ?", "%\""+q.Position+"\"%")
		}
		if err := query.Count(&result.Total).Error; err != nil {
			return err
		}
		var versions []gameVersion
		if err := query.Order("v.id ASC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Scan(&versions).Error; err != nil {
			return err
		}
		for _, v := range versions {
			row, err := s.catalogRecord(tx, v)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, row)
		}
		return nil
	})
	return result, publicError(err)
}

func (s *Service) CatalogPlayer(id uint64) (CatalogPlayer, error) {
	var record CatalogPlayer
	if !safeCatalogID(id) {
		return record, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var version gameVersion
		if err := activeCatalogVersions(tx).Where("v.id = ?", id).Take(&version).Error; err != nil {
			return catalogNotFound(err)
		}
		var err error
		record, err = s.catalogRecord(tx, version)
		return err
	})
	return record, publicError(err)
}

func catalogNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) catalogRecord(tx *gorm.DB, v gameVersion) (CatalogPlayer, error) {
	var p gameVersionProfile
	if err := tx.First(&p, "version_id = ?", v.ID).Error; err != nil {
		return CatalogPlayer{}, errInternal
	}
	a, err := versionAttributes(tx, v.ID)
	if err != nil {
		return CatalogPlayer{}, err
	}
	p.BaseStats = a.Attributes.Summary()
	reason, err := s.catalogDeleteReason(tx, v.ID)
	if err != nil {
		return CatalogPlayer{}, err
	}
	_, status, preview := boundSkill(v, p.profile())
	row, err := currentSkill(tx, v, p.profile())
	if err != nil {
		return CatalogPlayer{}, err
	}
	if row.Enabled {
		status = "implemented"
	}
	skill := row.Skill
	if row.Custom && !row.Builtin {
		p.SkillLevel, p.SkillDescription = &row.Edit.SkillLevel, row.Edit.SkillDescription
	}
	pair, err := currentPortraitPair(tx, v.ID, p.PortraitFile)
	if err != nil {
		return CatalogPlayer{}, err
	}
	var portrait *PortraitPair
	if pair.ID != "" {
		portrait = &pair
	}
	return CatalogPlayer{
		PortraitPair:    portrait,
		AttributeSource: a.Source,
		CreatePlayerInput: CreatePlayerInput{ID: v.ID, PlayerID: v.PlayerID, Code: v.Code, PlayerFields: PlayerFields{
			BaseAttributes: &a.Attributes,
			Name:           v.Name, Quality: int(v.Quality), Positions: append([]string{}, p.Positions...), Rating: p.Rating, Level: p.Level, Country: p.Country, Club: p.Club,
			BaseStats: append([]int{}, p.BaseStats[:]...), Skill: skill, SkillLevel: p.SkillLevel,
			Birthday: p.Birthday, BirthdayNote: p.BirthdayNote, Bio: p.Bio, PortraitFile: p.PortraitFile, PortraitDefault: p.PortraitDefault, SkillDescription: p.SkillDescription,
		}},
		SourceID: v.SourceID, SkillStatus: status, PreviewKey: preview,
		LegacyPosition: v.Position, PositionNames: positionNames(p.Positions), PositionAbbreviation: positionAbbreviation(p.Positions), Deletable: reason == "", DeleteReason: reason,
	}, nil
}

func systemVersion(id uint64) bool {
	return (id >= 1 && id <= 7) || (id >= 101 && id <= 105) || (id >= 201 && id <= 211) || id == 301
}

func reservedSourceVersion(id uint64) bool {
	if systemVersion(id) {
		return true
	}
	return id >= 1000001 && id <= 1000902
}

func (s *Service) catalogDeleteReason(tx *gorm.DB, id uint64) (string, error) {
	if id >= japanStart {
		var code string
		if err := tx.Model(&gameVersion{}).Where("id = ?", id).Pluck("code", &code).Error; err != nil {
			return "", err
		}
		if id == drawCR && code == drawCode {
			return "商城抽卡专属版本不能删除", nil
		}
		if japanCode(code) {
			return "国家挑战赛初始阵容引用的版本不能删除", nil
		}
	}
	// Registration/demo inventory and targeted preview grants are explicit
	// configuration references, not a blanket protection of all source records.
	if (id >= 1 && id <= 7) || id == 101 || id == 102 || (id >= 201 && id <= 211) || id == 105 || id == 301 {
		return "初始化或发卡配置引用的版本不能删除", nil
	}
	kit, err := readStarterKit(tx, s.demo)
	if err != nil {
		return "", err
	}
	for _, card := range kit.Cards {
		if card.VersionID == id {
			return "新账号初始背包引用的版本不能删除", nil
		}
	}
	if pending, err := drawReferenced(tx, id); err != nil {
		return "", err
	} else if pending {
		return "该版本有待选择的商城抽卡，不能修改或删除", nil
	}
	if pending, err := friendlyReferenced(tx, id); err != nil {
		return "", err
	} else if pending {
		return "该版本有待领取的友谊赛奖励，不能修改或删除", nil
	}
	if referenced, err := s.shopReference(tx, id, false); err != nil {
		return "", err
	} else if referenced {
		return "商城商品引用的版本不能删除", nil
	}
	models := []any{&gamePlayer{}, &gameCard{}, &gamePreviewGrant{}, &Listing{}, &Trade{}}
	for _, model := range models {
		var count int64
		if err := tx.Model(model).Where("version_id = ?", id).Count(&count).Error; err != nil {
			return "", err
		}
		if count > 0 {
			return "该版本已被球员、卡片或发放记录引用，不能删除", nil
		}
	}
	return "", nil
}
