package game

import (
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigrateAlbum installs drafts once. A later restart must not resurrect deleted groups.
func MigrateAlbum(db *gorm.DB) error {
	if err := db.AutoMigrate(&gameAlbumConfig{}, &gameAlbumProgress{}, &gameAlbumReceipt{}, &gameAlbumAudit{}); err != nil {
		return err
	}
	c := defaultAlbumConfig()
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&gameAlbumConfig{ID: 1, Revision: c.Revision, Data: c}).Error
}

func (s *Service) AlbumConfig() (AlbumConfig, error) {
	c, err := loadAlbumConfig(s.db, false)
	return albumConfigArrays(c), publicError(err)
}

func unlockedGroup(b AlbumBond, p AlbumProgress) bool {
	for _, tier := range b.Tiers[:b.Level(p.Counts)] {
		if len(tier.Skills) > 0 {
			return true
		}
	}
	return false
}

// Disabled groups and titles retain their permanent progress, but cannot occupy a slot.
func albumView(c AlbumConfig, p AlbumProgress) AlbumView {
	c.Rules = slices.DeleteFunc(c.Rules, func(r AlbumRule) bool { return !r.Enabled })
	c.Bonds = slices.DeleteFunc(c.Bonds, func(b AlbumBond) bool { return !b.Enabled })
	p.Equipped = slices.DeleteFunc(p.Equipped, func(key string) bool {
		return !slices.ContainsFunc(c.Bonds, func(b AlbumBond) bool { return b.Key == key && unlockedGroup(b, p) })
	})
	if !validTitle(c, p, p.Title) {
		p.Title = ""
	}
	return AlbumView{Config: c, Progress: p}
}

func validTitle(c AlbumConfig, p AlbumProgress, title string) bool {
	return title == "" || slices.Contains(p.Titles, title) && slices.ContainsFunc(c.Rules, func(r AlbumRule) bool { return r.Enabled && r.Kind == "title" && r.Key == title })
}

func (s *Service) Album(owner uint64) (AlbumView, error) {
	var view AlbumView
	err := s.db.Transaction(func(tx *gorm.DB) error {
		c, err := loadAlbumConfig(tx, false)
		if err != nil {
			return err
		}
		p, err := loadAlbumProgress(tx, owner)
		if err != nil {
			return err
		}
		view = albumView(c, p)
		return nil
	})
	return view, publicError(err)
}

func (s *Service) EquipAlbum(owner uint64, in AlbumEquip) (AlbumView, error) {
	var view AlbumView
	if len(in.Equipped) > 3 {
		return view, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := questAccount(tx, owner); err != nil {
			return err
		}
		c, err := loadAlbumConfig(tx, true)
		if err != nil {
			return err
		}
		p, err := loadAlbumProgress(tx, owner)
		if err != nil {
			return err
		}
		if c.Revision != in.Revision || p.Sequence != in.Sequence {
			return ErrConflict
		}
		if !validTitle(c, p, in.Title) {
			return ErrInvalid
		}
		for i, key := range in.Equipped {
			if slices.Contains(in.Equipped[:i], key) || !slices.ContainsFunc(c.Bonds, func(b AlbumBond) bool { return b.Key == key && unlockedGroup(b, p) }) {
				return ErrInvalid
			}
		}
		if p.Title != in.Title || !slices.Equal(p.Equipped, in.Equipped) {
			p.Title = in.Title
			p.Equipped = append([]string{}, in.Equipped...)
			p.Sequence++
			if err := expectRows(tx.Save(&gameAlbumProgress{OwnerID: owner, Data: p}), 1); err != nil {
				return err
			}
		}
		view = albumView(c, p)
		return nil
	})
	return view, publicError(err)
}

type AlbumHistory struct {
	View     AlbumView      `json:"view"`
	Receipts []AlbumReceipt `json:"receipts"`
}

func (s *Service) AlbumRecords(owner uint64) (AlbumHistory, error) {
	var out AlbumHistory
	if !safeCatalogID(owner) {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&gameAccount{}).Where("id=?", owner).Count(&n).Error; err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		var err error
		out.View.Config, err = loadAlbumConfig(tx, false)
		if err != nil {
			return err
		}
		out.View.Progress, err = loadAlbumProgress(tx, owner)
		if err != nil {
			return err
		}
		var rows []gameAlbumReceipt
		if err = tx.Where("owner_id=?", owner).Order("sequence desc").Limit(50).Find(&rows).Error; err != nil {
			return err
		}
		out.Receipts = make([]AlbumReceipt, 0, len(rows))
		for _, row := range rows {
			out.Receipts = append(out.Receipts, row.Data)
		}
		return nil
	})
	return out, publicError(err)
}

func (s *Service) AlbumAudits() ([]gameAlbumAudit, error) {
	var items []gameAlbumAudit
	err := s.db.Omit("data").Order("revision desc").Limit(100).Find(&items).Error
	return items, publicError(err)
}

type AlbumSource struct {
	VersionID    uint64 `json:"version_id"`
	Name         string `json:"name"`
	Quality      int    `json:"quality"`
	PortraitFile string `json:"portrait_file"`
	Pool         string `json:"pool"`
	BP           int    `json:"bp"`
	GroupSize    int    `json:"group_size"`
}

func (s *Service) AlbumSources() ([]AlbumSource, error) {
	var items []AlbumSource
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := grantableVersions(tx).Select("v.id AS version_id,v.name,v.quality,p.portrait_file").Order("v.id").Scan(&items).Error; err != nil {
			return err
		}
		index := make(map[uint64]*AlbumSource, len(items))
		for i := range items {
			index[items[i].VersionID] = &items[i]
		}
		var pools []gameDrawPool
		if err := tx.Find(&pools).Error; err != nil {
			return err
		}
		for _, row := range pools {
			if !row.Config.Enabled {
				continue
			}
			pool, err := publishedDraw(tx, row, false)
			if err == ErrPoolUnavailable {
				continue
			}
			if err != nil {
				return err
			}
			for i, ids := range pool.ids {
				for _, id := range ids {
					if v := index[id]; v != nil {
						v.Pool, v.BP, v.GroupSize = row.Config.Name, pool.bp[i], len(ids)
					}
				}
			}
		}
		return nil
	})
	return items, publicError(err)
}
