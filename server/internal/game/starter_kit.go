package game

import (
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type StarterItem struct {
	ID       int `json:"id"`
	Quantity int `json:"quantity"`
}

type StarterCard struct {
	VersionID uint64 `json:"version_id"`
	Level     int    `json:"level"`
	Quantity  int    `json:"quantity"`
}

type StarterGear struct {
	Kind     string `json:"kind"`
	Level    int    `json:"level"`
	Quantity int    `json:"quantity"`
}

type StarterKit struct {
	Vouchers int64         `json:"vouchers,omitempty" optional:"true" gorm:"not null;default:0"`
	Revision int           `json:"revision"`
	Items    []StarterItem `json:"items" gorm:"serializer:json;type:text;not null"`
	Cards    []StarterCard `json:"cards" gorm:"serializer:json;type:text;not null"`
	Gear     []StarterGear `json:"gear" gorm:"serializer:json;type:text;not null"`
}

type gameStarterKit struct {
	ID         int `gorm:"primaryKey;autoIncrement:false"`
	StarterKit `gorm:"embedded"`
}

func migrateStarterKit(db *gorm.DB) error {
	if err := db.AutoMigrate(&gameStarterKit{}); err != nil {
		return err
	}
	row := gameStarterKit{ID: 1, StarterKit: StarterKit{Revision: 1, Items: []StarterItem{}, Cards: []StarterCard{}, Gear: []StarterGear{}}}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

// Revision 1 follows the runtime mode. Even saving the displayed defaults
// creates an explicit kit, independent of future demo mode changes.
func readStarterKit(tx *gorm.DB, demo bool) (StarterKit, error) {
	var row gameStarterKit
	if err := tx.Take(&row, 1).Error; err != nil {
		return StarterKit{}, err
	}
	k := row.StarterKit
	if k.Revision == 1 && demo {
		k.Items = []StarterItem{{FilmItem, 10}}
		k.Cards = []StarterCard{{demoVersion, 1, 12}, {alternateVersion, 1, 1}}
		k.Gear = []StarterGear{{"boots", 0, 1}, {"gloves", 0, 1}, {"medal", 0, 1}}
	}
	if !k.valid() {
		return StarterKit{}, errInternal
	}
	return k, nil
}

func (s *Service) StarterKit() (StarterKit, error) {
	k, err := readStarterKit(s.db, s.demo)
	return k, publicError(err)
}

func (k StarterKit) valid() bool {
	if k.Vouchers < 0 || k.Vouchers > 9999999 || k.Revision < 1 || k.Items == nil || k.Cards == nil || k.Gear == nil {
		return false
	}
	items := map[int]bool{}
	for _, v := range k.Items {
		if !validItem(v.ID) || items[v.ID] || v.Quantity < 1 || v.Quantity > 9999 {
			return false
		}
		items[v.ID] = true
	}
	total := 0
	cards := map[StarterCard]bool{}
	for _, v := range k.Cards {
		key := StarterCard{VersionID: v.VersionID, Level: v.Level}
		if !safeCatalogID(v.VersionID) || v.Level < 1 || v.Level > 9 || cards[key] || v.Quantity < 1 || v.Quantity > 999 {
			return false
		}
		cards[key] = true
		total += v.Quantity
	}
	gear := map[StarterGear]bool{}
	for _, v := range k.Gear {
		key := StarterGear{Kind: v.Kind, Level: v.Level}
		if gearProfiles[v.Kind].Name == "" || v.Level < 0 || v.Level > len(gearChances) || gear[key] || v.Quantity < 1 || v.Quantity > 999 {
			return false
		}
		gear[key] = true
		total += v.Quantity
	}
	return total <= 1000
}

func (k StarterKit) checkVersions(tx *gorm.DB) error {
	ids := map[uint64]bool{}
	for _, c := range k.Cards {
		ids[c.VersionID] = true
	}
	if len(ids) == 0 {
		return nil
	}
	var found []uint64
	err := grantableVersions(tx).Select("v.id").Where("v.id IN ?", slices.Sorted(maps.Keys(ids))).Order("v.id").
		Clauses(clause.Locking{Strength: "SHARE", Table: clause.Table{Name: "v"}}).Find(&found).Error
	if err != nil {
		return err
	}
	if len(found) != len(ids) {
		return ErrInvalid
	}
	return nil
}

func (s *Service) SaveStarterKit(k StarterKit) (StarterKit, error) {
	if !k.valid() || k.Revision >= 9007199254740991 {
		return StarterKit{}, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		old := k.Revision
		k.Revision++
		w := tx.Model(&gameStarterKit{}).Where("id = 1 AND revision = ?", old).Select("Revision", "Vouchers", "Items", "Cards", "Gear").Updates(gameStarterKit{StarterKit: k})
		if w.Error != nil {
			return w.Error
		}
		if w.RowsAffected != 1 {
			return ErrConflict
		}
		return k.checkVersions(tx)
	})
	if err != nil {
		return StarterKit{}, publicError(err)
	}
	return k, nil
}

type starterItemOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type starterCardOption struct {
	VersionID uint64 `json:"version_id"`
	Name      string `json:"name"`
	Quality   int    `json:"quality"`
}

type starterGearOption struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type StarterKitOptions struct {
	Items []starterItemOption `json:"items"`
	Cards []starterCardOption `json:"cards"`
	Gear  []starterGearOption `json:"gear"`
}

func (s *Service) StarterKitOptions() (StarterKitOptions, error) {
	out := StarterKitOptions{Cards: []starterCardOption{}}
	for i, item := range itemCatalog {
		out.Items = append(out.Items, starterItemOption{NormalItem + i, item.Name})
	}
	for _, kind := range slices.Sorted(maps.Keys(gearProfiles)) {
		out.Gear = append(out.Gear, starterGearOption{kind, gearProfiles[kind].Name})
	}
	err := grantableVersions(s.db).Select("v.id AS version_id, v.name, v.quality").Order("v.id").Find(&out.Cards).Error
	return out, publicError(err)
}

func (k StarterKit) grant(tx *gorm.DB, owner uint64, wearer *gamePlayer) error {
	if err := k.checkVersions(tx); err != nil {
		return err
	}
	if k.Vouchers > 0 {
		balance, err := setLockedWalletBalance(tx, owner, WalletCurrencyVouchers, 0, k.Vouchers)
		if err != nil {
			return err
		}
		if err := recordWalletChange(tx, &gameWalletEntry{OwnerID: owner, Currency: WalletCurrencyVouchers, Delta: k.Vouchers, BalanceAfter: balance, Source: "starter_kit", Reason: "新手礼包", CreatedAt: time.Now().UnixMilli()}); err != nil {
			return err
		}
	}
	for _, item := range k.Items {
		if err := changeItem(tx, owner, item.ID, int64(item.Quantity)); err != nil {
			return err
		}
	}
	var cards []gameCard
	for _, c := range k.Cards {
		for range c.Quantity {
			cards = append(cards, gameCard{OwnerID: owner, VersionID: c.VersionID, Level: c.Level})
		}
	}
	var gear []gameGear
	if wearer != nil {
		cards = append(cards, gameCard{OwnerID: owner, VersionID: wearer.VersionID, Level: 8, PlayerID: &wearer.ID})
		gear = append(gear, gameGear{OwnerID: owner, Kind: "boots", PlayerID: &wearer.ID})
	}
	for _, g := range k.Gear {
		// The legacy demo boots are worn instead of going into the bag.
		if wearer != nil && k.Revision == 1 && g.Kind == "boots" {
			continue
		}
		for range g.Quantity {
			gear = append(gear, gameGear{OwnerID: owner, Kind: g.Kind, Level: g.Level})
		}
	}
	if len(cards) > 0 {
		if err := expectRows(tx.CreateInBatches(&cards, 100), len(cards)); err != nil {
			return err
		}
	}
	if len(gear) > 0 {
		return expectRows(tx.CreateInBatches(&gear, 100), len(gear))
	}
	return nil
}
