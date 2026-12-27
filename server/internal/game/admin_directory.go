package game

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// A single versioned document makes role and account changes atomic across instances.
// Password hashes are internal and must never be returned by the API.
type adminDirectory struct {
	ID       uint `gorm:"primaryKey"`
	Revision uint64
	Body     string `gorm:"type:longtext"`
}
type AdminAccount struct {
	Username string   `json:"username"`
	Label    string   `json:"label"`
	Enabled  bool     `json:"enabled"`
	Roles    []string `json:"roles"`
	Version  uint64   `json:"version"`
}
type AdminDirectory struct {
	Revision uint64              `json:"revision"`
	Accounts []AdminAccount      `json:"accounts"`
	Roles    map[string][]string `json:"roles"`
}
type AdminEvent struct {
	ID        uint64    `json:"id" gorm:"primaryKey"`
	CreatedAt time.Time `json:"time"`
	Operator  string    `json:"operator" gorm:"size:64"`
	Action    string    `json:"action" gorm:"size:160"`
	Target    string    `json:"target" gorm:"size:128"`
	Status    int       `json:"status"`
}

func (s *Service) AdminDirectory() (AdminDirectory, map[string]string, error) {
	var row adminDirectory
	var data struct {
		Directory AdminDirectory
		Hashes    map[string]string
	}
	err := s.db.First(&row, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AdminDirectory{Accounts: []AdminAccount{}}, map[string]string{}, nil
	}
	if err != nil {
		return AdminDirectory{}, nil, err
	}
	if err = json.Unmarshal([]byte(row.Body), &data); err != nil || data.Hashes == nil || data.Directory.Roles == nil || data.Directory.Revision != row.Revision {
		return AdminDirectory{}, nil, ErrInvalid
	}
	return data.Directory, data.Hashes, nil
}
func (s *Service) SaveAdminDirectory(d AdminDirectory, hashes map[string]string, event AdminEvent) error {
	old := d.Revision
	d.Revision++
	body, err := json.Marshal(struct {
		Directory AdminDirectory
		Hashes    map[string]string
	}{d, hashes})
	if err != nil {
		return err
	}
	row := adminDirectory{ID: 1, Revision: d.Revision, Body: string(body)}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var res *gorm.DB
		if old == 0 {
			res = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		} else {
			res = tx.Model(&adminDirectory{}).Where("id = ? AND revision = ?", 1, old).Updates(map[string]any{"revision": row.Revision, "body": row.Body})
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrConflict
		}
		return tx.Create(&event).Error
	})
}
func (s *Service) RecordAdminEvent(e AdminEvent) error { return s.db.Create(&e).Error }
func (s *Service) AdminEvents(before uint64) ([]AdminEvent, error) {
	var events []AdminEvent
	q := s.db.Order("id DESC").Limit(100)
	if before != 0 {
		q = q.Where("id < ?", before)
	}
	err := q.Find(&events).Error
	return events, err
}
