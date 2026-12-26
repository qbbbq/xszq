package game

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"football/internal/attributes"
	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ImportRow struct {
	Source         string            `json:"source"`
	ExternalID     string            `json:"external_id"`
	Date           string            `json:"date"`
	Name           string            `json:"name"`
	Country        string            `json:"country"`
	Club           string            `json:"club" optional:"true"`
	Positions      []string          `json:"positions"`
	Rating         int               `json:"rating"`
	Retired        bool              `json:"retired"`
	Quality        int               `json:"quality"`
	BaseAttributes attributes.Values `json:"base_attributes"`
	Estimated      []string          `json:"estimated"`
	Edited         bool              `json:"edited"`
	Birthday       string            `json:"birthday"`
	PortraitFile   string            `json:"portrait_file,omitempty" optional:"true"`
}

type PlayerImportRequest struct {
	Key  string      `json:"key"`
	Rows []ImportRow `json:"rows"`
}

type PlayerImportPreview struct {
	invalid bool
	Error   string `json:"error"`
	Code    string `json:"code"`
	ID      uint64 `json:"id"`
}

type PlayerImportResult struct {
	Key  string      `json:"key"`
	Time int64       `json:"time"`
	Rows []ImportRow `json:"rows"`
	IDs  []uint64    `json:"ids"`
}

type gamePlayerImport struct {
	ID       uint64             `gorm:"primaryKey"`
	BatchKey string             `gorm:"size:36;uniqueIndex;not null"`
	Result   PlayerImportResult `gorm:"serializer:json;type:longtext;not null"`
}

type gamePlayerImportSource struct {
	ExternalID string `gorm:"size:255;primaryKey"`
	Source     string `gorm:"size:128;primaryKey"`
	VersionID  uint64 `gorm:"not null"`
}

type gamePlayerImportGate struct {
	ID int `gorm:"primaryKey;autoIncrement:false"`
}

func migratePlayerImports(db *gorm.DB) error {
	if err := db.AutoMigrate(&gamePlayerImportGate{}, &gamePlayerImport{}, &gamePlayerImportSource{}); err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&gamePlayerImportGate{ID: 1}).Error
}

var importUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (in PlayerImportRequest) valid() bool {
	return len(in.Rows) > 0 && len(in.Rows) <= 100 && importUUID.MatchString(in.Key) && in.Key != "00000000-0000-0000-0000-000000000000"
}

func (r ImportRow) fields() PlayerFields {
	return PlayerFields{Name: r.Name, Country: r.Country, Club: r.Club, Positions: r.Positions, Rating: r.Rating, Quality: r.Quality, BaseAttributes: &r.BaseAttributes, Birthday: r.Birthday, PortraitFile: r.PortraitFile, PortraitDefault: r.PortraitFile == ""}
}

func (r ImportRow) problem() string {
	for _, f := range []struct {
		label, value string
		limit        int
	}{{"来源", r.Source, 128}, {"来源ID", r.ExternalID, 255}, {"姓名", r.Name, 64}, {"国籍", r.Country, 64}} {
		v := strings.TrimSpace(f.value)
		if v == "" || !utf8.ValidString(v) || strings.ContainsRune(v, 0) || utf8.RuneCountInString(v) > f.limit {
			return f.label + "缺失或无效"
		}
	}
	if !validPlayerClub(strings.TrimSpace(r.Club)) {
		return "俱乐部无效"
	}
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return "数据日期缺失或无效"
	}
	if r.Birthday != "" {
		if _, err := time.Parse(time.DateOnly, r.Birthday); err != nil || r.Birthday > r.Date {
			return "生日无效"
		}
	}
	if !validPositions(r.Positions) {
		return "位置缺失、重复或无效"
	}
	if r.Rating < 1 || r.Rating > 99 {
		return "评分应为 1 至 99"
	}
	if r.Retired {
		if r.Quality != int(cards.Veteran) || r.Rating < 85 {
			return "退役球员仅允许 85 至 99 分元老卡"
		}
	} else {
		switch {
		case r.Quality == int(cards.Green) && r.Rating <= 59,
			r.Quality == int(cards.Blue) && r.Rating >= 60 && r.Rating <= 69,
			r.Quality == int(cards.Purple) && r.Rating >= 70 && r.Rating <= 80,
			r.Quality == int(cards.Orange) && r.Rating >= 80:
		default:
			return "现役品质与评分不符或属于定制卡"
		}
	}
	if !validAttributes(r.BaseAttributes) {
		return "基础属性超出范围"
	}
	if r.Estimated == nil {
		return "缺少推算列表"
	}
	allowed := map[string]bool{}
	t := reflect.TypeOf(r.BaseAttributes)
	for i := 0; i < t.NumField(); i++ {
		allowed[t.Field(i).Tag.Get("json")] = true
	}
	for _, key := range r.Estimated {
		if !allowed[key] {
			return "推算属性无效或重复"
		}
		delete(allowed, key)
	}
	return ""
}

func importIdentity(a, b string) [2]string {
	return [2]string{strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))}
}

// Read version numbers and identities together, including reserved tombstone IDs.
func planPlayerImports(db *gorm.DB, rows []ImportRow) ([]PlayerImportPreview, uint64, error) {
	var versions []struct {
		ID, PlayerID        uint64
		Name, Country, Code string
		Tombstoned          bool
	}
	if err := db.Table("game_versions v").Select("v.id,v.player_id,v.name,p.country,v.code,v.tombstoned").Joins("LEFT JOIN game_version_profiles p ON p.version_id=v.id").Scan(&versions).Error; err != nil {
		return nil, 0, err
	}
	var id, playerID uint64
	names, sources := map[[2]string]int{}, map[[2]string]int{}
	codes := map[string]bool{}
	for _, v := range versions {
		id = max(id, v.ID)
		playerID = max(playerID, v.PlayerID)
		codes[strings.ToLower(v.Code)] = true
		if !v.Tombstoned {
			names[importIdentity(v.Country, v.Name)]++
		}
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		names[importIdentity(r.Country, r.Name)]++
		source := importIdentity(r.Source, r.ExternalID)
		sources[source]++
		ids[i] = source[1]
	}
	var prior []gamePlayerImportSource
	if err := db.Where("external_id IN ?", ids).Find(&prior).Error; err != nil {
		return nil, 0, err
	}
	for _, p := range prior {
		sources[[2]string{p.Source, p.ExternalID}]++
	}
	items := make([]PlayerImportPreview, len(rows))
	for i, r := range rows {
		item := &items[i]
		item.Error = r.problem()
		if item.Error == "" && r.PortraitFile != "" {
			if err := requirePortrait(db, r.PortraitFile); err == ErrInvalid {
				item.Error = "头像无效或尚未上传"
			} else if err != nil {
				return nil, 0, err
			}
		}
		if item.Error != "" {
			item.invalid = true
			continue
		}
		switch {
		case sources[importIdentity(r.Source, r.ExternalID)] > 1:
			item.Error = "来源ID在库内或本批次重复"
		case names[importIdentity(r.Country, r.Name)] > 1:
			item.Error = "同国同名球员已存在或本批次重复"
		default:
			for {
				id++
				if !safeCatalogID(id) || !safeCatalogID(playerID+uint64(i)+1) {
					item.Error = "球员编号超出范围"
					break
				}
				code := fmt.Sprintf("player-%d", id)
				if !reservedSourceVersion(id) && id != drawCR && !codes[code] {
					item.ID, item.Code = id, code
					break
				}
			}
		}
	}
	return items, playerID, nil
}

func (s *Service) PreviewPlayerImports(in PlayerImportRequest) ([]PlayerImportPreview, error) {
	if !in.valid() {
		return nil, ErrInvalid
	}
	items, _, err := planPlayerImports(s.db, in.Rows)
	return items, publicError(err)
}

func (s *Service) ImportPlayers(in PlayerImportRequest) (PlayerImportResult, error) {
	var out PlayerImportResult
	if !in.valid() {
		return out, ErrInvalid
	}
	key := strings.ToLower(in.Key)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Acquire the SQLite writer / MySQL row lock before replay and allocation.
		if err := tx.Model(&gamePlayerImportGate{}).Where("id = 1").UpdateColumn("id", 1).Error; err != nil {
			return err
		}
		var batch gamePlayerImport
		found := tx.Where("batch_key = ?", key).Limit(1).Find(&batch)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected != 0 {
			if !reflect.DeepEqual(batch.Result.Rows, in.Rows) {
				return ErrConflict
			}
			out = batch.Result
			return nil
		}
		items, playerID, err := planPlayerImports(tx, in.Rows)
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.Error != "" {
				if item.invalid {
					return ErrInvalid
				}
				return ErrConflict
			}
		}
		writer := *s
		writer.db = tx
		out = PlayerImportResult{Key: in.Key, Rows: in.Rows, IDs: make([]uint64, len(items))}
		for i, item := range items {
			row := in.Rows[i]
			_, err := writer.CreateCatalogPlayer(CreatePlayerInput{ID: item.ID, Code: item.Code, PlayerID: playerID + uint64(i) + 1, PlayerFields: row.fields()})
			if err != nil {
				return err
			}
			if len(row.Estimated) > 0 {
				if err := tx.Model(&gameVersionAttributes{}).Where("version_id = ?", item.ID).UpdateColumn("source", "estimated").Error; err != nil {
					return err
				}
			}
			source := importIdentity(row.Source, row.ExternalID)
			if err := tx.Create(&gamePlayerImportSource{Source: source[0], ExternalID: source[1], VersionID: item.ID}).Error; err != nil {
				return err
			}
			out.IDs[i] = item.ID
		}
		out.Time = time.Now().UnixMilli()
		return tx.Create(&gamePlayerImport{BatchKey: key, Result: out}).Error
	})
	if err != nil {
		return PlayerImportResult{}, catalogWriteError(err)
	}
	return out, nil
}

func (s *Service) PlayerImports() ([]PlayerImportResult, error) {
	var batches []gamePlayerImport
	if err := s.db.Order("id DESC").Limit(50).Find(&batches).Error; err != nil {
		return nil, publicError(err)
	}
	items := make([]PlayerImportResult, len(batches))
	for i, b := range batches {
		items[i] = b.Result
	}
	return items, nil
}
