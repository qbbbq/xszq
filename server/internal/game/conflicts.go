package game

import (
	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameSkillConflict struct {
	ID          int `gorm:"primaryKey;autoIncrement:false"`
	Revision    int `gorm:"not null"`
	BlockDirect int `gorm:"not null"`
	Immune      int `gorm:"not null"`
	AllowTackle int `gorm:"not null;default:0"`
}

func conflictPolicy(tx *gorm.DB) (match.ConflictPolicy, error) {
	var rows []gameSkillConflict
	if err := tx.Limit(2).Find(&rows).Error; err != nil {
		return match.ConflictPolicy{}, err
	}
	if len(rows) == 0 {
		return match.ConflictPolicy{}, nil
	}
	r := rows[0]
	if len(rows) != 1 || r.ID != 1 || r.Revision < 1 || r.BlockDirect < 0 || r.BlockDirect > 1 || r.Immune < 0 || r.Immune > 1 {
		return match.ConflictPolicy{}, errInternal
	}
	if r.AllowTackle < 0 || r.AllowTackle > 1 {
		return match.ConflictPolicy{}, errInternal
	}
	return match.ConflictPolicy{Revision: r.Revision, BlockDirect: r.BlockDirect == 1, Immune: r.Immune == 1, AllowTackle: r.AllowTackle == 1}, nil
}

func (s *Service) SkillConflicts() (match.ConflictPolicy, error) {
	p, err := conflictPolicy(s.db)
	return p, publicError(err)
}

func (s *Service) SaveSkillConflicts(p match.ConflictPolicy) (match.ConflictPolicy, error) {
	if p.Revision < 0 || p.Revision >= 2147483647 {
		return match.ConflictPolicy{}, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		current, err := conflictPolicy(tx)
		if err != nil {
			return err
		}
		if current.Revision != p.Revision {
			return ErrConflict
		}
		row := gameSkillConflict{ID: 1, Revision: p.Revision + 1}
		if p.AllowTackle {
			row.AllowTackle = 1
		}
		if p.BlockDirect {
			row.BlockDirect = 1
		}
		if p.Immune {
			row.Immune = 1
		}
		var op *gorm.DB
		if p.Revision == 0 {
			op = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		} else {
			op = tx.Model(&gameSkillConflict{}).Where("id = 1 AND revision = ?", p.Revision).Select("revision", "block_direct", "immune", "allow_tackle").Updates(row)
		}
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected != 1 {
			return ErrConflict
		}
		return nil
	})
	if err != nil {
		return match.ConflictPolicy{}, publicError(err)
	}
	p.Revision++
	return p, nil
}

func freezeCurrentFixture(tx *gorm.DB, kind string, startedAt int64, seed uint32, teams [2]fixtureTeam) ([]byte, error) {
	p, err := conflictPolicy(tx)
	if err != nil {
		return nil, err
	}
	return freezeWithPolicy(kind, startedAt, seed, teams, p)
}
