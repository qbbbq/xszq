package game

import (
	"football/internal/cards"
	"gorm.io/gorm"
)

const drawCR uint64 = 2601001
const drawCode = "shop-cr7-orange-92"

// An older database may already use this ID for a custom player.
func legacyPool(q *gorm.DB) *gorm.DB {
	return q.Where("NOT (v.id = ? AND v.code = ? AND v.player_id = ?)", drawCR, drawCode, 1000002)
}

func installDrawCR(tx *gorm.DB) error {
	var count int64
	if err := tx.Model(&gameVersion{}).Where("id=? OR code=?", drawCR, drawCode).Count(&count).Error; err != nil || count != 0 {
		return err
	}
	// Source bindings and their digest are immutable. Reuse only the verified identity.
	src := skillSources()[1000002]
	if src.PlayerID != 1000002 || src.SourceID != "C罗" || src.PortraitDefault || src.PortraitFile != "h171_067.png" {
		return nil
	}
	v := gameVersion{ID: drawCR, PlayerID: src.PlayerID, Code: drawCode, Name: src.Name, Position: "FW", Quality: cards.Orange}
	p := gameVersionProfile{VersionID: v.ID, Positions: defaultPositions(v.Position), Rating: 92, Country: src.Country, Club: src.Club, Birthday: src.Birthday, PortraitFile: src.PortraitFile, BaseStats: [5]int{121, 49, 88, 93, 25}}
	level := 7
	p.Skill, p.SkillLevel, p.SkillDescription = "劲射", &level, "射门时，本次射正率+10%；本次进球率+6%。"
	if err := expectRows(tx.Create(&v), 1); err != nil {
		return err
	}
	if err := expectRows(tx.Create(&p), 1); err != nil {
		return err
	}
	return saveAttributes(tx, p, nil, true)
}
