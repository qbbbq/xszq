package game

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
)

type gameQuestReceipt struct {
	OwnerID     uint64      `gorm:"primaryKey;autoIncrement:false"`
	RequestHash string      `gorm:"primaryKey;size:64"`
	Input       string      `gorm:"size:64"`
	Result      QuestPayout `gorm:"serializer:json;type:longtext"`
}

type gameQuestRecord struct {
	ID      uint64        `json:"-"`
	OwnerID uint64        `json:"-" gorm:"index"`
	Kind    string        `json:"kind" gorm:"size:16"`
	At      int64         `json:"at"`
	TaskID  string        `json:"task_id" gorm:"size:40"`
	Rewards []QuestReward `json:"rewards" gorm:"serializer:json;type:longtext"`
}

type QuestHistory struct {
	State   QuestState        `json:"state"`
	Records []gameQuestRecord `json:"records"`
}

func questRecord(tx *gorm.DB, owner uint64, kind, id string, rewards []QuestReward, now time.Time) error {
	return expectRows(tx.Create(&gameQuestRecord{OwnerID: owner, Kind: kind, At: now.UnixMilli(), TaskID: id, Rewards: rewards}), 1)
}

func sendQuestMail(tx *gorm.DB, owner uint64, row QuestRow, now time.Time) error {
	if len(row.Rewards) == 0 || slices.ContainsFunc(row.Rewards, questCoin) {
		return ErrInvalid
	}
	m := gameMessage{OwnerID: owner, Category: "quest", Title: "任务奖励补发", Body: "您已完成「" + row.Name + "」，奖励已转入附件，请领取。", CreatedAt: now.UnixMilli(), Attachments: row.Rewards, QuestID: row.ID, RewardsCurrent: true}
	if err := expectRows(tx.Create(&m), 1); err != nil {
		return err
	}
	return questRecord(tx, owner, "mail", row.ID, row.Rewards, now)
}

// Inbox and redemption resolve the same stored attachments without rewriting history.
func resolveQuestMail(tx *gorm.DB, msgs []gameMessage) error {
	var cfg QuestConfig
	for i := range msgs {
		m := &msgs[i]
		if m.Category != "quest" || m.AttachmentClaimed || len(m.Attachments) == 0 || !questKey.MatchString(m.QuestID) {
			continue
		}
		earned := m.Attachments
		m.Attachments = resolveQuestRewards(m.QuestID, earned, m.RewardsCurrent)
		if len(m.Attachments) != 0 {
			continue
		}
		if cfg.Revision == 0 {
			var err error
			cfg, err = readQuestConfig(tx)
			if err != nil {
				return err
			}
		}
		m.Attachments = cfg.replacementRewards(m.QuestID, earned)
	}
	return nil
}

func questAccount(tx *gorm.DB, owner uint64) (gameAccount, error) {
	if tx.Dialector.Name() == "sqlite" {
		if err := tx.Model(&gameAccount{}).Where("id=?", owner).UpdateColumn("coins", gorm.Expr("coins")).Error; err != nil {
			return gameAccount{}, err
		}
	}
	return loadAccount(lockedWalletAccountQuery(tx, owner), owner)
}

// Team snapshots also serve non-interactive clients. Do not mutate progress on these reads.
func questReady(tx *gorm.DB, owner uint64, now time.Time) (bool, error) {
	var rows []gameQuestProgress
	if err := tx.Select("task_id,period,claimed,earned IS NOT NULL AS complete").Where("owner_id=? AND (expires=0 OR expires>?)", owner, now.UnixMilli()).Find(&rows).Error; err != nil {
		return false, err
	}
	var p gameQuestPlayer
	if err := tx.Where("owner_id=?", owner).Limit(1).Find(&p).Error; err != nil {
		return false, err
	}
	if len(rows) == 0 && !p.Unlocked {
		return false, nil
	}
	cfg, err := readQuestConfig(tx)
	if err != nil {
		return false, err
	}
	if p.Beginner && p.Unlocked && cfg.Draw.Enabled {
		var batch gameQuestBatch
		if err := tx.Where("owner_id=?", owner).Limit(1).Find(&batch).Error; err != nil {
			return false, err
		}
		if batch.OwnerID == 0 || batch.Taken < len(batch.Cards) {
			return true, nil
		}
	}
	byKey := map[questProgressKey]gameQuestProgress{}
	for _, r := range rows {
		byKey[questProgressKey{r.TaskID, r.Period}] = r
	}
	window := questClock(now)
	first := map[string]QuestTask{}
	for _, q := range cfg.Tasks {
		if !q.Enabled || q.Category == "beginner" && !p.Beginner || q.Category == "limited" && (window.Now < q.Start || window.Now >= q.End) {
			continue
		}
		period, _ := questWindow(q, window)
		r := byKey[questProgressKey{q.ID, period}]
		if r.Claimed {
			continue
		}
		if q.Chain == "" {
			if r.Complete {
				return true, nil
			}
			continue
		}
		if old, ok := first[q.Chain]; !ok || q.Stage < old.Stage {
			first[q.Chain] = q
		}
	}
	for _, q := range first {
		if byKey[questProgressKey{q.ID, q.Category}].Complete {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) Quests(owner uint64, admin bool) (QuestHistory, error) {
	out := QuestHistory{Records: []gameQuestRecord{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := questAccount(tx, owner); err != nil {
			if err == ErrUnauthorized {
				return ErrNotFound
			}
			return err
		}
		var err error
		out.State, err = questState(tx, owner, time.Now())
		if err != nil {
			return err
		}
		if admin {
			return tx.Where("owner_id=?", owner).Order("id DESC").Limit(200).Find(&out.Records).Error
		}
		return nil
	})
	return out, publicError(err)
}

type QuestRequest struct {
	Kind, ID, Period string
	Count, Offset    int
	MailID           uint64
	ThroughID        uint64 `json:",omitempty"`
}

func (s *Service) RedeemQuest(owner uint64, key string, in QuestRequest) (QuestPayout, error) {
	out := QuestPayout{Rewards: []QuestReward{}, Cards: []QuestCard{}}
	if len(key) > 128 || strings.TrimSpace(key) == "" {
		return out, ErrInvalid
	}
	bulkMail := in.Kind == "mail" && in.MailID == 0
	if in.ThroughID != 0 && (!bulkMail || !safeCatalogID(in.ThroughID)) {
		return out, ErrInvalid
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return out, ErrInvalid
	}
	receipt := gameQuestReceipt{OwnerID: owner, RequestHash: digest(key), Input: digest(string(raw))}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		a, err := questAccount(tx, owner)
		if err != nil {
			return err
		}
		var prior gameQuestReceipt
		err = tx.Where("owner_id=? AND request_hash=?", owner, receipt.RequestHash).Take(&prior).Error
		if err == nil {
			if prior.Input != receipt.Input {
				return ErrConflict
			}
			out = prior.Result
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := time.Now()
		bound := in.ThroughID
		switch in.Kind {
		case "claim":
			rows, err := questClaim(tx, owner, in.ID, in.Period, now)
			if err != nil {
				return err
			}
			for _, r := range rows {
				if err := questRecord(tx, owner, "claim", r.ID, r.Rewards, now); err != nil {
					return err
				}
				out.Rewards = append(out.Rewards, r.Rewards...)
			}
		case "draw":
			out.Cards, err = questDrawCards(tx, owner, in.Count, in.Offset, now)
			if err != nil {
				return err
			}
			for _, c := range out.Cards {
				out.Rewards = append(out.Rewards, QuestReward{Kind: "card", ID: c.ID, Level: c.Level, Amount: 1})
			}
			if err := questRecord(tx, owner, "draw", "", out.Rewards, now); err != nil {
				return err
			}
		case "mail":
			var msgs []gameMessage
			q := tx.Where("owner_id=? AND category=? AND attachments IS NOT NULL AND attachment_claimed=?", owner, "quest", false)
			if in.MailID != 0 {
				q = q.Where("id=?", in.MailID)
			} else {
				if bound == 0 {
					// Freeze legacy requests before any reward writes can create messages.
					row := tx.Model(&gameMessage{}).Where("owner_id=?", owner).Select("COALESCE(MAX(id),0)").Row()
					if err := row.Scan(&bound); err != nil {
						return err
					}
				}
				q = q.Where("id <= ?", bound)
			}
			if err := q.Order("id").Find(&msgs).Error; err != nil {
				return err
			}
			if len(msgs) == 0 {
				return ErrConflict
			}
			if err := resolveQuestMail(tx, msgs); err != nil {
				return err
			}
			for _, m := range msgs {
				if len(m.Attachments) == 0 {
					continue
				}
				if err := expectRows(tx.Model(&gameMessage{ID: m.ID}).Where("owner_id=? AND attachment_claimed=?", owner, false).Updates(map[string]any{"attachment_claimed": true, "attachments": nil, "read_at": now.UnixMilli()}), 1); err != nil {
					return err
				}
				if err := questRecord(tx, owner, "attachment", m.QuestID, m.Attachments, now); err != nil {
					return err
				}
				out.Rewards = append(out.Rewards, m.Attachments...)
			}
		default:
			return ErrInvalid
		}
		if len(out.Rewards) == 0 {
			return ErrInvalid
		}
		if err := grantQuestRewards(tx, a, out.Rewards, now); err != nil {
			return err
		}
		if bulkMail {
			if err := tx.Model(&gameMessage{}).Where("owner_id=? AND id<=? AND read_at IS NULL", owner, bound).UpdateColumn("read_at", now.UnixMilli()).Error; err != nil {
				return err
			}
		}
		receipt.Result = out
		return expectRows(tx.Create(&receipt), 1)
	})
	if err != nil {
		return QuestPayout{}, publicError(err)
	}
	return out, nil
}

func grantQuestRewards(tx *gorm.DB, a gameAccount, rewards []QuestReward, now time.Time) error {
	for _, r := range rewards {
		if r.Amount < 1 || r.Amount > walletMaxAmount {
			return ErrInvalid
		}
		switch r.Kind {
		case WalletCurrencyVouchers:
			if a.Vouchers > walletMaxBalance-r.Amount {
				return ErrWalletFull
			}
			next, err := setLockedWalletBalance(tx, a.ID, r.Kind, a.Vouchers, a.Vouchers+r.Amount)
			if err != nil {
				return err
			}
			a.Vouchers = next
			if err := recordWalletChange(tx, &gameWalletEntry{OwnerID: a.ID, Currency: r.Kind, Delta: r.Amount, BalanceAfter: next, Source: "quest", Reason: "任务奖励", CreatedAt: now.UnixMilli()}); err != nil {
				return err
			}
		case "item":
			if err := changeItem(tx, a.ID, int(r.ID), r.Amount); err != nil {
				return err
			}
		case "card":
			if r.Amount > 100 {
				return ErrInvalid
			}
			if _, err := lockCatalogVersion(tx, r.ID); err != nil {
				return err
			}
			cards := make([]gameCard, int(r.Amount))
			for i := range cards {
				cards[i] = gameCard{OwnerID: a.ID, VersionID: r.ID, Level: r.Level}
			}
			if err := expectRows(tx.Create(&cards), len(cards)); err != nil {
				return err
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}
