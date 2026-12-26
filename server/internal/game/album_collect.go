package game

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) CollectAlbum(owner uint64, key string, in AlbumInput) (AlbumReceipt, error) {
	if owner == 0 {
		return AlbumReceipt{}, ErrUnauthorized
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 || len(in.Cards) < 1 || len(in.Cards) > 100 {
		return AlbumReceipt{}, ErrInvalid
	}
	// The selection is a set. Use the same order for retries and material locks.
	in.Cards = slices.Clone(in.Cards)
	slices.SortFunc(in.Cards, func(a, b AlbumCard) int { return cmp.Compare(a.CardID, b.CardID) })
	raw, err := json.Marshal(in)
	if err != nil {
		return AlbumReceipt{}, ErrInvalid
	}
	row := gameAlbumReceipt{OwnerID: owner, Key: digest(key), Hash: digest(string(raw))}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		a, err := questAccount(tx, owner)
		if err != nil {
			return err
		}
		var prior gameAlbumReceipt
		err = tx.Where(&gameAlbumReceipt{OwnerID: owner, Key: row.Key}).Take(&prior).Error
		if err == nil {
			if prior.Hash != row.Hash {
				return ErrConflict
			}
			row.Data = prior.Data
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		cfg, err := loadAlbumConfig(tx, true)
		if err != nil {
			return err
		}
		p, err := loadAlbumProgress(tx, owner)
		if err != nil {
			return err
		}
		if cfg.Revision != in.Revision || p.Sequence != in.Sequence {
			return ErrConflict
		}
		quality, err := consumeAlbumCards(tx, owner, in.Cards)
		if err != nil {
			return err
		}
		now := tx.NowFunc()
		p.Sequence++
		row.Sequence = p.Sequence
		row.Data = AlbumReceipt{Sequence: p.Sequence, CreatedAt: now.Unix(), Cards: in.Cards, Unlocked: []string{}}
		rewards, err := advanceAlbum(tx, cfg, &p, quality, &row.Data)
		if err != nil {
			return err
		}
		row.Data.Rewards, err = grantAlbumRewards(tx, a, rewards, now)
		if err != nil {
			return err
		}
		if err := expectRows(tx.Save(&gameAlbumProgress{OwnerID: owner, Data: p}), 1); err != nil {
			return err
		}
		return expectRows(tx.Create(&row), 1)
	})
	if err != nil {
		return AlbumReceipt{}, publicError(err)
	}
	return row.Data, nil
}

func consumeAlbumCards(tx *gorm.DB, owner uint64, selected []AlbumCard) (map[uint64]int, error) {
	ids := make([]uint64, len(selected))
	for i, c := range selected {
		if !safeCatalogID(c.CardID) || !safeCatalogID(c.VersionID) || i > 0 && ids[i-1] == c.CardID ||
			c.Level < 1 || c.Level > 9 || c.Experience < 0 || c.Experience > maxExperience {
			return nil, ErrInvalid
		}
		ids[i] = c.CardID
	}
	var rows []struct {
		AlbumCard
		Quality int
	}
	err := grantableVersions(tx).Joins("JOIN game_cards c ON c.version_id=v.id").
		Select("c.id AS card_id, c.version_id, c.card_level AS level, c.experience, v.quality").
		Where("c.owner_id=? AND c.id IN ? AND c.locked=? AND c.player_id IS NULL", owner, ids, false).
		Where("v.quality IN (?,?)", cards.Orange, cards.Veteran).
		Order("c.id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, ErrInvalid
	}
	quality := make(map[uint64]int)
	for i, c := range rows {
		if c.AlbumCard != selected[i] {
			return nil, ErrConflict
		}
		quality[c.VersionID] = c.Quality
	}
	var frozen int64
	if err := activeListings(tx, owner).Where("kind='card' AND instance_id IN ?", ids).Count(&frozen).Error; err != nil {
		return nil, err
	}
	if frozen != 0 {
		return nil, ErrInvalid
	}
	return quality, expectRows(tx.Where("owner_id=? AND id IN ?", owner, ids).Delete(&gameCard{}), len(ids))
}

func advanceAlbum(tx *gorm.DB, cfg AlbumConfig, p *AlbumProgress, quality map[uint64]int, receipt *AlbumReceipt) ([]AlbumReward, error) {
	// Historical versions still count if they have since left the reward pool.
	before := maps.Clone(p.Counts)
	distinct := map[int]int{0: len(before)}
	if len(before) > 0 {
		var qualities []int
		if err := tx.Model(&gameVersion{}).Where("id IN ?", slices.Collect(maps.Keys(before))).Pluck("quality", &qualities).Error; err != nil {
			return nil, err
		}
		for _, q := range qualities {
			distinct[q]++
		}
	}
	var rewards []AlbumReward
	claim := func(key, name string, grants []AlbumReward) {
		p.Claimed[key] = true
		receipt.Unlocked = append(receipt.Unlocked, name)
		rewards = append(rewards, grants...)
	}
	for _, c := range receipt.Cards {
		id := c.VersionID
		q := quality[id]
		p.Counts[id]++
		first := p.Counts[id] == 1
		if first {
			distinct[q]++
			distinct[0]++
		}
		for _, rule := range cfg.Rules {
			if !rule.Enabled || rule.Quality != 0 && rule.Quality != q {
				continue
			}
			key := "rule:" + rule.Key
			switch rule.Kind {
			case "first", "star":
				if p.Counts[id] != rule.Count {
					continue
				}
				key += fmt.Sprintf(":%d", id)
			case "milestone", "title":
				if !first || distinct[rule.Quality] != rule.Count {
					continue
				}
			case "event":
				if receipt.CreatedAt < rule.Start || receipt.CreatedAt >= rule.End {
					continue
				}
				p.Events[rule.Key]++
				if p.Events[rule.Key] != rule.Count {
					continue
				}
			default:
				return nil, ErrInvalid
			}
			if !p.Claimed[key] {
				if rule.Kind == "title" {
					p.Titles = append(p.Titles, rule.Key)
				}
				claim(key, rule.Name, rule.Rewards)
			}
		}
	}
	for _, bond := range cfg.Bonds {
		for _, tier := range bond.Tiers[bond.Level(before):bond.Level(p.Counts)] {
			key := fmt.Sprintf("bond:%s:%d", bond.Key, tier.Count)
			if !p.Claimed[key] {
				claim(key, fmt.Sprintf("%s (x%d)", bond.Name, tier.Count), tier.Rewards)
			}
		}
	}
	return rewards, nil
}
