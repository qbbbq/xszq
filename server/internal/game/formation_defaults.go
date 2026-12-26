package game

import (
	"log"
	"reflect"

	"gorm.io/gorm"
)

// Order is the original insertion order in formationPresets, not display suffixes.
var defaultTactics = [...]struct {
	key, target string
	bonus       FormationBonus
	scope, stat string
}{
	{"balanced", "long", FormationBonus{"all", "organization", 5}, "front", "attack"},
	{"wide", "defense", FormationBonus{"midfield", "attack", 10}, "back", "defense"},
	{"playmakers", "pair", FormationBonus{"midfield", "organization", 10}, "midfield", "organization"},
	{"pair", "control", FormationBonus{"front", "attack", 10}, "back", "defense"},
	{"defense", "trio", FormationBonus{"back", "defense", 10}, "front", "attack"},
	{"long", "playmakers", FormationBonus{"front", "physical", 10}, "midfield", "organization"},
	{"control", "balanced", FormationBonus{"midfield", "organization", 12}, "midfield", "organization"},
	{"trio", "wide", FormationBonus{"front", "attack", 12}, "back", "defense"},
}

// Keep the original eight-template fingerprint independent of this later batch.
func seedExtraFormations(tx *gorm.DB) error {
	const marker = "preset:extra:v1"
	var done int64
	if err := tx.Model(&gameFormationSequence{}).Where(map[string]any{"key": marker}).Count(&done).Error; err != nil || done != 0 {
		return err
	}
	four := formationLine{"LB CB CB RB", formationRows[4]}
	three := formationLine{"LB CB RB", formationRows[3]}
	cf := formationLine{"CF", formationRows[1]}
	batch := presetLayouts([][3]formationLine{
		{four, {"CM", formationRows[1]}, cf},
		{four, {"CAM CAM", []string{"high_left", "high_right"}}, {}},
		{three, {"WM CAM WM", []string{"mid_wide_left", "high_center", "mid_wide_right"}}, {}},
		{{"CB", formationRows[1]}, {"CDM CM", []string{"low_left", "mid_right"}}, {"LW CF RW", []string{"mid_wide_left", "high_center", "mid_wide_right"}}},
		{{"CB CB", formationRows[2]}, {"WM WM", []string{"mid_wide_left", "mid_wide_right"}}, {"CF CF", formationRows[2]}},
		{three, {"CAM CDM", []string{"high_center", "low_center"}}, cf},
	})
	rules := []struct {
		bonus       FormationBonus
		target      int
		scope, stat string
	}{
		{FormationBonus{"back", "defense", 10}, 3, "front", "attack"},
		{FormationBonus{"midfield", "attack", 12}, 4, "front", "attack"},
		{FormationBonus{"midfield", "organization", 12}, 0, "back", "defense"},
		{FormationBonus{"front", "attack", 12}, 5, "back", "defense"},
		{FormationBonus{"midfield", "physical", 10}, 2, "midfield", "organization"},
		{FormationBonus{"midfield", "organization", 10}, 1, "midfield", "attack"},
	}
	ids := make([]uint64, len(batch))
	for i, p := range batch {
		p.Bonuses = []FormationBonus{rules[i].bonus}
		f, err := saveFormation(tx, 0, p)
		if err != nil {
			return err
		}
		ids[i] = f.ID
	}
	for i, r := range rules {
		if err := tx.Create(&gameFormationCounter{ids[i], ids[r.target], r.scope, r.stat, 10}).Error; err != nil {
			return err
		}
	}
	return tx.Create(&gameFormationSequence{Key: marker, Sequence: 1}).Error
}

// Old layout imports had no stable keys. Require one intact consecutive batch;
// never infer identity from a display name or an isolated matching copy.
func existingPresetBatch(tx *gorm.DB) ([]Formation, error) {
	var ids []uint64
	if err := tx.Model(&gameFormation{}).Order("id").Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	want := formationPresets()
	var found, run []Formation
	for _, id := range ids {
		f, err := loadFormation(tx, id)
		if err != nil {
			return nil, err
		}
		if !f.Enabled || f.Description != "" {
			run = nil
			continue
		}
		if len(run) > 0 && (id != run[len(run)-1].ID+1 || !reflect.DeepEqual(f.Slots, want[len(run)].Slots)) {
			run = nil
		}
		if len(run) == 0 && !reflect.DeepEqual(f.Slots, want[0].Slots) {
			continue
		}
		run = append(run, f)
		if len(run) == len(want) {
			if found != nil {
				return nil, nil
			}
			found, run = run, nil
		}
	}
	return found, nil
}

// Runs under the formation writer lock and the layout migration transaction.
func seedFormationRules(tx *gorm.DB, batch []Formation) error {
	const marker = "preset:rules:v1"
	var done int64
	if err := tx.Model(&gameFormationSequence{}).Where(map[string]any{"key": marker}).Count(&done).Error; err != nil || done != 0 {
		return err
	}
	if batch == nil {
		var err error
		batch, err = existingPresetBatch(tx)
		if err != nil {
			return err
		}
	}
	if len(batch) != len(defaultTactics) {
		log.Print("未能唯一确认完整的八套阵型预设，跳过默认增益与克制，不改写现有模板")
		return tx.Create(&gameFormationSequence{Key: marker, Sequence: 0}).Error
	}
	ids := make(map[string]uint64, len(batch))
	for i, f := range batch {
		key := defaultTactics[i].key
		ids[key] = f.ID
		if err := tx.Create(&gameFormationSequence{Key: "preset:" + key, Sequence: f.ID}).Error; err != nil {
			return err
		}
	}
	for i, f := range batch {
		if len(f.Bonuses)+len(f.Counters) != 0 {
			log.Printf("阵型 #%d 已有规则，保留原配置", f.ID)
			continue
		}
		rule := defaultTactics[i]
		target := ids[rule.target]
		if target == 0 || target == f.ID {
			return ErrInvalid
		}
		b := rule.bonus
		if err := tx.Create(&gameFormationBonus{f.ID, b.Scope, b.Stat, b.Percent}).Error; err != nil {
			return err
		}
		if err := tx.Create(&gameFormationCounter{f.ID, target, rule.scope, rule.stat, 10}).Error; err != nil {
			return err
		}
	}
	return tx.Create(&gameFormationSequence{Key: marker, Sequence: 1}).Error
}
