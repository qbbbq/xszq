package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"football/internal/match"
	"gorm.io/gorm"
)

// A committed receipt is also the quota ledger. Difficulty zero is a purchase.
type gameNationPlay struct {
	ID          uint64
	SeasonID    uint64 `gorm:"index:idx_nation_progress"`
	OwnerID     uint64 `gorm:"index:idx_nation_progress;uniqueIndex:idx_nation_request"`
	RequestHash string `gorm:"size:64;uniqueIndex:idx_nation_request"`
	Difficulty  int
	StartedAt   int64
	Club        string `gorm:"size:64"`
	Home, Away  int
	Rewards     []QuestReward `gorm:"serializer:json;type:longtext"`
	Mailed      bool
	Report      string `gorm:"type:longtext"`
}

type gameNationAward struct {
	SeasonID uint64        `gorm:"primaryKey;autoIncrement:false"`
	OwnerID  uint64        `gorm:"primaryKey;autoIncrement:false"`
	Rewards  []QuestReward `gorm:"serializer:json;type:longtext"`
}

func migrateNationPlay(db *gorm.DB) error {
	return db.AutoMigrate(&gameNationPlay{}, &gameNationAward{})
}

func nationProgress(tx *gorm.DB, owner uint64, s NationSeason, now time.Time) (NationState, error) {
	local := now.In(beijing)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, beijing).UnixMilli()
	var counts struct{ Cleared, Bought, Used int }
	err := tx.Model(&gameNationPlay{}).Where("season_id=? AND owner_id=?", s.ID, owner).Select(`
 COALESCE(MAX(CASE WHEN home > away THEN difficulty ELSE 0 END),0) AS cleared,
 COUNT(CASE WHEN started_at >= ? AND difficulty=0 THEN 1 END) AS bought,
 COUNT(CASE WHEN started_at >= ? AND difficulty>0 THEN 1 END) AS used`, midnight, midnight).Scan(&counts).Error
	return NationState{Season: &s, Now: now.UnixMilli(), Cleared: counts.Cleared, Bought: counts.Bought, Remaining: s.Free + counts.Bought - counts.Used}, err
}

func (svc *Service) Nation(owner uint64) (NationState, error) {
	var out NationState
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		s, err := lockNation(tx, 0, time.Now().UnixMilli())
		now := time.Now()
		if err == ErrNotFound || err == nil && now.UnixMilli() >= s.End {
			out = NationState{Now: now.UnixMilli(), Teams: []NationTeam{}}
			return nil
		}
		if err != nil {
			return err
		}
		out, err = nationProgress(tx, owner, s, now)
		if err != nil {
			return err
		}
		out.Teams, err = nationTeams(tx, s)
		return err
	})
	return out, publicError(err)
}

func (svc *Service) NationAction(owner uint64, key, action string, id uint64, difficulty int) (NationResult, error) {
	if id == 0 || len(key) > 128 || strings.TrimSpace(key) == "" || !(action == "buy" && difficulty == 0 || action == "play" && difficulty >= 1 && difficulty <= 5) {
		return NationResult{}, ErrInvalid
	}
	p := gameNationPlay{SeasonID: id, OwnerID: owner, RequestHash: digest(key), Difficulty: difficulty, Rewards: []QuestReward{}}
	var report *match.Report
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		s, err := lockNation(tx, id, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		a, err := questAccount(tx, owner)
		if err != nil {
			return err
		}
		var prior gameNationPlay
		err = tx.Where("owner_id=? AND request_hash=?", owner, p.RequestHash).Take(&prior).Error
		if err == nil {
			if prior.SeasonID != id || prior.Difficulty != difficulty {
				return ErrConflict
			}
			p = prior
			if difficulty > 0 {
				return json.Unmarshal([]byte(p.Report), &report)
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// Recheck the clock after waiting for both locks, but never expire a receipt.
		now := time.Now()
		p.StartedAt = now.UnixMilli()
		if s.Status != "active" || p.StartedAt < s.Start || p.StartedAt >= s.End {
			return ErrConflict
		}
		state, err := nationProgress(tx, owner, s, now)
		if err != nil {
			return err
		}
		if action == "buy" {
			if state.Bought >= s.Limit {
				return ErrConflict
			}
			if err := nationVouchers(tx, &a, -int64(s.Price), now); err != nil {
				return err
			}
		} else {
			if state.Remaining <= 0 || difficulty > state.Cleared+1 {
				return ErrConflict
			}
			teams, err := nationTeams(tx, s)
			if err != nil {
				return err
			}
			seed, err := questRandom(1<<31 - 1)
			if err != nil {
				return err
			}
			r, err := simulateNation(tx, owner, teams[difficulty-1], int64(seed+1))
			if err != nil {
				return err
			}
			raw, err := json.Marshal(r)
			if err != nil {
				return err
			}
			report = &r
			p.Report, p.Club, p.Home, p.Away = string(raw), r.Clubs[0], r.Score[0], r.Score[1]
			if err := p.reward(tx, a, s, state.Cleared, now); err != nil {
				return err
			}
		}
		return expectRows(tx.Create(&p), 1)
	})
	if err != nil {
		return NationResult{}, publicError(err)
	}
	return NationResult{Report: report, Rewards: p.Rewards, Mailed: p.Mailed}, nil
}

func nationVouchers(tx *gorm.DB, a *gameAccount, delta int64, now time.Time) error {
	if delta < -a.Vouchers {
		return ErrInsufficientBalance
	}
	if delta > walletMaxBalance-a.Vouchers {
		return ErrWalletFull
	}
	next, err := setLockedWalletBalance(tx, a.ID, WalletCurrencyVouchers, a.Vouchers, a.Vouchers+delta)
	if err != nil {
		return err
	}
	a.Vouchers = next
	reason := "国家挑战赛胜利奖励"
	if delta < 0 {
		reason = "国家挑战赛购买次数"
	}
	return recordWalletChange(tx, &gameWalletEntry{OwnerID: a.ID, Currency: WalletCurrencyVouchers, Delta: delta, BalanceAfter: next, Source: "nation", Reason: reason, CreatedAt: now.UnixMilli()})
}

func (p *gameNationPlay) reward(tx *gorm.DB, a gameAccount, s NationSeason, cleared int, now time.Time) error {
	if p.Home <= p.Away {
		return nil
	}
	level := s.Levels[p.Difficulty-1]
	rewards := level.Repeat
	if p.Difficulty > cleared {
		rewards = level.First
	}
	if len(rewards) == 0 {
		return nil
	}
	p.Rewards = rewards
	if err := validateNationRewards(rewards); err != nil {
		return err
	}
	// Roll back the whole bundle before mailing it, including earlier wallet entries.
	err := tx.Transaction(func(grant *gorm.DB) error {
		for _, r := range rewards {
			if r.Kind == WalletCurrencyVouchers {
				if err := nationVouchers(grant, &a, r.Amount, now); err != nil {
					return err
				}
			} else if err := grantQuestRewards(grant, a, []QuestReward{r}, now); err != nil {
				// changeItem reports overflow of a valid positive grant as ErrInvalid.
				if r.Kind == "item" && err == ErrInvalid {
					return ErrWalletFull
				}
				return err
			}
		}
		return nil
	})
	if err != ErrWalletFull && err != ErrBenchFull {
		return err
	}
	p.Mailed = true
	return nationMail(tx, s, p.OwnerID, fmt.Sprintf("第%d档胜利", p.Difficulty), rewards)
}

func validateNationRewards(rewards []QuestReward) error {
	for _, r := range rewards {
		if r.Amount < 1 || r.Amount > walletMaxAmount {
			return ErrInvalid
		}
		switch r.Kind {
		case WalletCurrencyVouchers:
		case "item":
			if !validItem(int(r.ID)) {
				return ErrInvalid
			}
		case "card":
			if r.Amount > 100 || r.Level < 1 || r.Level > 9 {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}

func nationMail(tx *gorm.DB, s NationSeason, owner uint64, label string, rewards []QuestReward) error {
	return expectRows(tx.Create(&gameMessage{OwnerID: owner, Category: "quest", QuestID: fmt.Sprintf("nation:%d", s.ID), Title: "国家挑战赛奖励", Body: fmt.Sprintf("「%s」%s，奖励已转入附件，请领取。", s.Name, label), Attachments: rewards}), 1)
}
