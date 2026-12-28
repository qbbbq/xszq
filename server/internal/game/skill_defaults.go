package game

import (
	"fmt"
	"football/internal/match"
	"strings"
	"sync"
)

type SkillConfig struct {
	Control    *match.DribbleControl    `json:"control,omitempty" optional:"true"`
	Protection *match.DribbleProtection `json:"protection,omitempty" optional:"true"`
	DirectSave int                      `json:"direct_save,omitempty" optional:"true"`
	Transfer   match.TransferRule       `json:"transfer" optional:"true"`
	Play       match.PlayRule           `json:"play" optional:"true"`
	Rebound    match.ReboundRule        `json:"rebound"`
	Trigger    string                   `json:"trigger"`
	Cooldown   int                      `json:"cooldown"`
	Direct     int                      `json:"direct"`
	Aim        int                      `json:"aim"`
	Goal       int                      `json:"goal"`
	Save       int                      `json:"save"`
	Yellow     int                      `json:"yellow"`
	Red        int                      `json:"red"`
	Contact    match.LiveSkill          `json:"contact"`
	Effects    match.EffectSet          `json:"effects"`
}

var skillSources = sync.OnceValue(func() map[uint64]UnifiedSourceRecord {
	doc, err := loadUnifiedSource()
	if err != nil {
		return nil
	}
	records := map[uint64]UnifiedSourceRecord{}
	for _, r := range doc.Records {
		records[r.VersionID] = r
	}
	return records
})

func defaultSkill(v gameVersion, p playerProfile) (SkillConfig, bool) {
	if v.ID >= japanStart && v.SourceID == "" && p.SkillLevel != nil && *p.SkillLevel == 9 {
		for _, seed := range japanRoster {
			if v.Code == seed.code && p.Skill == seed.skill {
				return japanSkill(v.Code), true
			}
		}
	}
	src, ok := skillSources()[v.ID]
	if v.ID == drawCR && v.Code == drawCode && v.PlayerID == 1000002 && v.SourceID == "" && p.Skill == "劲射" && p.SkillLevel != nil && *p.SkillLevel == 7 {
		return SkillConfig{Trigger: "shot", Cooldown: 3000, Aim: 10, Goal: 6, Contact: match.LiveSkill{Chance: 10000, Target: "keeper", Count: 1, Duration: 180}}, true
	}
	if !ok || src.PlayerID != v.PlayerID || src.SourceID != v.SourceID || src.Code != v.Code || src.Skill != p.Skill || src.SkillLevel == nil || p.SkillLevel == nil || *src.SkillLevel != *p.SkillLevel {
		return SkillConfig{}, false
	}
	c := SkillConfig{Trigger: "shot", Cooldown: 3000, Effects: match.EffectSet{}, Contact: match.LiveSkill{Chance: 10000, Target: "keeper", Count: 1, Duration: 180}}
	stat := func(scope string, index, percent, mins int) {
		c.Effects = append(c.Effects, match.Effect{Scope: scope, Kind: "stat", Stat: index, Percent: percent, Seconds: mins * 60})
	}
	suppress := func(percent int) {
		c.Effects = append(c.Effects, match.Effect{Scope: "enemies", Kind: "shot_chance", Percent: -percent, Seconds: 300})
	}
	risk := func(injury, exit, loss, yellow, red int) {
		c.Contact.Injury, c.Contact.Exit, c.Contact.Loss = injury*100, exit*100, loss
		c.Yellow, c.Red = yellow*100, red*100
	}
	switch v.ID {
	case 1000249, 1000512:
		if p.SkillDescription != src.SkillDescription {
			return SkillConfig{}, false
		}
		c.Aim, c.Goal = 7, 3
		c.Rebound = match.ReboundRule{Chance: 1400, Cooldown: 3000, Miss: true, Save: true}
		if v.ID == 1000512 {
			c.Aim, c.Goal, c.Rebound.Chance = 8, 4, 1800
		}
	case 105:
		c.Aim, c.Goal = 25, 30
		stat("allies", 0, 20, 15)
	case 301:
		c.Trigger, c.Direct = "intercept", 80
		c.Contact.Target = "opponent"
		c.Contact.Down = 5000
		risk(0, 0, 0, 15, 3)
		stat("allies", 1, 25, 15)
		stat("allies", 3, 25, 15)
		suppress(20)
	case 1000344, 1000203, 1000485:
		c.Trigger, c.Direct, c.Contact.Target = "intercept", 40, "random"
		switch v.ID {
		case 1000344:
			risk(30, 10, 3, 35, 10)
			stat("allies", 1, 8, 10)
			stat("enemies", 2, -6, 10)
		case 1000203:
			risk(20, 5, 3, 25, 5)
			stat("allies", 1, 6, 10)
			stat("allies", 0, 3, 10)
			stat("enemies", 2, -4, 10)
		case 1000485:
			c.Cooldown = 3300
			risk(45, 20, 3, 45, 15)
			stat("allies", 1, 6, 10)
			stat("enemies", 2, -5, 10)
		}
	case 1000610:
		c.Trigger, c.Contact.Target = "dribble", "random"
		risk(30, 10, 3, 30, 8)
		stat("enemies", 0, -5, 15)
		suppress(10)
	case 1000138:
		c.Cooldown, c.Aim = 3300, 20
		risk(30, 10, 25, 10, 3)
		for j := 0; j < 5; j++ {
			stat("enemies", j, -15, 15)
		}
	case 1000319:
		c.Cooldown, c.Goal, c.Contact.Down = 3300, 35, 3500
		risk(40, 15, 30, 15, 5)
	case 1000888:
		c.Cooldown, c.Aim, c.Goal = 3300, 10, 8
		risk(40, 15, 8, 15, 5)
	case 1000369:
		c.Aim, c.Goal = 12, 5
		risk(25, 8, 6, 10, 2)
		stat("allies", 0, 4, 15)
	default:
		if p.SkillDescription != src.SkillDescription {
			return SkillConfig{}, false
		}
		cfg, ok := catalogRules()[v.ID]
		return cfg, ok
	}
	return c, true
}

func (c SkillConfig) rule(id uint64) match.SkillRule {
	return c.compileRule(id, true)
}

func (c SkillConfig) compileRule(id uint64, builtin bool) match.SkillRule {
	key := fmt.Sprintf("version_%d", id)
	var special match.Special
	if !builtin {
		key = fmt.Sprintf("custom_%d", id)
	} else if id == 105 || id == 301 {
		key = versionSkillRule(id, "").ID
	} else {
		_, special = specialClause(skillSources()[id])
	}
	short := builtin && id >= japanStart
	// Same-source statuses replace one another. Compile team bonuses first,
	// then the caster's combined total without mutating the editable defaults.
	if short && c.Trigger == "intercept" {
		team, personal := match.EffectSet{}, match.EffectSet{}
		for _, e := range c.Effects {
			if e.Scope == "self" && (e.Kind == "stat" || e.Kind == "attribute") {
				personal = append(personal, e)
			} else {
				team = append(team, e)
			}
		}
		for i, e := range personal {
			for _, bonus := range team {
				if bonus.Scope == "allies" && bonus.Kind == e.Kind && bonus.Stat == e.Stat && bonus.Seconds == e.Seconds {
					personal[i].Percent += bonus.Percent
				}
			}
		}
		c.Effects = append(team, personal...)
	}
	rule := match.SkillRule{ShortCooldown: short, Control: c.Control, Protection: c.Protection, DirectSave: c.DirectSave, Transfer: c.Transfer, Play: c.Play, Rebound: c.Rebound, Special: special, ID: key, Trigger: c.Trigger, Effect: key, Dedicated: true, Cooldown: c.Cooldown, DirectChance: c.Direct, OnTargetBonus: c.Aim, GoalBonus: c.Goal, Bonus: c.Save * 2, YellowBP: c.Yellow, RedBP: c.Red, Live: &c.Contact, Effects: &c.Effects}
	rule.ShotImpact = shotImpact(id, builtin, rule)
	return rule
}

func shotImpact(id uint64, builtin bool, rule match.SkillRule) int {
	if rule.Trigger != "shot" {
		return 0
	}
	if builtin && (strings.Contains(skillSources()[id].Skill, "重炮") || strings.Contains(rule.ID, "cannon")) {
		return 130
	}
	return 100
}

func specialDescription(m match.Special) string {
	switch {
	case m.Flying > 0:
		return fmt.Sprintf("；天外飞仙：%d%% 直接进球，无视门将", m.Flying)
	case m.Domain > 0:
		return fmt.Sprintf("；绝对领域：持续 %d 秒，全队累计最多 600 秒", m.Domain)
	case m.Rewind > 0:
		return fmt.Sprintf("；时光倒流：面临失球时 %d%% 判越位取消进球", m.Rewind)
	}
	return ""
}

func (c SkillConfig) description() string {
	r := c.Contact
	text := fmt.Sprintf("%s时发动率 %g%%，冷却 %g 分钟", map[string]string{"shot": "射门", "intercept": "拦截", "dribble": "突破", "save": "扑救", "pass": "传球", "mark": "无球盯防"}[c.Trigger], float64(r.Chance)/100, float64(c.Cooldown)/60)
	p := c.Play
	if b := c.Transfer; b.Seconds > 0 {
		names := map[string]string{"team": "全队", "opponent": "对位敌人", "self": "发动者", "GK": "门将", "DF": "后卫", "MF": "中场", "FW": "前锋"}
		stat := "全属性"
		if b.Stat >= 0 && b.Stat < 5 {
			stat = []string{"进攻", "防守", "组织", "身体", "守门"}[b.Stat]
		}
		target := names[b.To]
		if b.ToStat == 1 {
			target += "防守"
		}
		text += fmt.Sprintf("；掠夺对方%s%s %d%%，向本方%s分配实际扣减的 %d%%，持续 %g 分钟", names[b.From], stat, b.Percent, target, b.Ratio, float64(b.Seconds)/60)
	}
	if p.Mode != "" {
		text += fmt.Sprintf("；%s %g 米内", map[string]string{"holder": "持球人", "lane": "传球线", "duel": "防守者", "offball": "无球对手"}[p.Mode], float64(p.Radius)/100)
	}
	if p.Safe {
		text += "；免普通抢断"
	}
	if p.Unstoppable {
		text += "；可免技能直接断球"
	}
	if p.Control != "" {
		text += fmt.Sprintf("；%s最多 %d 人%s %d 秒", map[string]string{"random": "随机", "nearest": "接球点附近", "defense": "防守最高", "lane": "传球线附近"}[p.Order], p.Count, map[string]string{"freeze": "静止", "confuse": "困惑"}[p.Control], p.Seconds)
		if p.Loss > 0 {
			text += fmt.Sprintf("（防守、组织 −%d%%）", p.Loss)
		}
	}
	if p.Aim+p.Goal > 0 {
		text += fmt.Sprintf("；接球人本次控球下一脚射正 +%d、进球 +%d 个百分点", p.Aim, p.Goal)
	}
	if c.Direct > 0 {
		text += fmt.Sprintf("，直接断球 %d%%", c.Direct)
	}
	if c.DirectSave > 0 {
		text += fmt.Sprintf("，直接扑救 %d%%", c.DirectSave)
	}
	if c.Save != 0 {
		text += fmt.Sprintf("，扑救成功率 %+d 个百分点", c.Save)
	}
	if c.Aim+c.Goal > 0 {
		text += fmt.Sprintf("，射正 +%d、射正后进球 +%d 个百分点", c.Aim, c.Goal)
	}
	attributes := []string{"进攻", "防守", "组织", "身体", "守门", "全属性"}
	if v := c.Control; v != nil {
		when := map[string]string{"before": "发动时", "after": "突破成功后"}[v.Timing]
		kind := map[string]string{"freeze": "静止", "confuse": "困惑"}[v.Kind]
		target := "对位球员"
		if v.Target == "area" {
			target = fmt.Sprintf("%g 米内最近的至多 %d 名对手", float64(v.Radius)/100, v.Count)
		}
		text += fmt.Sprintf("；%s有 %d%% 概率使%s%s %d 秒（原地停留，无法拦截）", when, v.Chance, target, kind, v.Seconds)
		if v.Loss > 0 {
			text += fmt.Sprintf("，期间%s降低 %d%%", attributes[v.Stat], v.Loss)
		}
	}
	if v := c.Protection; v != nil {
		duration := "仅本次对抗"
		if v.Seconds > 0 {
			duration = fmt.Sprintf("自发动起 %d 秒", v.Seconds)
		}
		text += fmt.Sprintf("；自身防护（%s）：受伤、倒地、伤退概率分别降低 %d、%d、%d 个百分点", duration, v.Injury, v.Down, v.Exit)
	}
	for _, e := range c.Effects {
		name := map[string]string{"self": "自身", "allies": "本队", "opponent": "对位球员", "enemies": "对方"}[e.Scope]
		if e.ExcludeKeeper {
			name += "外场"
		}
		kind := map[string]string{"stun": "眩晕", "freeze": "静止", "confuse": "困惑", "shot_chance": "进攻机会"}[e.Kind]
		if e.Kind == "stat" {
			if e.Stat >= 0 && e.Stat < len(attributes) {
				kind = attributes[e.Stat]
			}
		} else if e.Kind == "attribute" && e.Stat >= 0 && e.Stat < match.AttributeCount {
			kind = [match.AttributeCount]string{"速度", "射门", "任意球", "侵略性", "干扰", "抢断", "控球", "传球", "意识", "控制", "体能", "力量", "反应", "位置感", "手控球"}[e.Stat]
		}
		text += "；" + name + kind
		if e.Percent != 0 {
			text += fmt.Sprintf("%+d%%", e.Percent)
		}
		text += fmt.Sprintf("（%g分钟）", float64(e.Seconds)/60)
	}
	if r.Injury+r.Down+r.Exit > 0 {
		if r.AllowMiss {
			text += fmt.Sprintf("；倒地与受伤互斥，无伤%g%%（抵抗、防护仍生效）", float64(10000-r.Down-r.Injury)/100)
		} else if r.Exclusive {
			text += "；接触结果三选一（抵抗、防护仍生效）"
		}
		text += "；" + map[string]string{"keeper": "对方门将", "random": fmt.Sprintf("随机%d名对手", r.Count), "opponent": "对位球员"}[r.Target]
		if r.Down > 0 {
			text += fmt.Sprintf("倒地%g%%（%g分钟）", float64(r.Down)/100, float64(r.Duration)/60)
		}
		if r.Injury+r.Exit > 0 {
			attr := "全属性"
			if r.Target == "keeper" {
				attr = "守门"
			}
			text += fmt.Sprintf("受伤%g%%（%s−%d%%至终场", float64(r.Injury)/100, attr, r.Loss)
			if r.Injury > 0 && r.InjuryRollSeconds > 0 {
				text += fmt.Sprintf("，翻滚 %d 秒，期间无法跑动", r.InjuryRollSeconds)
			}
			text += fmt.Sprintf("），伤退%g%%", float64(r.Exit)/100)
		}
		text += fmt.Sprintf("；造成伤害后黄牌%g%%、直红%g%%", float64(c.Yellow)/100, float64(c.Red)/100)
	}
	if b := c.Rebound; b.Cooldown > 0 {
		var conditions []string
		if b.Miss {
			conditions = append(conditions, "射偏")
		}
		if b.Save {
			conditions = append(conditions, "被扑出")
		}
		if b.Block {
			conditions = append(conditions, "被后卫封堵")
		}
		if len(conditions) == 0 || b.Chance == 0 {
			return text + "；补射已关闭"
		}
		text += fmt.Sprintf("；本队%s时 %g%% 补射一次，独立冷却 %g 分钟", strings.Join(conditions, "或"), float64(b.Chance)/100, float64(b.Cooldown)/60)
	}
	return text
}
