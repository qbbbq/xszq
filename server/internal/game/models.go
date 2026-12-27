package game

import (
	"football/internal/attributes"
	"football/internal/cards"
	"football/internal/match"

	"gorm.io/gorm"
)

type gameAccount struct {
	StarterRevision int `gorm:"not null;default:0" json:"-"`
	ID              uint64
	IsBot           bool   `gorm:"not null;default:false" json:"-"`
	AvatarSeed      int32  `gorm:"not null;default:0" json:"-"`
	Username        string `gorm:"size:64;not null;uniqueIndex"`
	PasswordHash    string `gorm:"size:60;not null"`
	Manager         string `gorm:"size:64;not null"`
	Club            string `gorm:"size:64;not null"`
	Coins           int64  `gorm:"not null"`
	Vouchers        int64  `gorm:"not null;default:0"`
	Films           int    `gorm:"not null"`
}

const (
	WalletCurrencyCoins    = "coins"
	WalletCurrencyVouchers = "vouchers"

	WalletSourceOpening       = "opening"
	WalletSourceDismantle     = "dismantle"
	WalletSourceCardMax       = "card_max"
	WalletSourceAdminGrant    = "admin_grant"
	WalletSourceAdminDeduct   = "admin_deduct"
	WalletSourceFriendlyExtra = "friendly_extra"

	walletMaxAmount  int64 = 1_000_000_000
	walletMaxBalance int64 = 9_999_999_999
)

type gameWalletEntry struct {
	ID           uint64 `gorm:"primaryKey;autoIncrement"`
	OwnerID      uint64 `gorm:"not null;index:idx_wallet_owner_currency,priority:1"`
	Currency     string `gorm:"size:8;not null;index:idx_wallet_owner_currency,priority:2"`
	Delta        int64  `gorm:"not null"`
	BalanceAfter int64  `gorm:"not null"`
	Source       string `gorm:"size:24;not null"`
	Reason       string `gorm:"size:100;not null"`
	Operator     string `gorm:"size:64;not null;default:''"`
	CreatedAt    int64  `gorm:"not null;autoCreateTime:false"`
	// Stored values are "idem:" + original key (at most 133 bytes). The ASCII prefix
	// prevents SQLite NUMERIC affinity from collapsing numeric-looking keys, while
	// varbinary(133) keeps comparisons binary/case-sensitive on MySQL.
	RequestKey  *string `gorm:"type:varbinary(133);uniqueIndex"`
	RequestHash string  `gorm:"size:64;not null;default:''"`
}

type gameSession struct {
	ID        uint64
	OwnerID   uint64 `gorm:"not null;index"`
	Digest    string `gorm:"size:64;not null;uniqueIndex"`
	ExpiresAt int64  `gorm:"not null"`
}

type gameVersion struct {
	ID              uint64        `json:"id" gorm:"primaryKey;autoIncrement:false;check:id > 0"`
	PlayerID        uint64        `json:"player_id" gorm:"not null;check:player_id > 0;uniqueIndex:ux_game_player_code"`
	Code            string        `json:"code" gorm:"size:32;not null;check:code <> '';uniqueIndex:ux_game_player_code"`
	Quality         cards.Quality `json:"quality" gorm:"not null;check:quality BETWEEN 1 AND 8"`
	Name            string        `json:"name" gorm:"size:64;not null"`
	Position        string        `json:"position" gorm:"size:2;not null"`
	Tombstoned      bool          `json:"-" gorm:"not null;default:false"`
	SourceID        string        `json:"source_id" gorm:"->;-:migration"`
	PortraitFile    string        `json:"portrait_file" gorm:"->;-:migration"`
	PortraitDefault bool          `json:"portrait_default" gorm:"->;-:migration"`
}

type gamePlayer struct {
	Attributes       attributes.Values `json:"attributes" gorm:"-"`
	GrowthAttributes attributes.Values `json:"growth_attributes" gorm:"-"`
	CardAttributes   attributes.Values `json:"card_attributes" gorm:"-"`
	GearAttributes   attributes.Values `json:"gear_attributes" gorm:"-"`
	BondAttributes   attributes.Values `json:"bond_attributes,omitzero" gorm:"-"`
	BondBonus        [5]int            `json:"bond_bonus,omitzero" gorm:"-"`
	BondSources      []string          `json:"bond_sources,omitempty" gorm:"-"`
	RoundingDelta    [5]int            `json:"rounding_delta" gorm:"-"`
	Experience       int               `json:"experience" gorm:"not null;default:0"`
	GrowthLevel      int               `json:"growth_level" gorm:"-"`
	GrowthBonus      [5]int            `json:"growth_bonus" gorm:"-"`
	ID               uint64            `json:"id"`
	OwnerID          uint64            `json:"-" gorm:"not null;index"`
	VersionID        uint64            `json:"version_id" gorm:"not null"`
	Starter          bool              `json:"starter" gorm:"not null"`
	playerProfile    `gorm:"-"`
	GearBonus        [5]int          `json:"gear_bonus" gorm:"-"`
	EffectiveRating  int             `json:"effective_rating" gorm:"-"`
	CardBonus        [5]int          `json:"card_bonus" gorm:"-"`
	Stats            [5]int          `json:"stats" gorm:"-"`
	SkillActive      bool            `json:"skill_active" gorm:"-"`
	SkillRule        match.SkillRule `json:"skill_rule" gorm:"-"`
	SkillStatus      string          `json:"skill_status" gorm:"-"`
	PreviewKey       string          `json:"preview_key" gorm:"-"`
}

type gameGear struct {
	Level       int     `json:"level" gorm:"column:gear_level;not null;default:0"`
	Locked      bool    `json:"locked" gorm:"not null;default:false"`
	Frozen      bool    `json:"frozen" gorm:"-"`
	ID          uint64  `json:"id"`
	OwnerID     uint64  `json:"-" gorm:"not null;index"`
	Kind        string  `json:"kind" gorm:"size:16;not null;uniqueIndex:ux_game_gear_kind"`
	PlayerID    *uint64 `json:"player_id" gorm:"uniqueIndex:ux_game_gear_kind"`
	gearProfile `gorm:"-"`
}

type gameCard struct {
	GrowthPanel *cardGrowthPanel `json:"growth_panel,omitempty" gorm:"-"`

	Experience  int     `json:"experience" gorm:"not null;default:0"`
	GrowthLevel int     `json:"growth_level" gorm:"-"`
	Frozen      bool    `json:"frozen" gorm:"-"`
	ID          uint64  `json:"id"`
	OwnerID     uint64  `json:"-" gorm:"not null;index"`
	VersionID   uint64  `json:"version_id" gorm:"not null"`
	Level       int     `json:"level" gorm:"column:card_level;not null;check:card_level BETWEEN 1 AND 9"`
	Locked      bool    `json:"locked" gorm:"not null"`
	PlayerID    *uint64 `json:"player_id" gorm:"uniqueIndex"`
}

type gameLog struct {
	ID          uint64
	OwnerID     uint64 `gorm:"not null;uniqueIndex:ux_game_request"`
	RequestHash string `gorm:"size:64;not null;uniqueIndex:ux_game_request"`
	Action      Action `gorm:"column:action_data;serializer:json;type:text;not null"`
	Result      Result `gorm:"column:result_data;serializer:json;type:text;not null"`
	CreatedAt   int64
}

var starters = [...]gameVersion{
	{ID: 1, Position: "GK"}, {ID: 2, Position: "DF"}, {ID: 3, Position: "DF"},
	{ID: 4, Position: "MF"}, {ID: 5, Position: "MF"}, {ID: 6, Position: "MF"}, {ID: 7, Position: "FW"},
}

// The first seven entries start; the rest are substitutes in display order.
var lineupA = [...]gameVersion{
	{ID: 201, Position: "FW"}, {ID: 202, Position: "MF"}, {ID: 203, Position: "MF"},
	{ID: 204, Position: "MF"}, {ID: 205, Position: "DF"}, {ID: 206, Position: "DF"},
	{ID: 207, Position: "GK"}, {ID: 208, Position: "MF"}, {ID: 209, Position: "MF"},
	{ID: 210, Position: "DF"}, {ID: 211, Position: "FW"},
}

const demoVersion = 101
const alternateVersion = 102

func expectRows(write *gorm.DB, n int) error {
	if write.Error != nil {
		return write.Error
	}
	if write.RowsAffected != int64(n) {
		return errInternal
	}
	return nil
}

func Migrate(db *gorm.DB) error {
	return publicError(migrate(db))
}

func migrate(db *gorm.DB) error {
	if _, err := guardItemSchema(db); err != nil {
		return err
	}
	if err := migrateUnifiedCatalog(db); err != nil {
		return err
	}
	if db.Dialector.Name() == "sqlite" {
		if err := sqliteCatalogTransaction(db, migrateTeams); err != nil {
			return err
		}
		if err := sqliteCatalogTransaction(db, migrateWallet); err != nil {
			return err
		}
		if err := sqliteCatalogTransaction(db, migrateStamina); err != nil {
			return err
		}
		if err := sqliteCatalogTransaction(db, migrateExchange); err != nil {
			return err
		}
		if err := sqliteCatalogTransaction(db, migrateDismantleBatch); err != nil {
			return err
		}
		return migrateRuntimeCatalog(db)
	}
	if err := migrateTeams(db); err != nil {
		return err
	}
	if err := migrateWallet(db); err != nil {
		return err
	}
	if err := migrateStamina(db); err != nil {
		return err
	}
	if err := migrateExchange(db); err != nil {
		return err
	}
	if err := migrateDismantleBatch(db); err != nil {
		return err
	}
	return migrateRuntimeCatalog(db)
}

func migrateRuntimeCatalog(db *gorm.DB) error {
	if err := migrateBotProfiles(db); err != nil {
		return err
	}
	if err := migrateNations(db); err != nil {
		return err
	}
	if err := migrateDraw(db); err != nil {
		return err
	}
	return MigrateAlbum(db)
}

func migrateTeams(db *gorm.DB) error {
	// The offline catalog upgrade also serves catalog reads before runtime seeding.
	if err := db.AutoMigrate(&gameDrawPool{}, &gameDrawAudit{}, &gameDrawRound{}, &gameDrawCandidate{}, &gameDrawAward{}, &gameDrawReceipt{}); err != nil {
		return err
	}
	if err := migrateCustomGrowth(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(&gamePortrait{}, &gamePortraitPair{}); err != nil {
		return err
	}
	if err := migratePlayerImports(db); err != nil {
		return err
	}
	if err := migrateAttributes(db); err != nil {
		return err
	}
	for _, field := range []struct {
		model any
		name  string
	}{{&gamePlayer{}, "Experience"}, {&gameGear{}, "Level"}, {&gameCard{}, "Experience"},
		{&gameAccount{}, "IsBot"}, {&gameAccount{}, "AvatarSeed"}, {&gameAccount{}, "StarterRevision"}} {
		if !db.Migrator().HasColumn(field.model, field.name) {
			if err := db.Migrator().AddColumn(field.model, field.name); err != nil {
				return err
			}
		}
	}
	if err := migrateStarterKit(db); err != nil {
		return err
	}
	if err := migrateBench(db); err != nil {
		return err
	}
	if err := migrateQuestConfig(db); err != nil {
		return err
	}
	if err := migrateQuestProgress(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(&gameQuestReceipt{}, &gameQuestRecord{}); err != nil {
		return err
	}
	return db.AutoMigrate(&adminDirectory{}, &AdminEvent{}, &skillAnimation{}, &gameMessage{}, &gameAnnouncement{}, &gameLineup{}, &gameTactics{}, &gameBotRequest{}, &gameTeamReference{}, &gameContest{},
		&gameLeagueSeason{}, &gameLeagueEntry{}, &gameLeagueMatch{}, &gameResistance{}, &gameSkillOverride{}, &gameSkillConflict{})
}
