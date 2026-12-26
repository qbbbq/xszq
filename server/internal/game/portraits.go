package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image/png"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var portraitName = regexp.MustCompile(`^sync_[0-9a-f]{64}\.png$`)

type PortraitUpload struct {
	PNG     string `json:"png"`
	Source  string `json:"source"`
	Author  string `json:"author"`
	License string `json:"license"`
}

type PortraitPairUpload struct {
	OriginalFile string `json:"original_file" optional:"true"`
	VersionID    uint64 `json:"version_id"`
	PNG          string `json:"png"`
	CardPNG      string `json:"card_png"`
	Source       string `json:"source"`
	Author       string `json:"author"`
	License      string `json:"license"`
}

type PortraitChange struct {
	PreviousDefault *bool  `json:"previous_default,omitempty" optional:"true"`
	PairID          string `json:"pair_id"`
	Previous        string `json:"previous"`
	PreviousPairID  string `json:"previous_pair_id"`
}

type PortraitPair struct {
	ID       string `json:"id" gorm:"primaryKey;size:64"`
	Original string `json:"original" gorm:"size:73;not null"`
	Card     string `json:"card" gorm:"size:73;not null"`
}

// Image blobs are shared by content. Only an explicit bind under the version
// lock makes a pair visible; uploading a second crop never changes a profile.
type gamePortraitPair struct {
	PortraitPair
	VersionID uint64 `gorm:"not null;index"`
	Active    bool   `gorm:"not null"`
}

type PortraitCredits struct {
	Source  string `json:"source" gorm:"not null"`
	Author  string `json:"author" gorm:"not null"`
	License string `json:"license" gorm:"not null"`
}

type gamePortrait struct {
	File string `gorm:"primaryKey;size:73"`
	Data []byte `gorm:"not null"`
	PortraitCredits
}

func preparePortrait(in PortraitUpload) (gamePortrait, error) {
	const maxPNG = 256 << 10
	credits := PortraitCredits{strings.TrimSpace(in.Source), strings.TrimSpace(in.Author), strings.TrimSpace(in.License)}
	for _, v := range []string{credits.Source, credits.Author, credits.License} {
		if v == "" || len(v) > 4096 || strings.ContainsRune(v, 0) {
			return gamePortrait{}, ErrInvalid
		}
	}
	if len(in.PNG) > base64.StdEncoding.EncodedLen(maxPNG) || strings.ContainsAny(in.PNG, "\r\n") {
		return gamePortrait{}, ErrInvalid
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(in.PNG)
	if err != nil || len(raw) > maxPNG {
		return gamePortrait{}, ErrInvalid
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 192 || cfg.Height != 192 {
		return gamePortrait{}, ErrInvalid
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return gamePortrait{}, ErrInvalid
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil || buf.Len() > maxPNG {
		return gamePortrait{}, ErrInvalid
	}
	file := fmt.Sprintf("sync_%x.png", sha256.Sum256(buf.Bytes()))
	return gamePortrait{File: file, Data: buf.Bytes(), PortraitCredits: credits}, nil
}

func (s *Service) UploadPortrait(in PortraitUpload) (string, error) {
	row, err := preparePortrait(in)
	if err != nil {
		return "", err
	}
	// A retry cannot rewrite the original public attribution.
	err = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
	return row.File, publicError(err)
}

func (s *Service) UploadPortraitPair(in PortraitPairUpload) (PortraitPair, error) {
	if !safeCatalogID(in.VersionID) {
		return PortraitPair{}, ErrInvalid
	}
	var photo gamePortrait
	if in.OriginalFile != "" {
		if in.PNG != "" || !portraitName.MatchString(in.OriginalFile) {
			return PortraitPair{}, ErrInvalid
		}
		if err := s.db.Where("file = ?", in.OriginalFile).Limit(1).Find(&photo).Error; err != nil {
			return PortraitPair{}, publicError(err)
		}
		if photo.File != in.OriginalFile || photo.PortraitCredits != (PortraitCredits{in.Source, in.Author, in.License}) {
			return PortraitPair{}, ErrInvalid
		}
	} else {
		var err error
		photo, err = preparePortrait(PortraitUpload{in.PNG, in.Source, in.Author, in.License})
		if err != nil {
			return PortraitPair{}, err
		}
	}
	card, err := preparePortrait(PortraitUpload{in.CardPNG, in.Source, in.Author, in.License})
	if err != nil {
		return PortraitPair{}, err
	}
	key := fmt.Sprintf("%d:%s:%s", in.VersionID, photo.File, card.File)
	pair := PortraitPair{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(key))), Original: photo.File, Card: card.File}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		images := []gamePortrait{card}
		if in.OriginalFile == "" {
			images = append(images, photo)
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(images).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&gamePortraitPair{PortraitPair: pair, VersionID: in.VersionID}).Error
	})
	return pair, publicError(err)
}

func (s *Service) Portrait(file string) ([]byte, PortraitCredits, error) {
	var row gamePortrait
	if !portraitName.MatchString(file) {
		return nil, PortraitCredits{}, ErrNotFound
	}
	err := s.db.Take(&row, "file = ?", file).Error
	return row.Data, row.PortraitCredits, publicError(catalogNotFound(err))
}

func requirePortrait(db *gorm.DB, file string) error {
	if !portraitName.MatchString(file) {
		return ErrInvalid
	}
	var count int64
	if err := db.Model(&gamePortrait{}).Where("file = ?", file).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrInvalid
	}
	return nil
}

func currentPortraitPair(tx *gorm.DB, id uint64, file string) (PortraitPair, error) {
	var row gamePortraitPair
	if !portraitName.MatchString(file) {
		return PortraitPair{}, nil
	}
	err := tx.Where("version_id = ? AND active = ?", id, true).Limit(1).Find(&row).Error
	if file != row.Original && file != row.Card {
		return PortraitPair{}, err
	}
	return row.PortraitPair, err
}

func bindPortraitPair(tx *gorm.DB, id uint64, file string, change PortraitChange, current PortraitPair) error {
	if change.PreviousPairID != current.ID {
		return ErrConflict
	}
	if change.PairID == "" {
		if err := requirePortrait(tx, file); err != nil {
			return err
		}
		if current.ID != "" && file != current.Original && file != current.Card {
			return clearPortraitPair(tx, id)
		}
		return nil
	}
	var row gamePortraitPair
	if err := tx.Where("version_id = ? AND id = ?", id, change.PairID).Limit(1).Find(&row).Error; err != nil {
		return err
	}
	if row.ID != change.PairID || (file != row.Original && file != row.Card) {
		return ErrInvalid
	}
	for _, name := range []string{row.Original, row.Card} {
		if err := requirePortrait(tx, name); err != nil {
			return err
		}
	}
	if current.ID == row.ID {
		return nil
	}
	if err := clearPortraitPair(tx, id); err != nil {
		return err
	}
	return expectRows(tx.Model(&row).Update("active", true), 1)
}

func clearPortraitPair(tx *gorm.DB, id uint64) error {
	return tx.Model(&gamePortraitPair{}).Where("version_id = ? AND active = ?", id, true).Update("active", false).Error
}

func (s *Service) SetPlayerPortrait(id uint64, file, previous string) error {
	return s.setPlayerPortrait(id, file, PortraitChange{Previous: previous}, true)
}

func (s *Service) SetPlayerPortraitChoice(id uint64, file string, change PortraitChange) error {
	return s.setPlayerPortrait(id, file, change, false)
}

func (s *Service) setPlayerPortrait(id uint64, file string, change PortraitChange, legacy bool) error {
	if !safeCatalogID(id) {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		v, err := lockCatalogVersion(tx, id)
		if err != nil {
			return err
		}
		if err := requirePortrait(tx, file); err != nil {
			return err
		}
		current, err := currentPortraitPair(tx, id, v.PortraitFile)
		if err != nil {
			return err
		}
		same := v.PortraitFile == file && !v.PortraitDefault
		if same && (change.PairID == "" || change.PairID == current.ID) {
			return nil
		}
		if v.PortraitFile != change.Previous || (change.PreviousDefault != nil && *change.PreviousDefault != v.PortraitDefault) {
			return ErrConflict
		}
		if used, err := drawReferenced(tx, id); err != nil {
			return err
		} else if used {
			return ErrProtected
		}
		if legacy {
			change.PreviousPairID = current.ID
		}
		if err := bindPortraitPair(tx, id, file, change, current); err != nil {
			return err
		}
		if same {
			return nil
		}
		return expectRows(tx.Model(&gameVersionProfile{}).Where("version_id = ?", id).Updates(map[string]any{"portrait_file": file, "portrait_default": false}), 1)
	}))
}
