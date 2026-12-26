package game

import (
	"encoding/json"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AlbumReward struct {
	Kind    string   `json:"kind"`
	ID      uint64   `json:"id"`
	Amount  int64    `json:"amount"`
	Level   int      `json:"level"`
	Quality int      `json:"quality"`
	ItemIDs []uint64 `json:"item_ids"`
}

type AlbumRule struct {
	Key     string        `json:"key"`
	Name    string        `json:"name"`
	Enabled bool          `json:"enabled"`
	Kind    string        `json:"kind"`
	Quality int           `json:"quality"`
	Count   int           `json:"count"`
	Start   int64         `json:"start"`
	End     int64         `json:"end"`
	Rewards []AlbumReward `json:"rewards"`
}

type AlbumBonus struct {
	Stat    string `json:"stat"`
	Scope   string `json:"scope"`
	Target  string `json:"target"`
	Fixed   int    `json:"fixed"`
	Percent int    `json:"percent"`
}

type AlbumSkill struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Target   uint64 `json:"target"`
	Partner  uint64 `json:"partner"`
	Chance   int    `json:"chance"`
	Percent  int    `json:"percent"`
	Duration int    `json:"duration"`
	Cooldown int    `json:"cooldown"`
	Limit    int    `json:"limit"`
}

type AlbumTier struct {
	Count   int           `json:"count"`
	Bonuses []AlbumBonus  `json:"bonuses"`
	Skills  []AlbumSkill  `json:"skills"`
	Rewards []AlbumReward `json:"rewards"`
}

type AlbumBond struct {
	Key     string      `json:"key"`
	Name    string      `json:"name"`
	Enabled bool        `json:"enabled"`
	Members []uint64    `json:"members"`
	Tiers   []AlbumTier `json:"tiers"`
}

func (b AlbumBond) Level(counts map[uint64]int) int {
	if !b.Enabled || len(b.Members) == 0 {
		return 0
	}
	minimum := counts[b.Members[0]]
	for _, id := range b.Members[1:] {
		minimum = min(minimum, counts[id])
	}
	for i, t := range b.Tiers {
		if minimum < t.Count {
			return i
		}
	}
	return len(b.Tiers)
}

type AlbumConfig struct {
	Revision   uint64      `json:"revision"`
	FixedCap   int         `json:"fixed_cap"`
	PercentCap int         `json:"percent_cap"`
	Rules      []AlbumRule `json:"rules"`
	Bonds      []AlbumBond `json:"bonds"`
}

type AlbumProgress struct {
	Sequence uint64          `json:"sequence"`
	Counts   map[uint64]int  `json:"counts"`
	Events   map[string]int  `json:"events"`
	Equipped []string        `json:"equipped"`
	Titles   []string        `json:"titles"`
	Title    string          `json:"title"`
	Claimed  map[string]bool `json:"claimed"`
}

type AlbumView struct {
	Config   AlbumConfig   `json:"config"`
	Progress AlbumProgress `json:"progress"`
}

type AlbumCard struct {
	CardID     uint64 `json:"card_id"`
	VersionID  uint64 `json:"version_id"`
	Level      int    `json:"level"`
	Experience int    `json:"experience"`
}

type AlbumInput struct {
	Revision uint64      `json:"revision"`
	Sequence uint64      `json:"sequence"`
	Cards    []AlbumCard `json:"cards"`
}

type AlbumEquip struct {
	Revision uint64   `json:"revision"`
	Sequence uint64   `json:"sequence"`
	Equipped []string `json:"equipped"`
	Title    string   `json:"title"`
}

type AlbumReceipt struct {
	Sequence  uint64        `json:"sequence"`
	CreatedAt int64         `json:"created_at"`
	Cards     []AlbumCard   `json:"cards"`
	Rewards   []AlbumReward `json:"rewards"`
	Unlocked  []string      `json:"unlocked"`
}

type gameAlbumConfig struct {
	ID       int `gorm:"primaryKey;autoIncrement:false"`
	Revision uint64
	Data     AlbumConfig `gorm:"serializer:json;type:longtext;not null"`
}

type gameAlbumProgress struct {
	OwnerID uint64        `gorm:"primaryKey;autoIncrement:false"`
	Data    AlbumProgress `gorm:"serializer:json;type:longtext;not null"`
}

type gameAlbumAudit struct {
	Revision  uint64      `gorm:"primaryKey;autoIncrement:false" json:"revision"`
	Operator  string      `json:"operator"`
	CreatedAt int64       `json:"created_at"`
	Data      AlbumConfig `gorm:"serializer:json;type:longtext;not null" json:"-"`
}

type gameAlbumReceipt struct {
	OwnerID  uint64       `gorm:"primaryKey;autoIncrement:false;index:album_history,priority:1"`
	Key      string       `gorm:"primaryKey;size:128"`
	Hash     string       `gorm:"size:64;not null"`
	Sequence uint64       `gorm:"index:album_history,priority:2"`
	Data     AlbumReceipt `gorm:"serializer:json;type:longtext;not null"`
}

func loadAlbumConfig(tx *gorm.DB, lock bool) (AlbumConfig, error) {
	var row gameAlbumConfig
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := tx.First(&row, 1).Error
	return row.Data, err
}

// Writes serialize on the account lock, including the very first deposit.
func loadAlbumProgress(tx *gorm.DB, owner uint64) (AlbumProgress, error) {
	var row gameAlbumProgress
	err := tx.Where("owner_id = ?", owner).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AlbumProgress{Counts: map[uint64]int{}, Events: map[string]int{}, Equipped: []string{}, Titles: []string{}, Claimed: map[string]bool{}}, nil
	}
	return row.Data, err
}

// Preserve empty arrays across the database and the Godot JSON boundary.
func (c AlbumConfig) MarshalJSON() ([]byte, error) {
	type raw AlbumConfig
	if c.Bonds == nil {
		c.Bonds = []AlbumBond{}
	}
	if c.Rules == nil {
		c.Rules = []AlbumRule{}
	}
	return json.Marshal(raw(c))
}
