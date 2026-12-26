package game

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const formationWriteKey = "__write_lock__"

func migrateFormations(db *gorm.DB) error {
	if db.Dialector.Name() == "sqlite" {
		// sqliteCatalogTransaction already holds BEGIN IMMEDIATE on its pinned connection.
		if _, pinned := db.Statement.ConnPool.(*sql.Conn); pinned && db.SkipDefaultTransaction {
			return migrateSQLiteFormations(db)
		}
		return sqliteCatalogTransaction(db, migrateSQLiteFormations)
	}
	// MySQL DDL commits implicitly, so prepare the schema before locking the data.
	if err := prepareFormationTables(db); err != nil {
		return err
	}
	return db.Transaction(upgradeFormationLayout)
}

func migrateSQLiteFormations(db *gorm.DB) error {
	if err := prepareFormationTables(db); err != nil {
		return err
	}
	return upgradeFormationLayout(db)
}

func prepareFormationTables(db *gorm.DB) error {
	if err := db.AutoMigrate(&gameFormation{}, &gameFormationSlot{}, &gameFormationBonus{}, &gameFormationCounter{}, &gameFormationSequence{}); err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&gameFormationSequence{Key: formationWriteKey}).Error
}

// Serialize template mutations across service instances and database connections.
// This protects target existence and deletion as well as name allocation, including
// cycles of mutually countering templates. Readers still use ordinary transactions.
func lockFormations(tx *gorm.DB) error {
	if tx.Dialector.Name() == "sqlite" {
		if err := tx.Model(&gameFormationSequence{}).Where(map[string]any{"key": formationWriteKey}).UpdateColumn("sequence", gorm.Expr("sequence")).Error; err != nil {
			return err
		}
	}
	var gate gameFormationSequence
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&gate, map[string]any{"key": formationWriteKey}).Error
}

func formationStoreError(err error) error {
	if err == nil {
		return nil
	}
	var known *FormationError
	if errors.As(err, &known) {
		return err
	}
	return catalogWriteError(err)
}

func loadFormation(tx *gorm.DB, id uint64) (Formation, error) {
	var row gameFormation
	if err := tx.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Formation{}, formationError(ErrNotFound, "阵型模板 #%d 不存在", id)
		}
		return Formation{}, err
	}
	f := Formation{ID: row.ID, Name: row.Name, FormationInput: FormationInput{Enabled: row.Enabled, Description: row.Description, Slots: []FormationSlot{}, Bonuses: []FormationBonus{}, Counters: []FormationCounter{}}, ReferencedBy: []FormationReference{}}
	var slots []gameFormationSlot
	var bonuses []gameFormationBonus
	var counters []gameFormationCounter
	if err := tx.Where("formation_id = ?", id).Order("slot_id").Find(&slots).Error; err != nil {
		return f, err
	}
	if err := tx.Where("formation_id = ?", id).Order("scope, stat").Find(&bonuses).Error; err != nil {
		return f, err
	}
	if err := tx.Where("formation_id = ?", id).Order("target_formation_id, scope, stat").Find(&counters).Error; err != nil {
		return f, err
	}
	for _, s := range slots {
		f.Slots = append(f.Slots, FormationSlot{s.SlotID, s.Zone, s.Place, append([]string{}, s.AllowedPositions...)})
		switch s.Zone {
		case "front":
			f.FrontCount++
		case "midfield":
			f.MidfieldCount++
		case "back":
			f.BackCount++
		}
	}
	for _, b := range bonuses {
		f.Bonuses = append(f.Bonuses, FormationBonus{b.Scope, b.Stat, b.Percent})
	}
	for _, c := range counters {
		f.Counters = append(f.Counters, FormationCounter{c.TargetFormationID, c.Scope, c.Stat, c.Percent})
	}
	err := tx.Table("game_formations f").Select("DISTINCT f.id, f.name").Joins("JOIN game_formation_counters c ON c.formation_id = f.id").Where("c.target_formation_id = ?", id).Order("f.id").Scan(&f.ReferencedBy).Error
	return f, err
}

func allocateFormationName(tx *gorm.DB, shape string) (string, error) {
	seq := gameFormationSequence{Key: shape}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seq).Error; err != nil {
		return "", err
	}
	if err := tx.First(&seq, map[string]any{"key": shape}).Error; err != nil {
		return "", err
	}
	if seq.Sequence >= 9007199254740991 {
		return "", formationError(ErrConflict, "该人数组合的阵型编号已用尽")
	}
	seq.Sequence++
	if err := tx.Save(&seq).Error; err != nil {
		return "", err
	}
	return formationDisplayName(shape, formationSuffix(seq.Sequence)), nil
}

func saveFormation(tx *gorm.DB, id uint64, p FormationInput) (Formation, error) {
	counts, err := validateFormation(p)
	if err != nil {
		return Formation{}, err
	}
	row := gameFormation{ID: id}
	if id != 0 {
		if err := tx.First(&row, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return Formation{}, formationError(ErrNotFound, "阵型模板不存在")
			}
			return Formation{}, err
		}
	}
	for _, c := range p.Counters {
		if id != 0 && c.TargetFormationID == id {
			return Formation{}, formationError(ErrInvalid, "阵型不能克制自己")
		}
		var target gameFormation
		if err := tx.First(&target, c.TargetFormationID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return Formation{}, formationError(ErrNotFound, "克制目标 #%d 已不存在，请重新选择", c.TargetFormationID)
			}
			return Formation{}, err
		}
	}
	shape := formationShape(counts)
	if id == 0 || row.Shape != shape {
		row.Name, err = allocateFormationName(tx, shape)
		if err != nil {
			return Formation{}, err
		}
	}
	row.Shape = shape
	row.Enabled = p.Enabled
	row.Description = strings.TrimSpace(p.Description)
	if err := tx.Save(&row).Error; err != nil {
		return Formation{}, err
	}
	if err := clearFormationChildren(tx, row.ID); err != nil {
		return Formation{}, err
	}
	for _, s := range p.Slots {
		record := gameFormationSlot{FormationID: row.ID, SlotID: s.SlotID, Zone: s.Zone, Place: s.Place, AllowedPositions: s.AllowedPositions}
		if err := tx.Create(&record).Error; err != nil {
			return Formation{}, err
		}
	}
	for _, b := range p.Bonuses {
		record := gameFormationBonus{row.ID, b.Scope, b.Stat, b.Percent}
		if err := tx.Create(&record).Error; err != nil {
			return Formation{}, err
		}
	}
	for _, c := range p.Counters {
		record := gameFormationCounter{row.ID, c.TargetFormationID, c.Scope, c.Stat, c.Percent}
		if err := tx.Create(&record).Error; err != nil {
			return Formation{}, err
		}
	}
	return loadFormation(tx, row.ID)
}

func clearFormationChildren(tx *gorm.DB, id uint64) error {
	for _, model := range []any{&gameFormationSlot{}, &gameFormationBonus{}, &gameFormationCounter{}} {
		if err := tx.Where("formation_id = ?", id).Delete(model).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SaveFormation(id uint64, p FormationInput) (Formation, error) {
	var result Formation
	if id != 0 && !safeCatalogID(id) {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockFormations(tx); err != nil {
			return err
		}
		var err error
		result, err = saveFormation(tx, id, p)
		if err == nil && id != 0 {
			return protectLeagueLineups(tx, id)
		}
		return err
	})
	return result, formationStoreError(err)
}
func (s *Service) CopyFormation(id uint64) (Formation, error) {
	var result Formation
	if !safeCatalogID(id) {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockFormations(tx); err != nil {
			return err
		}
		original, err := loadFormation(tx, id)
		if err != nil {
			return err
		}
		original.Enabled = false
		result, err = saveFormation(tx, 0, original.FormationInput)
		return err
	})
	return result, formationStoreError(err)
}
func (s *Service) DeleteFormation(id uint64) error {
	if !safeCatalogID(id) {
		return ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockFormations(tx); err != nil {
			return err
		}
		f, err := loadFormation(tx, id)
		if err != nil {
			return err
		}
		if len(f.ReferencedBy) > 0 {
			return formationError(ErrConflict, "阵型被 %s 等模板的克制规则引用，请先解除引用", f.ReferencedBy[0].Name)
		}
		if tx.Migrator().HasTable(&gameLineup{}) {
			var users int64
			if err := tx.Model(&gameLineup{}).Where("formation_id = ?", id).Count(&users).Error; err != nil {
				return err
			}
			if users != 0 {
				return formationError(ErrConflict, "阵型正在被球队使用，不能删除")
			}
		}
		if err := clearFormationChildren(tx, id); err != nil {
			return err
		}
		if err := expectRows(tx.Delete(&gameFormation{}, id), 1); err != nil {
			return err
		}
		return protectLeagueLineups(tx, id)
	})
	return formationStoreError(err)
}
func (s *Service) Formation(id uint64) (Formation, error) {
	var f Formation
	if !safeCatalogID(id) {
		return f, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error { var err error; f, err = loadFormation(tx, id); return err })
	return f, formationStoreError(err)
}
func (s *Service) FormationOptions() ([]FormationOption, error) {
	result := []FormationOption{}
	err := s.db.Model(&gameFormation{}).Select("id, name, enabled").Order("id DESC").Scan(&result).Error
	return result, formationStoreError(err)
}
func (s *Service) ListFormations(q FormationQuery) (FormationPage, error) {
	result := FormationPage{Items: []Formation{}, Page: q.Page, PageSize: q.PageSize}
	if q.Page < 1 || (q.PageSize != 10 && q.PageSize != 20 && q.PageSize != 50) || q.Page > math.MaxInt/q.PageSize || !utf8.ValidString(q.Keyword) || utf8.RuneCountInString(q.Keyword) > 64 {
		return result, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&gameFormation{})
		if q.Keyword != "" {
			pattern := literalLike(strings.TrimSpace(q.Keyword))
			query = query.Where("(name LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!')", pattern, pattern)
		}
		if q.Enabled != nil {
			query = query.Where("enabled = ?", *q.Enabled)
		}
		if err := query.Count(&result.Total).Error; err != nil {
			return err
		}
		var rows []gameFormation
		if err := query.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			f, err := loadFormation(tx, row.ID)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, f)
		}
		return nil
	})
	return result, formationStoreError(err)
}
