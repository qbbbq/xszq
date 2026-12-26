package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

type BotInput struct {
	RequestID   string `json:"request_id"`
	Low         int    `json:"low"`
	High        int    `json:"high"`
	Tolerance   int    `json:"tolerance"`
	Quantity    int    `json:"quantity"`
	Style       string `json:"style"`
	FormationID uint64 `json:"formation_id"`
	Manager     string `json:"manager"`
	Club        string `json:"club"`
	Preview     bool   `json:"preview"`
}

type botResult struct {
	Draft *botDraft `json:"draft,omitempty"`
	ID    uint64    `json:"id,omitempty"`
	Error string    `json:"error,omitempty"`
}

type gameBotRequest struct {
	Key       string `gorm:"primaryKey;size:64"`
	InputHash string `gorm:"size:64;not null"`
	Params    []byte `gorm:"type:longblob"`
	Expires   int64  `gorm:"index"`
	Rows      []byte `gorm:"type:longblob;not null"`
}

var batchID = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,64}$`)

func botName(value, generated string, index, count int) string {
	if value == "" {
		return generated
	}
	if count == 1 {
		return value
	}
	return fmt.Sprintf("%s%03d", value, index+1)
}

// Persist the draft before attempting individual teams. A retry reuses both the
// selected lineup and each committed result instead of creating duplicates.
func (s *Service) BotBatch(session string, in BotInput, confirm bool) ([]botResult, error) {
	if session == "" || !batchID.MatchString(in.RequestID) {
		return nil, ErrInvalid
	}
	in.Manager, in.Club = strings.TrimSpace(in.Manager), strings.TrimSpace(in.Club)
	if !confirm && (in.Quantity < 1 || in.Quantity > 100 || in.Low < 7 || in.High > 6993 || in.High < in.Low || in.Tolerance < 0 || in.Tolerance > 6993 || in.Style != "" && !slices.Contains(botStyles, in.Style) || utf8.RuneCountInString(in.Manager) > 60 || utf8.RuneCountInString(in.Club) > 60) {
		return nil, ErrInvalid
	}
	key := digest(session + ":" + in.RequestID)
	input, err := json.Marshal(in)
	if err != nil {
		return nil, ErrInvalid
	}
	hash := digest(string(input))
	var stored gameBotRequest
	var results []botResult
	err = s.db.Where(map[string]any{"key": key}).Take(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && !confirm {
		var pool botPool
		err = s.db.Transaction(func(tx *gorm.DB) error {
			var e error
			pool, e = loadBotPool(tx)
			return e
		})
		if err != nil {
			return nil, errInternal
		}
		for i := range in.Quantity {
			d, e := pool.pick(in.Low, in.High, in.Tolerance, in.Style, in.FormationID)
			if e != nil {
				var failure *FormationError
				if !errors.As(e, &failure) {
					return nil, publicError(e)
				}
				results = append(results, botResult{Error: failure.Message})
				continue
			}
			d.Manager = botName(in.Manager, d.Manager, i, in.Quantity)
			d.Club = botName(in.Club, d.Club, i, in.Quantity)
			results = append(results, botResult{Draft: &d})
		}
		data, e := json.Marshal(results)
		if e != nil {
			return nil, errInternal
		}
		stored = gameBotRequest{Key: key, InputHash: hash, Params: input, Expires: time.Now().Add(15 * time.Minute).Unix(), Rows: data}
		if err := s.db.Where("expires < ?", time.Now().Add(-24*time.Hour).Unix()).Delete(&gameBotRequest{}).Error; err != nil {
			return nil, errInternal
		}
		if err := s.db.Create(&stored).Error; err != nil {
			return nil, catalogWriteError(err)
		}
	} else if err != nil {
		return nil, catalogNotFound(err)
	} else if (!confirm && stored.InputHash != hash) || stored.Expires < time.Now().Unix() {
		return nil, ErrConflict
	} else if json.Unmarshal(stored.Rows, &results) != nil {
		return nil, errInternal
	}
	if !confirm && in.Preview {
		return results, nil
	}
	for i, result := range results {
		if result.ID != 0 || result.Error != "" {
			continue
		}
		err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := lockFormations(tx); err != nil {
				return err
			}
			var current gameBotRequest
			if err := tx.Where(map[string]any{"key": key}).Take(&current).Error; err != nil {
				return err
			}
			var rows []botResult
			if json.Unmarshal(current.Rows, &rows) != nil || len(rows) != len(results) || rows[i].Draft == nil {
				return errInternal
			}
			if rows[i].ID != 0 {
				results[i] = rows[i]
				return nil
			}
			id, err := createBotTeam(tx, *rows[i].Draft)
			if err != nil {
				return err
			}
			rows[i].ID = id
			data, err := json.Marshal(rows)
			if err != nil {
				return err
			}
			results[i] = rows[i]
			return expectRows(tx.Model(&current).UpdateColumn("rows", data), 1)
		})
		if err != nil {
			results[i] = botResult{Error: "保存失败，请重试"}
			if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) {
				results[i].Error = "图鉴或阵型已变化，请重新生成"
			}
		}
	}
	return results, nil
}

func (s *Service) RerollBot(session, id string, index int) ([]botResult, error) {
	if session == "" || !batchID.MatchString(id) || index < 0 {
		return nil, ErrInvalid
	}
	var rows []botResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockFormations(tx); err != nil {
			return err
		}
		var batch gameBotRequest
		if err := tx.Where(map[string]any{"key": digest(session + ":" + id)}).Take(&batch).Error; err != nil {
			return catalogNotFound(err)
		}
		var in BotInput
		if batch.Expires < time.Now().Unix() || json.Unmarshal(batch.Params, &in) != nil || !in.Preview || json.Unmarshal(batch.Rows, &rows) != nil || slices.ContainsFunc(rows, func(r botResult) bool { return r.ID != 0 }) {
			return ErrConflict
		}
		if index >= len(rows) {
			return ErrInvalid
		}
		pool, err := loadBotPool(tx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Draft != nil {
				pool.names[row.Draft.Manager], pool.names[row.Draft.Club] = true, true
			}
		}
		d, err := pool.pick(in.Low, in.High, in.Tolerance, in.Style, in.FormationID)
		if err != nil {
			return err
		}
		d.Manager = botName(in.Manager, d.Manager, index, in.Quantity)
		d.Club = botName(in.Club, d.Club, index, in.Quantity)
		rows[index] = botResult{Draft: &d}
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		return expectRows(tx.Model(&batch).UpdateColumn("rows", data), 1)
	})
	return rows, formationStoreError(err)
}
