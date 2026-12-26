package game

import (
	"errors"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameFriendlyCurrent struct {
	OwnerID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	ContestID uint64 `gorm:"not null"`
	Round     int    `gorm:"not null"`
}

type gameFriendlyRound struct {
	OwnerID    uint64               `gorm:"primaryKey;autoIncrement:false"`
	ContestID  uint64               `gorm:"primaryKey;autoIncrement:false"`
	Round      int                  `gorm:"primaryKey;autoIncrement:false"`
	Candidates [5]friendlyCandidate `gorm:"serializer:json;type:text;not null"`
	Slot       *int
	CardID     *uint64 `gorm:"uniqueIndex"`
	CreatedAt  int64
	PickedAt   int64
	FinishedAt int64
}

// Only the current, unpicked round holds catalog references. Slots may repeat a version.
type gameFriendlyRef struct {
	OwnerID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	ContestID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Round     int    `gorm:"primaryKey;autoIncrement:false"`
	Slot      int    `gorm:"primaryKey;autoIncrement:false"`
	VersionID uint64 `gorm:"not null;index"`
}

type FriendlyReward struct {
	State      string              `json:"state"`
	ContestID  uint64              `json:"contest_id,omitempty"`
	Round      int                 `json:"round,omitempty"`
	Slot       *int                `json:"slot,omitempty"`
	Candidates []friendlyCandidate `json:"candidates,omitempty"`
	Vouchers   int64               `json:"vouchers"`
}

func (s *Service) FriendlyReward(owner uint64) (FriendlyReward, error) {
	if err := s.resumeContests(owner, "friendly"); err != nil {
		return FriendlyReward{}, err
	}
	return s.friendlyReward(owner, 0, 0, "", 0)
}

func (s *Service) FriendlyPick(owner, contest uint64, round, slot int) (FriendlyReward, error) {
	return s.friendlyReward(owner, contest, round, "pick", slot)
}

func (s *Service) FriendlyExtra(owner, contest uint64, round int) (FriendlyReward, error) {
	return s.friendlyReward(owner, contest, round, "extra", 0)
}

func (s *Service) FriendlyFinish(owner, contest uint64, round int) (FriendlyReward, error) {
	return s.friendlyReward(owner, contest, round, "finish", 0)
}

func (s *Service) friendlyReward(owner, contest uint64, round int, op string, slot int) (FriendlyReward, error) {
	var out FriendlyReward
	if op != "" && (!safeCatalogID(contest) || round < 1 || round > 2 || slot < 0 || slot > 4) {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if op != "" && tx.Dialector.Name() == "sqlite" {
			if err := tx.Exec("UPDATE game_accounts SET id=id WHERE id=? AND is_bot=0", owner).Error; err != nil {
				return err
			}
		}
		var account gameAccount
		if err := lockedWalletAccountQuery(tx, owner).Select("id", "vouchers").Take(&account).Error; err != nil {
			return catalogNotFound(err)
		}
		out = FriendlyReward{State: "idle", Vouchers: account.Vouchers}
		var current gameFriendlyCurrent
		lock := clause.Locking{Strength: "UPDATE"}
		err := tx.Clauses(lock).Where("owner_id = ?", owner).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if op == "" {
				return nil
			}
			if op == "finish" {
				var count int64
				if err := tx.Model(&gameFriendlyRound{}).Where("owner_id = ? AND contest_id = ? AND round = ? AND finished_at > 0", owner, contest, round).Count(&count).Error; err != nil {
					return err
				}
				if count == 1 {
					return nil
				}
			}
			return ErrConflict
		}
		if err != nil {
			return err
		}
		// Kickoff reserves the round and stamina together. Don't expose or
		// release the draw until settlement has committed.
		var pending int64
		if err := tx.Model(&gameContest{}).Where("id = ? AND report IS NULL", current.ContestID).Count(&pending).Error; err != nil {
			return err
		}
		if pending != 0 {
			if op != "" {
				return ErrConflict
			}
			return nil
		}
		if op == "extra" && contest == current.ContestID && round == 1 && current.Round == 2 {
			op = "" // Replay the current paid round, even if already picked.
		}
		if op != "" && (current.ContestID != contest || current.Round != round) {
			return ErrConflict
		}
		var r gameFriendlyRound
		if err := tx.Clauses(lock).Where("owner_id = ? AND contest_id = ? AND round = ?", owner, current.ContestID, current.Round).Take(&r).Error; err != nil {
			return err
		}
		switch op {
		case "pick":
			if r.Slot == nil {
				card := gameCard{OwnerID: owner, VersionID: r.Candidates[slot].VersionID, Level: 1}
				if err := expectRows(tx.Create(&card), 1); err != nil {
					return err
				}
				r.Slot, r.CardID, r.PickedAt = &slot, &card.ID, time.Now().Unix()
				if err := expectRows(tx.Model(&r).Where("slot IS NULL").Select("Slot", "CardID", "PickedAt").Updates(&r), 1); err != nil {
					return err
				}
				if err := expectRows(tx.Where("owner_id = ? AND contest_id = ? AND round = ?", owner, contest, round).Delete(&gameFriendlyRef{}), 5); err != nil {
					return err
				}
			}
		case "extra":
			if round != 1 || r.Slot == nil {
				return ErrConflict
			}
			out.Vouchers, err = chargeFriendlyExtra(tx, account, contest)
			if err != nil {
				return err
			}
			if err := expectRows(tx.Model(&current).Where("contest_id = ? AND round = 1", contest).Update("round", 2), 1); err != nil {
				return err
			}
			current.Round = 2
			out.State, out.ContestID, out.Round = "pending", contest, 2
			return createFriendlyRound(tx, current)
		case "finish":
			if r.Slot == nil {
				return ErrConflict
			}
			if err := expectRows(tx.Model(&r).Where("finished_at = 0").Update("finished_at", time.Now().Unix()), 1); err != nil {
				return err
			}
			return expectRows(tx.Where("contest_id = ? AND round = ?", contest, round).Delete(&current), 1)
		}
		out.State, out.ContestID, out.Round = "pending", current.ContestID, current.Round
		if r.Slot != nil {
			out.State, out.Slot, out.Candidates = "picked", r.Slot, r.Candidates[:]
		}
		return nil
	})
	if err != nil {
		return FriendlyReward{}, publicError(err)
	}
	return out, nil
}

func startFriendlyReward(tx *gorm.DB, owner, contest uint64, now int64) error {
	var count int64
	if err := tx.Model(&gameFriendlyCurrent{}).Where("owner_id = ?", owner).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return formationError(ErrConflict, "有待领取的友谊赛奖励，请先领取")
	}
	st, err := loadStamina(tx, owner, now)
	if err != nil {
		return err
	}
	if st.Energy < 1 {
		return formationError(ErrInvalid, "体能不足，请先补充体能")
	}
	st.Energy--
	st.settle(now)
	if err := tx.Save(&st).Error; err != nil {
		return err
	}
	current := gameFriendlyCurrent{OwnerID: owner, ContestID: contest, Round: 1}
	if err := tx.Create(&current).Error; err != nil {
		return err
	}
	return createFriendlyRound(tx, current)
}

func createFriendlyRound(tx *gorm.DB, current gameFriendlyCurrent) error {
	candidates, err := drawFriendlyRound(tx)
	if err != nil {
		return err
	}
	refs := make([]gameFriendlyRef, len(candidates))
	for i, c := range candidates {
		refs[i] = gameFriendlyRef{OwnerID: current.OwnerID, ContestID: current.ContestID, Round: current.Round, Slot: i, VersionID: c.VersionID}
	}
	// The pool read can precede a concurrent catalog edit. Lock in ID order and
	// validate the drawn snapshots against the current rows before publishing.
	sort.Slice(refs, func(i, j int) bool { return refs[i].VersionID < refs[j].VersionID })
	for i, ref := range refs {
		if i > 0 && refs[i-1].VersionID == ref.VersionID {
			continue
		}
		v, err := lockCatalogVersion(tx, ref.VersionID)
		if err != nil {
			return err
		}
		c := candidates[ref.Slot]
		if v.Name != c.Name || v.Quality != c.Quality || v.PortraitFile != c.PortraitFile || v.PortraitDefault != c.PortraitDefault {
			return ErrConflict
		}
	}
	if err := expectRows(tx.Create(&refs), len(refs)); err != nil {
		return err
	}
	return expectRows(tx.Create(&gameFriendlyRound{
		OwnerID: current.OwnerID, ContestID: current.ContestID, Round: current.Round, Candidates: candidates,
	}), 1)
}

func friendlyReferenced(tx *gorm.DB, id uint64) (bool, error) {
	var count int64
	err := tx.Model(&gameFriendlyRef{}).Where("version_id = ?", id).Count(&count).Error
	return count > 0, err
}
