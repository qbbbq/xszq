package game

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"football/internal/cards"
	"gorm.io/gorm"
)

var errFriendlyPoolEmpty = errors.New("friendly reward pool empty")

// Persist all five snapshots in slot order. Only reveal them after a pick.
type friendlyCandidate struct {
	VersionID       uint64        `json:"version_id"`
	Name            string        `json:"name"`
	Quality         cards.Quality `json:"quality"`
	PortraitFile    string        `json:"portrait_file"`
	PortraitDefault bool          `json:"portrait_default"`
}

type friendlyPool map[cards.Quality][]friendlyCandidate

func friendlyQuality(roll int) cards.Quality {
	switch {
	case roll < 600:
		return cards.Green
	case roll < 868:
		return cards.Blue
	case roll < 968:
		return cards.Purple
	case roll < 998:
		return cards.Orange
	default:
		return cards.Veteran
	}
}

// The embedded version manifest is checked against client PNGs at release test time.
var friendlyPortraits = sync.OnceValues(func() (map[uint64]UnifiedSourceRecord, error) {
	doc, err := loadUnifiedSource()
	if err != nil {
		return nil, err
	}
	faces := make(map[uint64]UnifiedSourceRecord)
	for _, r := range doc.Records {
		if !r.PortraitDefault && r.PortraitFile != "face_default.png" {
			faces[r.VersionID] = r
		}
	}
	return faces, nil
})

func loadFriendlyPool(tx *gorm.DB) (friendlyPool, error) {
	faces, err := friendlyPortraits()
	if err != nil {
		return nil, err
	}
	qualities := []cards.Quality{cards.Green, cards.Blue, cards.Purple, cards.Orange, cards.Veteran}
	var versions []gameVersion
	err = activeCatalogVersions(tx).Where("v.quality IN ? AND p.version_id IS NOT NULL", qualities).
		Where("b.version_id IS NULL OR b.tombstoned = ?", false).Find(&versions).Error
	if err != nil {
		return nil, err
	}
	pool := friendlyPool{}
	for _, v := range versions {
		if v.Quality == cards.Orange || v.Quality == cards.Veteran {
			r, ok := faces[v.ID]
			if !ok || v.PortraitDefault || v.PortraitFile != r.PortraitFile || v.SourceID != r.SourceID || v.PlayerID != r.PlayerID || v.Code != r.Code {
				continue
			}
		}
		pool[v.Quality] = append(pool[v.Quality], friendlyCandidate{
			VersionID: v.ID, Name: v.Name, Quality: v.Quality,
			PortraitFile: v.PortraitFile, PortraitDefault: v.PortraitDefault,
		})
	}
	for _, q := range qualities {
		if len(pool[q]) == 0 {
			return nil, fmt.Errorf("%w: quality %d", errFriendlyPoolEmpty, q)
		}
	}
	return pool, nil
}

func (pool friendlyPool) draw(intn func(int) (int, error)) ([5]friendlyCandidate, error) {
	var round [5]friendlyCandidate
	for i := range round {
		roll, err := intn(1000)
		if err != nil {
			return [5]friendlyCandidate{}, err
		}
		versions := pool[friendlyQuality(roll)]
		index, err := intn(len(versions))
		if err != nil {
			return [5]friendlyCandidate{}, err
		}
		round[i] = versions[index]
	}
	return round, nil
}

// drawFriendlyRound only reads the caller's transaction. Return errors to roll it back.
func drawFriendlyRound(tx *gorm.DB) ([5]friendlyCandidate, error) {
	pool, err := loadFriendlyPool(tx)
	if err != nil {
		return [5]friendlyCandidate{}, err
	}
	return pool.draw(func(n int) (int, error) {
		value, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
		if err != nil {
			return 0, err
		}
		return int(value.Int64()), nil
	})
}
