package game

import (
	"errors"
	"math"
	"time"

	"football/internal/cards"
	"gorm.io/gorm"
)

const (
	NormalItem      = cards.NormalItem
	SupremeItem     = cards.SupremeItem
	ExperienceItem  = 103
	MaxLevelItem    = 104
	StoneItem       = 105
	FilmItem        = 106
	NicePackItem    = 107
	LegendPackItem  = 108
	FragmentItem    = 109
	OrangePackItem  = 110
	VeteranPackItem = 111
)

var itemCatalog = [...]struct{ Name, Usage string }{
	{"普通强化卡", "强化任意品质球员卡"},
	{"至尊强化卡", "强化任意品质球员卡，成功率增加20个百分点，最高100%"},
	{"经验卡（中）", "球员增加1000经验"},
	{"满级卡", "球员升至30级"},
	{"强化石", "强化一件装备"},
	{"卡牌保护膜", "球员卡强化失败时消耗并保留材料"},
	{"不错卡包", "随机获得一张不错+1球员卡"},
	{"传奇卡包", "随机获得一张传奇+1球员卡"},
	{"至尊碎片", "100个随机或200个自选一张至尊+1球员卡"},
	{"橙卡球员卡包", "随机获得一张橙卡+1球员卡"},
	{"元老卡球员卡包", "随机获得一张元老+1球员卡"},
}

func validItem(item int) bool { return item >= NormalItem && item <= VeteranPackItem }

type gameItem struct {
	OwnerID  uint64 `gorm:"primaryKey;autoIncrement:false"`
	Item     int    `gorm:"primaryKey;autoIncrement:false"`
	Quantity int64  `gorm:"not null;check:quantity >= 0"`
	Locked   bool   `gorm:"not null"`
}

type ItemStock struct {
	ItemInfo
	Available int64 `json:"available"`
	Frozen    int64 `json:"frozen"`
	Locked    bool  `json:"locked"`
}

// A listing is the reservation. No worker or login is needed to release it.
func activeListings(tx *gorm.DB, owner uint64) *gorm.DB {
	return tx.Model(&Listing{}).Where("seller_id = ? AND status = ? AND expires_at > ?", owner, "active", time.Now().UnixMilli())
}

func (x *Snapshot) loadInventory(tx *gorm.DB, owner uint64) error {
	var items []gameItem
	if err := tx.Where("owner_id = ?", owner).Find(&items).Error; err != nil {
		return err
	}
	info, err := itemPermissions(tx)
	if err != nil {
		return err
	}
	x.Items = make([]ItemStock, len(info))
	for i := range info {
		x.Items[i].ItemInfo = info[i]
	}
	for _, v := range items {
		if !validItem(v.Item) || v.Item == FilmItem && v.Quantity != 0 {
			return errInternal
		}
		x.Items[v.Item-NormalItem].Available = v.Quantity
		x.Items[v.Item-NormalItem].Locked = v.Locked
	}
	films, err := filmBalance(tx, owner)
	if err != nil {
		return err
	}
	x.Items[FilmItem-NormalItem].Available = films
	var listings []Listing
	if err := activeListings(tx, owner).Find(&listings).Error; err != nil {
		return err
	}
	for _, l := range listings {
		switch l.Kind {
		case "item":
			if !validItem(l.Item) || l.Remaining < 1 || l.Remaining > x.Items[l.Item-NormalItem].Available {
				return errInternal
			}
			x.Items[l.Item-NormalItem].Available -= l.Remaining
			x.Items[l.Item-NormalItem].Frozen += l.Remaining
		case "card":
			for i := range x.Cards {
				if x.Cards[i].ID == l.InstanceID {
					x.Cards[i].Frozen = true
				}
			}
		case "gear":
			for i := range x.Equipment {
				if x.Equipment[i].ID == l.InstanceID {
					x.Equipment[i].Frozen = true
				}
			}
		}
	}
	return nil
}

func (s *Service) AdminItems(owner uint64) ([]ItemStock, error) {
	var x Snapshot
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := loadAccount(tx.Where("is_bot = ?", false), owner); err != nil {
			return err
		}
		return x.loadInventory(tx, owner)
	})
	if err != nil {
		return nil, publicError(err)
	}
	return x.Items, nil
}

func checkUnlisted(tx *gorm.DB, owner uint64, asset Asset) error {
	q := activeListings(tx, owner).Where("kind = ? AND instance_id = ? AND item = ?", asset.Kind, asset.InstanceID, asset.Item)
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n != 0 {
		return ErrInvalid
	}
	return nil
}

func filmBalance(tx *gorm.DB, owner uint64) (int64, error) {
	var a gameAccount
	err := tx.Select("films").Take(&a, owner).Error
	return int64(a.Films), err
}

func availableItem(tx *gorm.DB, owner uint64, item int) (int64, error) {
	if !validItem(item) {
		return 0, ErrInvalid
	}
	var stock gameItem
	err := tx.Where("owner_id = ? AND item = ?", owner, item).Take(&stock).Error
	if err != nil && !(item == FilmItem && errors.Is(err, gorm.ErrRecordNotFound)) {
		return 0, assetError(err)
	}
	if stock.Locked {
		return 0, ErrInvalid
	}
	if item == FilmItem {
		stock.Quantity, err = filmBalance(tx, owner)
		if err != nil {
			return 0, err
		}
	}
	var frozen int64
	if err := activeListings(tx, owner).Where("kind = 'item' AND item = ?", item).Select("COALESCE(SUM(remaining),0)").Scan(&frozen).Error; err != nil {
		return 0, err
	}
	return stock.Quantity - frozen, nil
}

// Call only under the account lock. Negative changes consume either a checked
// free quantity or a reservation already validated by settlement.
func changeItem(tx *gorm.DB, owner uint64, item int, delta int64) error {
	if !validItem(item) || delta == 0 {
		return ErrInvalid
	}
	if item == FilmItem {
		q := tx.Model(&gameAccount{}).Where("id = ?", owner)
		if delta > 0 {
			q = q.Where("films <= ?", math.MaxInt-delta)
		} else {
			q = q.Where("films >= ? AND NOT EXISTS (?)", -delta, tx.Model(&gameItem{}).Select("1").Where("owner_id = ? AND item = ? AND locked = ?", owner, item, true))
		}
		w := q.Update("films", gorm.Expr("films + ?", delta))
		if w.Error == nil && w.RowsAffected == 0 {
			return ErrInvalid
		}
		return expectRows(w, 1)
	}
	var stock gameItem
	err := tx.Where("owner_id = ? AND item = ?", owner, item).Take(&stock).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && delta > 0 {
		return expectRows(tx.Create(&gameItem{OwnerID: owner, Item: item, Quantity: delta}), 1)
	}
	if err != nil {
		return assetError(err)
	}
	if delta > 0 && stock.Quantity > math.MaxInt64-delta || delta < 0 && (stock.Locked || delta < -stock.Quantity) {
		return ErrInvalid
	}
	return expectRows(tx.Model(&stock).Where("quantity = ?", stock.Quantity).Update("quantity", stock.Quantity+delta), 1)
}

func setAssetLock(tx *gorm.DB, owner uint64, a Action) error {
	if a != (Action{Kind: a.Kind, CardID: a.CardID, GearID: a.GearID, Item: a.Item}) {
		return ErrInvalid
	}
	var asset Asset
	var q *gorm.DB
	switch {
	case a.CardID != 0 && a.GearID == 0 && a.Item == 0:
		asset = Asset{Kind: "card", InstanceID: a.CardID}
		q = tx.Model(&gameCard{}).Where("id = ?", a.CardID)
	case a.GearID != 0 && a.CardID == 0 && a.Item == 0:
		asset = Asset{Kind: "gear", InstanceID: a.GearID}
		q = tx.Model(&gameGear{}).Where("id = ?", a.GearID)
	case validItem(a.Item) && a.GearID == 0 && a.CardID == 0:
		asset = Asset{Kind: "item", Item: a.Item}
		q = tx.Model(&gameItem{}).Where("item = ? AND quantity > 0", a.Item)
	default:
		return ErrInvalid
	}
	if err := checkUnlisted(tx, owner, asset); err != nil {
		return err
	}
	lock := a.Kind == "lock"
	// A film row is only a lock flag. Its balance always lives in the wallet.
	if asset.Item == FilmItem {
		row := gameItem{OwnerID: owner, Item: FilmItem, Locked: true}
		if lock {
			free, err := availableItem(tx, owner, FilmItem)
			if err != nil {
				return err
			}
			if free < 1 {
				return ErrInvalid
			}
			return expectRows(tx.Create(&row), 1)
		}
		w := tx.Where("locked = ?", true).Delete(&row)
		if w.Error == nil && w.RowsAffected == 0 {
			return ErrInvalid
		}
		return expectRows(w, 1)
	}
	if lock && asset.Kind != "item" {
		q = q.Where("player_id IS NULL")
	}
	w := q.Where("owner_id = ? AND locked = ?", owner, !lock).Update("locked", lock)
	if w.Error == nil && w.RowsAffected == 0 {
		return ErrInvalid
	}
	return expectRows(w, 1)
}
