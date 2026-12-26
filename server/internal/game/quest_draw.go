package game

import (
	"crypto/rand"
	"math/big"

	"gorm.io/gorm"
)

func questCatalog(tx *gorm.DB) (map[uint64]int, error) {
	var versions []struct {
		ID      uint64
		Quality int
	}
	err := legacyPool(grantableVersions(tx)).Select("v.id, v.quality").Find(&versions).Error
	if err != nil {
		return nil, err
	}
	catalog := make(map[uint64]int, len(versions))
	for _, v := range versions {
		catalog[v.ID] = v.Quality
	}
	return catalog, nil
}

type questPool [9][]uint64 // Indexed by quality, 1 through 8.

func questDrawPool(d QuestDraw, catalog map[uint64]int) (questPool, error) {
	var pool questPool
	if d.Count < 1 || d.Count > 20 || d.Rounds < 1 || d.Rounds > 10 || d.Level < 1 || d.Level > 9 || d.Quality < 1 || d.Quality > 8 || len(d.Weights) != 8 || d.Guarantees < 0 || d.Guarantees > d.Count {
		return pool, ErrInvalid
	}
	total := 0
	for _, w := range d.Weights {
		if w < 0 || w > 100 {
			return pool, ErrInvalid
		}
		total += w
	}
	if total != 100 || d.Mode != "fixed" && len(d.Positions) != 0 || d.Mode != "none" && d.Guarantees == 0 {
		return pool, ErrInvalid
	}
	switch d.Mode {
	case "none":
		if d.Guarantees != 0 {
			return pool, ErrInvalid
		}
	case "independent", "tail":
	case "fixed":
		if len(d.Positions) != d.Guarantees {
			return pool, ErrInvalid
		}
		var seen [21]bool
		for _, p := range d.Positions {
			if p < 1 || p > d.Count || seen[p] {
				return pool, ErrInvalid
			}
			seen[p] = true
		}
	default:
		return pool, ErrInvalid
	}
	if len(d.Pool) == 0 {
		for id, q := range catalog {
			pool[q] = append(pool[q], id)
		}
	} else {
		seen := map[uint64]bool{}
		for _, id := range d.Pool {
			if !safeCatalogID(id) || seen[id] {
				return pool, ErrInvalid
			}
			seen[id] = true
			q := catalog[id]
			if q == 0 {
				return pool, ErrPoolUnavailable
			}
			pool[q] = append(pool[q], id)
		}
	}
	reserved := d.Guarantees * d.Rounds
	regular := (d.Count - d.Guarantees) * d.Rounds
	if len(pool[d.Quality]) < reserved && (!d.Repeat || len(pool[d.Quality]) == 0) {
		return pool, ErrPoolUnavailable
	}
	capacity := 0
	for i, w := range d.Weights {
		if w == 0 || regular == 0 {
			continue
		}
		if len(pool[i+1]) == 0 {
			return pool, ErrPoolUnavailable
		}
		capacity += len(pool[i+1])
		if i+1 == d.Quality {
			capacity -= reserved
		}
	}
	if !d.Repeat && capacity < regular {
		return pool, ErrPoolUnavailable
	}
	return pool, nil
}

func questRandom(n int) (int, error) {
	x, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(x.Int64()), nil
}

func rollQuestCards(tx *gorm.DB, d QuestDraw) ([]QuestCard, error) {
	if !d.Enabled {
		return nil, ErrInvalid
	}
	catalog, err := questCatalog(tx)
	if err != nil {
		return nil, err
	}
	pool, err := questDrawPool(d, catalog)
	if err != nil {
		return nil, err
	}
	cards := make([]QuestCard, 0, d.Count*d.Rounds)
	reserved := d.Guarantees * d.Rounds
	for range d.Rounds {
		var fixed [21]bool
		for _, p := range d.Positions {
			fixed[p] = true
		}
		needed := d.Guarantees
		for pos := 1; pos <= d.Count; pos++ {
			left := d.Count - pos + 1
			forced := fixed[pos] || d.Mode == "tail" && left == needed
			if d.Mode == "independent" && needed > 0 {
				// Sequential sampling selects a uniform subset without replacement.
				roll, err := questRandom(left)
				if err != nil {
					return nil, err
				}
				forced = roll < needed
			}
			quality := d.Quality
			if !forced {
				// Natural tail hits also fulfill this round's quota. Other modes must
				// keep enough distinct cards for every remaining guaranteed position.
				keep := reserved
				if d.Mode == "tail" && needed > 0 {
					keep--
				}
				var weights [9]int
				total := 0
				for i, w := range d.Weights {
					q := i + 1
					if len(pool[q]) == 0 || !d.Repeat && q == d.Quality && len(pool[q]) <= keep {
						continue
					}
					weights[q] = w
					total += w
				}
				if total == 0 {
					return nil, ErrPoolUnavailable
				}
				roll, err := questRandom(total)
				if err != nil {
					return nil, err
				}
				for q, w := range weights {
					if roll < w {
						quality = q
						break
					}
					roll -= w
				}
			}
			if forced || d.Mode == "tail" && quality == d.Quality && needed > 0 {
				needed--
				reserved--
			}
			ids := pool[quality]
			if len(ids) == 0 {
				return nil, ErrPoolUnavailable
			}
			index, err := questRandom(len(ids))
			if err != nil {
				return nil, err
			}
			cards = append(cards, QuestCard{ID: ids[index], Quality: quality, Level: d.Level})
			if !d.Repeat {
				ids[index] = ids[len(ids)-1]
				pool[quality] = ids[:len(ids)-1]
			}
		}
	}
	return cards, nil
}
