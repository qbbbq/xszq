package game

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"football/internal/cards"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const dismantlePerLevel int64 = 100

var enhancementChances = [...]int{10000, 8500, 7000, 5500, 4000, 3000, 2000, 1000}

var supremeEnhancementChances = func() [8]int {
	chances := enhancementChances
	for i, base := range chances {
		chances[i] = min(10000, base+2000)
	}
	return chances
}()

type Action struct {
	Revision      uint64       `json:"revision,omitempty"`
	Capacity      int          `json:"capacity,omitempty"`
	VersionID     uint64       `json:"version_id,omitempty"`
	OrangeCount   int64        `json:"orange_count,omitempty"`
	VeteranCount  int64        `json:"veteran_count,omitempty"`
	NiceCount     int64        `json:"nice_count,omitempty"`
	LegendCount   int64        `json:"legend_count,omitempty"`
	Item          int          `json:"item,omitempty"`
	Kind          string       `json:"kind"`
	GearID        uint64       `json:"gear_id,omitempty"`
	CardID        uint64       `json:"card_id,omitempty"`
	CardIDs       FusionIDs    `json:"card_ids,omitzero"`
	CardStates    FusionStates `json:"card_states,omitzero"`
	ExpectedCost  int64        `json:"expected_cost,omitempty"`
	MaterialID    uint64       `json:"material_id,omitempty"`
	PlayerID      uint64       `json:"player_id"`
	StarterID     uint64       `json:"starter_id,omitempty"`
	ExpectedLevel int          `json:"expected_level,omitempty"`
	Film          bool         `json:"film,omitempty"`
}

type Result struct {
	Experience       int               `json:"experience,omitempty"`
	Rewards          *map[uint64]int64 `json:"rewards,omitempty"`
	Kind             string            `json:"kind"`
	GearID           uint64            `json:"gear_id,omitempty"`
	Success          bool              `json:"success"`
	CardID           uint64            `json:"card_id"`
	PlayerID         uint64            `json:"player_id"`
	Level            int               `json:"level"`
	Chance           int               `json:"chance"`
	MaterialConsumed bool              `json:"material_consumed"`
	FilmConsumed     bool              `json:"film_consumed"`
	CoinsGained      int64             `json:"coins_gained"`
}

func serverRoll() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func (s *Service) Apply(owner uint64, key string, a Action) (Result, error) {
	if owner == 0 {
		return Result{}, ErrUnauthorized
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return Result{}, ErrInvalid
	}
	hash := digest(key)
	var result Result
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// SQLite ignores FOR UPDATE. Acquire its writer lock before reading a snapshot.
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Model(&gameAccount{}).Where("id = ?", owner).UpdateColumn("coins", gorm.Expr("coins")).Error; err != nil {
				return err
			}
		}
		account, err := loadAccount(tx.Where("is_bot = ?", false).Clauses(clause.Locking{Strength: "UPDATE"}), owner)
		if err != nil {
			return err
		}
		var prior gameLog
		err = tx.Where("owner_id = ? AND request_hash = ?", owner, hash).Take(&prior).Error
		if err == nil {
			if prior.Action != a {
				return ErrConflict
			}
			result = prior.Result
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		result = Result{Kind: a.Kind, CardID: a.CardID, PlayerID: a.PlayerID, GearID: a.GearID, Success: true}
		if err := s.execute(tx, account, a, &result); err != nil {
			return err
		}
		if err := expectRows(tx.Create(&gameLog{OwnerID: owner, RequestHash: hash, Action: a, Result: result}), 1); err != nil {
			return err
		}
		if !result.Success {
			return nil
		}
		switch a.Kind {
		case "use":
			return questEvent(tx, owner, "recruit", 1, time.Now())
		case "enhance", "enhance_gear":
			return questEvent(tx, owner, "enhance", 1, time.Now())
		case "use_exp":
			return questEvent(tx, owner, "train", 1, time.Now())
		case "dismantle":
			return questEvent(tx, owner, "dismantle", 1, time.Now())
		}
		return nil
	})
	if err != nil {
		return Result{}, publicError(err)
	}
	return result, nil
}

func (c gameCard) ruleCard() cards.Card {
	return cards.Card{ID: c.ID, Owner: c.OwnerID, Version: c.VersionID, Level: c.Level, Locked: c.Locked, Equipped: c.PlayerID != nil}
}

func (s *Service) execute(tx *gorm.DB, account gameAccount, a Action, r *Result) error {
	owner := account.ID
	if a.Kind != "fuse" && (a.CardIDs != (FusionIDs{}) || a.CardStates != (FusionStates{})) {
		return ErrInvalid
	}
	if a.Kind != "card_max" && a.ExpectedCost != 0 {
		return ErrInvalid
	}
	switch a.Kind {
	case "card_max", "fuse":
		return labAction(tx, account, a, r)
	case "return_player":
		return returnPlayer(tx, owner, a, r)
	case "expand_bench":
		return expandBench(tx, account, a)
	case "use_exp", "enhance_gear", "open_pack", "open_all", "redeem_random", "redeem_choice":
		return s.useItem(tx, owner, a, r)
	}
	if a.VersionID != 0 || a.NiceCount != 0 || a.LegendCount != 0 || a.OrangeCount != 0 || a.VeteranCount != 0 {
		return ErrInvalid
	}
	if a.Kind == "lock" || a.Kind == "unlock" {
		return setAssetLock(tx, owner, a)
	}
	if a.Item != 0 && a.Kind != "enhance" {
		return ErrInvalid
	}
	if a.Kind == "wear_gear" || a.Kind == "remove_gear" {
		return changeGear(tx, owner, a)
	}
	if a.GearID != 0 || (a.Kind != "enhance" && (a.MaterialID != 0 || a.Film)) {
		return ErrInvalid
	}
	if a.Kind == "swap" {
		return swapPlayers(tx, owner, a)
	}
	if a.StarterID != 0 || (a.Kind != "equip" && a.Kind != "unequip" && a.PlayerID != 0) {
		return ErrInvalid
	}
	if a.Kind == "unequip" {
		if a.PlayerID == 0 && a.CardID == 0 {
			return ErrInvalid
		}
		var c gameCard
		q := tx.Where("owner_id = ? AND player_id IS NOT NULL", owner)
		if a.PlayerID != 0 {
			q = q.Where("player_id = ?", a.PlayerID)
		}
		if a.CardID != 0 {
			q = q.Where("id = ?", a.CardID)
		}
		if err := q.Take(&c).Error; err != nil {
			return assetError(err)
		}
		if c.Locked {
			return ErrInvalid
		}
		if err := checkUnlisted(tx, owner, Asset{Kind: "card", InstanceID: c.ID}); err != nil {
			return err
		}
		r.CardID, r.PlayerID = c.ID, *c.PlayerID
		return expectRows(tx.Model(&c).Update("player_id", nil), 1)
	}
	if a.CardID == 0 {
		return ErrInvalid
	}
	var c gameCard
	if err := tx.Where("owner_id = ? AND id = ?", owner, a.CardID).Take(&c).Error; err != nil {
		return assetError(err)
	}
	if !cards.CanEquip(owner, c.VersionID, c.ruleCard()) {
		return ErrInvalid
	}
	if err := checkUnlisted(tx, owner, Asset{Kind: "card", InstanceID: c.ID}); err != nil {
		return err
	}
	switch a.Kind {
	case "use":
		if c.Level != 1 {
			return ErrInvalid
		}
		if _, err := lockCatalogVersion(tx, c.VersionID); err != nil {
			if errors.Is(err, ErrNotFound) {
				return ErrInvalid
			}
			return err
		}
		var used int64
		if err := tx.Model(&gamePlayer{}).Where("owner_id=? AND starter=?", owner, false).Count(&used).Error; err != nil {
			return err
		}
		if err := checkBenchLimit(tx, owner, int(used)+1); err != nil {
			return err
		}
		p := gamePlayer{OwnerID: owner, VersionID: c.VersionID, Experience: c.Experience}
		if err := expectRows(tx.Create(&p), 1); err != nil {
			return err
		}
		r.PlayerID = p.ID
		return expectRows(tx.Delete(&c), 1)
	case "equip":
		if a.PlayerID == 0 {
			return ErrInvalid
		}
		var p gamePlayer
		if err := tx.Where("owner_id = ? AND id = ?", owner, a.PlayerID).Take(&p).Error; err != nil {
			return assetError(err)
		}
		if !cards.CanEquip(owner, p.VersionID, c.ruleCard()) {
			return ErrInvalid
		}
		var used int64
		if err := tx.Model(&gameCard{}).Where("owner_id = ? AND player_id = ?", owner, p.ID).Count(&used).Error; err != nil {
			return err
		}
		if used != 0 {
			return ErrInvalid
		}
		return expectRows(tx.Model(&c).Update("player_id", p.ID), 1)
	case "dismantle":
		if a.ExpectedLevel < 1 || a.ExpectedLevel > 9 {
			return ErrInvalid
		}
		if a.ExpectedLevel != c.Level {
			return ErrConflict
		}
		r.CoinsGained = dismantlePerLevel * int64(c.Level)
		if account.Coins < 0 || account.Coins > walletMaxBalance-r.CoinsGained {
			return ErrWalletFull
		}
		cardID := c.ID
		if err := expectRows(tx.Delete(&c), 1); err != nil {
			return err
		}
		balance, err := setLockedWalletBalance(tx, owner, WalletCurrencyCoins, account.Coins, account.Coins+r.CoinsGained)
		if err != nil {
			return err
		}
		entry := gameWalletEntry{
			OwnerID: owner, Currency: WalletCurrencyCoins, Delta: r.CoinsGained, BalanceAfter: balance,
			Source: WalletSourceDismantle, Reason: fmt.Sprintf("分解球员卡 #%d", cardID), Operator: "",
			CreatedAt: time.Now().UnixMilli(),
		}
		return recordWalletChange(tx, &entry)
	case "enhance":
		return s.enhance(tx, account, c, a, r)
	default:
		return ErrInvalid
	}
}

func changeGear(tx *gorm.DB, owner uint64, a Action) error {
	if a.PlayerID == 0 || a.GearID == 0 || a != (Action{Kind: a.Kind, PlayerID: a.PlayerID, GearID: a.GearID}) {
		return ErrInvalid
	}
	var gear gameGear
	if err := tx.Where("owner_id = ? AND id = ?", owner, a.GearID).Take(&gear).Error; err != nil {
		return assetError(err)
	}
	if gear.Locked {
		return ErrInvalid
	}
	if err := checkUnlisted(tx, owner, Asset{Kind: "gear", InstanceID: gear.ID}); err != nil {
		return err
	}
	var player struct{ Position string }
	if err := tx.Table("game_players AS p").Joins("JOIN game_versions AS v ON v.id = p.version_id").
		Select("v.position").Where("p.owner_id = ? AND p.id = ?", owner, a.PlayerID).Take(&player).Error; err != nil {
		return assetError(err)
	}
	if a.Kind == "remove_gear" {
		if gear.PlayerID == nil || *gear.PlayerID != a.PlayerID {
			return ErrInvalid
		}
		return expectRows(tx.Model(&gear).Update("player_id", nil), 1)
	}
	if gear.PlayerID != nil {
		return ErrInvalid
	}
	slot := tx.Model(&gameGear{}).Where("owner_id = ? AND player_id = ?", owner, a.PlayerID)
	switch gear.Kind {
	case "boots", "gloves":
		if (gear.Kind == "gloves") != (player.Position == "GK") {
			return ErrInvalid
		}
		slot = slot.Where("kind IN ('boots', 'gloves')")
	default:
		return ErrInvalid
	}
	var used int64
	if err := slot.Count(&used).Error; err != nil {
		return err
	}
	if used != 0 {
		return ErrInvalid
	}
	return expectRows(tx.Model(&gear).Update("player_id", a.PlayerID), 1)
}

func swapPlayers(tx *gorm.DB, owner uint64, a Action) error {
	if a.CardID != 0 || a.PlayerID == 0 || a.StarterID == 0 || a.PlayerID == a.StarterID {
		return ErrInvalid
	}
	var line gameLineup
	if err := tx.Where("owner_id = ?", owner).Take(&line).Error; err == nil {
		for i, id := range line.Slots {
			if id == a.StarterID {
				line.Slots[i] = a.PlayerID
				for j, sub := range line.Bench {
					if sub == a.PlayerID {
						line.Bench[j] = id
					}
				}
				_, err := saveTeamLineup(tx, line)
				return err
			}
		}
		return ErrInvalid
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var positions []string
	err := tx.Table("game_players AS p").Joins("JOIN game_versions AS v ON v.id = p.version_id").
		Where("p.owner_id = ?", owner).
		Where("(p.id = ? AND p.starter = ?) OR (p.id = ? AND p.starter = ?)", a.PlayerID, false, a.StarterID, true).
		Pluck("v.position", &positions).Error
	if err != nil {
		return err
	}
	if len(positions) != 2 || positions[0] == "" || positions[0] != positions[1] {
		return ErrInvalid
	}
	return expectRows(tx.Model(&gamePlayer{}).
		Where("owner_id = ? AND id IN ?", owner, []uint64{a.PlayerID, a.StarterID}).
		Update("starter", gorm.Expr("(id = ?)", a.PlayerID)), 2)
}

func assetError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrInvalid
	}
	return err
}

func (s *Service) enhance(tx *gorm.DB, account gameAccount, main gameCard, a Action, r *Result) error {
	if (a.MaterialID == 0) == (a.Item == 0) || a.ExpectedLevel < 1 || a.ExpectedLevel > len(enhancementChances) {
		return ErrInvalid
	}
	if a.ExpectedLevel != main.Level {
		return ErrConflict
	}
	var material gameCard
	var version gameVersion
	if a.Item != 0 {
		available, err := availableItem(tx, account.ID, a.Item)
		if err != nil {
			return err
		}
		if available < 1 {
			return ErrInvalid
		}
		version, err = lockCatalogVersion(tx, main.VersionID)
		if err != nil {
			return err
		}
	} else if err := tx.Where("owner_id = ? AND id = ?", account.ID, a.MaterialID).Take(&material).Error; err != nil {
		return assetError(err)
	} else if err := checkUnlisted(tx, account.ID, Asset{Kind: "card", InstanceID: material.ID}); err != nil {
		return err
	}
	if a.Film {
		free, err := availableItem(tx, account.ID, FilmItem)
		if err != nil {
			return err
		}
		if free < 1 {
			return ErrInvalid
		}
	}
	roll, err := s.roll()
	if err != nil {
		return err
	}
	r.Chance = enhancementChances[main.Level-1]
	if a.Item == cards.SupremeItem {
		r.Chance = supremeEnhancementChances[main.Level-1]
	}
	var plan cards.Change
	var ok bool
	if a.Item != 0 {
		plan, ok = cards.EnhanceWithItem(account.ID, main.ruleCard(), version.Quality, a.Item, a.Film, account.Films, r.Chance, roll)
	} else {
		plan, ok = cards.Enhance(account.ID, main.ruleCard(), material.ruleCard(), a.Film, account.Films, r.Chance, roll)
	}
	if !ok {
		return ErrInvalid
	}
	r.Level, r.Success = plan.Level, plan.Level > main.Level
	r.MaterialConsumed, r.FilmConsumed = plan.ConsumeMaterial, plan.ConsumeFilm
	if plan.ConsumeMaterial {
		if a.Item != 0 {
			if err := changeItem(tx, account.ID, a.Item, -1); err != nil {
				return err
			}
		} else if err := expectRows(tx.Delete(&material), 1); err != nil {
			return err
		}
	}
	if plan.ConsumeFilm {
		if err := changeItem(tx, account.ID, FilmItem, -1); err != nil {
			return err
		}
	}
	if r.Success {
		return expectRows(tx.Model(&main).Update("card_level", plan.Level), 1)
	}
	return nil
}
