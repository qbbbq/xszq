package game

import (
	"football/internal/attributes"
	"gorm.io/gorm"
)

type FormationAttributes struct {
	BaseAttributes  attributes.Values `json:"base_attributes"`
	FinalAttributes attributes.Values `json:"final_attributes"`
}

type FormationSlotPreview struct {
	*FormationAttributes
	SlotID           int    `json:"slot_id"`
	Label            string `json:"label"`
	Zone             string `json:"zone"`
	BaseStats        [5]int `json:"base_stats"`
	BonusPercent     [5]int `json:"bonus_percent"`
	ReductionPercent [5]int `json:"reduction_percent"`
	FinalStats       [5]int `json:"final_stats"`
}

// Supply position-adjusted values. Never apply the same bonus to the summary.
func (p *FormationSlotPreview) applyAttributes(base attributes.Values) {
	p.FormationAttributes = &FormationAttributes{}
	p.BaseAttributes, p.BaseStats = base, base.Summary()
	for i, group := range attributeGroups(&base) {
		for _, v := range group {
			*v = formationAttribute(*v, p.BonusPercent[i], p.ReductionPercent[i])
		}
	}
	p.FinalAttributes, p.FinalStats = base, base.Summary()
}

type FormationSidePreview struct {
	Formation    Formation              `json:"formation"`
	Slots        []FormationSlotPreview `json:"slots"`
	MatchedRules []FormationCounter     `json:"matched_rules"`
}
type FormationPreview struct {
	Left  FormationSidePreview `json:"left"`
	Right FormationSidePreview `json:"right"`
}

func previewFormationSide(own, opponent Formation, base [5]int) FormationSidePreview {
	var stats [7][5]int
	for i := range stats {
		stats[i] = base
	}
	return calculateFormationSide(own, opponent, stats)
}

// Pure, account-independent rule preview. This deliberately does not call match.
func (s *Service) PreviewFormations(leftID, rightID uint64, base []int) (FormationPreview, error) {
	var result FormationPreview
	if !safeCatalogID(leftID) || !safeCatalogID(rightID) || len(base) != 5 {
		return result, formationError(ErrInvalid, "请选择两个阵型，示例五维必须恰好有五项")
	}
	for _, value := range base {
		if value < 0 || value > 9999 {
			return result, formationError(ErrInvalid, "示例五维必须为 0～9999 的整数")
		}
	}
	return s.PreviewFormationAttributes(leftID, rightID, attributes.Uniform([5]int(base)))
}

func (s *Service) PreviewFormationAttributes(leftID, rightID uint64, base attributes.Values) (FormationPreview, error) {
	var result FormationPreview
	if !safeCatalogID(leftID) || !safeCatalogID(rightID) || !validAttributes(base) {
		return result, ErrInvalid
	}
	var values [7]attributes.Values
	for i := range values {
		values[i] = base
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		left, err := loadFormation(tx, leftID)
		if err != nil {
			return err
		}
		right, err := loadFormation(tx, rightID)
		if err != nil {
			return err
		}
		result.Left = formationAttributeSide(left, right, values)
		result.Right = formationAttributeSide(right, left, values)
		return nil
	})
	return result, formationStoreError(err)
}
