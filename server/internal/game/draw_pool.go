package game

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"football/internal/attributes"
	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DrawConfig struct {
	// Missing tokens reach PublishDraw so old clients receive a refresh conflict.
	CatalogSnapshot string        `json:"catalog_snapshot,omitempty" optional:"true"`
	Pool            string        `json:"pool"`
	Revision        uint64        `json:"revision"`
	Name            string        `json:"name"`
	Enabled         bool          `json:"enabled"`
	SinglePrice     int64         `json:"single_price"`
	TenPrice        int64         `json:"ten_price"`
	VersionIDs      []uint64      `json:"version_ids"`
	Bands           []DrawBand    `json:"bands"`
	Specials        []DrawSpecial `json:"specials"`
}
type DrawBand struct {
	Min int `json:"min"`
	Max int `json:"max"`
	BP  int `json:"bp"`
}
type DrawSpecial struct {
	VersionID uint64 `json:"version_id"`
	BP        int    `json:"bp"`
}
type DrawOption struct {
	VersionID    uint64        `json:"version_id"`
	Name         string        `json:"name"`
	Quality      cards.Quality `json:"quality"`
	Position     string        `json:"position"`
	Rating       int           `json:"rating"`
	PortraitFile string        `json:"portrait_file"`
}

func drawQuality(pool string) cards.Quality {
	switch pool {
	case "orange":
		return cards.Orange
	case "veteran":
		return cards.Veteran
	}
	return 0
}

// Hash exactly the ordered editor options, including identity fields that are
// not exposed on player cards. Publication compiles the same locked result.
func drawCatalog(tx *gorm.DB, pool string, lock bool) ([]DrawOption, string, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(pool); err != nil {
		return nil, "", err
	}
	opts, err := scanDrawOptions(tx, pool, nil, lock, enc)
	if err != nil {
		return nil, "", err
	}
	return opts, hex.EncodeToString(h.Sum(nil)), nil
}

func drawOptions(tx *gorm.DB, pool string, ids []uint64, lock bool) ([]DrawOption, error) {
	return scanDrawOptions(tx, pool, ids, lock, nil)
}

// A nil whitelist is for the editor and first installation only. A published
// pool never gains a player when new catalog rows are imported.
func scanDrawOptions(tx *gorm.DB, pool string, ids []uint64, lock bool, snapshot *json.Encoder) ([]DrawOption, error) {
	quality := drawQuality(pool)
	if quality == 0 || len(ids) > 10000 {
		return nil, ErrInvalid
	}
	q := grantableVersions(tx).Joins("JOIN game_version_attributes a ON a.version_id=v.id").
		Select("v.*, b.source_id, p.portrait_file, p.portrait_default, p.rating, p.positions, p.base_stats, a.attributes").
		Where("v.quality=? AND p.rating BETWEEN 80 AND 99 AND p.portrait_default=?", quality, false).Order("v.id")
	if ids != nil {
		q = q.Where("v.id IN ?", ids)
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []struct {
		Version    gameVersion `gorm:"embedded"`
		Rating     int
		Positions  []string          `gorm:"serializer:json"`
		BaseStats  [5]int            `gorm:"serializer:json"`
		Attributes attributes.Values `gorm:"serializer:json"`
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	faces, err := friendlyPortraits()
	if err != nil {
		return nil, err
	}
	options := []DrawOption{}
	for _, r := range rows {
		v := r.Version
		if !auditIdentity(v, nil) || strings.TrimSpace(v.Name) == "" || !validPositions(r.Positions) || len(defaultPositions(v.Position)) == 0 || !validAttributes(r.Attributes) || r.BaseStats == [5]int{} || r.Attributes.Summary() != r.BaseStats {
			continue
		}
		if v.ID == drawCR && (v.Code != drawCode || v.PlayerID != 1000002 || v.Position != "FW" || r.Rating != 92 || quality != cards.Orange) {
			continue
		}
		if v.ID == 103 && (v.PlayerID != 10 || v.Code != "web-103" || r.Rating != 92 || quality != cards.Orange) {
			continue
		}
		if portraitName.MatchString(v.PortraitFile) {
			if err := requirePortrait(tx, v.PortraitFile); err == ErrInvalid {
				continue
			} else if err != nil {
				return nil, err
			}
		} else {
			faceID := v.ID
			if faceID == drawCR {
				faceID = 1000002
			}
			if face, ok := faces[faceID]; !ok || face.PortraitFile != v.PortraitFile {
				continue
			}
		}
		option := DrawOption{v.ID, v.Name, v.Quality, v.Position, r.Rating, v.PortraitFile}
		if snapshot != nil {
			if err := snapshot.Encode(struct {
				DrawOption
				PlayerID       uint64
				Code, SourceID string
			}{option, v.PlayerID, v.Code, v.SourceID}); err != nil {
				return nil, err
			}
		}
		options = append(options, option)
	}
	return options, nil
}

func initialDraw(pool string, options []DrawOption) DrawConfig {
	c := DrawConfig{Pool: pool, Revision: 1, Enabled: true, VersionIDs: []uint64{}, Name: "元老卡包", SinglePrice: 200, TenPrice: 2000, Specials: []DrawSpecial{}}
	bp := []int{3000, 5000, 1500, 500}
	if pool == "orange" {
		c.Name = "橙卡包"
		c.SinglePrice = 100
		c.TenPrice = 1000
		bp = []int{6000, 3500, 300, 0}
		c.Specials = []DrawSpecial{{103, 100}, {drawCR, 100}}
	}
	for i, b := range bp {
		c.Bands = append(c.Bands, DrawBand{80 + i*5, 84 + i*5, b})
	}
	for _, v := range options {
		c.VersionIDs = append(c.VersionIDs, v.VersionID)
	}
	return c
}

type drawPool struct {
	bp      []int
	ids     [][]uint64
	options map[uint64]DrawOption
}

func compileDraw(c DrawConfig, options []DrawOption) (drawPool, error) {
	p := drawPool{options: make(map[uint64]DrawOption)}
	quality := drawQuality(c.Pool)
	if quality == 0 || !safeCatalogID(c.Revision) || strings.TrimSpace(c.Name) == "" || utf8.RuneCountInString(c.Name) > 64 || c.SinglePrice < 1 || c.TenPrice < 1 || max(c.SinglePrice, c.TenPrice) > walletMaxBalance || len(c.Bands) == 0 || len(c.Bands) > 20 || len(c.VersionIDs) > 10000 {
		return p, ErrInvalid
	}
	for _, o := range options {
		p.options[o.VersionID] = o
	}
	total := 0
	var slots [100]int
	for i, b := range c.Bands {
		if b.Min < 80 || b.Max > 99 || b.Min > b.Max || b.BP < 0 || b.BP > 10000 {
			return p, ErrInvalid
		}
		for j := b.Min; j <= b.Max; j++ {
			if slots[j] != 0 {
				return p, ErrInvalid
			}
			slots[j] = i + 1
		}
		total += b.BP
		p.bp = append(p.bp, b.BP)
		p.ids = append(p.ids, []uint64{})
	}
	special := map[uint64]bool{}
	for _, s := range c.Specials {
		if special[s.VersionID] || s.BP < 0 || s.BP > 10000 {
			return p, ErrInvalid
		}
		special[s.VersionID] = true
		total += s.BP
		p.bp = append(p.bp, s.BP)
		p.ids = append(p.ids, []uint64{s.VersionID})
	}
	if total != 10000 || quality == cards.Orange && (!special[103] || !special[drawCR]) {
		return p, ErrInvalid
	}
	seen := map[uint64]bool{}
	for _, id := range c.VersionIDs {
		if seen[id] || !safeCatalogID(id) {
			return p, ErrInvalid
		}
		seen[id] = true
		o, ok := p.options[id]
		if !ok || o.Quality != quality || o.Rating < 80 || o.Rating > 99 {
			return p, ErrPoolUnavailable
		}
		if special[id] {
			continue
		}
		i := slots[o.Rating] - 1
		if i < 0 {
			return p, ErrInvalid
		}
		p.ids[i] = append(p.ids[i], id)
	}
	for id := range special {
		if !seen[id] {
			return p, ErrPoolUnavailable
		}
	}
	for i, list := range p.ids {
		if p.bp[i] > 0 && len(list) == 0 {
			return p, ErrPoolUnavailable
		}
		slices.Sort(list)
	}
	return p, nil
}

func drawBucket(bp []int, ticket int) int {
	for i, n := range bp {
		if ticket < n {
			return i
		}
		ticket -= n
	}
	return -1
}
func (p drawPool) pick(intn func(int) (int, error)) (uint64, error) {
	r, err := intn(10000)
	if err != nil {
		return 0, err
	}
	ids := p.ids[drawBucket(p.bp, r)]
	j, err := intn(len(ids))
	if err != nil {
		return 0, err
	}
	return ids[j], nil
}
