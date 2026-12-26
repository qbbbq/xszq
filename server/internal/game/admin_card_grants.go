package game

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CardGrantInput struct {
	VersionID uint64 `json:"version_id"`
	Level     int    `json:"level"`
	Quantity  int    `json:"quantity"`
	Reason    string `json:"reason"`
}

type CardGrant struct {
	ID        uint64   `json:"id" gorm:"index:idx_card_grant_history,priority:2"`
	AccountID uint64   `json:"account_id" gorm:"not null;index:idx_card_grant_history,priority:1"`
	VersionID uint64   `json:"version_id" gorm:"not null"`
	Name      string   `json:"name" gorm:"size:64;not null"`
	Level     int      `json:"level" gorm:"not null"`
	Quantity  int      `json:"quantity" gorm:"not null"`
	Reason    string   `json:"reason" gorm:"size:200;not null"`
	Admin     string   `json:"admin" gorm:"size:64;not null"`
	CreatedAt int64    `json:"created_at" gorm:"autoCreateTime:milli;not null"`
	CardIDs   []uint64 `json:"card_ids" gorm:"serializer:json;type:text;not null"`
}

func (CardGrant) TableName() string { return "game_card_grants" }

type CardGrantPage struct {
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	Records  []CardGrant `json:"records"`
}

func (s *Service) AdminGrantCards(owner uint64, operator, key string, in CardGrantInput) (CardGrant, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" || len(operator) > 64 || !utf8.ValidString(operator) {
		return CardGrant{}, ErrUnauthorized
	}
	key = strings.TrimSpace(key)
	in.Reason = strings.TrimSpace(in.Reason)
	if !safeCatalogID(owner) || !safeCatalogID(in.VersionID) || !utf8.ValidString(key) ||
		in.Level < 1 || in.Level > 9 || in.Quantity < 1 || in.Quantity > 100 ||
		in.Reason == "" || !utf8.ValidString(in.Reason) || utf8.RuneCountInString(in.Reason) > 200 {
		return CardGrant{}, ErrInvalid
	}
	grant, err := exchangeWrite(s, owner, operator, key, "admin_card_grant", in, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (CardGrant, error) {
		var v gameVersion
		query := grantableVersions(tx).Where("v.id = ?", in.VersionID).Clauses(clause.Locking{Strength: "UPDATE"})
		if err := query.Take(&v).Error; err != nil {
			return CardGrant{}, catalogNotFound(err)
		}
		batch := make([]gameCard, in.Quantity)
		for i := range batch {
			batch[i] = gameCard{OwnerID: owner, VersionID: v.ID, Level: in.Level}
		}
		if err := expectRows(tx.Create(&batch), len(batch)); err != nil {
			return CardGrant{}, err
		}
		g := CardGrant{AccountID: owner, VersionID: v.ID, Name: v.Name, Level: in.Level,
			Quantity: in.Quantity, Reason: in.Reason, Admin: operator, CardIDs: make([]uint64, len(batch))}
		for i, card := range batch {
			g.CardIDs[i] = card.ID
		}
		if err := expectRows(tx.Create(&g), 1); err != nil {
			return CardGrant{}, err
		}
		msg := gameMessage{OwnerID: owner, Category: "announcement", Title: "球员卡到账", CreatedAt: g.CreatedAt,
			Body: fmt.Sprintf("%s（强化 +%d）共 %d 张已放入背包。", g.Name, g.Level, g.Quantity)}
		return g, expectRows(tx.Create(&msg), 1)
	})
	// With a validated operator, exchangeWrite reports a missing human account as unauthorized.
	if err == ErrUnauthorized {
		return CardGrant{}, ErrNotFound
	}
	return grant, err
}

func (s *Service) AdminCardGrants(owner uint64, page, pageSize int) (CardGrantPage, error) {
	if !safeCatalogID(owner) || !validWalletPage(page, pageSize) {
		return CardGrantPage{}, ErrInvalid
	}
	out := CardGrantPage{Page: page, PageSize: pageSize, Records: []CardGrant{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("id").Where("id = ? AND is_bot = ?", owner, false).Take(&gameAccount{}).Error; err != nil {
			return catalogNotFound(err)
		}
		q := tx.Model(&CardGrant{}).Where("account_id = ?", owner)
		if err := q.Count(&out.Total).Error; err != nil {
			return err
		}
		return q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&out.Records).Error
	})
	return out, publicError(err)
}
