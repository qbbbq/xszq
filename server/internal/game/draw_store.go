package game

import (
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameDrawPool struct {
	Pool     string `gorm:"primaryKey;size:16"`
	Revision uint64
	Config   DrawConfig `gorm:"serializer:json;type:longtext"`
	Members  [][]uint64 `gorm:"serializer:json;type:longtext"`
}

type gameDrawAudit struct {
	ID            uint64     `json:"id"`
	Pool          string     `json:"pool" gorm:"size:16;uniqueIndex:ux_draw_publish"`
	Revision      uint64     `json:"revision" gorm:"uniqueIndex:ux_draw_publish"`
	Operator      string     `json:"operator" gorm:"size:64"`
	At            int64      `json:"at"`
	Before        DrawConfig `json:"before" gorm:"serializer:json;type:longtext"`
	After         DrawConfig `json:"after" gorm:"serializer:json;type:longtext"`
	BeforeMembers [][]uint64 `json:"before_members" gorm:"serializer:json;type:longtext"`
	AfterMembers  [][]uint64 `json:"after_members" gorm:"serializer:json;type:longtext"`
}

type DrawCard struct {
	DrawOption
	Slot        int    `json:"slot"`
	CardID      uint64 `json:"card_id"`
	Level       int    `json:"level"`
	GrowthLevel int    `json:"growth_level"`
	Experience  int    `json:"experience"`
	Star        bool   `json:"star"`
}
type DrawReply struct {
	RoundID uint64     `json:"round_id"`
	Backs   int        `json:"backs,omitempty"`
	Cards   []DrawCard `json:"cards,omitempty"`
	Shown   bool       `json:"shown,omitempty"`
}
type gameDrawRound struct {
	ID            uint64     `json:"round_id"`
	OwnerID       uint64     `json:"owner_id" gorm:"index:idx_draw_state"`
	Username      string     `json:"username" gorm:"size:64"`
	Club          string     `json:"club" gorm:"size:64"`
	Pool          string     `json:"pool" gorm:"size:16;index:idx_draw_revision"`
	Revision      uint64     `json:"revision" gorm:"index:idx_draw_revision"`
	Mode          string     `json:"mode" gorm:"size:8"`
	Status        string     `json:"status" gorm:"size:8;index:idx_draw_state"`
	At            int64      `json:"at" gorm:"index"`
	Cost          int64      `json:"cost"`
	WalletEntryID uint64     `json:"wallet_entry_id" gorm:"uniqueIndex"`
	Cards         []DrawCard `json:"cards" gorm:"serializer:json;type:longtext"`
}
type gameDrawCandidate struct {
	RoundID   uint64     `gorm:"primaryKey;autoIncrement:false"`
	Slot      int        `gorm:"primaryKey;autoIncrement:false"`
	VersionID uint64     `gorm:"index"`
	Face      DrawOption `gorm:"serializer:json;type:longtext"`
}
type gameDrawAward struct {
	RoundID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	Slot      int    `gorm:"primaryKey;autoIncrement:false"`
	CardID    uint64 `gorm:"uniqueIndex"`
	VersionID uint64
	At        int64
}
type gameDrawReceipt struct {
	OwnerID     uint64    `gorm:"primaryKey;autoIncrement:false"`
	RequestHash string    `gorm:"primaryKey;size:64"`
	Input       string    `gorm:"size:64"`
	Result      DrawReply `gorm:"serializer:json;type:longtext"`
}

func migrateDraw(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := installDrawCR(tx); err != nil {
			return err
		}
		for _, pool := range []string{"orange", "veteran"} {
			var n int64
			if err := tx.Model(&gameDrawPool{}).Where("pool=?", pool).Count(&n).Error; err != nil {
				return err
			}
			if n != 0 {
				continue
			}
			opts, err := drawOptions(tx, pool, nil, false)
			if err != nil {
				return err
			}
			c := initialDraw(pool, opts)
			p, err := compileDraw(c, opts)
			if err != nil {
				c.Enabled = false
				p.ids = nil
			}
			if err := expectRows(tx.Create(&gameDrawPool{pool, c.Revision, c, p.ids}), 1); err != nil {
				return err
			}
		}
		return nil
	})
}

func readDrawPool(tx *gorm.DB, pool string, lock bool) (gameDrawPool, error) {
	var row gameDrawPool
	if drawQuality(pool) == 0 {
		return row, ErrInvalid
	}
	if lock {
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Model(&gameDrawPool{}).Where("pool=?", pool).UpdateColumn("revision", gorm.Expr("revision")).Error; err != nil {
				return row, err
			}
		}
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := tx.Where("pool=?", pool).Take(&row).Error
	if err == nil && (row.Config.Pool != pool || row.Config.Revision != row.Revision) {
		return row, ErrConflict
	}
	return row, err
}

func (s *Service) DrawConfig(pool string) (DrawConfig, error) {
	var config DrawConfig
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row, err := readDrawPool(tx, pool, false)
		if err != nil {
			return err
		}
		config = row.Config
		_, config.CatalogSnapshot, err = drawCatalog(tx, pool, false)
		return err
	})
	return config, publicError(err)
}

func (s *Service) PublishDraw(operator string, in DrawConfig) (DrawConfig, error) {
	if strings.TrimSpace(operator) == "" || utf8.RuneCountInString(operator) > 64 || !safeCatalogID(in.Revision+1) {
		return DrawConfig{}, ErrInvalid
	}
	in.Name = strings.TrimSpace(in.Name)
	// The preview token is a write precondition, not part of stored config or audit history.
	preview := in.CatalogSnapshot
	in.CatalogSnapshot = ""
	err := s.db.Transaction(func(tx *gorm.DB) error {
		old, err := readDrawPool(tx, in.Pool, true)
		if err != nil {
			return err
		}
		if old.Revision != in.Revision || preview == "" {
			return ErrConflict
		}
		opts, snapshot, err := drawCatalog(tx, in.Pool, true)
		if err != nil {
			return err
		}
		if snapshot != preview {
			return ErrConflict
		}
		p, err := compileDraw(in, opts)
		if err != nil {
			// A broken catalog must not prevent an emergency switch-off.
			off := old.Config
			off.Enabled = false
			if in.Enabled || !reflect.DeepEqual(in, off) {
				return err
			}
			p.ids = old.Members
		}
		in.Revision++
		next := gameDrawPool{in.Pool, in.Revision, in, p.ids}
		w := tx.Model(&gameDrawPool{}).Where("pool=? AND revision=?", in.Pool, old.Revision).Select("Revision", "Config", "Members").Updates(&next)
		if w.Error != nil {
			return w.Error
		}
		if w.RowsAffected != 1 {
			return ErrConflict
		}
		audit := gameDrawAudit{Pool: in.Pool, Revision: in.Revision, Operator: operator, At: time.Now().UnixMilli(), Before: old.Config, After: in, BeforeMembers: old.Members, AfterMembers: next.Members}
		return expectRows(tx.Create(&audit), 1)
	})
	if err != nil {
		return DrawConfig{}, publicError(err)
	}
	in.CatalogSnapshot = preview
	return in, nil
}
