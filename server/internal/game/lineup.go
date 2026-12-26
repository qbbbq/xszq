package game

import (
	"encoding/json"
	"errors"
	"math/bits"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SavedLineup struct {
	SlotAttributes []FormationSlotPreview `json:"slot_attributes,omitempty"`
	Formation      Formation              `json:"formation"`
	Slots          [7]uint64              `json:"slots"`
	Bench          []uint64               `json:"bench"`
	Score          int                    `json:"score"`
	Valid          bool                   `json:"valid"`
}

type LineupPlayer struct {
	ID        uint64   `json:"id"`
	Identity  uint64   `json:"identity"`
	Name      string   `json:"name"`
	Positions []string `gorm:"serializer:json" json:"positions"`
	Rating    int      `json:"rating"`
	Starter   bool     `json:"starter"`
}

type LineupChoice struct {
	Slots   [7]uint64 `json:"slots"`
	Score   int       `json:"score"`
	Missing []int     `json:"missing"`
}

type LineupEditor struct {
	LineupChoice
	FormationID uint64           `json:"formation_id"`
	Revision    uint64           `json:"revision"`
	Bench       []uint64         `json:"bench"`
	Fingerprint string           `json:"fingerprint"`
	Players     []LineupPlayer   `json:"players"`
	Formations  []Formation      `json:"formations"`
	Places      []FormationPlace `json:"places"`
}

// A mask describes occupied slots. Descending masks ensure that all versions
// of the same footballer together can contribute at most one player.
func bestLineup(f Formation, players []LineupPlayer, startersOnly bool) LineupChoice {
	groups := map[uint64][]LineupPlayer{}
	var order []uint64
	for _, p := range players {
		if startersOnly && !p.Starter || p.Identity == 0 || p.Rating < 1 {
			continue
		}
		if groups[p.Identity] == nil {
			order = append(order, p.Identity)
		}
		groups[p.Identity] = append(groups[p.Identity], p)
	}
	var dp [128]LineupChoice
	for _, id := range order {
		for mask := 126; mask >= 0; mask-- {
			if mask != 0 && dp[mask].Score == 0 {
				continue
			}
			for _, p := range groups[id] {
				for _, slot := range f.Slots {
					i := slot.SlotID - 1
					next := mask | (1 << i)
					if next == mask {
						continue
					}
					value := positionValue(p.Rating, positionPercent(p.Positions, slot))
					score := dp[mask].Score + value
					if value == 0 || score <= dp[next].Score {
						continue
					}
					dp[next] = dp[mask]
					dp[next].Slots[i], dp[next].Score = p.ID, score
				}
			}
		}
	}
	best := 0
	for mask, result := range dp {
		n, prev := bits.OnesCount(uint(mask)), bits.OnesCount(uint(best))
		if result.Score > 0 && (n > prev || n == prev && result.Score > dp[best].Score) {
			best = mask
		}
	}
	choice := dp[best]
	choice.Missing = []int{}
	for i, id := range choice.Slots {
		if id == 0 {
			choice.Missing = append(choice.Missing, i+1)
		}
	}
	return choice
}

// Keep surviving substitutes in order and append newly available instances.
func orderedBench(players []LineupPlayer, slots [7]uint64, order []uint64) []uint64 {
	available := make(map[uint64]bool, len(players))
	for _, p := range players {
		available[p.ID] = true
	}
	for _, id := range slots {
		delete(available, id)
	}
	bench := make([]uint64, 0, len(available))
	add := func(id uint64) {
		if available[id] {
			bench = append(bench, id)
			delete(available, id)
		}
	}
	for _, id := range order {
		add(id)
	}
	for _, p := range players {
		add(p.ID)
	}
	return bench
}

func loadLineupEditor(tx *gorm.DB, owner uint64) (LineupEditor, error) {
	state := LineupEditor{Places: FormationPlaces(), Players: []LineupPlayer{}, Formations: []Formation{}}
	err := lineupPlayers(tx).Where("p.owner_id = ?", owner).Find(&state.Players).Error
	if err != nil {
		return state, err
	}
	var line gameLineup
	if err := tx.Where("owner_id = ?", owner).Take(&line).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return state, err
	}
	state.Revision = line.Revision
	var ids []uint64
	if err := tx.Model(&gameFormation{}).Where("enabled = ?", true).Order("id").Pluck("id", &ids).Error; err != nil {
		return state, err
	}
	for _, id := range ids {
		f, err := loadFormation(tx, id)
		if err != nil {
			return state, err
		}
		if _, err := validateFormation(f.FormationInput); err != nil {
			return state, err
		}
		state.Formations = append(state.Formations, f)
		if id == line.FormationID {
			score, err := scoreSlots(line, f, state.Players)
			if err == nil {
				state.FormationID = id
				state.LineupChoice = LineupChoice{Slots: line.Slots, Score: score, Missing: []int{}}
			} else if !errors.Is(err, ErrInvalid) {
				return state, err
			}
		}
	}
	if state.FormationID == 0 {
		for _, f := range state.Formations {
			choice := bestLineup(f, state.Players, true)
			if state.FormationID == 0 || len(choice.Missing) < len(state.Missing) {
				state.FormationID, state.LineupChoice = f.ID, choice
			}
			if len(choice.Missing) == 0 {
				break
			}
		}
	}
	state.Bench = orderedBench(state.Players, state.Slots, line.Bench)
	raw, err := json.Marshal(state)
	state.Fingerprint = digest(string(raw))
	return state, err
}

func (s *Service) Lineup(owner uint64) (LineupEditor, error) {
	var state LineupEditor
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		state, err = loadLineupEditor(tx, owner)
		return err
	})
	return state, publicError(err)
}

func (s *Service) RecommendLineup(owner, id uint64, startersOnly bool) (LineupChoice, error) {
	state, err := s.Lineup(owner)
	if err != nil {
		return LineupChoice{}, err
	}
	for _, f := range state.Formations {
		if f.ID == id {
			return bestLineup(f, state.Players, startersOnly), nil
		}
	}
	return LineupChoice{}, ErrInvalid
}

type benchIDs []uint64

func (ids *benchIDs) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return ErrInvalid
	}
	return json.Unmarshal(data, (*[]uint64)(ids))
}

type LineupInput struct {
	FormationID uint64   `json:"formation_id"`
	Revision    uint64   `json:"revision"`
	Slots       []uint64 `json:"slots"`
	Bench       benchIDs `json:"bench,omitempty"`
	Fingerprint string   `json:"fingerprint"`
}

func (s *Service) SaveLineup(owner uint64, in LineupInput) (int, error) {
	if len(in.Slots) != 7 || !safeCatalogID(in.FormationID) || len(in.Fingerprint) != 64 {
		return 0, ErrInvalid
	}
	var score int
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var account gameAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ? AND is_bot = ?", owner, false).Take(&account).Error; err != nil {
			return ErrUnauthorized
		}
		if err := lockFormations(tx); err != nil {
			return err
		}
		state, err := loadLineupEditor(tx, owner)
		if err != nil {
			return err
		}
		if state.Revision != in.Revision || state.Fingerprint != in.Fingerprint {
			return ErrConflict
		}
		line := gameLineup{OwnerID: owner, FormationID: in.FormationID, Revision: in.Revision, Slots: [7]uint64(in.Slots)}
		// Count all non-starters, including players hidden by catalog filters.
		var used int64
		if err := tx.Model(&gamePlayer{}).Where("owner_id = ? AND id NOT IN ?", owner, line.Slots[:]).Count(&used).Error; err != nil {
			return err
		}
		if err := checkBenchLimit(tx, owner, int(used)); err != nil {
			return err
		}
		order := state.Bench
		if in.Bench != nil {
			order = in.Bench
		}
		line.Bench = orderedBench(state.Players, line.Slots, order)
		if in.Bench != nil && !slices.Equal(in.Bench, line.Bench) {
			return ErrInvalid
		}
		score, err = saveTeamLineup(tx, line)
		if err != nil {
			return err
		}
		return questEvent(tx, owner, "lineup", 1, time.Now())
	})
	return score, publicError(err)
}
