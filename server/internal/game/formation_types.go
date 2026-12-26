package game

type FormationSlot struct {
	SlotID           int      `json:"slot_id"`
	Zone             string   `json:"zone"`
	Place            string   `json:"place"`
	AllowedPositions []string `json:"allowed_positions"`
}
type FormationBonus struct {
	Scope   string `json:"scope"`
	Stat    string `json:"stat"`
	Percent int    `json:"percent"`
}
type FormationCounter struct {
	TargetFormationID uint64 `json:"target_formation_id"`
	Scope             string `json:"scope"`
	Stat              string `json:"stat"`
	Percent           int    `json:"percent"`
}
type FormationInput struct {
	Enabled     bool               `json:"enabled"`
	Description string             `json:"description"`
	Slots       []FormationSlot    `json:"slots"`
	Bonuses     []FormationBonus   `json:"bonuses"`
	Counters    []FormationCounter `json:"counters"`
}
type FormationReference struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}
type Formation struct {
	ID            uint64 `json:"id"`
	Name          string `json:"name"`
	FrontCount    int    `json:"front_count"`
	MidfieldCount int    `json:"midfield_count"`
	BackCount     int    `json:"back_count"`
	FormationInput
	ReferencedBy []FormationReference `json:"referenced_by"`
}
type FormationOption struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}
type FormationQuery struct {
	Keyword        string
	Enabled        *bool
	Page, PageSize int
}
type FormationPage struct {
	Items    []Formation `json:"items"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

// No player/account foreign keys: these are public templates, not saved lineups.
type gameFormation struct {
	ID          uint64
	Name        string `gorm:"size:64;not null;uniqueIndex"`
	Shape       string `gorm:"size:16;not null"`
	Enabled     bool   `gorm:"not null"`
	Description string `gorm:"type:text;not null"`
}
type gameFormationSlot struct {
	FormationID uint64 `gorm:"primaryKey;autoIncrement:false"`
	SlotID      int    `gorm:"primaryKey;autoIncrement:false"`
	Zone        string `gorm:"size:16;not null"`
	Place       string `gorm:"size:16;not null;default:''"`
	// Old tables require a non-null label; only the upgrade reads Y.
	Label            string `gorm:"size:32;not null"`
	Y                int
	AllowedPositions []string `gorm:"serializer:json;type:text;not null"`
}
type gameFormationBonus struct {
	FormationID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Scope       string `gorm:"primaryKey;size:16"`
	Stat        string `gorm:"primaryKey;size:16"`
	Percent     int
}
type gameFormationCounter struct {
	FormationID       uint64 `gorm:"primaryKey;autoIncrement:false"`
	TargetFormationID uint64 `gorm:"primaryKey;autoIncrement:false;index"`
	Scope             string `gorm:"primaryKey;size:16"`
	Stat              string `gorm:"primaryKey;size:16"`
	Percent           int
}
type gameFormationSequence struct {
	Key      string `gorm:"primaryKey;size:32"`
	Sequence uint64 `gorm:"not null"`
}
