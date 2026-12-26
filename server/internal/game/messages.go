package game

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"football/internal/match"
	"gorm.io/gorm"
)

type gameMessage struct {
	Attachments       []QuestReward `json:"attachments,omitempty" gorm:"serializer:json;type:longtext"`
	AttachmentClaimed bool          `json:"attachment_claimed,omitempty" gorm:"not null;default:false"`
	QuestID           string        `json:"-" gorm:"size:40"`
	RewardsCurrent    bool          `json:"-"`
	ID                uint64        `json:"id" gorm:"index:idx_inbox,priority:2"`
	OwnerID           uint64        `json:"-" gorm:"not null;index:idx_inbox,priority:1;index:idx_unread,priority:1"`
	Category          string        `json:"category" gorm:"size:16;not null"`
	Title             string        `json:"title" gorm:"size:100;not null"`
	Body              string        `json:"body" gorm:"type:text;not null"`
	CreatedAt         int64         `json:"created_at" gorm:"autoCreateTime:milli;not null"`
	ReadAt            *int64        `json:"read_at" gorm:"index:idx_unread,priority:2"`
	Read              bool          `json:"read" gorm:"-"`
}

type gameAnnouncement struct {
	ID          uint64
	RequestKey  string `gorm:"size:64;uniqueIndex;not null"`
	RequestHash string `gorm:"size:64;not null"`
	Operator    string `gorm:"size:64;not null"`
	Sent        int64  `gorm:"not null"`
}

type MessagePage struct {
	Items        []gameMessage `json:"items"`
	Page         int           `json:"page"`
	PageSize     int           `json:"page_size"`
	Total        int64         `json:"total"`
	Unread       int64         `json:"unread"`
	ThroughID    uint64        `json:"through_id"`
	HasClaimable bool          `json:"has_claimable"`
}

func unreadMessages(tx *gorm.DB, owner uint64, count *int64) error {
	return tx.Model(&gameMessage{}).Where("owner_id = ? AND read_at IS NULL", owner).Count(count).Error
}

func hasClaimableQuestMail(tx *gorm.DB, owner, through uint64) (bool, error) {
	// Legacy attachments can be pending pricing. Resolve across pages within the bulk claim boundary.
	const batch = 64
	for through > 0 {
		var msgs []gameMessage
		err := tx.Select("id, category, quest_id, rewards_current, attachments").
			Where("owner_id = ? AND id <= ? AND category = 'quest' AND attachment_claimed = false AND attachments IS NOT NULL", owner, through).
			Order("id DESC").Limit(batch).Find(&msgs).Error
		if err != nil {
			return false, err
		}
		if err := resolveQuestMail(tx, msgs); err != nil {
			return false, err
		}
		for _, m := range msgs {
			if len(m.Attachments) > 0 {
				return true, nil
			}
		}
		if len(msgs) < batch {
			break
		}
		through = msgs[len(msgs)-1].ID - 1
	}
	return false, nil
}

func (s *Service) Messages(owner uint64, page int) (MessagePage, error) {
	out := MessagePage{Page: page, PageSize: 10, Items: []gameMessage{}}
	if owner == 0 || page < 1 || page > 10000000 {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row := tx.Model(&gameMessage{}).Where("owner_id = ?", owner).Select("COUNT(*), COALESCE(MAX(id), 0)").Row()
		if err := row.Scan(&out.Total, &out.ThroughID); err != nil {
			return err
		}
		if err := unreadMessages(tx, owner, &out.Unread); err != nil {
			return err
		}
		if err := tx.Where("owner_id = ?", owner).Order("id DESC").Offset((page - 1) * out.PageSize).Limit(out.PageSize).Find(&out.Items).Error; err != nil {
			return err
		}
		if err := resolveQuestMail(tx, out.Items); err != nil {
			return err
		}
		var err error
		out.HasClaimable, err = hasClaimableQuestMail(tx, owner, out.ThroughID)
		return err
	})
	if err != nil {
		return MessagePage{}, publicError(err)
	}
	for i := range out.Items {
		out.Items[i].Read = out.Items[i].ReadAt != nil
	}
	return out, nil
}

func (s *Service) MarkMessageRead(owner, id uint64) error {
	if owner == 0 || !safeCatalogID(id) {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&gameMessage{}).Where("owner_id = ? AND id = ?", owner, id).Session(&gorm.Session{})
		write := q.Where("read_at IS NULL").UpdateColumn("read_at", time.Now().UnixMilli())
		if write.Error != nil || write.RowsAffected == 1 {
			return write.Error
		}
		var msg gameMessage
		return catalogNotFound(q.Select("id").Take(&msg).Error)
	}))
}

func (s *Service) BulkMessages(owner, through uint64, remove bool) error {
	if owner == 0 || !safeCatalogID(through) {
		return ErrInvalid
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&gameMessage{}).Where("owner_id = ? AND id <= ?", owner, through)
		if remove {
			return q.Where("attachments IS NULL").Delete(&gameMessage{}).Error
		}
		return q.Where("read_at IS NULL").UpdateColumn("read_at", time.Now().UnixMilli()).Error
	}))
}

type AnnouncementResult struct {
	Sent     int64 `json:"sent"`
	Replayed bool  `json:"replayed"`
}

func (s *Service) PublishAnnouncement(key, title, body, operator string) (AnnouncementResult, error) {
	key, title, body = strings.TrimSpace(key), strings.TrimSpace(title), strings.TrimSpace(body)
	var out AnnouncementResult
	if key == "" || len(key) > 128 || !utf8.ValidString(key) || operator == "" || utf8.RuneCountInString(operator) > 64 {
		return out, ErrInvalid
	}
	if title == "" || !utf8.ValidString(title) || utf8.RuneCountInString(title) > 100 || body == "" || !utf8.ValidString(body) || utf8.RuneCountInString(body) > 2000 {
		return out, ErrInvalid
	}
	row := gameAnnouncement{RequestKey: digest(key), RequestHash: digest(digest(title) + body), Operator: operator}
	// Claim the key before selecting recipients, even when the audience is empty.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := expectRows(tx.Create(&row), 1); err != nil {
			return err
		}
		write := tx.Exec(`INSERT INTO game_messages (owner_id,category,title,body,created_at)
			SELECT id,?,?,?,? FROM game_accounts WHERE is_bot = ?`, "announcement", title, body, time.Now().UnixMilli(), false)
		if write.Error != nil {
			return write.Error
		}
		out.Sent = write.RowsAffected
		if out.Sent == 0 {
			return nil
		}
		return expectRows(tx.Model(&row).Update("sent", out.Sent), 1)
	})
	if isWalletDuplicateKey(err) {
		var prior gameAnnouncement
		if err := s.db.Where("request_key = ?", row.RequestKey).Take(&prior).Error; err != nil {
			return AnnouncementResult{}, errInternal
		}
		if prior.RequestHash != row.RequestHash {
			return AnnouncementResult{}, ErrConflict
		}
		return AnnouncementResult{Sent: prior.Sent, Replayed: true}, nil
	}
	if err != nil {
		return AnnouncementResult{}, publicError(err)
	}
	return out, nil
}

func recordWalletChange(tx *gorm.DB, entry *gameWalletEntry) error {
	if err := expectRows(tx.Create(entry), 1); err != nil {
		return err
	}
	currency, direction := "金币", "收入"
	if entry.Currency == WalletCurrencyVouchers {
		currency = "点券"
	}
	if entry.Delta < 0 {
		direction = "支出"
	}
	return expectRows(tx.Create(&gameMessage{OwnerID: entry.OwnerID, Category: "wallet", Title: currency + direction, CreatedAt: entry.CreatedAt,
		Body: fmt.Sprintf("%s：%s%+d，余额 %d。", entry.Reason, currency, entry.Delta, entry.BalanceAfter)}), 1)
}

func notifyMatch(tx *gorm.DB, home, away uint64, kind string, report match.Report) error {
	var ids []uint64
	if err := tx.Model(&gameAccount{}).Where("id IN ? AND is_bot = ?", []uint64{home, away}, false).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	title := "挑战赛结算"
	body := fmt.Sprintf("%s %d : %d %s", report.Clubs[0], report.Score[0], report.Score[1], report.Clubs[1])
	if kind == "friendly" {
		title = "友谊赛结算"
	}
	if kind == "league" {
		// League scores are private until the season's publication window.
		title, body = "联赛结算", fmt.Sprintf("%s 对阵 %s，比赛已结束。赛果公布后可查看战报。", report.Clubs[0], report.Clubs[1])
	}
	rows := make([]gameMessage, len(ids))
	for i, id := range ids {
		rows[i] = gameMessage{OwnerID: id, Category: "match", Title: title, Body: body}
	}
	return expectRows(tx.Create(&rows), len(rows))
}
