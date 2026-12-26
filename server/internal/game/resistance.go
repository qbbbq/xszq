package game

import (
	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Integer basis points. Quality codes are not ordered (7 is blue).
func defaultResistance(q cards.Quality) int {
	switch q {
	case 3:
		return 50
	case 4:
		return 200
	case 5, 6, 8:
		return 300
	}
	return 0
}

type gameResistance struct {
	VersionID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Rate      int    `gorm:"not null;check:rate BETWEEN 0 AND 10000"`
}

type ResistanceView struct {
	Default int  `json:"default"`
	Rate    int  `json:"rate"`
	Custom  bool `json:"custom"`
}

func (s *Service) Resistance(id uint64) (ResistanceView, error) {
	var row gameVersion
	if err := s.db.Where("id = ? AND tombstoned = ?", id, false).Take(&row).Error; err != nil {
		return ResistanceView{}, catalogNotFound(err)
	}
	base := defaultResistance(row.Quality)
	v := ResistanceView{Default: base, Rate: base}
	var custom gameResistance
	q := s.db.Where("version_id = ?", id).Limit(1).Find(&custom)
	if q.RowsAffected > 0 && base > 0 {
		v.Custom, v.Rate = true, custom.Rate
	}
	return v, publicError(q.Error)
}

func (s *Service) SetResistance(id uint64, rate int, reset bool) error {
	if rate < 0 || rate > 10000 || reset && rate != 0 {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		var row gameVersion
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND tombstoned = ?", id, false).Take(&row).Error; err != nil {
			return catalogNotFound(err)
		}
		if reset {
			return tx.Where("version_id = ?", id).Delete(&gameResistance{}).Error
		}
		if defaultResistance(row.Quality) == 0 {
			return ErrInvalid
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&gameResistance{VersionID: id, Rate: rate}).Error
	}))
}

// Stable server-only keys. A new rule must opt into a scope and an effect;
// unregistered overrides are never forwarded to a player or a report.
type hiddenRule struct {
	defaultValue func(cards.Quality) int
	applies      func(gameVersion) bool
	load         func(*gorm.DB, []uint64) (map[uint64]int, error)
	apply        func(*Snapshot, uint64, int)
}

var hiddenRules = map[string]hiddenRule{
	"resistance": {
		defaultValue: defaultResistance,
		applies:      func(v gameVersion) bool { return defaultResistance(v.Quality) > 0 },
		load: func(tx *gorm.DB, ids []uint64) (map[uint64]int, error) {
			var rows []gameResistance
			if err := tx.Where("version_id IN ?", ids).Find(&rows).Error; err != nil {
				return nil, err
			}
			values := make(map[uint64]int, len(rows))
			for _, r := range rows {
				values[r.VersionID] = r.Rate
			}
			return values, nil
		},
		apply: func(x *Snapshot, id uint64, rate int) { x.resistance[id] = rate },
	},
}

func (x *Snapshot) loadHidden(tx *gorm.DB) error {
	var ids []uint64
	owned := map[uint64]bool{}
	x.resistance = make(map[uint64]int)
	for _, p := range x.Players {
		if !owned[p.VersionID] {
			ids = append(ids, p.VersionID)
			owned[p.VersionID] = true
		}
	}
	for _, rule := range hiddenRules {
		overrides, err := rule.load(tx, ids)
		if err != nil {
			return err
		}
		for _, v := range x.Versions {
			if !owned[v.ID] || !rule.applies(v) {
				continue
			}
			value, ok := overrides[v.ID]
			if !ok {
				value = rule.defaultValue(v.Quality)
			}
			rule.apply(x, v.ID, value)
		}
	}
	return nil
}
