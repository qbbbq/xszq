package game

import (
	"errors"
	"slices"

	"gorm.io/gorm"
)

// Apply holds the account lock and records the result in the same transaction.
func returnPlayer(tx *gorm.DB, owner uint64, a Action, r *Result) error {
	if a.PlayerID == 0 || a != (Action{Kind: a.Kind, PlayerID: a.PlayerID, Revision: a.Revision}) {
		return ErrInvalid
	}
	if err := lockFormations(tx); err != nil {
		return err
	}
	var line gameLineup
	err := tx.Where("owner_id = ?", owner).Take(&line).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// The first return also persists a legacy team's implicit starting seven.
		current, err := currentLineup(tx, owner)
		if err != nil {
			return err
		}
		if current == nil || !current.Valid {
			return ErrInvalid
		}
		line = gameLineup{OwnerID: owner, FormationID: current.Formation.ID, Slots: current.Slots}
	} else if err != nil {
		return err
	}
	if line.Revision != a.Revision {
		return ErrConflict
	}
	if slices.Contains(line.Slots[:], a.PlayerID) {
		return ErrInvalid
	}
	var p gamePlayer
	if err := tx.Where("id = ? AND owner_id = ? AND starter = ?", a.PlayerID, owner, false).Take(&p).Error; err != nil {
		return assetError(err)
	}
	var players []LineupPlayer
	if err := lineupPlayers(tx).Where("p.owner_id = ?", owner).Find(&players).Error; err != nil {
		return err
	}
	line.Bench = orderedBench(players, line.Slots, line.Bench)
	i := slices.Index(line.Bench, p.ID)
	if i < 0 {
		return ErrInvalid
	}
	line.Bench = slices.Delete(line.Bench, i, i+1)
	if err := writeLineupRevision(tx, line); err != nil {
		return err
	}
	for _, model := range []any{&gameCard{}, &gameGear{}} {
		if err := tx.Model(model).Where("owner_id = ? AND player_id = ?", owner, p.ID).UpdateColumn("player_id", nil).Error; err != nil {
			return err
		}
		// Never detach another owner's assets or leave an orphan on deletion.
		var remaining int64
		if err := tx.Model(model).Where("player_id = ?", p.ID).Count(&remaining).Error; err != nil {
			return err
		}
		if remaining != 0 {
			return ErrConflict
		}
	}
	if err := expectRows(tx.Where("owner_id = ? AND starter = ?", owner, false).Delete(&p), 1); err != nil {
		return err
	}
	card := gameCard{OwnerID: owner, VersionID: p.VersionID, Level: 1, Experience: p.Experience}
	if err := expectRows(tx.Create(&card), 1); err != nil {
		return err
	}
	r.PlayerID, r.CardID, r.Level, r.Experience = p.ID, card.ID, card.Level, card.Experience
	return nil
}
