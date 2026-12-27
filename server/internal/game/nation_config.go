package game

import (
	"bytes"
	"cmp"
	"encoding/gob"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"football/internal/cards"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameNationSeason struct {
	ID        uint64
	Revision  int
	StartsAt  int64 `gorm:"index"`
	EndsAt    int64 `gorm:"index"`
	Published bool
	Settled   bool
	Config    NationSeason `gorm:"serializer:json;type:longtext;not null"`
	Snapshot  []byte
}

// Serialize publication even when no existing row matches the new interval.
type gameNationGate struct{ ID uint64 }

func migrateNationConfig(db *gorm.DB) error {
	if err := db.AutoMigrate(&gameNationSeason{}, &gameNationGate{}); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&gameNationGate{ID: 1}).Error; err != nil {
			return err
		}
		if err := lockNationGate(tx); err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&gameNationSeason{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return nil
		}
		formation, players, err := installJapan(tx)
		if err != nil {
			return err
		}
		start := time.Now().UnixMilli()
		s := NationSeason{Name: "日本国家队挑战赛", Country: "日本", Flag: "JP", Formation: formation, Players: players, Free: 5, Limit: 10, Price: 50, Ranks: []NationPrize{}}
		for i, p := range []int{0, 10, 20, 35, 50} {
			s.Levels = append(s.Levels, NationLevel{Enhance: 2*i + 1, Skill: 2*i + 1, Fixed: []int{0, 10, 20, 30, 50}[i], Percent: p, First: []QuestReward{}, Repeat: []QuestReward{}})
		}
		return tx.Create(&gameNationSeason{Revision: 1, StartsAt: start, EndsAt: start + 7*24*60*60*1000, Config: s}).Error
	})
}

func lockNationGate(tx *gorm.DB) error {
	if tx.Dialector.Name() == "sqlite" {
		return tx.Model(&gameNationGate{}).Where("id = 1").UpdateColumn("id", 1).Error
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&gameNationGate{}, 1).Error
}

func (r gameNationSeason) season(now int64) NationSeason {
	s := r.Config
	s.ID, s.Revision, s.Start, s.End = r.ID, r.Revision, r.StartsAt, r.EndsAt
	switch {
	case !r.Published:
		s.Status = "draft"
	case r.Settled:
		s.Status = "settled"
	case now < r.StartsAt:
		s.Status = "scheduled"
	case now < r.EndsAt:
		s.Status = "active"
	default:
		s.Status = "ended"
	}
	return s
}

func (svc *Service) Nations() ([]NationSeason, error) {
	var rows []gameNationSeason
	if err := svc.db.Omit("snapshot").Order("id DESC").Find(&rows).Error; err != nil {
		return nil, publicError(err)
	}
	out := make([]NationSeason, len(rows))
	now := time.Now().UnixMilli()
	for i, r := range rows {
		out[i] = r.season(now)
	}
	return out, nil
}

func readNation(q *gorm.DB, now int64) (NationSeason, error) {
	var r gameNationSeason
	err := q.Omit("snapshot").Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return NationSeason{}, ErrNotFound
	}
	if err != nil {
		return NationSeason{}, err
	}
	return r.season(now), nil
}

func lockNation(tx *gorm.DB, id uint64, now int64) (NationSeason, error) {
	// SQLite ignores FOR UPDATE. Take the writer lock before reading the season.
	if tx.Dialector.Name() == "sqlite" {
		if err := lockNationGate(tx); err != nil {
			return NationSeason{}, err
		}
	}
	q := tx.Clauses(clause.Locking{Strength: "UPDATE"})
	if id != 0 {
		q = q.Where("id = ?", id)
	} else {
		q = q.Where("published = ? AND settled = ? AND starts_at <= ? AND ends_at > ?", true, false, now, now)
	}
	return readNation(q, now)
}

func nationHistorySeason(tx *gorm.DB, id uint64, now int64) (NationSeason, error) {
	q := tx.Where("published = ? AND starts_at <= ?", true, now)
	if id != 0 {
		q = q.Where("id = ?", id)
	}
	return readNation(q.Order("starts_at DESC, id DESC"), now)
}

func dueNations(db *gorm.DB, now int64) ([]uint64, error) {
	var ids []uint64
	err := db.Model(&gameNationSeason{}).Where("published = ? AND settled = ? AND ends_at <= ?", true, false, now).Order("ends_at, id").Pluck("id", &ids).Error
	return ids, err
}

func markNationSettled(tx *gorm.DB, id uint64) error {
	return expectRows(tx.Model(&gameNationSeason{}).Where("id = ? AND published = ? AND settled = ?", id, true, false).Updates(map[string]any{"settled": true, "revision": gorm.Expr("revision + 1")}), 1)
}

func nationTeams(tx *gorm.DB, s NationSeason) ([]NationTeam, error) {
	var row gameNationSeason
	if err := tx.Select("snapshot").Where("id = ? AND published = ?", s.ID, true).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var teams []NationTeam
	if err := gob.NewDecoder(bytes.NewReader(row.Snapshot)).Decode(&teams); err != nil || len(teams) != 5 {
		return nil, errInternal
	}
	return teams, nil
}

func (svc *Service) SaveNation(action string, s NationSeason) (NationSeason, error) {
	var out NationSeason
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		if err := lockNationGate(tx); err != nil {
			return err
		}
		var old NationSeason
		if s.ID != 0 {
			var err error
			old, err = lockNation(tx, s.ID, time.Now().UnixMilli())
			if err != nil {
				return err
			}
		} else if action != "save" && action != "publish" {
			return ErrInvalid
		}
		if old.Revision != s.Revision {
			return ErrConflict
		}
		now := time.Now().UnixMilli()
		row := gameNationSeason{ID: s.ID, Revision: s.Revision + 1}
		switch action {
		case "withdraw":
			if old.Status != "scheduled" || old.Start <= now {
				return ErrConflict
			}
			s = old
		case "end":
			if old.Status != "active" || old.End <= now {
				return ErrConflict
			}
			result := tx.Model(&gameNationSeason{}).Where("id = ?", s.ID).Updates(map[string]any{"ends_at": now, "revision": row.Revision})
			if err := expectRows(result, 1); err != nil {
				return err
			}
			out = old
			out.End, out.Status, out.Revision = now, "ended", row.Revision
			return nil
		case "save", "publish":
			if s.ID != 0 && old.Status != "draft" {
				return ErrConflict
			}
			if err := validateNationConfig(tx, s); err != nil {
				return err
			}
			if action == "save" {
				// Drafts must respect the same slot and lineup rules as publication.
				if _, err := buildNation(tx, s, 1); err != nil {
					return err
				}
			} else {
				if s.End <= now {
					return ErrInvalid
				}
				var n int64
				if err := tx.Model(&gameNationSeason{}).Where("published = ? AND starts_at < ? AND ends_at > ?", true, s.End, s.Start).Count(&n).Error; err != nil {
					return err
				}
				if n != 0 {
					return ErrConflict
				}
				teams := make([]NationTeam, 5)
				for i := range teams {
					team, err := buildNation(tx, s, i+1)
					if err != nil {
						return err
					}
					teams[i] = team
				}
				// The public JSON omits Squad and match.Player.Resistance.
				var buf bytes.Buffer
				if err := gob.NewEncoder(&buf).Encode(teams); err != nil {
					return err
				}
				row.Published, row.Snapshot = true, buf.Bytes()
			}
		default:
			return ErrInvalid
		}
		row.StartsAt, row.EndsAt = s.Start, s.End
		s.ID, s.Revision, s.Status, s.Start, s.End = 0, 0, "", 0, 0
		row.Config = s
		if row.ID == 0 {
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else if err := expectRows(tx.Model(&row).Select("*").Updates(&row), 1); err != nil {
			return err
		}
		out = row.season(time.Now().UnixMilli())
		return nil
	})
	return out, publicError(err)
}

func validateNationConfig(tx *gorm.DB, s NationSeason) error {
	for _, text := range []string{s.Name, s.Country, s.Flag, s.Formation} {
		if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 64 || strings.IndexFunc(text, unicode.IsControl) >= 0 {
			return ErrInvalid
		}
	}
	if utf8.RuneCountInString(s.Flag) > 16 || s.Start < 0 || s.End <= s.Start || s.End > 9007199254740991 || len(s.Players) != 7 || len(s.Levels) != 5 || s.Free < 0 || s.Free > 100 || s.Limit < 0 || s.Limit > 100 || s.Price < 1 || s.Price > 1000000 {
		return ErrInvalid
	}
	for _, id := range s.Players {
		if !safeCatalogID(id) {
			return ErrInvalid
		}
	}
	var count int64
	if err := tx.Model(&gameFormation{}).Where("name = ? AND enabled = ?", s.Formation, true).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrInvalid
	}
	if err := activeCatalogVersions(tx).
		Where("v.id IN ? AND v.quality NOT IN (?, ?) AND (b.version_id IS NULL OR b.tombstoned = ?)", s.Players, cards.Green, cards.Blue, false).
		Where("TRIM(p.country) = ?", strings.TrimSpace(s.Country)).
		Distinct("v.player_id").Count(&count).Error; err != nil {
		return err
	}
	if count != 7 {
		return ErrInvalid
	}
	var rewards [][]QuestReward
	for _, l := range s.Levels {
		if l.Enhance < 1 || l.Enhance > 9 || l.Skill < 1 || l.Skill > 9 || l.Fixed < 0 || l.Fixed > 1000 || l.Percent < 0 || l.Percent > 500 {
			return ErrInvalid
		}
		rewards = append(rewards, l.First, l.Repeat)
	}
	ranks := slices.Clone(s.Ranks)
	slices.SortFunc(ranks, func(a, b NationPrize) int { return cmp.Compare(a.From, b.From) })
	last := 0
	for _, r := range ranks {
		if r.From <= last || r.To < r.From {
			return ErrInvalid
		}
		last = r.To
		rewards = append(rewards, r.Rewards)
	}
	var catalog map[uint64]int
	for _, list := range rewards {
		for _, r := range list {
			if r.Amount < 1 || r.Amount > walletMaxAmount || r.Kind != "card" && r.Level != 0 {
				return ErrInvalid
			}
			switch r.Kind {
			case WalletCurrencyVouchers:
				if r.ID != 0 {
					return ErrInvalid
				}
			case "item":
				if !safeCatalogID(r.ID) || !validItem(int(r.ID)) {
					return ErrInvalid
				}
			case "card":
				if !safeCatalogID(r.ID) || r.Level < 1 || r.Level > 9 || r.Amount > 100 {
					return ErrInvalid
				}
				if catalog == nil {
					var err error
					catalog, err = questCatalog(tx)
					if err != nil {
						return err
					}
				}
				if catalog[r.ID] == 0 {
					return ErrInvalid
				}
			default:
				return ErrInvalid
			}
		}
	}
	return nil
}
