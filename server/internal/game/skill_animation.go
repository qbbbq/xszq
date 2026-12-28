package game

import (
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Animation data is presentation-only. No scripts, URLs, probabilities or match state.
// Only bounded drawing data crosses the wire, never code, SVG, paths or URLs.
type BallPart struct {
	Shape string `json:"shape"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Angle int    `json:"angle"`
	Color string `json:"color"`
}
type BallForm struct {
	Shape string     `json:"shape"`
	Size  int        `json:"size"`
	Spin  int        `json:"spin"`
	Arc   int        `json:"arc"`
	Parts []BallPart `json:"parts,omitempty" optional:"true"`
}

func (b *BallForm) Valid() bool {
	if b == nil || b.Size < 30 || b.Size > 116 || b.Spin < -2 || b.Spin > 2 || b.Arc < 0 || b.Arc > 100 {
		return false
	}
	switch b.Shape {
	case "potato", "watermelon", "star", "meteor":
		return len(b.Parts) == 0
	case "custom":
		if len(b.Parts) < 2 || len(b.Parts) > 16 {
			return false
		}
		for _, p := range b.Parts {
			switch p.Shape {
			case "oval", "box", "triangle", "star", "diamond":
			default:
				return false
			}
			if p.X < -100 || p.X > 100 || p.Y < -100 || p.Y > 100 || p.W < 2 || p.W > 200 || p.H < 2 || p.H > 200 || p.Angle < -180 || p.Angle > 180 || !animationColor.MatchString(p.Color) {
				return false
			}
		}
		return true
	}
	return false
}

type AnimationScene struct {
	Form  *BallForm `json:"form,omitempty" optional:"true"`
	Kind  string    `json:"kind"`
	MS    int       `json:"ms"`
	Color string    `json:"color"`
	Power int       `json:"power"`
	Text  string    `json:"text"`
}

// A result adds one presentation-only ending. The match report, not an AI
// response or client RNG, selects which of these three fixed actions to use.
type AnimationEnding struct {
	MS    int    `json:"ms"`
	Color string `json:"color"`
	Power int    `json:"power"`
	Text  string `json:"text"`
}

type AnimationOutcomes struct {
	Down   AnimationEnding `json:"down"`
	Injury AnimationEnding `json:"injury"`
	Exit   AnimationEnding `json:"exit"`
}

func (o *AnimationOutcomes) Valid() bool {
	if o == nil {
		return true
	}
	for _, end := range [...]AnimationEnding{o.Down, o.Injury, o.Exit} {
		if end.MS < 1000 || end.MS > 7000 || end.Power < 1 || end.Power > 5 || !animationColor.MatchString(end.Color) || utf8.RuneCountInString(end.Text) > 24 || strings.IndexFunc(end.Text, unicode.IsControl) >= 0 {
			return false
		}
	}
	return true
}

type AnimationPlan struct {
	Outcomes *AnimationOutcomes `json:"outcomes,omitempty" optional:"true"`
	Version  int                `json:"version"`
	SkillID  uint64             `json:"skill_id"`
	Name     string             `json:"name"`
	Trigger  string             `json:"trigger"`
	Scenes   []AnimationScene   `json:"scenes"`
}
type AnimationDraft struct {
	Number   uint64        `json:"number"`
	Prompt   string        `json:"prompt"`
	Operator string        `json:"operator"`
	Created  int64         `json:"created"`
	Plan     AnimationPlan `json:"plan"`
}
type AnimationBook struct {
	Revision  uint64           `json:"revision"`
	History   []AnimationDraft `json:"history"`
	Published *AnimationDraft  `json:"published"`
}
type skillAnimation struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement:false"`
	Revision  uint64
	History   string `gorm:"type:longtext"`
	Published string `gorm:"type:text"`
}

var animationColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (p AnimationPlan) Valid() bool {
	if p.Version != 1 || !safeCatalogID(p.SkillID) || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 64 || strings.IndexFunc(p.Name, unicode.IsControl) >= 0 || len(p.Scenes) < 3 || len(p.Scenes) > 8 {
		return false
	}
	switch p.Trigger {
	case "shot", "save", "intercept", "pass", "dribble", "mark":
	default:
		return false
	}
	total := 0
	sweep, wreath, morph := false, false, false
	for i, f := range p.Scenes {
		if f.Kind != "morph" && f.Form != nil {
			return false
		}
		if f.MS < 300 || f.MS > 2500 || f.Power < 1 || f.Power > 5 || !animationColor.MatchString(f.Color) || utf8.RuneCountInString(f.Text) > 24 || strings.IndexFunc(f.Text, unicode.IsControl) >= 0 {
			return false
		}
		switch {
		case i == 0:
			if f.Kind != "approach" {
				return false
			}
		case i == len(p.Scenes)-1:
			if f.Kind != "return" {
				return false
			}
		default:
			switch f.Kind {
			case "morph":
				if p.Trigger != "shot" || morph || !f.Form.Valid() {
					return false
				}
				morph = true
			case "sweep":
				if p.Trigger != "intercept" || sweep {
					return false
				}
				sweep = true
			case "wreath":
				wreath = true
			case "focus", "aura", "lightning", "impact", "shockwave", "wolf", "wind", "fire":
			default:
				return false
			}
		}
		total += f.MS
	}
	return !((sweep || morph) && wreath) && total <= 10000 && p.Outcomes.Valid()
}

func (p AnimationPlan) HasSweep() bool {
	for _, f := range p.Scenes {
		if f.Kind == "sweep" {
			return true
		}
	}
	return false
}
func (s *Service) AnimationSkill(id uint64) (SkillRow, error) {
	if !safeCatalogID(id) {
		return SkillRow{}, ErrInvalid
	}
	var v gameVersion
	if err := activeCatalogVersions(s.db).Where("v.id = ?", id).Scan(&v).Error; err != nil {
		return SkillRow{}, err
	}
	if v.ID == 0 {
		return SkillRow{}, ErrInvalid
	}
	var profile gameVersionProfile
	if err := s.db.First(&profile, "version_id = ?", id).Error; err != nil {
		return SkillRow{}, catalogNotFound(err)
	}
	if strings.TrimSpace(profile.Skill) == "" {
		return SkillRow{}, ErrInvalid
	}
	return currentSkill(s.db, v, profile.profile())
}
func (s *Service) AnimationBook(id uint64) (AnimationBook, error) {
	b := AnimationBook{History: []AnimationDraft{}}
	if !safeCatalogID(id) {
		return b, ErrInvalid
	}
	var row skillAnimation
	if err := s.db.Where("id = ?", id).Find(&row).Error; err != nil {
		return b, err
	}
	b.Revision = row.Revision
	if row.History != "" {
		if err := json.Unmarshal([]byte(row.History), &b.History); err != nil {
			return b, err
		}
	}
	if row.Published != "" {
		if err := json.Unmarshal([]byte(row.Published), &b.Published); err != nil {
			return b, err
		}
	}
	return b, nil
}
func animationMatches(row SkillRow, p AnimationPlan) bool {
	return p.Valid() && row.ID == p.SkillID && p.Name == row.Edit.Skill && p.Trigger == row.Edit.Config.Trigger
}

// An animation never changes match effects. Don't attach a carrier-only
// cut-in to a random-target, stackable or forced-exit rule, even after edits.
func animationPlayable(row SkillRow, p AnimationPlan) bool {
	if !row.Enabled || !animationMatches(row, p) {
		return false
	}
	if !p.HasSweep() {
		return true
	}
	r := row.Edit.Config.Contact
	return r.Exit == 0 && (r.Injury+r.Down == 0 || (r.Exclusive && r.Target == "opponent" && r.Count == 1))
}

// Compare-and-swap prevents an old browser tab from publishing over a newer edit.
func (s *Service) EditAnimation(id, revision, number uint64, action, operator, prompt string, plan AnimationPlan) (AnimationBook, error) {
	b, err := s.AnimationBook(id)
	if err != nil {
		return b, err
	}
	if b.Revision != revision {
		return b, ErrConflict
	}
	b.Revision++
	if action == "withdraw" {
		if b.Published == nil {
			return b, ErrInvalid
		}
		b.Published = nil
	} else {
		skill, err := s.AnimationSkill(id)
		if err != nil {
			return b, err
		}
		switch action {
		case "save":
			if !animationMatches(skill, plan) || utf8.RuneCountInString(prompt) > 800 {
				return b, ErrInvalid
			}
			b.History = append([]AnimationDraft{{Number: b.Revision, Prompt: prompt, Operator: operator, Created: time.Now().Unix(), Plan: plan}}, b.History...)
			if len(b.History) > 20 {
				b.History = b.History[:20]
			}
		case "publish":
			var pick *AnimationDraft
			for i := range b.History {
				if b.History[i].Number == number {
					pick = &b.History[i]
					break
				}
			}
			if pick == nil || !animationPlayable(skill, pick.Plan) {
				return b, ErrInvalid
			}
			b.Published = pick
		default:
			return b, ErrInvalid
		}
	}
	history, err := json.Marshal(b.History)
	if err != nil {
		return b, err
	}
	row := skillAnimation{ID: id, Revision: b.Revision, History: string(history)}
	if b.Published != nil {
		live, err := json.Marshal(b.Published)
		if err != nil {
			return b, err
		}
		row.Published = string(live)
	}
	var result *gorm.DB
	if revision == 0 {
		result = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	} else {
		result = s.db.Model(&skillAnimation{}).Where("id = ? AND revision = ?", id, revision).Select("Revision", "History", "Published").Updates(&row)
	}
	if result.Error != nil {
		return b, result.Error
	}
	if result.RowsAffected != 1 {
		return b, ErrConflict
	}
	return b, nil
}
func (s *Service) LiveAnimations() ([]AnimationPlan, error) {
	out := []AnimationPlan{}
	var rows []skillAnimation
	if err := s.db.Select("id", "published").Where("id < ? AND published <> ?", blueprintBase, "").Order("id").Find(&rows).Error; err != nil || len(rows) == 0 {
		return out, err
	}
	skills, err := s.Skills()
	if err != nil {
		return out, err
	}
	enabled := map[uint64]SkillRow{}
	for _, skill := range skills {
		if skill.Enabled {
			enabled[skill.ID] = skill
		}
	}
	for _, row := range rows {
		var d AnimationDraft
		if json.Unmarshal([]byte(row.Published), &d) == nil && animationPlayable(enabled[row.ID], d.Plan) {
			out = append(out, d.Plan)
		}
	}
	return out, nil
}
