package game

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Slots holds owned player instance IDs at slot_id - 1, never catalog IDs.
type gameLineup struct {
	OwnerID     uint64    `gorm:"primaryKey;autoIncrement:false"`
	FormationID uint64    `gorm:"not null;index"`
	Revision    uint64    `gorm:"not null"`
	Slots       [7]uint64 `gorm:"serializer:json;type:text;not null"`
	Bench       []uint64  `gorm:"serializer:json;type:text"`
}

// Match populateStats: apply the worn card before rounding for position fit.
const lineupRating = "ROUND(profile.rating * (100 + 2 * COALESCE(worn.card_level, 0)) / 100.0) AS rating"

func lineupPlayers(tx *gorm.DB) *gorm.DB {
	return tx.Table("game_players p").Select("p.id, p.starter, v.player_id AS identity, v.name, profile.positions, "+lineupRating).
		Joins("LEFT JOIN game_cards worn ON worn.player_id = p.id AND worn.owner_id = p.owner_id AND worn.version_id = p.version_id").
		Joins("JOIN game_versions v ON v.id = p.version_id").Joins("JOIN game_version_profiles profile ON profile.version_id = v.id").
		Where("v.tombstoned = ?", false).Order("p.starter DESC, p.id")
}

func currentLineup(tx *gorm.DB, owner uint64) (*SavedLineup, error) {
	var line gameLineup
	err := tx.Where("owner_id = ?", owner).Take(&line).Error
	legacy := errors.Is(err, gorm.ErrRecordNotFound)
	if legacy {
		// All valid formations have one keeper and six interchangeable outfield slots.
		err = tx.Model(&gameFormation{}).Where("enabled = ?", true).Order("id").Limit(1).Pluck("id", &line.FormationID).Error
		if err == nil && line.FormationID == 0 {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	f, err := loadFormation(tx, line.FormationID)
	if err != nil {
		return nil, err
	}
	var players []LineupPlayer
	if err := lineupPlayers(tx).Where("p.owner_id = ?", owner).Find(&players).Error; err != nil {
		return nil, err
	}
	if legacy {
		line.Slots = bestLineup(f, players, true).Slots
	}
	score, err := scoreSlots(line, f, players)
	if err != nil && !errors.Is(err, ErrInvalid) {
		return nil, err
	}
	return &SavedLineup{Formation: f, Slots: line.Slots, Bench: orderedBench(players, line.Slots, line.Bench), Score: score, Valid: err == nil}, nil
}

func lineupScore(tx *gorm.DB, line gameLineup, f Formation) (int, error) {
	var rows []LineupPlayer
	if err := lineupPlayers(tx).Where("p.owner_id = ? AND p.id IN ?", line.OwnerID, line.Slots[:]).Find(&rows).Error; err != nil {
		return 0, err
	}
	return scoreSlots(line, f, rows)
}

func scoreSlots(line gameLineup, f Formation, rows []LineupPlayer) (int, error) {
	if !f.Enabled || f.ID != line.FormationID {
		return 0, ErrInvalid
	}
	if _, err := validateFormation(f.FormationInput); err != nil {
		return 0, err
	}
	members := make(map[uint64]LineupPlayer, len(rows))
	seen := make(map[uint64]bool, 7)
	score := 0
	for _, r := range rows {
		members[r.ID] = r
	}
	for _, slot := range f.Slots {
		member := members[line.Slots[slot.SlotID-1]]
		percent := positionPercent(member.Positions, slot)
		if member.Identity == 0 || seen[member.Identity] || member.Rating < 1 || percent == 0 {
			return 0, ErrInvalid
		}
		seen[member.Identity] = true
		score += positionValue(member.Rating, percent)
	}
	return score, nil
}

// Caller owns the transaction. Lock the account before the formation gate, as
// legacy substitutions already hold the account lock when entering here.
func saveTeamLineup(tx *gorm.DB, line gameLineup) (int, error) {
	if !safeCatalogID(line.OwnerID) || !safeCatalogID(line.FormationID) {
		return 0, ErrInvalid
	}
	var account gameAccount
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&account, line.OwnerID).Error; err != nil {
		return 0, catalogNotFound(err)
	}
	if err := lockFormations(tx); err != nil {
		return 0, err
	}
	f, err := loadFormation(tx, line.FormationID)
	if err != nil {
		return 0, err
	}
	score, err := lineupScore(tx, line, f)
	if err != nil {
		return 0, err
	}
	if err := writeLineupRevision(tx, line); err != nil {
		return 0, err
	}
	err = tx.Model(&gamePlayer{}).Where("owner_id = ?", line.OwnerID).
		UpdateColumn("starter", gorm.Expr("(id IN ?)", line.Slots[:])).Error
	return score, err
}

func writeLineupRevision(tx *gorm.DB, line gameLineup) error {
	previous := line.Revision
	line.Revision++
	if previous == 0 {
		return catalogWriteError(expectRows(tx.Create(&line), 1))
	}
	write := tx.Model(&gameLineup{}).Where("owner_id = ? AND revision = ?", line.OwnerID, previous).Updates(&line)
	if write.Error != nil {
		return write.Error
	}
	if write.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}
