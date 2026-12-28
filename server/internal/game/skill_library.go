package game

import (
	"encoding/json"
	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Standalone studio documents use a disjoint, server-only namespace of the
// existing animation store. No player can have these IDs (even a future one).
// History holds one editable blueprint here, never a published animation.
// The web API receives the low 52 bits only, scoped by source=library.
const blueprintBase uint64 = 1 << 53

type SkillBlueprint struct {
	ID     uint64         `json:"id"`
	Edit   SkillEdit      `json:"edit"`
	Plan   *AnimationPlan `json:"plan,omitempty" optional:"true"`
	Prompt string         `json:"prompt" optional:"true"`
}
type SkillChoice struct {
	Source   string `json:"source"`
	ID       uint64 `json:"id"`
	Revision int    `json:"revision"`
	Binding  string `json:"binding"`
}
type SkillOption struct {
	Choice      SkillChoice `json:"choice"`
	Skill       string      `json:"skill"`
	Player      string      `json:"player"`
	Trigger     string      `json:"trigger"`
	Level       int         `json:"level"`
	Description string      `json:"description"`
}

func blueprintID(name string) uint64 {
	n, _ := strconv.ParseUint(digest(strings.ToLower(strings.TrimSpace(name)))[:13], 16, 64)
	return n + 1
}
func baseSweep() SkillBlueprint {
	id := blueprintID("横扫")
	p := SweepPlan(id)
	return SkillBlueprint{ID: id, Plan: &p, Edit: SkillEdit{Skill: "横扫", SkillLevel: 1, SkillDescription: "拦截时发出横贯全场的刀光。仅持球人可能倒地或受伤翻滚。", Config: SkillConfig{Trigger: "intercept", Cooldown: 3000, Contact: match.LiveSkill{Chance: 10000, Target: "opponent", Count: 1, Duration: 4, AllowMiss: true, Exclusive: true, Injury: 2000, Down: 4000, InjuryRollSeconds: 3, Loss: 5}, Effects: match.EffectSet{}}}}
}
func decodeBlueprint(row skillAnimation) (SkillBlueprint, error) {
	var b SkillBlueprint
	if row.Published != "" || json.Unmarshal([]byte(row.History), &b) != nil || b.ID+blueprintBase != row.ID || b.ID != blueprintID(b.Edit.Skill) || b.Edit.Revision < 1 || uint64(b.Edit.Revision) != row.Revision || b.Edit.Enabled || b.Edit.Reset {
		return b, errInternal
	}
	return b, nil
}
func (s *Service) SkillLibrary() ([]SkillBlueprint, error) {
	var rows []skillAnimation
	if err := s.db.Where("id >= ?", blueprintBase).Order("id").Find(&rows).Error; err != nil {
		return nil, publicError(err)
	}
	out := []SkillBlueprint{}
	def := baseSweep()
	found := false
	for _, row := range rows {
		b, err := decodeBlueprint(row)
		if err != nil {
			return nil, err
		}
		found = found || def.ID == b.ID
		out = append(out, b)
	}
	if !found {
		out = append(out, def)
	}
	return out, nil
}
func loadBlueprint(tx *gorm.DB, name string) (SkillBlueprint, error) {
	var row skillAnimation
	id := blueprintID(name)
	if err := tx.Where("id = ?", blueprintBase+id).Limit(1).Find(&row).Error; err != nil {
		return SkillBlueprint{}, err
	}
	if row.ID != 0 {
		return decodeBlueprint(row)
	}
	if name == "横扫" {
		return baseSweep(), nil
	}
	return SkillBlueprint{}, ErrNotFound
}
func saveBlueprint(tx *gorm.DB, b SkillBlueprint) (SkillBlueprint, error) {
	e := &b.Edit
	e.Skill = strings.TrimSpace(e.Skill)
	id := blueprintID(e.Skill)
	if e.Revision < 0 || e.Revision >= 2147483647 || e.Reset || e.Enabled || e.Binding != "" || strings.IndexFunc(e.Skill, unicode.IsControl) >= 0 || utf8.RuneCountInString(b.Prompt) > 800 {
		return b, ErrInvalid
	}
	if b.ID == 0 {
		if e.Revision != 0 || e.Skill == "横扫" {
			return b, ErrConflict
		}
	} else if b.ID != id || (e.Revision == 0 && e.Skill != "横扫") {
		return b, ErrConflict
	}
	if e.Revision > 0 {
		old, err := loadBlueprint(tx, e.Skill)
		if err != nil {
			return b, err
		}
		if !strings.EqualFold(old.Edit.Skill, e.Skill) || old.Edit.Revision != e.Revision {
			return b, ErrConflict
		}
	}
	b.ID = id
	row := SkillRow{ID: id, Edit: *e, MinCooldown: 2700}
	if err := row.validateEdit(e); err != nil {
		return b, err
	}
	if b.Plan != nil {
		p := *b.Plan
		p.Name = e.Skill
		p.SkillID = id
		b.Plan = &p
		row.Enabled = true
		if !animationPlayable(row, p) {
			return b, SkillValidationError("动画与触发动作或目标不一致，请调整后再保存。")
		}
	} else if b.Prompt != "" {
		return b, ErrInvalid
	}
	prev := e.Revision
	e.Revision++
	raw, err := json.Marshal(b)
	if err != nil || len(raw) > 196608 {
		return b, ErrInvalid
	}
	doc := skillAnimation{ID: blueprintBase + id, Revision: uint64(e.Revision), History: string(raw)}
	var op *gorm.DB
	if prev == 0 {
		op = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&doc)
	} else {
		op = tx.Model(&skillAnimation{}).Where("id = ? AND revision = ? AND published = ?", doc.ID, prev, "").Select("Revision", "History").Updates(&doc)
	}
	if op.Error != nil {
		return b, op.Error
	}
	if op.RowsAffected != 1 {
		return b, ErrConflict
	}
	return b, nil
}
func (s *Service) SaveBlueprint(in SkillBlueprint) (SkillBlueprint, error) {
	var out SkillBlueprint
	err := s.db.Transaction(func(tx *gorm.DB) error { var err error; out, err = saveBlueprint(tx, in); return err })
	if _, ok := err.(SkillValidationError); ok {
		return out, err
	}
	return out, catalogWriteError(err)
}
func (s *Service) PlayerSkillOptions() ([]SkillOption, error) {
	lib, err := s.SkillLibrary()
	if err != nil {
		return nil, err
	}
	rows, err := s.Skills()
	if err != nil {
		return nil, err
	}
	options := []SkillOption{}
	add := func(source string, id uint64, who string, e SkillEdit) {
		options = append(options, SkillOption{Choice: SkillChoice{source, id, e.Revision, e.Binding}, Skill: e.Skill, Player: who, Trigger: e.Config.Trigger, Level: e.SkillLevel, Description: e.SkillDescription})
	}
	for _, b := range lib {
		add("library", b.ID, "", b.Edit)
	}
	for _, v := range rows {
		if v.Locked || v.Edit.SkillLevel < 1 || v.Edit.SkillLevel > 9 {
			continue
		}
		add("player", v.ID, v.Name, v.Edit)
	}
	return options, nil
}

// Saving a player never activates an ability. A pick copies a snapshot, not a
// mutable cross-player link. New templates, profiles and drafts commit together.
func applySkillChoice(tx *gorm.DB, v gameVersion, p gameVersionProfile, f PlayerFields) error {
	pick := f.SkillChoice
	if pick == nil {
		return nil
	}
	if p.Skill == "" || p.SkillLevel == nil {
		return ErrInvalid
	}
	dest, err := currentSkill(tx, v, p.profile())
	if err != nil {
		return err
	}
	if dest.Builtin || dest.Enabled || dest.Locked {
		return ErrProtected
	}
	// A replacement with no artwork must not reactivate the prior published
	// animation if its name happens to match. Preserve history for review.
	svc := New(tx, false)
	book, err := svc.AnimationBook(v.ID)
	if err != nil {
		return err
	}
	if book.Published != nil {
		book, err = svc.EditAnimation(v.ID, book.Revision, 0, "withdraw", f.SkillOperator, "", AnimationPlan{})
		if err != nil {
			return err
		}
	}
	var src SkillEdit
	var plan *AnimationPlan
	var prompt string
	switch pick.Source {
	case "new":
		if pick.ID != 0 || pick.Binding != "" || pick.Revision != 0 {
			return ErrInvalid
		}
		rows, err := svc.Skills()
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID != v.ID && !row.Locked && strings.EqualFold(strings.TrimSpace(row.Edit.Skill), p.Skill) {
				return ErrConflict
			}
		}
		e := dest.Edit
		e.Binding = ""
		e.Revision = 0
		e.Skill = p.Skill
		e.SkillLevel = *p.SkillLevel
		e.SkillDescription = p.SkillDescription
		_, err = saveBlueprint(tx, SkillBlueprint{Edit: e})
		return err
	case "library":
		draft, e := loadBlueprint(tx, p.Skill)
		if e != nil {
			return e
		}
		if draft.ID != pick.ID {
			return ErrConflict
		}
		src, plan, prompt = draft.Edit, draft.Plan, draft.Prompt
	case "player":
		if !safeCatalogID(pick.ID) || pick.ID == v.ID {
			return ErrInvalid
		}
		s := New(tx, false)
		source, e := s.AnimationSkill(pick.ID)
		if e != nil {
			return e
		}
		if source.Locked {
			return ErrProtected
		}
		src = source.Edit
		// Special version-only logic and rebound rules are never cloned.
		src.Config.Rebound = match.ReboundRule{}
		src.Config.Cooldown = max(2700, src.Config.Cooldown)
		book, e := s.AnimationBook(pick.ID)
		if e != nil {
			return e
		}
		if book.Published != nil && animationPlayable(source, book.Published.Plan) {
			plan = &book.Published.Plan
		}
	default:
		return ErrInvalid
	}
	if src.Skill != p.Skill || src.Binding != pick.Binding || src.Revision != pick.Revision {
		return ErrConflict
	}
	edit := dest.Edit
	edit.Skill = p.Skill
	edit.Config = src.Config
	edit.Enabled = false
	edit.SkillLevel = *p.SkillLevel
	edit.SkillDescription = p.SkillDescription
	if err = dest.validateEdit(&edit); err != nil {
		return ErrInvalid
	}
	if err = writeSkill(tx, dest, edit); err != nil {
		return err
	}
	if plan == nil {
		return nil
	}
	rebound := *plan
	rebound.SkillID = v.ID
	rebound.Name = edit.Skill
	_, err = svc.EditAnimation(v.ID, book.Revision, 0, "save", f.SkillOperator, prompt, rebound)
	return err
}
func SweepPlan(id uint64) AnimationPlan {
	return AnimationPlan{Version: 1, SkillID: id, Name: "横扫", Trigger: "intercept",
		Scenes: []AnimationScene{
			{Kind: "approach", MS: 620, Power: 3, Color: "#62E8FF"},
			{Kind: "sweep", MS: 1800, Power: 5, Color: "#62E8FF"},
			{Kind: "return", MS: 420, Power: 3, Color: "#62E8FF"},
		},
		// The shared schema requires three styles. Exit is unused by sweep.
		Outcomes: &AnimationOutcomes{
			Down:   AnimationEnding{MS: 1200, Power: 4, Color: "#FFCE54"},
			Injury: AnimationEnding{MS: 2100, Power: 5, Color: "#FF985C"},
			Exit:   AnimationEnding{MS: 6100, Power: 3, Color: "#F6D3AB"},
		},
	}
}
