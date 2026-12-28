package game

import (
	"encoding/json"
	"fmt"
	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"slices"
	"strings"
	"unicode/utf8"
)

type gameSkillOverride struct {
	VersionID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Revision  int
	Data      []byte
}

// Older overrides contain only the flattened config and an optional name.
// An unbound record can only override a verified built-in skill.
type storedSkillOverride struct {
	Binding          string `json:"binding,omitempty"`
	Skill            string `json:"skill,omitempty"`
	SkillLevel       int    `json:"skill_level,omitempty"`
	SkillDescription string `json:"skill_description,omitempty"`
	Enabled          bool   `json:"enabled,omitempty"`
	SkillConfig
}

func validSkillName(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsRune(name, 0) && utf8.RuneCountInString(name) >= 1 && utf8.RuneCountInString(name) <= 64
}

func (s *Service) SkillTrial(id uint64, in SkillEdit) (map[string]int, error) {
	if in.Reset {
		return nil, ErrInvalid
	}
	rows, err := s.Skills()
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID != id {
			continue
		}
		// Trial executes the submitted draft without persisting its enabled state.
		if !row.Builtin {
			in.Enabled = true
		}
		if err := row.validateEdit(&in); err != nil {
			return nil, err
		}
		squad := drillPlayers()
		policy, err := s.SkillConflicts()
		if err != nil {
			return nil, err
		}
		i := map[string]int{"shot": 6, "pass": 4, "dribble": 4, "intercept": 1, "save": 0, "mark": 1}[in.Config.Trigger]
		squad[i].Active, squad[i].Skill, squad[i].SkillRule = true, in.Skill, in.Config.compileRule(id, row.Builtin)
		result := map[string]int{"games": 100, "casts": 0, "yellow": 0, "red": 0, "exit": 0, "goals": 0}
		for seed := uint32(1); seed <= 100; seed++ {
			r := match.SimulateWithPolicy([2]string{"试用队", "陪练队"}, squad, seed, nil, policy)
			for _, row := range r.Transfers {
				if row.Source == i {
					for _, value := range row.Points {
						if value > 0 {
							result["gain_seconds"] += value * (row.End - row.Start)
						} else {
							result["loss_seconds"] -= value * (row.End - row.Start)
						}
					}
				}
			}
			if in.Config.Trigger == "mark" {
				for _, cast := range r.Marks {
					if cast.Actor == i {
						result["casts"]++
					}
				}
			}
			result["goals"] += r.Score[0]
			for _, e := range r.Events {
				if e.Actor == i && e.Rebound {
					result["rebounds"]++
				}
				if e.Actor == i && e.Skill != "" || e.Target == i && e.DribbleSkill != "" {
					result["casts"]++
				}
			}
			for _, e := range r.Incidents {
				if e.Kind == "second_yellow" {
					result["red"]++
				} else {
					result[e.Kind]++
				}
			}
		}
		return result, nil
	}
	if in.Binding != "" {
		return nil, ErrConflict
	}
	return nil, ErrInvalid
}

type SkillEdit struct {
	Revision         int         `json:"revision"`
	Reset            bool        `json:"reset"`
	Binding          string      `json:"binding" optional:"true"`
	Enabled          bool        `json:"enabled" optional:"true"`
	Skill            string      `json:"skill" optional:"true"`
	SkillLevel       int         `json:"skill_level" optional:"true"`
	SkillDescription string      `json:"skill_description" optional:"true"`
	Config           SkillConfig `json:"config"`
}
type SkillRow struct {
	MinCooldown int       `json:"min_cooldown"`
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Skill       string    `json:"skill"`
	Source      string    `json:"source"`
	Builtin     bool      `json:"builtin"`
	Locked      bool      `json:"locked,omitempty"`
	Enabled     bool      `json:"enabled"`
	Custom      bool      `json:"custom"`
	Edit        SkillEdit `json:"edit"`
}

func (c SkillConfig) validFor(id uint64) bool {
	if id < japanStart && c.Cooldown < 2700 {
		return false
	}
	b := c.Rebound
	if id == 1000249 || id == 1000512 {
		if c.Trigger != "shot" || b.Chance < 0 || b.Chance > 10000 || b.Cooldown < 2700 || b.Cooldown > 5400 {
			return false
		}
	} else if b != (match.ReboundRule{}) {
		return false
	}
	_, m := specialClause(skillSources()[id])
	return c.valid() && (m == (match.Special{}) || c.Trigger == catalogRules()[id].Trigger)
}

func (c SkillConfig) validPlay() bool {
	p := c.Play
	if p == (match.PlayRule{}) {
		return c.Trigger != "mark"
	}
	if p.Radius < 0 || p.Radius > 7500 {
		return false
	}
	if c.Trigger == "pass" {
		if p.Mode != "" || p.Aim < 0 || p.Aim > 100 || p.Goal < 0 || p.Goal > 100 {
			return false
		}
		if p.Control == "" {
			return p.Order == "" && p.Radius == 0 && p.Count == 0 && p.Seconds == 0 && p.Loss == 0 && !p.Keeper
		}
		if p.Count < 1 || p.Count > 7 || p.Count == 7 && !p.Keeper || p.Seconds < 1 || p.Seconds > 5400 || !slices.Contains([]string{"random", "nearest", "defense", "lane"}, p.Order) {
			return false
		}
		return p.Control == "freeze" && p.Loss == 0 || p.Control == "confuse" && p.Loss >= 1 && p.Loss <= 100
	}
	if p.Radius == 0 || p != (match.PlayRule{Mode: p.Mode, Radius: p.Radius, Keeper: p.Keeper}) {
		return false
	}
	if c.Contact.Exit+c.Contact.Injury+c.Contact.Down > 0 && c.Contact.Target != "opponent" {
		return false
	}
	switch c.Trigger {
	case "intercept":
		return !p.Keeper && (p.Mode == "holder" || p.Mode == "lane")
	case "dribble":
		return p.Mode == "duel"
	case "mark":
		if p.Mode != "offball" || c.Contact.Exit+c.Contact.Injury+c.Contact.Down != 0 || len(c.Effects) == 0 {
			return false
		}
		for _, e := range c.Effects {
			if e.Scope == "self" && (e.Kind == "stat" || e.Kind == "attribute") && e.Percent > 0 {
				continue
			}
			if e.Scope != "opponent" || e.Percent > 0 {
				return false
			}
		}
		return true
	}
	return false
}

func (c SkillConfig) valid() bool {
	return c.configError() == ""
}

func (c SkillConfig) configError() SkillValidationError {
	if c.Control != nil {
		v := c.Control
		if c.Trigger != "dribble" || !slices.Contains([]string{"before", "after"}, v.Timing) || !slices.Contains([]string{"freeze", "confuse"}, v.Kind) || !slices.Contains([]string{"opponent", "area"}, v.Target) || v.Chance < 0 || v.Chance > 100 || v.Seconds < 1 || v.Seconds > 5400 || v.Stat < 0 || v.Stat > 5 || v.Loss < 0 || v.Loss > 100 {
			return "突破控制：请选择突破动作、控制时机和目标，持续 1～5400 秒，概率和降幅为 0～100%。"
		}
		if v.Target == "opponent" {
			if v.Radius != 0 || v.Count != 1 {
				return "突破控制：对位球员只能选择 1 人，半径须为 0。"
			}
		} else if v.Radius < 1 || v.Radius > 1200 || v.Count < 1 || v.Count > 7 {
			return "突破控制：半径须为 1～1200 厘米，人数须为 1～7。"
		}
	}
	if c.Protection != nil {
		v := c.Protection
		if c.Trigger != "dribble" || v.Injury < 0 || v.Injury > 100 || v.Down < 0 || v.Down > 100 || v.Exit < 0 || v.Exit > 100 || v.Seconds < 0 || v.Seconds > 5400 {
			return "突破防护：仅适用于突破，减免须为 0～100，持续 0～5400 秒。"
		}
	}
	if b := c.Transfer; b != (match.TransferRule{}) {
		if b.ToStat != 0 && (b.ToStat != 1 || b.Stat != 0) {
			return "属性掠夺：仅进攻可转为防守。"
		}
		if b.Stat < 0 || b.Stat > 5 || b.Percent < 0 || b.Percent > 100 || b.Seconds < 1 || b.Seconds > 5400 || b.Ratio < 0 || b.Ratio > 500 {
			return "属性掠夺：掠夺比例须为 0～100%，持续 1～5400 秒，收益倍率 0～500%。"
		}
		if !slices.Contains([]string{"team", "opponent", "GK", "DF", "MF", "FW"}, b.From) || !slices.Contains([]string{"team", "self", "GK", "DF", "MF", "FW"}, b.To) {
			return "属性掠夺：请选择对方范围和本方受益对象。"
		}
		if b.From == "GK" && !b.FromKeeper || b.To == "GK" && !b.ToKeeper {
			return "属性掠夺：范围选门将时须包含对应门将。"
		}
		if b.From == "opponent" && (c.Trigger == "pass" || c.Trigger == "dribble" && c.Play.Mode != "duel") {
			return "属性掠夺：请更改对方范围。传球不能选对位球员，突破需先选贴身防守者。"
		}
	}
	if !c.validPlay() {
		if c.Trigger == "mark" {
			if c.Contact.Exit+c.Contact.Injury+c.Contact.Down != 0 {
				return "无球盯防不能造成伤害，请关闭伤害与判罚。"
			}
			for i, e := range c.Effects {
				if !(e.Scope == "self" && (e.Kind == "stat" || e.Kind == "attribute") && e.Percent > 0 || e.Scope == "opponent" && e.Percent <= 0) {
					return SkillValidationError(fmt.Sprintf("效果 %d：无球盯防只能给自身增加属性，或给对位球员施加减益。", i+1))
				}
			}
			return "无球盯防需要正数的最大距离和至少一项效果。"
		}
		if c.Trigger == "pass" {
			return "传球效果：控制人数为 1～7（不含门将最多 6），持续 1～5400 秒，困惑降幅为 1～100%。"
		}
		return "发动条件与触发动作不匹配，请检查接触对象、最大距离和伤害目标（须为对位球员）。"
	}
	r := c.Contact
	if c.Cooldown < 300 || c.Cooldown > 5400 {
		return "冷却时间须为 5～90 分钟。"
	}
	if !slices.Contains([]string{"pass", "shot", "save", "dribble", "intercept", "mark"}, c.Trigger) {
		return "请选择触发动作。"
	}
	for i, v := range []int{r.Chance, r.Injury, r.Exit, r.Down, c.Yellow, c.Red} {
		if v < 0 || v > 10000 {
			return SkillValidationError([]string{"发动", "受伤", "伤退", "倒地", "黄牌", "红牌"}[i] + "概率须为 0～100%。")
		}
	}
	switch {
	case r.AllowMiss && (!r.Exclusive || c.Trigger != "intercept" || r.Target != "opponent" || r.Count != 1 || r.Exit != 0 || r.Down+r.Injury > 10000):
		return "横扫式接触仅适用于拦截时的单名对位球员，伤退须为 0，倒地与受伤合计不能超过 100%。"
	case r.Exclusive && !r.AllowMiss && r.Exit+r.Injury+r.Down != 10000:
		return "三选一模式下，倒地、受伤和伤退的概率之和必须为 100%。"
	case r.Exit+r.Injury > 10000:
		return "受伤和伤退概率之和不能超过 100%。"
	case c.Yellow+c.Red > 10000:
		return "黄牌和红牌概率之和不能超过 100%。"
	case r.Injury > 0 && r.Loss == 0:
		return "受伤概率大于 0 时，请填写受伤降幅（1～100%）。"
	case r.Loss < 0 || r.Loss > 100:
		return "受伤降幅须为 0～100%。"
	case r.InjuryRollSeconds < 0 || r.InjuryRollSeconds > 5400:
		return "受伤翻滚时长须为 0～5400 秒。"
	case r.Duration < 1 || r.Duration > 5400:
		return "倒地秒数须为 1～5400。"
	case !slices.Contains([]string{"random", "keeper", "opponent"}, r.Target):
		return "请选择伤害目标。"
	case r.Target == "keeper" && r.ExcludeKeeper:
		return "伤害目标为对方门将时，不能同时选择排除门将。"
	case r.Target != "random" && r.Count != 1:
		return "伤害目标为门将或对位球员时，人数只能为 1。"
	case r.Count < 1 || r.Count > 7 || r.ExcludeKeeper && r.Count > 6:
		return "伤害人数须为 1～7，排除门将时最多 6 人。"
	case r.Target == "opponent" && c.Trigger == "pass":
		return "传球的伤害目标不能是对位球员。"
	case c.Trigger != "shot" && (c.Aim != 0 || c.Goal != 0):
		return "射正和进球加成仅适用于射门。"
	case c.Trigger != "intercept" && c.Direct != 0:
		return "直接断球率仅适用于拦截。"
	}
	if c.Save != 0 && c.Trigger != "save" {
		return "扑救加成仅适用于扑救。"
	}
	if c.DirectSave < 0 || c.DirectSave > 100 || c.DirectSave != 0 && c.Trigger != "save" {
		return "直接扑救仅适用于扑救，成功率须为 0～100%。"
	}
	for i, v := range []int{c.Aim, c.Goal, c.Direct} {
		if v < 0 || v > 100 {
			return SkillValidationError([]string{"射正加成", "进球加成", "直接断球率"}[i] + "须为 0～100。")
		}
	}
	if c.Save < -100 || c.Save > 100 {
		return "扑救加成须为 -100～100。"
	}
	if len(c.Effects) > 20 {
		return "最多添加 20 项效果。"
	}
	for i, e := range c.Effects {
		issue := func(detail string) SkillValidationError {
			return SkillValidationError(fmt.Sprintf("效果 %d：%s", i+1, detail))
		}
		if !slices.Contains([]string{"self", "allies", "opponent", "enemies"}, e.Scope) || e.Scope == "opponent" && c.Trigger == "pass" {
			return issue("请选择有效范围，传球不能选择对位球员。")
		}
		if e.Seconds < 1 || e.Seconds > 5400 {
			return issue("持续秒数须为 1～5400。")
		}
		if e.Stat < 0 || e.Percent < -100 || e.Percent > 100 {
			return issue("请选择有效属性，变化须为 -100～100%。")
		}
		switch e.Kind {
		case "stat":
			if e.Stat > 5 {
				return issue("请选择综合属性。")
			}
		case "attribute":
			if e.Stat >= match.AttributeCount || e.Percent == 0 {
				return issue("请选择单项属性，变化不能为 0%。")
			}
		case "shot_chance":
			if e.Stat > 4 || e.Percent >= 0 {
				return issue("射门机会变化须为 -100～-1%。")
			}
		case "confuse", "stun", "freeze":
			if e.Stat > 4 || e.Percent != 0 {
				return issue("控制效果不能附加属性变化，请重新选择类型。")
			}
		default:
			return issue("请选择效果类型。")
		}
	}
	return ""
}

func (row SkillRow) validConfig(c SkillConfig) bool {
	if row.Builtin {
		return c.validFor(row.ID)
	}
	return c.Cooldown >= row.MinCooldown && c.Rebound == (match.ReboundRule{}) && c.valid()
}

type SkillValidationError string

func (e SkillValidationError) Error() string { return string(e) }
func (e SkillValidationError) Unwrap() error { return ErrInvalid }

// A save always originates at the keeper; a shot always targets the keeper.
func (c SkillConfig) keeperOnly(scope string) bool {
	return c.Trigger == "save" && scope == "self" || c.Trigger == "shot" && scope == "opponent"
}

func (c SkillConfig) validateCustom(live bool) error {
	// Match addStatus replaces the same source/target/kind/index. Reject
	// ambiguous writes before compilation, including the expansion of stat 5.
	for i, a := range c.Effects {
		for j, b := range c.Effects[:i] {
			if a.Kind != b.Kind || (a.Scope == "self" || a.Scope == "allies") != (b.Scope == "self" || b.Scope == "allies") {
				continue
			}
			if (a.ExcludeKeeper || b.ExcludeKeeper) && (c.keeperOnly(a.Scope) || c.keeperOnly(b.Scope)) {
				continue
			}
			if a.Stat != b.Stat && (a.Kind == "attribute" || a.Kind == "stat" && a.Stat != 5 && b.Stat != 5) {
				continue
			}
			return SkillValidationError(fmt.Sprintf("效果 %d 与 %d 的目标和效果重叠，请合并或更改范围。", j+1, i+1))
		}
	}
	if !live {
		return nil
	}
	if c.Contact.Chance == 0 {
		return SkillValidationError("试用或启用实战时，发动概率必须大于 0%。")
	}
	if !c.hasEffect() {
		return SkillValidationError("试用或启用实战至少需要一项有效效果，请检查数值和排除门将设置。")
	}
	return nil
}

func (c SkillConfig) hasEffect() bool {
	if c.Direct != 0 || c.Aim != 0 || c.Goal != 0 || c.Save != 0 || c.DirectSave != 0 ||
		c.Play.Safe || c.Play.Unstoppable || c.Play.Control != "" || c.Play.Aim+c.Play.Goal > 0 ||
		c.Control != nil && c.Control.Chance > 0 || c.Protection != nil && c.Protection.Injury+c.Protection.Down+c.Protection.Exit > 0 {
		return true
	}
	r, t := c.Contact, c.Transfer
	if r.Down+r.Injury+r.Exit > 0 && !(r.ExcludeKeeper && c.keeperOnly(r.Target)) {
		return true
	}
	if t.Percent > 0 && (t.ToKeeper || !c.keeperOnly(t.To)) && (t.FromKeeper || !c.keeperOnly(t.From)) {
		return true
	}
	return slices.ContainsFunc(c.Effects, func(e match.Effect) bool {
		return !(e.ExcludeKeeper && c.keeperOnly(e.Scope)) && (e.Kind != "stat" || e.Percent != 0)
	})
}

func (row SkillRow) validateEdit(in *SkillEdit) error {
	if row.Locked {
		return ErrProtected
	}
	if !in.Reset && !row.validConfig(in.Config) {
		if in.Config.Cooldown < row.MinCooldown {
			return SkillValidationError(fmt.Sprintf("此技能的冷却时间不能少于 %d 分钟。", row.MinCooldown/60))
		}
		if issue := in.Config.configError(); issue != "" {
			return issue
		}
		if row.Builtin && (row.ID == 1000249 || row.ID == 1000512) {
			return SkillValidationError("补射技能须选择射门，补射概率为 0～100%，独立冷却为 45～90 分钟。")
		}
		if in.Config.Rebound != (match.ReboundRule{}) {
			return SkillValidationError("此版本不支持补射，请移除补射配置。")
		}
		actions := map[string]string{"shot": "射门", "pass": "传球", "save": "扑救", "dribble": "突破", "intercept": "拦截", "mark": "无球盯防"}
		return SkillValidationError("此专属技能的触发动作固定为“" + actions[row.Edit.Config.Trigger] + "”，请改回该动作。")
	}
	// The original built-in editor did not send profile fields or a binding.
	legacy := row.Builtin && in.Binding == ""
	if !legacy && in.Binding != row.Edit.Binding {
		return ErrConflict
	}
	if !in.Reset {
		in.Skill = strings.TrimSpace(in.Skill)
		if legacy && in.Skill == "" {
			in.Skill = row.Skill
		}
		if !validSkillName(in.Skill) {
			return SkillValidationError("请填写技能名称（1～64 个字符，不能全是空格）。")
		}
		if row.Builtin {
			if !legacy && (!in.Enabled || in.SkillLevel != row.Edit.SkillLevel || in.SkillDescription != row.Edit.SkillDescription) {
				return SkillValidationError("内置技能不能停用或修改门槛、技能描述。")
			}
		} else if in.SkillLevel < 1 || in.SkillLevel > 9 {
			return SkillValidationError("请填写同版本卡门槛（1～9 的整数）。")
		} else if len(in.SkillDescription) > 65535 || !utf8.ValidString(in.SkillDescription) || strings.ContainsRune(in.SkillDescription, 0) {
			return SkillValidationError("技能描述不能超过 65535 字节或包含无效字符。")
		}
	}
	if in.Revision != row.Edit.Revision {
		return ErrConflict
	}
	if !row.Builtin && !in.Reset {
		return in.Config.validateCustom(in.Enabled)
	}
	return nil
}

func resolveSkill(v gameVersion, p playerProfile, o gameSkillOverride) (SkillRow, error) {
	cfg, builtin := defaultSkill(v, p)
	row := SkillRow{ID: v.ID, Name: v.Name, Skill: p.Skill, Source: p.SkillDescription, Builtin: builtin, Enabled: builtin, MinCooldown: 2700}
	level := 0
	if p.SkillLevel != nil {
		level = *p.SkillLevel
	}
	// Bind to the original profile, never to the editable display name. A
	// replaced skill must not inherit an override even at the same version ID.
	identity := fmt.Sprintf("%d:%d:%q:%q:%q:%d:%t", v.ID, v.PlayerID, v.Code, v.SourceID, p.Skill, level, builtin)
	if !builtin {
		identity += ":" + p.SkillDescription
		_, _, preview := boundSkillIdentity(v)
		row.Locked = !auditIdentity(v, nil) || preview != "" || japanCode(v.Code) || v.ID == drawCR
		trigger := map[string]string{"GK": "save", "DF": "intercept", "MF": "pass", "FW": "shot"}[v.Position]
		if trigger == "" {
			trigger = "shot"
		}
		cfg = SkillConfig{Trigger: trigger, Cooldown: 3000, Contact: match.LiveSkill{Chance: 10000, Target: "random", Count: 1, Duration: 180}}
	} else if japanCode(v.Code) {
		row.MinCooldown = 300
	}
	row.Edit = SkillEdit{Revision: o.Revision, Binding: digest(identity), SkillLevel: level, SkillDescription: p.SkillDescription}
	if len(o.Data) != 0 && !row.Locked {
		var saved storedSkillOverride
		if err := json.Unmarshal(o.Data, &saved); err != nil {
			return SkillRow{}, err
		}
		if saved.Binding == row.Edit.Binding || builtin && saved.Binding == "" {
			cfg, row.Custom = saved.SkillConfig, true
			if saved.Skill != "" {
				row.Skill = saved.Skill
			}
			if !builtin {
				row.Enabled = saved.Enabled
				row.Edit.SkillLevel, row.Edit.SkillDescription = saved.SkillLevel, saved.SkillDescription
			}
		}
	}
	if cfg.Effects == nil {
		cfg.Effects = match.EffectSet{}
	}
	row.Edit.Skill, row.Edit.Enabled, row.Edit.Config = row.Skill, row.Enabled, cfg
	if row.Enabled && (!row.validConfig(cfg) || row.Edit.SkillLevel < 1 || row.Edit.SkillLevel > 9) {
		return SkillRow{}, ErrInvalid
	}
	return row, nil
}

func currentSkill(tx *gorm.DB, v gameVersion, p playerProfile) (SkillRow, error) {
	var o gameSkillOverride
	if err := tx.Where("version_id = ?", v.ID).Limit(1).Find(&o).Error; err != nil {
		return SkillRow{}, err
	}
	return resolveSkill(v, p, o)
}

// The catalog form sends back the effective fields. Do not copy an override
// into its own source profile on an unrelated edit, or break reset/binding.
func prepareCatalogSkill(tx *gorm.DB, v gameVersion, fields *PlayerFields) error {
	var p gameVersionProfile
	if err := tx.First(&p, "version_id = ?", v.ID).Error; err != nil {
		return err
	}
	row, err := currentSkill(tx, v, p.profile())
	if err != nil {
		return err
	}
	level := p.SkillLevel
	if row.Custom && !row.Builtin {
		level = &row.Edit.SkillLevel
	}
	if fields.SkillChoice != nil || fields.Skill != row.Skill || !equalNullableLevel(fields.SkillLevel, level) {
		if row.Enabled || row.Locked {
			return ErrProtected
		}
		// Keep a revision even when the old skill had no saved config (A -> B -> A).
		if p.Skill != "" {
			return writeSkill(tx, row, SkillEdit{Revision: row.Edit.Revision, Reset: true})
		}
		return nil
	}
	fields.Skill, fields.SkillLevel = p.Skill, p.SkillLevel
	if row.Custom && !row.Builtin {
		description := fields.SkillDescription
		fields.SkillDescription = p.SkillDescription
		if description != row.Edit.SkillDescription {
			row.Edit.SkillDescription = description
			return writeSkill(tx, row, row.Edit)
		}
	}
	return nil
}

func skillRows(tx *gorm.DB, vs []gameVersion, profiles map[uint64]playerProfile) ([]SkillRow, error) {
	var stored []gameSkillOverride
	if len(vs) <= 7 {
		var ids []uint64
		for _, v := range vs {
			ids = append(ids, v.ID)
		}
		tx = tx.Where("version_id IN ?", ids)
	}
	if err := tx.Find(&stored).Error; err != nil {
		return nil, err
	}
	overrides := map[uint64]gameSkillOverride{}
	for _, o := range stored {
		overrides[o.VersionID] = o
	}
	rows := []SkillRow{}
	for _, v := range vs {
		p := profiles[v.ID]
		if strings.TrimSpace(p.Skill) == "" {
			continue
		}
		row, err := resolveSkill(v, p, overrides[v.ID])
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *Service) Skills() ([]SkillRow, error) {
	var rows []SkillRow
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var vs []gameVersion
		if err := activeCatalogVersions(tx).Order("v.id").Scan(&vs).Error; err != nil {
			return err
		}
		profiles, err := loadCatalogProfiles(tx)
		if err != nil {
			return err
		}
		rows, err = skillRows(tx, vs, profiles)
		return err
	})
	return rows, publicError(err)
}

func (s *Service) SaveSkill(id uint64, in SkillEdit) error {
	if !safeCatalogID(id) {
		return ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		v, err := lockCatalogVersion(tx, id)
		if err != nil {
			return err
		}
		var p gameVersionProfile
		if err := tx.First(&p, "version_id = ?", id).Error; err != nil {
			return catalogNotFound(err)
		}
		if strings.TrimSpace(p.Skill) == "" {
			return ErrConflict
		}
		row, err := currentSkill(tx, v, p.profile())
		if err != nil {
			return err
		}
		if err := row.validateEdit(&in); err != nil {
			return err
		}
		return writeSkill(tx, row, in)
	})
	if _, ok := err.(SkillValidationError); ok {
		return err
	}
	return publicError(err)
}

func writeSkill(tx *gorm.DB, row SkillRow, in SkillEdit) error {
	id := row.ID
	next := gameSkillOverride{VersionID: id, Revision: in.Revision + 1}
	if !in.Reset {
		saved := storedSkillOverride{Binding: row.Edit.Binding, Skill: in.Skill, SkillConfig: in.Config}
		if !row.Builtin {
			saved.Enabled, saved.SkillLevel, saved.SkillDescription = in.Enabled, in.SkillLevel, in.SkillDescription
		}
		data, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		next.Data = data
	}
	var op *gorm.DB
	if in.Revision == 0 {
		op = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&next)
	} else {
		op = tx.Model(&gameSkillOverride{}).Where("version_id = ? AND revision = ?", id, in.Revision).Updates(map[string]any{"data": next.Data, "revision": next.Revision})
	}
	if op.Error != nil {
		return op.Error
	}
	if op.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}

func (x *Snapshot) loadSkills(tx *gorm.DB, profiles map[uint64]playerProfile) error {
	rows, err := skillRows(tx, x.Versions, profiles)
	if err != nil {
		return err
	}
	x.live = map[uint64]match.SkillRule{}
	for _, row := range rows {
		profile := x.VersionProfiles[row.ID]
		profile.Skill = row.Skill
		if row.Custom && !row.Builtin {
			profile.SkillLevel, profile.SkillDescription = &row.Edit.SkillLevel, row.Edit.SkillDescription
		}
		if row.Enabled {
			x.live[row.ID] = row.Edit.Config.compileRule(row.ID, row.Builtin)
			if !row.Builtin {
				profile.SkillRule = x.live[row.ID]
			}
			profile.LiveDescription = row.Edit.Config.description() + specialDescription(x.live[row.ID].Special)
			profile.SkillStatus = "implemented"
		}
		x.VersionProfiles[row.ID] = profile
	}
	for i := range x.Players {
		p := &x.Players[i]
		profile := x.VersionProfiles[p.VersionID]
		p.Skill, p.SkillDescription, p.SkillLevel = profile.Skill, profile.SkillDescription, profile.SkillLevel
		p.SkillStatus, p.SkillActive = profile.SkillStatus, false
		if rule, ok := x.live[p.VersionID]; ok {
			p.SkillRule = rule
			for _, card := range x.Cards {
				if card.PlayerID != nil && *card.PlayerID == p.ID && card.VersionID == p.VersionID && p.SkillLevel != nil && *p.SkillLevel > 0 && card.Level >= *p.SkillLevel {
					p.SkillActive = true
					break
				}
			}
		}
	}
	return nil
}
