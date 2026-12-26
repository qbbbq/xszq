package game

import (
	"reflect"
	"unicode/utf8"

	"gorm.io/gorm"
)

type DrawAdmin struct {
	CanWrite    bool                    `json:"can_write"`
	Configs     []DrawConfig            `json:"configs"`
	Options     map[string][]DrawOption `json:"options"`
	Diagnostics map[string]string       `json:"diagnostics"`
}

func (s *Service) DrawAdmin() (DrawAdmin, error) {
	out := DrawAdmin{Options: map[string][]DrawOption{}, Diagnostics: map[string]string{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, pool := range []string{"orange", "veteran"} {
			row, err := readDrawPool(tx, pool, false)
			if err != nil {
				return err
			}
			opts, snapshot, err := drawCatalog(tx, pool, false)
			if err != nil {
				return err
			}
			row.Config.CatalogSnapshot = snapshot
			out.Configs = append(out.Configs, row.Config)
			out.Options[pool] = opts
			p, err := compileDraw(row.Config, opts)
			if err != nil {
				out.Diagnostics[pool] = "缺少有效版本或正概率档为空，请核对评分、头像和启用版本"
			} else if !reflect.DeepEqual(p.ids, row.Members) {
				out.Diagnostics[pool] = "目录分档已变化，请复核后重新发布"
			}
		}
		return nil
	})
	return out, publicError(err)
}

type DrawFilter struct {
	OwnerID, Revision    uint64
	Username, Club, Pool string
	From, To             int64
	Page, PageSize       int
}

type DrawPage[T any] struct {
	Total int64 `json:"total"`
	Items []T   `json:"items"`
}
type DrawRecords struct {
	DrawPage[gameDrawRound]
	Cost int64 `json:"cost"`
}
type DrawStat struct {
	Pool      string `json:"pool"`
	Revision  uint64 `json:"revision"`
	VersionID uint64 `json:"version_id"`
	Count     int64  `json:"count"`
}
type DrawStats struct {
	DrawPage[DrawStat]
	Cost   int64 `json:"cost"`
	Awards int64 `json:"awards"`
}

func (f DrawFilter) valid() bool {
	return (f.Pool == "" || drawQuality(f.Pool) != 0) && (f.OwnerID == 0 || safeCatalogID(f.OwnerID)) && (f.Revision == 0 || safeCatalogID(f.Revision)) &&
		f.From >= 0 && f.To >= 0 && (f.To == 0 || f.From < f.To) && f.Page >= 1 && f.Page <= 1000000 && f.PageSize >= 1 && f.PageSize <= 50 && utf8.RuneCountInString(f.Username) <= 64 && utf8.RuneCountInString(f.Club) <= 64
}

func (f DrawFilter) query(q *gorm.DB) *gorm.DB {
	if f.Pool != "" {
		q = q.Where("r.pool=?", f.Pool)
	}
	if f.Revision != 0 {
		q = q.Where("r.revision=?", f.Revision)
	}
	if f.OwnerID != 0 {
		q = q.Where("r.owner_id=?", f.OwnerID)
	}
	if f.Username != "" {
		q = q.Where("r.username=?", f.Username)
	}
	if f.Club != "" {
		q = q.Where("r.club=?", f.Club)
	}
	if f.From != 0 {
		q = q.Where("r.at>=?", f.From)
	}
	if f.To != 0 {
		q = q.Where("r.at<?", f.To)
	}
	return q.Session(&gorm.Session{})
}

func (s *Service) DrawRecords(f DrawFilter) (DrawRecords, error) {
	var out DrawRecords
	if !f.valid() {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := f.query(tx.Table("game_draw_rounds r"))
		if err := q.Count(&out.Total).Error; err != nil {
			return err
		}
		if err := q.Select("COALESCE(SUM(r.cost),0)").Scan(&out.Cost).Error; err != nil {
			return err
		}
		return q.Order("r.id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out.Items).Error
	})
	return out, publicError(err)
}

func (s *Service) DrawStats(f DrawFilter) (DrawStats, error) {
	var out DrawStats
	if !f.valid() {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := f.query(tx.Table("game_draw_rounds r"))
		// A round is charged once, even when it has zero or ten award rows.
		if err := q.Select("COALESCE(SUM(r.cost),0)").Scan(&out.Cost).Error; err != nil {
			return err
		}
		awards := q.Joins("JOIN game_draw_awards a ON a.round_id=r.id").Session(&gorm.Session{})
		if err := awards.Count(&out.Awards).Error; err != nil {
			return err
		}
		grouped := awards.Select("r.pool,r.revision,a.version_id,COUNT(a.card_id) AS count").Group("r.pool,r.revision,a.version_id").Session(&gorm.Session{})
		if err := tx.Table("(?) AS groups_draw", grouped).Count(&out.Total).Error; err != nil {
			return err
		}
		return grouped.Order("r.pool,r.revision DESC,a.version_id").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out.Items).Error
	})
	return out, publicError(err)
}

func (s *Service) DrawAudit(f DrawFilter) (DrawPage[gameDrawAudit], error) {
	var out DrawPage[gameDrawAudit]
	if !f.valid() || f.OwnerID != 0 || f.Username != "" || f.Club != "" {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := f.query(tx.Table("game_draw_audits r"))
		if err := q.Count(&out.Total).Error; err != nil {
			return err
		}
		return q.Order("r.id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out.Items).Error
	})
	return out, publicError(err)
}
