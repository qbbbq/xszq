package game

import (
	"football/internal/match"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Only compile complete, known clauses in the immutable, validated source.
// Edited descriptions and partially understood compound skills never execute.
var catalogRules = sync.OnceValue(func() map[uint64]SkillConfig {
	rules := map[uint64]SkillConfig{}
	for id, src := range skillSources() {
		if c, ok := compileTemplate(src); ok && c.valid() {
			rules[id] = c
		}
	}
	return rules
})

var (
	transferClause  = regexp.MustCompile(`^(.+。) (国家传奇|荣耀典藏|青训|周最佳|联赛传奇)机制：(.*)【属性掠夺】掠夺对方全队(进攻|组织|防守) ([1-9][0-9]?)%，本队(进攻|组织|防守) \+([1-9][0-9]?)%，持续 ([1-9][0-9]?) 分钟。$`)
	flyingClause    = regexp.MustCompile(`^【天外飞仙】射门时 ([1-9][0-9]?)% 几率直接进球（不看门将），每场最多 1 次。$`)
	domainClause    = regexp.MustCompile(`^【绝对领域】张开绝对领域 ([1-9]) 分钟：这段时间对方无法进球（每场全队无敌合计最多 10 分钟）。$`)
	rewindClause    = regexp.MustCompile(`^【时光倒流】本队丢球后 ([1-9][0-9]?)% 几率“时光倒流”：这个进球被吹掉（越位），每场最多 1 次。$`)
	actionBonus     = regexp.MustCompile(`^本次(射正率|进球率|扑救成功率)\+([0-9]{1,3})%$`)
	interceptChance = regexp.MustCompile(`^([0-9]{1,3})%几率直接断下对方本次进攻$`)
	timedStats      = regexp.MustCompile(`^(本队|对方)(.+)（([0-9]{1,2})分钟）$`)
	statDelta       = regexp.MustCompile(`^([进攻防守组织身体门全属性、]+)([+-][0-9]{1,3})%$`)
)

// Match a complete mechanism, not a skill title. Compound clauses with
// unsupported effects stay descriptive rather than silently losing effects.
func transferClauseFor(src UnifiedSourceRecord) (string, match.Special, match.TransferRule) {
	m := transferClause.FindStringSubmatch(src.SkillDescription)
	if m == nil || m[4] != m[6] || m[5] != m[7] {
		return "", match.Special{}, match.TransferRule{}
	}
	var special match.Special
	if m[3] != "" {
		f := flyingClause.FindStringSubmatch(strings.TrimSpace(m[3]))
		if f == nil {
			return "", special, match.TransferRule{}
		}
		special.Flying, _ = strconv.Atoi(f[1])
	}
	base := m[1]
	if m[2] == "青训" {
		base = src.Skill + "：" + base
	}
	percent, _ := strconv.Atoi(m[5])
	duration, _ := strconv.Atoi(m[8])
	return base, special, match.TransferRule{Stat: map[string]int{"进攻": 0, "组织": 2, "防守": 1}[m[4]], Percent: percent, Seconds: duration * 60, From: "team", To: "team", FromKeeper: true, ToKeeper: true, Ratio: 100, Stack: true}
}

func specialClause(src UnifiedSourceRecord) (string, match.Special) {
	if base, m, _ := transferClauseFor(src); base != "" {
		return base, m
	}
	body, tail, ok := strings.Cut(src.SkillDescription, "。 ")
	if ok {
		family, text, _ := strings.Cut(tail, "机制：")
		if family == "青训" {
			body = src.Skill + "：" + body
		}
		if family == "国家传奇" || family == "荣耀典藏" || family == "青训" {
			if m := flyingClause.FindStringSubmatch(text); m != nil {
				n, _ := strconv.Atoi(m[1])
				return body + "。", match.Special{Flying: n}
			}
			if m := domainClause.FindStringSubmatch(text); m != nil {
				n, _ := strconv.Atoi(m[1])
				return body + "。", match.Special{Domain: n * 60}
			}
			if m := rewindClause.FindStringSubmatch(text); m != nil {
				n, _ := strconv.Atoi(m[1])
				return body + "。", match.Special{Rewind: n}
			}
		}
	}
	return src.SkillDescription, match.Special{}
}

func compileTemplate(src UnifiedSourceRecord) (SkillConfig, bool) {
	var zero SkillConfig
	base, special := specialClause(src)
	body, ok := strings.CutPrefix(base, src.Skill+"：")
	if !ok || !strings.HasSuffix(body, "。") {
		return zero, false
	}
	when, rest, ok := strings.Cut(strings.TrimSuffix(body, "。"), "，")
	if !ok {
		return zero, false
	}
	trigger := map[string]string{"组织进攻时": "pass", "射门时": "shot", "防守时": "intercept", "门将扑救时": "save", "突破时": "dribble"}[when]
	if trigger == "" {
		return zero, false
	}
	c := SkillConfig{Trigger: trigger, Cooldown: 3000, Effects: match.EffectSet{}, Contact: match.LiveSkill{Target: "opponent", Chance: 10000, Count: 1, Duration: 180}}
	_, _, c.Transfer = transferClauseFor(src)
	if trigger == "pass" {
		c.Contact.Target = "random"
	}
	if trigger == "shot" {
		c.Contact.Target = "keeper"
	}
	if trigger == "intercept" {
		c.Contact.Down = 2000
		c.Contact.Injury = 1000
		c.Contact.Exit = 300
		c.Contact.Loss = 3
		c.Yellow = 1500
		c.Red = 300
	}
	if rest == "" && trigger == "pass" && c.Transfer.Seconds > 0 {
		return c, true
	}
	for _, part := range strings.Split(rest, "；") {
		if m := actionBonus.FindStringSubmatch(part); m != nil {
			value, _ := strconv.Atoi(m[2])
			switch m[1] {
			case "射正率":
				c.Aim = value
			case "进球率":
				c.Goal = value
			case "扑救成功率":
				c.Save = value
			}
			continue
		}
		if m := interceptChance.FindStringSubmatch(part); m != nil {
			c.Direct, _ = strconv.Atoi(m[1])
			continue
		}
		m := timedStats.FindStringSubmatch(part)
		if m == nil {
			return zero, false
		}
		scope := "allies"
		if m[1] == "对方" {
			scope = "enemies"
		}
		mins, _ := strconv.Atoi(m[3])
		seen := map[int]int{}
		for _, delta := range strings.Split(m[2], "，") {
			d := statDelta.FindStringSubmatch(delta)
			if d == nil {
				return zero, false
			}
			percent, _ := strconv.Atoi(d[2])
			if d[1] == "全属性" {
				d[1] = "进攻、防守、组织、身体、守门"
			}
			for _, attr := range strings.Split(d[1], "、") {
				j, ok := map[string]int{"进攻": 0, "防守": 1, "组织": 2, "身体": 3, "守门": 4}[attr]
				if !ok {
					return zero, false
				}
				if idx, exists := seen[j]; exists {
					if (special == (match.Special{}) && c.Transfer.Seconds == 0) || !strings.HasPrefix(delta, "全属性") {
						return zero, false
					}
					c.Effects[idx].Percent += percent
					continue
				}
				seen[j] = len(c.Effects)
				c.Effects = append(c.Effects, match.Effect{Scope: scope, Kind: "stat", Stat: j, Percent: percent, Seconds: mins * 60})
			}
		}
	}
	return c, true
}
