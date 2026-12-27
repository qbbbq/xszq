package game

import (
	"crypto/rand"
	"math/big"

	"football/internal/cards"
	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxExperience = 29000

var gearChances = [...]int{10000, 9000, 8000, 7000, 6000, 5000, 4000, 3000, 2000}

// Called only after winning the contest report / league done transition.
// IN deduplicates instances and the owner predicate excludes academy stand-ins.
func finishMatch(tx *gorm.DB, home, away uint64, kind string, report match.Report) error {
	if err := questMatchEvents(tx, home, away, kind, report.Score); err != nil {
		return err
	}
	for side, owner := range []uint64{home, away} {
		if owner == 0 {
			continue
		}
		var ids [7]uint64
		for i := range ids {
			ids[i] = report.Players[7*side+i].ID
		}
		err := tx.Model(&gamePlayer{}).Where("owner_id = ? AND id IN ? AND experience < ?", owner, ids[:], maxExperience).
			UpdateColumn("experience", gorm.Expr("CASE WHEN experience + 100 > ? THEN ? ELSE experience + 100 END", maxExperience, maxExperience)).Error
		if err != nil {
			return err
		}
	}
	return notifyMatch(tx, home, away, kind, report)
}

func consumeItem(tx *gorm.DB, owner uint64, item int, n int64) error {
	free, err := availableItem(tx, owner, item)
	if err == ErrInvalid || err == nil && free < n {
		return ErrItemUnavailable
	}
	if err != nil {
		return err
	}
	return changeItem(tx, owner, item, -n)
}

func (s *Service) useItem(tx *gorm.DB, owner uint64, a Action, r *Result) error {
	r.MaterialConsumed = true
	switch a.Kind {
	case "use_exp":
		if a != (Action{Kind: a.Kind, Item: a.Item, PlayerID: a.PlayerID, ExpectedLevel: a.ExpectedLevel}) || !safeCatalogID(a.PlayerID) || a.Item != ExperienceItem && a.Item != MaxLevelItem || a.ExpectedLevel < 1 || a.ExpectedLevel > 30 {
			return ErrInvalid
		}
		var p gamePlayer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND id = ?", owner, a.PlayerID).Take(&p).Error; err != nil {
			return assetError(err)
		}
		if p.Experience < 0 || p.Experience >= maxExperience {
			return ErrInvalid
		}
		if a.ExpectedLevel != 1+p.Experience/1000 {
			return ErrConflict
		}
		if _, err := lockCatalogVersion(tx, p.VersionID); err != nil {
			return err
		}
		if err := consumeItem(tx, owner, a.Item, 1); err != nil {
			return err
		}
		r.Experience = min(maxExperience, p.Experience+1000)
		if a.Item == MaxLevelItem {
			r.Experience = maxExperience
		}
		r.Level = 1 + r.Experience/1000
		return expectRows(tx.Model(&p).Where("experience = ?", p.Experience).Update("experience", r.Experience), 1)
	case "enhance_gear":
		if a != (Action{Kind: a.Kind, Item: StoneItem, GearID: a.GearID, ExpectedLevel: a.ExpectedLevel}) || !safeCatalogID(a.GearID) || a.ExpectedLevel < 0 || a.ExpectedLevel >= len(gearChances) {
			return ErrInvalid
		}
		var g gameGear
		if err := tx.Where("owner_id = ? AND id = ? AND player_id IS NULL AND locked = ?", owner, a.GearID, false).Take(&g).Error; err != nil {
			return assetError(err)
		}
		if g.Kind == "medal" || gearProfiles[g.Kind].Name == "" {
			return ErrInvalid
		}
		if g.Level != a.ExpectedLevel {
			return ErrConflict
		}
		if err := checkUnlisted(tx, owner, Asset{Kind: "gear", InstanceID: g.ID}); err != nil {
			return err
		}
		if err := consumeItem(tx, owner, StoneItem, 1); err != nil {
			return err
		}
		roll, err := s.roll()
		if err != nil {
			return err
		}
		if roll < 0 || roll >= 10000 {
			return errInternal
		}
		r.Level, r.Chance = g.Level, gearChances[g.Level]
		r.Success = roll < r.Chance
		if !r.Success {
			return nil
		}
		r.Level++
		return expectRows(tx.Model(&g).Where("gear_level = ?", g.Level).Update("gear_level", r.Level), 1)
	case "redeem_random", "redeem_choice":
		if a != (Action{Kind: a.Kind, Item: FragmentItem, VersionID: a.VersionID}) {
			return ErrInvalid
		}
		cost := int64(100)
		if a.Kind == "redeem_choice" {
			if !safeCatalogID(a.VersionID) {
				return ErrInvalid
			}
			cost = 200
		} else if a.VersionID != 0 {
			return ErrInvalid
		}
		if err := consumeItem(tx, owner, a.Item, cost); err != nil {
			return err
		}
		return awardCards(tx, owner, cards.Supreme, a.VersionID, 1, r)
	case "open_pack":
		if a != (Action{Kind: a.Kind, Item: a.Item}) || packQuality[a.Item] == 0 {
			return ErrInvalid
		}
		if err := consumeItem(tx, owner, a.Item, 1); err != nil {
			return err
		}
		return awardCards(tx, owner, packQuality[a.Item], 0, 1, r)
	case "open_all":
		packs := []struct {
			item  int
			count int64
		}{
			{NicePackItem, a.NiceCount}, {LegendPackItem, a.LegendCount},
			{OrangePackItem, a.OrangeCount}, {VeteranPackItem, a.VeteranCount},
		}
		if a != (Action{Kind: a.Kind, NiceCount: a.NiceCount, LegendCount: a.LegendCount, OrangeCount: a.OrangeCount, VeteranCount: a.VeteranCount}) || (a.NiceCount == 0 && a.LegendCount == 0 && a.OrangeCount == 0 && a.VeteranCount == 0) {
			return ErrInvalid
		}
		var x Snapshot
		if err := x.loadInventory(tx, owner); err != nil {
			return err
		}
		for _, p := range packs {
			if p.count < 0 {
				return ErrInvalid
			}
			stock := x.Items[p.item-NormalItem]
			if stock.Locked {
				stock.Available = 0
			}
			if stock.Available != p.count {
				return ErrItemUnavailable
			}
		}
		for _, p := range packs {
			if p.count == 0 {
				continue
			}
			if err := changeItem(tx, owner, p.item, -p.count); err != nil {
				return err
			}
			if err := awardCards(tx, owner, packQuality[p.item], 0, p.count, r); err != nil {
				return err
			}
		}
		return nil
	}
	return ErrInvalid
}

var packQuality = map[int]cards.Quality{NicePackItem: cards.Blue, LegendPackItem: cards.Legend, OrangePackItem: cards.Orange, VeteranPackItem: cards.Veteran}

func grantableVersions(tx *gorm.DB) *gorm.DB {
	return activeCatalogVersions(tx).Where("p.version_id IS NOT NULL AND (b.version_id IS NULL OR b.tombstoned = ?)", false)
}

func awardCards(tx *gorm.DB, owner uint64, quality cards.Quality, choice uint64, count int64, r *Result) error {
	q := grantableVersions(tx).Where("v.quality = ?", quality)
	if choice != 0 {
		q = q.Where("v.id = ?", choice)
	} else {
		q = legacyPool(q)
	}
	var pool []uint64
	if err := q.Select("v.id").Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "v"}}).Order("v.id").Find(&pool).Error; err != nil {
		return err
	}
	if len(pool) == 0 {
		return ErrPoolUnavailable
	}
	if r.Rewards == nil {
		r.Rewards = &map[uint64]int64{}
	}
	bound := big.NewInt(int64(len(pool)))
	// Keep memory bounded by the catalog, not by the number of opened packs.
	for count > 0 {
		batch := make([]gameCard, min(count, 100))
		for i := range batch {
			index, err := rand.Int(rand.Reader, bound)
			if err != nil {
				return err
			}
			version := pool[index.Int64()]
			batch[i] = gameCard{OwnerID: owner, VersionID: version, Level: 1}
			(*r.Rewards)[version]++
		}
		if err := expectRows(tx.Create(&batch), len(batch)); err != nil {
			return err
		}
		if r.Kind != "open_all" {
			r.CardID = batch[0].ID
		}
		count -= int64(len(batch))
	}
	r.Level = 1
	return nil
}
