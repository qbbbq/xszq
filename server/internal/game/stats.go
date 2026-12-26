package game

import (
	"football/internal/attributes"
	"football/internal/match"
)

func versionSkillRule(id uint64, position string) match.SkillRule {
	switch id {
	case 105:
		return match.SkillRule{
			ID: "blue_white_crown", Trigger: "shot", Effect: "blue_white_crown", Dedicated: true,
			Cooldown: 300, OnTargetBonus: 15, GoalBonus: 13,
			Effects: &match.EffectSet{{Scope: "allies", Kind: "stat", Stat: 0, Percent: 4, Seconds: 900}},
		}
	case 301:
		return match.SkillRule{
			ID: "red_black_soul", Trigger: "intercept", Effect: "red_black_soul", Dedicated: true,
			DirectChance: 35, Cooldown: 900,
			Effects: &match.EffectSet{
				{Scope: "allies", Kind: "stat", Stat: 1, Percent: 6, Seconds: 900},
				{Scope: "allies", Kind: "stat", Stat: 3, Percent: 6, Seconds: 900},
				{Scope: "enemies", Kind: "shot_chance", Percent: -8, Seconds: 300},
			},
		}
	}
	return match.SkillRule{}
}

// Only a verified permanent binding can acquire executable skill capability.
func boundSkill(v gameVersion, p playerProfile) (match.SkillRule, string, string) {
	status := "none"
	if p.Skill != "" {
		status = "described"
	}
	rule, skill, preview := boundSkillIdentity(v)
	if preview != "" && p.Skill == skill && p.SkillLevel != nil && *p.SkillLevel == 9 {
		return rule, "implemented", preview
	}
	return match.SkillRule{}, status, ""
}

func boundSkillIdentity(v gameVersion) (match.SkillRule, string, string) {
	if v.ID == 105 && v.PlayerID == 10 && v.Code == "web-105" && v.SourceID == "梅西(世界冠军)" {
		return versionSkillRule(105, v.Position), "蓝白加冕", "crown"
	}
	if v.ID == 301 && v.PlayerID == 301 && v.Code == "web-301" && v.SourceID == "马尔蒂尼" {
		return versionSkillRule(301, v.Position), "红黑之魂", "red_black"
	}
	return match.SkillRule{}, "", ""
}

type playerProfile struct {
	GrowthFactor     int               `json:"growth_factor"`
	BaseAttributes   attributes.Values `json:"base_attributes"`
	AttributeSource  string            `json:"attribute_source"`
	Positions        []string          `json:"-"`
	Rating           int               `json:"rating"`
	Level            *int              `json:"level"`
	Country          string            `json:"country"`
	Club             string            `json:"club"`
	BaseStats        [5]int            `json:"base_stats"`
	Skill            string            `json:"skill"`
	SkillLevel       *int              `json:"skill_level"`
	SourceID         string            `json:"source_id"`
	Birthday         string            `json:"birthday"`
	BirthdayNote     string            `json:"birthday_note"`
	Bio              string            `json:"bio"`
	PortraitFile     string            `json:"portrait_file"`
	PortraitDefault  bool              `json:"portrait_default"`
	SkillDescription string            `json:"skill_description"`
}

type versionProfile struct {
	LiveDescription string `json:"live_description,omitempty"`
	playerProfile
	SkillRule   match.SkillRule `json:"skill_rule"`
	SkillStatus string          `json:"skill_status"`
	PreviewKey  string          `json:"preview_key"`
}

type cardGrowthPanel struct {
	Attributes attributes.Values `json:"attributes"`
	Stats      [5]int            `json:"stats"`
}

func growthPanel(base attributes.Values, experience, level, factor int) cardGrowthPanel {
	values := base.Growth(1+experience/1000, level, factor)
	return cardGrowthPanel{Attributes: values, Stats: values.Summary()}
}

type gearProfile struct {
	BaseAttributes attributes.Values `json:"base_attributes"`
	Attributes     attributes.Values `json:"attributes"`
	Name           string            `json:"name"`
	Bonus          [5]int            `json:"bonus"`
}

var gearProfiles = map[string]gearProfile{
	"boots":  {Name: "疾风球鞋", Bonus: [5]int{8, 0, 3, 4, 0}},
	"gloves": {Name: "铁壁手套", Bonus: [5]int{0, 4, 0, 3, 9}},
	"medal":  {Name: "荣耀勋章"},
}

func (g gameGear) profile(custom map[string]attributes.Values) gearProfile {
	p := gearProfiles[g.Kind]
	base, ok := custom[g.Kind]
	if !ok {
		base = attributes.Uniform(p.Bonus)
	}
	p.BaseAttributes = base
	p.Attributes = base.Equipment(g.Level)
	p.Bonus = p.Attributes.Summary()
	return p
}

func (x *Snapshot) populateStats(profiles map[uint64]playerProfile) {
	x.VersionProfiles = make(map[uint64]versionProfile, len(x.Versions))
	positions := make(map[uint64]string)
	for _, v := range x.Versions {
		profile, ok := profiles[v.ID]
		if !ok {
			continue
		}
		profile.SourceID = v.SourceID
		if len(x.album.bonuses) > 0 {
			positions[v.ID] = v.Position
		}
		profile.GrowthFactor = growthFactor(v.Quality, profile.GrowthFactor)
		rule, status, preview := boundSkill(v, profile)
		x.VersionProfiles[v.ID] = versionProfile{playerProfile: profile, SkillRule: rule, SkillStatus: status, PreviewKey: preview}
	}
	players := make(map[uint64]*gamePlayer, len(x.Players))
	for i := range x.Players {
		p := &x.Players[i]
		p.GrowthLevel = 1 + p.Experience/1000
		p.GearAttributes, p.CardAttributes = attributes.Values{}, attributes.Values{}
		p.CardBonus = [5]int{}
		p.SkillActive = false
		profile := x.VersionProfiles[p.VersionID]
		p.playerProfile, p.SkillRule = profile.playerProfile, profile.SkillRule
		p.EffectiveRating = profile.Rating
		p.SkillStatus, p.PreviewKey = profile.SkillStatus, profile.PreviewKey
		players[p.ID] = p
	}
	for i := range x.Equipment {
		g := &x.Equipment[i]
		g.gearProfile = g.profile(x.gearAttributes)
		// Legacy medals stay in inventory, but even custom bonuses are suspended.
		if g.PlayerID != nil && g.Kind != "medal" {
			if p := players[*g.PlayerID]; p != nil {
				p.GearAttributes = p.GearAttributes.Add(g.Attributes)
			}
		}
	}
	for i := range x.Cards {
		c := &x.Cards[i]
		c.GrowthLevel = 1 + c.Experience/1000
		c.GrowthPanel = nil
		if c.PlayerID == nil {
			if profile, ok := x.VersionProfiles[c.VersionID]; ok {
				panel := growthPanel(profile.BaseAttributes, c.Experience, c.Level, profile.GrowthFactor)
				c.GrowthPanel = &panel
			}
			continue
		}
		p := players[*c.PlayerID]
		if p == nil || p.VersionID != c.VersionID {
			continue
		}
		p.SkillActive = p.SkillRule.ID != "" && p.SkillLevel != nil && *p.SkillLevel > 0 && c.Level >= *p.SkillLevel
		p.CardAttributes = p.BaseAttributes.Percent(2 * c.Level)
		p.EffectiveRating = positionValue(p.Rating, 100+2*c.Level)
		p.CardBonus = positionStats(p.BaseStats, 2*c.Level)
	}
	for _, p := range players {
		p.GrowthAttributes = p.BaseAttributes.LevelBonus(p.GrowthLevel, p.GrowthFactor)
		p.Attributes = p.BaseAttributes.Add(p.GrowthAttributes).Add(p.CardAttributes).Add(p.GearAttributes)
		p.Stats = p.Attributes.Summary()
		// Legacy bonus arrays retain their original arithmetic. Only the final
		// panel is derived from individually rounded attributes.
		p.GrowthBonus = attributes.Uniform(p.BaseStats).LevelBonus(p.GrowthLevel, p.GrowthFactor).Summary()
		p.GearBonus = p.GearAttributes.Summary()
		for i, b := range p.BaseStats {
			p.RoundingDelta[i] = p.Stats[i] - b - p.GrowthBonus[i] - p.CardBonus[i] - p.GearBonus[i]
		}
		x.album.apply(p, positions[p.VersionID])
	}
	if line := x.Lineup; line != nil && line.Valid {
		var values [7]attributes.Values
		for _, slot := range line.Formation.Slots {
			i := slot.SlotID - 1
			if p := players[line.Slots[i]]; p != nil {
				values[i] = p.Attributes.Percent(positionPercent(p.Positions, slot))
			}
		}
		line.SlotAttributes = formationAttributeSide(line.Formation, Formation{}, values).Slots
	}
}
