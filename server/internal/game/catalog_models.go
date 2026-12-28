package game

import "football/internal/attributes"

type gameVersionProfile struct {
	VersionID        uint64   `gorm:"primaryKey;autoIncrement:false"`
	Positions        []string `gorm:"serializer:json;type:text;not null"`
	Rating           int      `gorm:"not null"`
	Level            *int
	Country          string `gorm:"size:64;not null"`
	Club             string `gorm:"size:64;not null"`
	BaseStats        [5]int `gorm:"serializer:json;type:text;not null"`
	Skill            string `gorm:"size:64;not null"`
	SkillLevel       *int
	Birthday         string `gorm:"size:32;not null"`
	BirthdayNote     string `gorm:"type:text;not null"`
	Bio              string `gorm:"type:text;not null"`
	PortraitFile     string `gorm:"size:255;not null"`
	PortraitDefault  bool   `gorm:"not null"`
	SkillDescription string `gorm:"type:text;not null"`
}

func (p gameVersionProfile) profile() playerProfile {
	return playerProfile{Positions: p.Positions, Rating: p.Rating, Level: p.Level, Country: p.Country, Club: p.Club, BaseStats: p.BaseStats, Skill: p.Skill, SkillLevel: p.SkillLevel,
		Birthday: p.Birthday, BirthdayNote: p.BirthdayNote, Bio: p.Bio, PortraitFile: p.PortraitFile, PortraitDefault: p.PortraitDefault, SkillDescription: p.SkillDescription}
}

type PlayerFields struct {
	SkillChoice      *SkillChoice       `json:"skill_choice,omitempty"`
	SkillOperator    string             `json:"-"`
	BaseAttributes   *attributes.Values `json:"base_attributes,omitempty"`
	Name             string             `json:"name"`
	Quality          int                `json:"quality"`
	Positions        []string           `json:"positions"`
	Rating           int                `json:"rating"`
	Level            *int               `json:"level"`
	Country          string             `json:"country"`
	Club             string             `json:"club"`
	KeepPortrait     bool               `json:"-"`
	PreserveClub     bool               `json:"-"`
	BaseStats        []int              `json:"base_stats"`
	Skill            string             `json:"skill"`
	SkillLevel       *int               `json:"skill_level"`
	Birthday         string             `json:"birthday"`
	BirthdayNote     string             `json:"birthday_note"`
	Bio              string             `json:"bio"`
	PortraitFile     string             `json:"portrait_file"`
	PortraitDefault  bool               `json:"portrait_default"`
	PortraitChange   *PortraitChange    `json:"portrait_change,omitempty"`
	SkillDescription string             `json:"skill_description"`
}

type CreatePlayerInput struct {
	ID       uint64 `json:"id"`
	PlayerID uint64 `json:"player_id"`
	Code     string `json:"code"`
	PlayerFields
}

type CatalogPlayer struct {
	PortraitPair    *PortraitPair `json:"portrait_pair,omitempty"`
	AttributeSource string        `json:"attribute_source"`
	CreatePlayerInput
	SourceID             string   `json:"source_id"`
	SkillStatus          string   `json:"skill_status"`
	PreviewKey           string   `json:"preview_key"`
	LegacyPosition       string   `json:"legacy_position"`
	PositionNames        []string `json:"position_names"`
	PositionAbbreviation string   `json:"position_abbreviation"`
	Deletable            bool     `json:"deletable"`
	DeleteReason         string   `json:"delete_reason"`
}

type CatalogQuery struct {
	MissingPortrait bool
	Country         string
	PlayerType      string
	Keyword         string
	Quality         int
	Position        string
	Page            int
	PageSize        int
}

type CatalogPage struct {
	Items    []CatalogPlayer `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}
