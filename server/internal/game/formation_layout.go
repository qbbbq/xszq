package game

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

type FormationPlace struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Row    int    `json:"row"`
	Column int    `json:"column"`
}

func FormationPlaces() []FormationPlace {
	places := make([]FormationPlace, 0, 15)
	for row, prefix := range []string{"high", "mid", "low"} {
		for column, suffix := range []string{"wide_left", "left", "center", "right", "wide_right"} {
			label := []string{"左边路", "左路", "居中", "右路", "右边路"}[column] + []string{"靠前", "", "靠后"}[row]
			places = append(places, FormationPlace{prefix + "_" + suffix, label, row, column})
		}
	}
	return places
}

var formationPlaces = FormationPlaces()

func formationPlaceLabel(code string) string {
	for _, p := range formationPlaces {
		if p.Code == code {
			return p.Label
		}
	}
	return ""
}

// Keep the front-midfield-back sequence key, including numbers consumed by deleted templates.
func formationDisplayName(shape, suffix string) string {
	parts := strings.Split(shape, "-")
	return parts[2] + "-" + parts[1] + "-" + parts[0] + suffix
}

var formationRows = [][]string{
	nil,
	{"mid_center"},
	{"mid_left", "mid_right"},
	{"mid_left", "mid_center", "mid_right"},
	{"mid_wide_left", "mid_left", "mid_right", "mid_wide_right"},
	{"mid_wide_left", "mid_left", "mid_center", "mid_right", "mid_wide_right"},
	// Fill each column before moving right to preserve legacy Y order.
	{"high_left", "low_left", "high_center", "low_center", "high_right", "low_right"},
}

func upgradeFormationLayout(tx *gorm.DB) error {
	if err := lockFormations(tx); err != nil {
		return err
	}
	const marker = "__fixed_layout_v1__"
	var done int64
	if err := tx.Model(&gameFormationSequence{}).Where(map[string]any{"key": marker}).Count(&done).Error; err != nil {
		return err
	}
	if done != 0 {
		if err := seedFormationRules(tx, nil); err != nil {
			return err
		}
		return seedExtraFormations(tx)
	}
	var rows []gameFormation
	if err := tx.Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := upgradeFormationSlots(tx, row); err != nil {
			return fmt.Errorf("formation %d: %w", row.ID, err)
		}
	}
	var batch []Formation
	for _, preset := range formationPresets() {
		f, err := saveFormation(tx, 0, preset)
		if err != nil {
			return err
		}
		batch = append(batch, f)
	}
	if err := seedFormationRules(tx, batch); err != nil {
		return err
	}
	if err := seedExtraFormations(tx); err != nil {
		return err
	}
	return tx.Create(&gameFormationSequence{Key: marker, Sequence: 1}).Error
}

func upgradeFormationSlots(tx *gorm.DB, row gameFormation) error {
	var slots []gameFormationSlot
	if err := tx.Where("formation_id = ?", row.ID).Order("zone, y, slot_id").Find(&slots).Error; err != nil {
		return err
	}
	var input FormationInput
	for start := 0; start < len(slots); {
		end := start + 1
		for end < len(slots) && slots[end].Zone == slots[start].Zone {
			end++
		}
		if end-start > 6 {
			return ErrInvalid
		}
		for i, s := range slots[start:end] {
			place := formationRows[end-start][i]
			input.Slots = append(input.Slots, FormationSlot{s.SlotID, s.Zone, place, s.AllowedPositions})
		}
		start = end
	}
	counts, err := validateFormation(input)
	if err != nil {
		return err
	}
	suffix, ok := strings.CutPrefix(row.Name, row.Shape+"-")
	if row.Shape != formationShape(counts) || !ok || suffix == "" {
		return ErrInvalid
	}
	for _, slot := range input.Slots {
		if err := expectRows(tx.Model(&gameFormationSlot{}).Where("formation_id = ? AND slot_id = ?", row.ID, slot.SlotID).Update("place", slot.Place), 1); err != nil {
			return err
		}
	}
	return expectRows(tx.Model(&row).Update("name", formationDisplayName(row.Shape, suffix)), 1)
}

type formationLine struct {
	roles  string
	places []string
}

func formationPresets() []FormationInput {
	type line = formationLine
	twoBack := line{"CB CB", formationRows[2]}
	threeBack := line{"LB CB RB", formationRows[3]}
	oneMid := line{"CM", formationRows[1]}
	oneFront := line{"CF", formationRows[1]}
	twoFront := line{"CF CF", formationRows[2]}
	return presetLayouts([][3]line{
		{twoBack, {"CM CM CM", formationRows[3]}, oneFront},
		{twoBack, {"WM CM WM", []string{"mid_wide_left", "mid_center", "mid_wide_right"}}, oneFront},
		{twoBack, {"CAM CAM CDM", []string{"high_left", "high_right", "low_center"}}, oneFront},
		{twoBack, {"CM CM", formationRows[2]}, twoFront},
		{threeBack, {"CDM CM", formationRows[2]}, oneFront},
		{threeBack, oneMid, twoFront},
		{{"CB", formationRows[1]}, {"CM CDM CM", formationRows[3]}, twoFront},
		{twoBack, oneMid, {"LW CF RW", []string{"mid_wide_left", "high_center", "mid_wide_right"}}},
	})
}

func presetLayouts(layouts [][3]formationLine) []FormationInput {
	var presets []FormationInput
	for _, lines := range layouts {
		p := FormationInput{Enabled: true, Slots: []FormationSlot{{1, "goalkeeper", "mid_center", []string{"GK"}}}}
		for i, l := range lines {
			zone := []string{"back", "midfield", "front"}[i]
			for j, role := range strings.Fields(l.roles) {
				p.Slots = append(p.Slots, FormationSlot{len(p.Slots) + 1, zone, l.places[j], []string{role}})
			}
		}
		presets = append(presets, p)
	}
	return presets
}
