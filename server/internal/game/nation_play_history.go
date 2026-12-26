package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"football/internal/match"
	"gorm.io/gorm"
)

func (p gameNationPlay) record() NationRecord {
	return NationRecord{ID: p.ID, OwnerID: p.OwnerID, Club: p.Club, Difficulty: p.Difficulty, Score: [2]int{p.Home, p.Away}, Time: p.StartedAt, Rewards: p.Rewards, Mailed: p.Mailed}
}

func nationBoard(tx *gorm.DB, id uint64) ([]NationRecord, error) {
	var wins []gameNationPlay
	err := tx.Select("id, owner_id, club, difficulty, home, away, started_at").Where("season_id=? AND difficulty=5 AND home>away", id).Order("(home-away) DESC, home DESC, started_at, id").Find(&wins).Error
	if err != nil {
		return nil, err
	}
	board := []NationRecord{}
	seen := map[uint64]bool{}
	for _, p := range wins {
		if !seen[p.OwnerID] {
			seen[p.OwnerID] = true
			p.Rewards = []QuestReward{}
			board = append(board, p.record())
		}
	}
	return board, nil
}

func (svc *Service) NationHistory(owner, id uint64) (NationHistory, error) {
	out := NationHistory{Board: []NationRecord{}, Records: []NationRecord{}}
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		s, err := nationHistorySeason(tx, id, time.Now().UnixMilli())
		if id == 0 && err == ErrNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		out.Board, err = nationBoard(tx, s.ID)
		if err != nil {
			return err
		}
		if s.Status == "settled" {
			var awards []gameNationAward
			if err := tx.Where("season_id=?", s.ID).Find(&awards).Error; err != nil {
				return err
			}
			byOwner := map[uint64][]QuestReward{}
			for _, a := range awards {
				byOwner[a.OwnerID] = a.Rewards
			}
			for i, r := range out.Board {
				if rewards, ok := byOwner[r.OwnerID]; ok {
					out.Board[i].Rewards, out.Board[i].Mailed = rewards, true
				}
			}
		}
		q := tx.Omit("report").Where("season_id=? AND difficulty>0", s.ID)
		if owner != 0 {
			q = q.Where("owner_id=?", owner)
		}
		var records []gameNationPlay
		if err := q.Order("id DESC").Find(&records).Error; err != nil {
			return err
		}
		for _, p := range records {
			out.Records = append(out.Records, p.record())
		}
		return nil
	})
	return out, publicError(err)
}

func (svc *Service) NationReplay(owner, id uint64) (match.Report, error) {
	var p gameNationPlay
	var r match.Report
	err := svc.db.Select("report").Where("id=? AND owner_id=? AND difficulty>0", id, owner).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal([]byte(p.Report), &r)
	}
	return r, publicError(err)
}

func (svc *Service) SettleNations() error {
	ids, err := dueNations(svc.db, time.Now().UnixMilli())
	if err != nil {
		return publicError(err)
	}
	var first error
	for _, id := range ids {
		err := svc.db.Transaction(func(tx *gorm.DB) error {
			// A play holds this same lock through report persistence and reward delivery.
			s, err := lockNation(tx, id, time.Now().UnixMilli())
			if err != nil {
				return err
			}
			if s.Status != "ended" {
				return nil
			}
			board, err := nationBoard(tx, id)
			if err != nil {
				return err
			}
			for i, r := range board {
				rank := i + 1
				for _, prize := range s.Ranks {
					if rank < prize.From || rank > prize.To || len(prize.Rewards) == 0 {
						continue
					}
					if err := validateNationRewards(prize.Rewards); err != nil {
						return err
					}
					if _, err := questAccount(tx, r.OwnerID); err != nil {
						return err
					}
					award := gameNationAward{SeasonID: id, OwnerID: r.OwnerID, Rewards: prize.Rewards}
					if err := expectRows(tx.Create(&award), 1); err != nil {
						return err
					}
					if err := nationMail(tx, s, r.OwnerID, fmt.Sprintf("排名第%d名", rank), prize.Rewards); err != nil {
						return err
					}
					break
				}
			}
			return markNationSettled(tx, id)
		})
		if err != nil && first == nil {
			first = err
		}
	}
	return publicError(first)
}
