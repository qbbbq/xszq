package game

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

// Copy the editable slices before normalizing them, including nested reward pools.
func albumConfigArrays(c AlbumConfig) AlbumConfig {
	rewards := func(list []AlbumReward) []AlbumReward {
		out := append([]AlbumReward{}, list...)
		for i := range out {
			out[i].ItemIDs = append([]uint64{}, out[i].ItemIDs...)
		}
		return out
	}
	c.Rules = append([]AlbumRule{}, c.Rules...)
	for i, r := range c.Rules {
		c.Rules[i].Rewards = rewards(r.Rewards)
	}
	c.Bonds = append([]AlbumBond{}, c.Bonds...)
	for i := range c.Bonds {
		b := &c.Bonds[i]
		b.Members = append([]uint64{}, b.Members...)
		b.Tiers = append([]AlbumTier{}, b.Tiers...)
		for j := range b.Tiers {
			t := &b.Tiers[j]
			t.Bonuses = append([]AlbumBonus{}, t.Bonuses...)
			t.Skills = append([]AlbumSkill{}, t.Skills...)
			t.Rewards = rewards(t.Rewards)
		}
	}
	return c
}

func (s *Service) SaveAlbumConfig(in AlbumConfig, operator string) (AlbumConfig, error) {
	if !validAlbumName(operator) || !safeCatalogID(in.Revision) || !safeCatalogID(in.Revision+1) {
		return AlbumConfig{}, ErrInvalid
	}
	out := albumConfigArrays(in)
	out.Revision++
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Compare and swap first, so even SQLite serializes publishers before reading pools.
		row := gameAlbumConfig{Revision: out.Revision, Data: out}
		op := tx.Model(&gameAlbumConfig{}).Where("id = 1 AND revision = ?", in.Revision).Select("revision", "data").Updates(row)
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected != 1 {
			return ErrConflict
		}
		if err := validateAlbumConfig(tx, out); err != nil {
			return err
		}
		audit := gameAlbumAudit{Revision: out.Revision, Data: out, Operator: operator, CreatedAt: tx.NowFunc().Unix()}
		return expectRows(tx.Create(&audit), 1)
	})
	if err != nil {
		return AlbumConfig{}, publicError(err)
	}
	return out, nil
}

var albumConfigKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validAlbumName(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 64
}

func validateAlbumConfig(tx *gorm.DB, c AlbumConfig) error {
	if !safeCatalogID(c.Revision) || c.FixedCap < 0 || c.FixedCap > 1000 || c.PercentCap < 0 || c.PercentCap > 100 {
		return ErrInvalid
	}
	keys := map[string]bool{}
	type cardStage struct {
		kind           string
		quality, count int
	}
	stages := map[cardStage]bool{}
	refs := albumConfigRefs{
		members: map[uint64]bool{}, versions: map[uint64]bool{}, countries: map[string]bool{},
		qualities: map[int]bool{}, minimum: map[int]int{},
	}
	for _, r := range c.Rules {
		if !albumConfigKey.MatchString(r.Key) || keys[r.Key] || !validAlbumName(r.Name) || r.Count < 1 || r.Count > 1000000 {
			return ErrInvalid
		}
		keys[r.Key] = true
		if r.Quality != 0 && r.Quality != 3 && r.Quality != 4 || r.Kind != "event" && (r.Start != 0 || r.End != 0) {
			return ErrInvalid
		}
		needed := 1
		switch r.Kind {
		case "first", "star":
			if r.Kind == "first" && r.Count != 1 {
				return ErrInvalid
			}
			// A shared rule already pays this stage for both qualities.
			for _, q := range []int{3, 4} {
				if r.Enabled && (r.Quality == 0 || r.Quality == q) {
					stage := cardStage{r.Kind, q, r.Count}
					if stages[stage] {
						return ErrInvalid
					}
					stages[stage] = true
				}
			}
		case "milestone", "title":
			needed = r.Count
		case "event":
			if r.Start < 0 || r.End <= r.Start || r.End > 253402300799 {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		if r.Enabled {
			if r.Kind != "title" && len(r.Rewards) == 0 {
				return ErrInvalid
			}
			refs.minimum[r.Quality] = max(refs.minimum[r.Quality], needed)
		}
		if !refs.validRewards(r.Rewards, r.Enabled) {
			return ErrInvalid
		}
	}
	for _, b := range c.Bonds {
		if !albumConfigKey.MatchString(b.Key) || keys[b.Key] || !validAlbumName(b.Name) || len(b.Members) < 2 || len(b.Tiers) == 0 {
			return ErrInvalid
		}
		keys[b.Key] = true
		members := map[uint64]bool{}
		for _, id := range b.Members {
			if !safeCatalogID(id) || members[id] {
				return ErrInvalid
			}
			members[id] = true
			if b.Enabled {
				refs.members[id] = true
			}
		}
		last := 0
		skills := map[albumConfigSkillKey]bool{}
		for _, tier := range b.Tiers {
			if tier.Count <= last || tier.Count > 1000000 || !refs.validRewards(tier.Rewards, b.Enabled) {
				return ErrInvalid
			}
			last = tier.Count
			for _, bonus := range tier.Bonuses {
				if !refs.validBonus(bonus, b.Enabled) {
					return ErrInvalid
				}
			}
			for _, skill := range tier.Skills {
				if !validAlbumConfigSkill(skill, members, skills, b.Enabled) {
					return ErrInvalid
				}
			}
		}
	}
	return refs.validate(tx)
}

type albumConfigSkillKey struct {
	kind            string
	target, partner uint64
}

func validAlbumConfigSkill(s AlbumSkill, members map[uint64]bool, seen map[albumConfigSkillKey]bool, enabled bool) bool {
	if !validAlbumName(s.Name) || !members[s.Target] || s.Chance < 1 || s.Chance > 10000 || s.Percent < 1 || s.Percent > 100 ||
		s.Duration < 1 || s.Duration > 5400 || s.Cooldown < 0 || s.Cooldown > 5400 || s.Limit < 1 || s.Limit > 100 {
		return false
	}
	key := albumConfigSkillKey{s.Kind, s.Target, s.Partner}
	switch s.Kind {
	case "genius", "king":
		if s.Partner != 0 {
			return false
		}
	case "duo":
		if !members[s.Partner] || s.Partner == s.Target {
			return false
		}
		if s.Target > s.Partner {
			key.target, key.partner = s.Partner, s.Target
		}
	default:
		if enabled || !albumConfigKey.MatchString(s.Kind) || s.Partner != 0 && (!members[s.Partner] || s.Partner == s.Target) {
			return false
		}
	}
	if seen[key] {
		return false
	}
	seen[key] = true
	return true
}

// Only enabled entries require live references. A draft can describe a future release.
type albumConfigRefs struct {
	members   map[uint64]bool // must be obtainable from a published pool
	minimum   map[int]int     // distinct obtainable versions, 0 means both qualities
	versions  map[uint64]bool // reward and bonus targets need only be grantable
	qualities map[int]bool
	countries map[string]bool
}

func (refs albumConfigRefs) validBonus(b AlbumBonus, enabled bool) bool {
	if b.Fixed < 0 || b.Fixed > 1000 || b.Percent < 0 || b.Percent > 100 || b.Fixed == 0 && b.Percent == 0 {
		return false
	}
	switch b.Stat {
	case "attack", "defense", "organization", "body", "goalkeeping",
		"speed", "shooting", "free_kick", "aggression", "interference", "tackling",
		"ball_control", "passing", "awareness", "control", "stamina", "strength", "reaction", "positioning", "handling":
	default:
		return false
	}
	switch b.Scope {
	case "all":
		return b.Target == ""
	case "position":
		return b.Target == "FW" || b.Target == "MF" || b.Target == "DF" || b.Target == "GK"
	case "version":
		id, err := strconv.ParseUint(b.Target, 10, 64)
		if err != nil || !safeCatalogID(id) || strconv.FormatUint(id, 10) != b.Target {
			return false
		}
		if enabled {
			refs.versions[id] = true
		}
	case "country":
		if !validAlbumName(b.Target) || strings.TrimSpace(b.Target) != b.Target {
			return false
		}
		if enabled {
			refs.countries[b.Target] = true
		}
	default:
		return false
	}
	return true
}

func (refs albumConfigRefs) validRewards(rewards []AlbumReward, enabled bool) bool {
	for _, r := range rewards {
		if r.Amount < 1 || r.Amount > walletMaxAmount || r.Kind != "random_item" && len(r.ItemIDs) != 0 ||
			r.Kind != "random_card" && r.Quality != 0 || r.Kind != "card" && r.Kind != "item" && r.ID != 0 {
			return false
		}
		if r.Kind == "card" || r.Kind == "random_card" {
			if r.Level < 1 || r.Level > 9 || r.Amount > 100 {
				return false
			}
		} else if r.Level != 0 {
			return false
		}
		switch r.Kind {
		case "vouchers":
		case "item":
			if !safeCatalogID(r.ID) || !validItem(int(r.ID)) {
				return false
			}
		case "random_item":
			if len(r.ItemIDs) == 0 || r.Amount > 100 {
				return false
			}
			seen := map[uint64]bool{}
			for _, id := range r.ItemIDs {
				if !safeCatalogID(id) || !validItem(int(id)) || seen[id] {
					return false
				}
				seen[id] = true
			}
		case "card":
			if !safeCatalogID(r.ID) {
				return false
			}
			if enabled {
				refs.versions[r.ID] = true
			}
		case "random_card":
			if r.Quality < 1 || r.Quality > 8 {
				return false
			}
			if enabled {
				refs.qualities[r.Quality] = true
			}
		default:
			return false
		}
	}
	return true
}

func (refs albumConfigRefs) validate(tx *gorm.DB) error {
	if len(refs.qualities) > 0 {
		// Match grantAlbumRewards: shop exclusives are not in the random pool.
		var qualities []int
		if err := legacyPool(grantableVersions(tx)).Select("DISTINCT v.quality").Find(&qualities).Error; err != nil {
			return err
		}
		for _, q := range qualities {
			delete(refs.qualities, q)
		}
		if len(refs.qualities) > 0 {
			return ErrInvalid
		}
	}
	if len(refs.versions)+len(refs.countries) > 0 {
		var rows []struct {
			ID      uint64
			Country string
		}
		if err := grantableVersions(tx).Select("v.id, p.country").Find(&rows).Error; err != nil {
			return err
		}
		for _, v := range rows {
			delete(refs.versions, v.ID)
			delete(refs.countries, v.Country)
		}
		if len(refs.versions)+len(refs.countries) != 0 {
			return ErrInvalid
		}
	}
	if len(refs.members)+len(refs.minimum) == 0 {
		return nil
	}
	var pools []gameDrawPool
	if err := tx.Where("pool IN ?", []string{"orange", "veteran"}).Find(&pools).Error; err != nil {
		return err
	}
	counts := map[int]int{}
	for _, row := range pools {
		if !row.Config.Enabled || row.Pool != row.Config.Pool || row.Revision != row.Config.Revision {
			continue
		}
		pool, err := publishedDraw(tx, row, false)
		if err == ErrPoolUnavailable {
			continue
		}
		if err != nil {
			return err
		}
		for i, ids := range pool.ids {
			if pool.bp[i] > 0 {
				counts[int(drawQuality(row.Pool))] += len(ids)
				counts[0] += len(ids)
				for _, id := range ids {
					delete(refs.members, id)
				}
			}
		}
	}
	for q, n := range refs.minimum {
		if counts[q] < n {
			return ErrInvalid
		}
	}
	if len(refs.members) != 0 {
		return ErrInvalid
	}
	return nil
}
