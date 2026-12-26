package game

import (
	"football/internal/attributes"
	"gorm.io/gorm"
)

// Keep the source profile and its legacy schema independent of the new data.
type gameVersionAttributes struct {
	VersionID  uint64            `gorm:"primaryKey;autoIncrement:false" json:"version_id"`
	Attributes attributes.Values `gorm:"serializer:json;type:text;not null" json:"attributes"`
	Source     string            `gorm:"size:16;not null" json:"source"`
}

func attributeGroups(v *attributes.Values) [5][3]*int {
	return [5][3]*int{
		{&v.Speed, &v.Shooting, &v.FreeKick}, {&v.Aggression, &v.Interference, &v.Tackling},
		{&v.BallControl, &v.Passing, &v.Awareness}, {&v.Control, &v.Stamina, &v.Strength},
		{&v.Reaction, &v.Positioning, &v.Handling},
	}
}

func validAttributes(v attributes.Values) bool {
	for _, group := range attributeGroups(&v) {
		for _, n := range group {
			if *n < 0 || *n > 9999 {
				return false
			}
		}
	}
	return true
}

func attributePosition(p gameVersionProfile) string {
	position := ""
	if len(p.Positions) > 0 {
		position = p.Positions[0]
	}
	return position
}

func estimateAttributes(p gameVersionProfile) gameVersionAttributes {
	v := attributes.Split(p.BaseStats, attributePosition(p), p.Skill+" "+p.SkillDescription+" "+p.Bio)
	return gameVersionAttributes{p.VersionID, v, "estimated"}
}

type attributeChange struct {
	gameVersionAttributes
	Before   [5]int `json:"before"`
	After    [5]int `json:"after"`
	Delta    [5]int `json:"delta"`
	Rating   int    `json:"rating"`
	Position string `json:"position"`
	Fallback string `json:"fallback,omitempty"`
	Insert   bool   `json:"insert"`
	Replace  bool   `json:"replace"`
}

type attributeReport struct {
	Changes []attributeChange `json:"changes"`
	// Delete only an exact match, never a subsequently edited version.
	Rollback     []gameVersionAttributes `json:"delete_if_unchanged"`
	Restore      []gameVersionAttributes `json:"restore_previous"`
	PositionOnly []uint64                `json:"position_only"`
	Uniform      []uint64                `json:"uniform"`
}

func previewAttributes(tx *gorm.DB) (attributeReport, error) {
	var report attributeReport
	var profiles []gameVersionProfile
	if err := tx.Table("game_version_profiles p").Select("p.*").Joins("JOIN game_versions v ON v.id=p.version_id").Order("p.version_id").Scan(&profiles).Error; err != nil {
		return report, err
	}
	existing := map[uint64]gameVersionAttributes{}
	if tx.Migrator().HasTable(&gameVersionAttributes{}) {
		var rows []gameVersionAttributes
		if err := tx.Find(&rows).Error; err != nil {
			return report, err
		}
		for _, r := range rows {
			existing[r.VersionID] = r
		}
	}
	for _, p := range profiles {
		row, found := existing[p.VersionID]
		// A legacy writer can change the five columns without knowing the new
		// table. Only reconcile estimates, never a confirmed distribution.
		replace := found && row.Source == "estimated" && (row.Attributes.Summary() != p.BaseStats || !validAttributes(row.Attributes))
		if !found || replace {
			if found {
				report.Restore = append(report.Restore, row)
			}
			row = estimateAttributes(p)
			for i, g := range attributeGroups(&row.Attributes) {
				if *g[0]+*g[1]+*g[2] != 3*p.BaseStats[i] {
					return report, ErrConflict
				}
			}
			if !found {
				report.Rollback = append(report.Rollback, row)
			}
		}
		change := attributeChange{gameVersionAttributes: row, Before: p.BaseStats, After: row.Attributes.Summary(), Rating: p.Rating, Position: attributePosition(p), Insert: !found, Replace: replace}
		if !found || replace {
			if row.Attributes == attributes.Uniform(p.BaseStats) {
				change.Fallback = "uniform"
				report.Uniform = append(report.Uniform, p.VersionID)
			} else if row.Attributes == attributes.Split(p.BaseStats, change.Position, "") {
				change.Fallback = "position"
				report.PositionOnly = append(report.PositionOnly, p.VersionID)
			}
		}
		for i, b := range change.Before {
			change.Delta[i] = change.After[i] - b
		}
		report.Changes = append(report.Changes, change)
	}
	return report, nil
}

func migrateAttributes(tx *gorm.DB) error {
	report, err := previewAttributes(tx)
	if err != nil {
		return err
	}
	for _, m := range []any{&gameVersionAttributes{}, &gameGearAttributes{}} {
		if !tx.Migrator().HasTable(m) {
			if err := tx.Migrator().CreateTable(m); err != nil {
				return err
			}
		}
	}
	for _, change := range report.Changes {
		if change.Replace {
			write := tx.Model(&gameVersionAttributes{}).Where("version_id = ? AND source = ?", change.VersionID, "estimated").Select("Attributes").Updates(change.gameVersionAttributes)
			if err := expectRows(write, 1); err != nil {
				return err
			}
		}
	}
	if len(report.Rollback) > 0 {
		return tx.CreateInBatches(&report.Rollback, 200).Error
	}
	return nil
}

func versionAttributes(tx *gorm.DB, id uint64) (gameVersionAttributes, error) {
	var row gameVersionAttributes
	err := tx.Take(&row, "version_id = ?", id).Error
	return row, err
}

func saveAttributes(tx *gorm.DB, p gameVersionProfile, input *attributes.Values, create bool) error {
	var row gameVersionAttributes
	if !create {
		current, err := versionAttributes(tx, p.VersionID)
		if err != nil {
			return err
		}
		if input == nil {
			if current.Attributes.Summary() == p.BaseStats {
				return nil
			}
			if current.Source != "estimated" {
				return ErrConflict
			}
		} else if current.Attributes == *input {
			return nil
		}
	}
	if input == nil {
		row = estimateAttributes(p)
	} else {
		row = gameVersionAttributes{p.VersionID, *input, "edited"}
	}
	if create {
		return tx.Create(&row).Error
	}
	return tx.Save(&row).Error
}
