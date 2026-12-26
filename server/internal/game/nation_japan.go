package game

import (
	"football/internal/cards"
	"football/internal/match"
	"gorm.io/gorm"
)

const japanStart uint64 = 2600001

// The extension lives outside the immutable web import and its binding digest.
var japanRoster = [...]struct {
	code, name, position, skill string
	quality                     cards.Quality
	rating                      int
	stats                       [5]int
}{
	{"jp26-suzuki", "铃木彩艳", "GK", "蓝色守护", cards.Purple, 84, [5]int{35, 72, 66, 94, 118}},
	{"jp26-tomiyasu", "富安健洋", "CB", "全能壁垒", cards.Orange, 90, [5]int{71, 128, 93, 118, 34}},
	{"jp26-itakura", "板仓滉", "CB", "钢铁防线", cards.Purple, 85, [5]int{62, 117, 82, 106, 31}},
	{"jp26-mitoma", "三笘薰", "WM", "三笘区域", cards.Orange, 91, [5]int{125, 68, 121, 99, 32}},
	{"jp26-endo", "远藤航", "CM", "中场铁闸", cards.Orange, 90, [5]int{79, 124, 110, 112, 34}},
	{"jp26-kubo", "久保建英", "WM", "蓝武士之星", cards.Orange, 91, [5]int{118, 65, 128, 98, 32}},
	{"jp26-ueda", "上田绮世", "CF", "禁区猎手", cards.Purple, 85, [5]int{119, 57, 89, 105, 31}},
}

func japanCode(code string) bool {
	for _, p := range japanRoster {
		if p.code == code {
			return true
		}
	}
	return false
}

// Caller owns the migration transaction. Reuse an existing Japanese player's
// identity, but never reuse another version's profile, attributes or overrides.
func installJapan(tx *gorm.DB) (string, []uint64, error) {
	ids := make([]uint64, len(japanRoster))
	next := japanStart
	for i, p := range japanRoster {
		var existing []gameVersion
		if err := tx.Where("code = ?", p.code).Find(&existing).Error; err != nil {
			return "", nil, err
		}
		if len(existing) > 0 {
			if len(existing) != 1 || existing[0].ID < japanStart || existing[0].Tombstoned || existing[0].Name != p.name {
				return "", nil, ErrConflict
			}
			ids[i] = existing[0].ID
			continue
		}
		for {
			var used int64
			if err := tx.Model(&gameVersion{}).Where("id = ? OR player_id = ?", next, next).Count(&used).Error; err != nil {
				return "", nil, err
			}
			if used == 0 {
				break
			}
			next++
		}
		var players []uint64
		if err := tx.Table("game_versions v").Joins("JOIN game_version_profiles p ON p.version_id=v.id").Where("v.name = ? AND p.country = ?", p.name, "日本").Distinct().Pluck("v.player_id", &players).Error; err != nil {
			return "", nil, err
		}
		if len(players) > 1 {
			return "", nil, ErrConflict
		}
		v := gameVersion{ID: next, PlayerID: next, Code: p.code, Name: p.name, Quality: p.quality, Position: legacyPosition(p.position)}
		if len(players) == 1 {
			v.PlayerID = players[0]
		}
		level := 9
		profile := gameVersionProfile{VersionID: v.ID, Positions: []string{p.position}, Country: "日本", Club: "日本国家队", Rating: p.rating, BaseStats: p.stats, Skill: p.skill, SkillLevel: &level, SkillDescription: japanSkill(p.code).description(), PortraitFile: "face_default.png", PortraitDefault: true}
		if err := expectRows(tx.Create(&v), 1); err != nil {
			return "", nil, err
		}
		if err := expectRows(tx.Create(&profile), 1); err != nil {
			return "", nil, err
		}
		if err := saveAttributes(tx, profile, nil, true); err != nil {
			return "", nil, err
		}
		ids[i] = next
		next++
	}
	return "2-3-1B", ids, nil
}

func japanSkill(code string) SkillConfig {
	c := SkillConfig{Cooldown: 600, Contact: match.LiveSkill{Chance: 10000, Target: "keeper", Count: 1, Duration: 180}, Effects: match.EffectSet{}}
	stat := func(scope string, index, percent, seconds int) {
		c.Effects = append(c.Effects, match.Effect{Scope: scope, Kind: "stat", Stat: index, Percent: percent, Seconds: seconds})
	}
	switch code {
	case "jp26-suzuki":
		c.Trigger, c.DirectSave, c.Save = "save", 20, 25
	case "jp26-tomiyasu":
		c.Trigger, c.Cooldown = "intercept", 900
		stat("allies", 1, 10, 600)
		stat("self", 1, 35, 600)
		stat("self", 3, 25, 600)
	case "jp26-itakura":
		c.Trigger = "mark"
		c.Play = match.PlayRule{Mode: "offball", Radius: 800}
		stat("self", 1, 25, 300)
		stat("opponent", 0, -15, 300)
	case "jp26-mitoma":
		c.Trigger, c.Cooldown = "dribble", 300
		c.Control = &match.DribbleControl{Timing: "after", Kind: "confuse", Target: "opponent", Count: 1, Chance: 100, Seconds: 5}
		c.Protection = &match.DribbleProtection{Injury: 10, Down: 10}
		stat("self", 0, 40, 1)
		stat("self", 2, 30, 1)
	case "jp26-endo":
		c.Trigger, c.Cooldown = "intercept", 900
		c.Transfer = match.TransferRule{From: "opponent", To: "self", Stat: 0, ToStat: 1, Percent: 20, Ratio: 100, Seconds: 600, Stack: true}
		stat("self", 1, 40, 600)
		stat("enemies", 2, -10, 600)
	case "jp26-kubo":
		c.Trigger, c.Cooldown = "pass", 900
		c.Play = match.PlayRule{Safe: true, Unstoppable: true}
		stat("allies", 0, 10, 600)
		stat("allies", 2, 15, 600)
	case "jp26-ueda":
		c.Trigger, c.Aim, c.Goal = "shot", 20, 15
	}
	return c
}
