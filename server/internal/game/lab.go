package game

import (
	"encoding/json"
	"slices"

	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FusionIDs [5]uint64

func (ids FusionIDs) valid() bool {
	for i, id := range ids {
		if !safeCatalogID(id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func (ids *FusionIDs) UnmarshalJSON(data []byte) error {
	// Decoding straight into an array silently drops excess elements.
	var values []uint64
	if err := json.Unmarshal(data, &values); err != nil || len(values) != len(ids) || !FusionIDs(values).valid() {
		return ErrInvalid
	}
	*ids = FusionIDs(values)
	return nil
}

type FusionStates [5]int

func (states FusionStates) valid() bool {
	for _, state := range states {
		if state < 1 || state/10 > maxExperience || state%10 == 0 {
			return false
		}
	}
	return true
}

func (states *FusionStates) UnmarshalJSON(data []byte) error {
	var values []int
	if err := json.Unmarshal(data, &values); err != nil || len(values) != len(states) || !FusionStates(values).valid() {
		return ErrInvalid
	}
	*states = FusionStates(values)
	return nil
}

var cardMaxCosts = map[cards.Quality]int64{
	cards.Green: 1000, cards.Blue: 2000, cards.Purple: 5000, cards.Orange: 10000,
	cards.Veteran: 20000, cards.Legend: 30000, cards.Red: 50000, cards.Supreme: 80000,
}

var fusionTargets = map[cards.Quality]cards.Quality{
	cards.Green: cards.Blue, cards.Blue: cards.Purple, cards.Purple: cards.Orange,
}

func labAction(tx *gorm.DB, account gameAccount, a Action, r *Result) error {
	ids := a.CardIDs[:]
	if a.Kind == "card_max" {
		if a != (Action{Kind: a.Kind, CardID: a.CardID, ExpectedLevel: a.ExpectedLevel, ExpectedCost: a.ExpectedCost}) ||
			!safeCatalogID(a.CardID) || a.ExpectedLevel < 1 || a.ExpectedLevel >= 30 || a.ExpectedCost <= 0 {
			return ErrInvalid
		}
		ids = []uint64{a.CardID}
	} else if a != (Action{Kind: "fuse", CardIDs: a.CardIDs, CardStates: a.CardStates}) || !a.CardIDs.valid() || !a.CardStates.valid() {
		return ErrInvalid
	}

	var inputs []struct {
		ID         uint64
		CardLevel  int
		Quality    cards.Quality
		Experience int
	}
	err := grantableVersions(tx).Joins("JOIN game_cards c ON c.version_id = v.id").
		Select("c.id, c.card_level, v.quality, c.experience").Where("c.owner_id = ? AND c.id IN ? AND c.player_id IS NULL AND c.locked = ?", account.ID, ids, false).
		Order("c.id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&inputs).Error
	if err != nil {
		return err
	}
	if len(inputs) != len(ids) {
		return ErrInvalid
	}
	var frozen int64
	if err := activeListings(tx, account.ID).Where("kind = 'card' AND instance_id IN ?", ids).Count(&frozen).Error; err != nil {
		return err
	}
	if frozen != 0 {
		return ErrInvalid
	}

	first := inputs[0]
	if a.Kind == "card_max" {
		cost := cardMaxCosts[first.Quality]
		if cost == 0 || first.Experience < 0 || first.Experience >= maxExperience {
			return ErrInvalid
		}
		if a.ExpectedCost != cost || a.ExpectedLevel != 1+first.Experience/1000 {
			return ErrConflict
		}
		if err := chargeCardMax(tx, account, a.CardID, cost); err != nil {
			return err
		}
		r.Level, r.Experience = 30, maxExperience
		return expectRows(tx.Model(&gameCard{}).Where("owner_id=? AND id=? AND experience=?", account.ID, a.CardID, first.Experience).Update("experience", maxExperience), 1)
	}
	target, ok := fusionTargets[first.Quality]
	if !ok {
		return ErrInvalid
	}
	for _, c := range inputs {
		if c.Quality != first.Quality {
			return ErrInvalid
		}
		// Rows are locked in ID order, but states follow the client's slot order.
		state := a.CardStates[slices.Index(ids, c.ID)]
		if state/10 != c.Experience || state%10 != c.CardLevel {
			return ErrConflict
		}
	}
	if err := expectRows(tx.Where("owner_id=? AND id IN ?", account.ID, ids).Delete(&gameCard{}), len(ids)); err != nil {
		return err
	}
	var award Result
	if err := awardCards(tx, account.ID, target, 0, 1, &award); err != nil {
		return err
	}
	r.CardID, r.Level, r.MaterialConsumed = award.CardID, award.Level, true
	return nil
}
