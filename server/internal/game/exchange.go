package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"football/internal/attributes"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ExchangeRules struct {
	ID          uint64 `json:"id" optional:"true" gorm:"primaryKey;autoIncrement:false"`
	MinPrice    int64  `json:"min_price"`
	MaxPrice    int64  `json:"max_price"`
	MaxListings int    `json:"max_listings"`
	Hours       int    `json:"hours"`
	FeeBPS      int64  `json:"fee_bps"`
}

func (ExchangeRules) TableName() string { return "game_exchange_rules" }

func (r ExchangeRules) valid() bool {
	return r.MinPrice > 0 && r.MaxPrice >= r.MinPrice && r.MaxPrice <= walletMaxBalance && r.MaxListings > 0 && r.MaxListings <= 10000 && r.Hours > 0 && r.Hours <= 87600 && r.FeeBPS >= 0 && r.FeeBPS <= 10000
}

type Asset struct {
	Kind       string `json:"kind" gorm:"size:16"`
	InstanceID uint64 `json:"instance_id,omitempty"`
	Item       int    `json:"item,omitempty"`
}

type ListingInput struct {
	Asset     `gorm:"embedded"`
	Quantity  int64 `json:"quantity"`
	UnitPrice int64 `json:"unit_price"`
}

type Purchase struct {
	ListingID uint64 `json:"listing_id"`
	Quantity  int64  `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
}

// Product is copied into history, never reconstructed from today's inventory.
type Product struct {
	GrowthPanel   cardGrowthPanel   `json:"growth_panel,omitzero" gorm:"serializer:json;type:text"`
	Attributes    attributes.Values `json:"attributes" gorm:"serializer:json;type:text"`
	Experience    int               `json:"experience,omitempty" gorm:"not null;default:0"`
	Asset         `gorm:"embedded"`
	VersionID     uint64 `json:"version_id,omitempty" gorm:"index"`
	Name          string `json:"name" gorm:"size:64"`
	Quality       int    `json:"quality,omitempty"`
	Position      string `json:"position,omitempty" gorm:"size:8"`
	PositionCodes string `json:"position_codes,omitempty" gorm:"size:128"`
	Stats         [5]int `json:"stats" gorm:"serializer:json;type:text"`
	PortraitFile  string `json:"portrait_file,omitempty" gorm:"size:255"`
	Level         int    `json:"level,omitempty"`
	GearKind      string `json:"gear_kind,omitempty" gorm:"size:16"`
}

type Listing struct {
	ID        uint64 `json:"id"`
	SellerID  uint64 `json:"seller_id" gorm:"index:idx_seller_status"`
	Product   `gorm:"embedded"`
	Quantity  int64  `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Remaining int64  `json:"remaining"`
	FeeBPS    int64  `json:"fee_bps"`
	Status    string `json:"status" gorm:"size:16;index:idx_seller_status;index:idx_listing_expiry"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime:false"`
	ExpiresAt int64  `json:"expires_at" gorm:"index:idx_listing_expiry"`
}

func (Listing) TableName() string { return "game_listings" }

type Trade struct {
	ID        uint64 `json:"id"`
	Source    string `json:"source" gorm:"size:16"`
	ListingID uint64 `json:"listing_id" gorm:"index"`
	SellerID  uint64 `json:"seller_id" gorm:"index"`
	BuyerID   uint64 `json:"buyer_id" gorm:"index"`
	Product   `gorm:"embedded"`
	Quantity  int64  `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Total     int64  `json:"total"`
	Fee       int64  `json:"fee"`
	Net       int64  `json:"net"`
	Remaining int64  `json:"remaining"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime:false"`
	Direction string `json:"direction,omitempty" gorm:"-"`
	Delta     int64  `json:"delta" gorm:"-"`
}

func (Trade) TableName() string { return "game_trades" }

type exchangeReceipt struct {
	ID          uint64
	OwnerID     uint64 `gorm:"index"`
	Operator    string `gorm:"size:64"`
	RequestKey  string `gorm:"size:64;uniqueIndex"`
	RequestHash string `gorm:"size:64"`
	Operation   string `gorm:"size:24"`
	Input       string `gorm:"type:text"`
	Result      string `gorm:"type:text"`
	CreatedAt   int64  `gorm:"autoCreateTime:milli"`
}

func (exchangeReceipt) TableName() string { return "game_exchange_receipts" }

func migrateExchange(tx *gorm.DB) error {
	current, err := guardItemSchema(tx)
	if err != nil {
		return err
	}
	if !tx.Migrator().HasColumn(&gameGear{}, "Locked") {
		if err := tx.Migrator().AddColumn(&gameGear{}, "Locked"); err != nil {
			return err
		}
	}
	for _, m := range []any{&ExchangeRules{}, &Listing{}, &Trade{}, &exchangeReceipt{}, &CardGrant{}, &gameItem{}, &ShopProduct{}, &shopState{}} {
		if !tx.Migrator().HasTable(m) {
			if err := tx.Migrator().CreateTable(m); err != nil {
				return err
			}
		}
	}
	for _, m := range []any{&Listing{}, &Trade{}, &ShopProduct{}} {
		for _, field := range []string{"Experience", "Attributes", "PositionCodes", "Stats", "PortraitFile", "GrowthPanel"} {
			if tx.Migrator().HasColumn(m, field) {
				continue
			}
			if err := tx.Migrator().AddColumn(m, field); err != nil {
				return err
			}
		}
	}
	if err := ensureShopVersions(tx); err != nil {
		return err
	}
	rules := ExchangeRules{ID: 1, MinPrice: 1, MaxPrice: 9999999, MaxListings: 10, Hours: 72, FeeBPS: 500}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rules).Error; err != nil {
		return err
	}
	if err := seedShop(tx); err != nil {
		return err
	}
	if err := fillLiveProductAttributes(tx); err != nil {
		return err
	}
	if !current {
		return initializeItems(tx)
	}
	return nil
}

// Existing trade history and expired batches have no trustworthy breakdown.
// Populate only quotes still backed by the same version or legacy gear bonus.
func fillLiveProductAttributes(tx *gorm.DB) error {
	if !tx.Migrator().HasTable(&gameVersionAttributes{}) {
		return nil
	}
	now := time.Now().UnixMilli()
	current := tx.Model(&shopState{}).Select("batch_id").Where("batch_expires_at > ?", now)
	for _, query := range []*gorm.DB{
		tx.Model(&Listing{}).Where("status = 'active' AND expires_at > ?", now),
		tx.Model(&ShopProduct{}).Where("enabled = ? AND (batch_id = 0 OR batch_id IN (?))", true, current),
	} {
		var quotes []struct {
			ID      uint64
			Product `gorm:"embedded"`
		}
		if err := query.Where("attributes IS NULL AND kind IN ?", []string{"gear", "card"}).Find(&quotes).Error; err != nil {
			return err
		}
		for _, q := range quotes {
			value := attributes.Uniform(q.Stats)
			if q.Kind == "card" {
				row, err := versionAttributes(tx, q.VersionID)
				if err != nil {
					return err
				}
				if row.Attributes.Summary() != q.Stats {
					continue
				}
				value = row.Attributes
			}
			data, err := json.Marshal(value)
			if err != nil {
				return err
			}
			if err := tx.Table(query.Statement.Table).Where("id = ? AND attributes IS NULL", q.ID).UpdateColumn("attributes", string(data)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureShopVersions(tx *gorm.DB) error {
	for _, column := range []string{"QuoteVersion", "StockVersion", "Experience"} {
		if !tx.Migrator().HasColumn(&ShopProduct{}, column) {
			if err := tx.Migrator().AddColumn(&ShopProduct{}, column); err != nil {
				return err
			}
		}
	}
	return nil
}

func lockExchange(tx *gorm.DB) (ExchangeRules, error) {
	var rules ExchangeRules
	if tx.Dialector.Name() == "sqlite" {
		if err := tx.Model(&ExchangeRules{}).Where("id = 1").UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
			return rules, err
		}
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&rules, 1).Error
	return rules, err
}

func (s *Service) ExchangeRules() (ExchangeRules, error) {
	var r ExchangeRules
	err := s.db.First(&r, 1).Error
	return r, publicError(err)
}

// SQLite needs a writer before the first read. On MySQL the rules row orders
// exchange writes; account locks also serialize with Apply and wallet changes.
func exchangeWrite[T any](s *Service, owner uint64, operator, key, op string, input any, run func(*gorm.DB, ExchangeRules, gameAccount) (T, error)) (T, error) {
	var result, zero T
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return zero, ErrInvalid
	}
	scope := fmt.Sprintf("player:%d:", owner)
	if strings.HasPrefix(op, "admin_") {
		if strings.TrimSpace(operator) == "" || len(operator) > 64 {
			return zero, ErrUnauthorized
		}
		scope = "admin:"
	} else if owner == 0 {
		return zero, ErrUnauthorized
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return zero, ErrInvalid
	}
	req := exchangeReceipt{OwnerID: owner, Operator: operator, Operation: op, Input: string(raw), RequestKey: digest(scope + key)}
	req.RequestHash = digest(fmt.Sprintf("%d:%s:%q:%s", owner, op, operator, raw))
	err = s.db.Transaction(func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		rules, err := lockExchange(tx)
		if err != nil {
			return err
		}
		if !rules.valid() {
			return errInternal
		}
		// A receipt is not authorization. Only global admin operations have no owner.
		var account gameAccount
		if owner != 0 {
			var err error
			account, err = loadAccount(lockedWalletAccountQuery(tx, owner), owner)
			if err != nil {
				return err
			}
		}
		var prior exchangeReceipt
		err = tx.Clauses(lock).Where("request_key = ?", req.RequestKey).Take(&prior).Error
		if err == nil {
			if prior.RequestHash != req.RequestHash {
				return ErrConflict
			}
			return json.Unmarshal([]byte(prior.Result), &result)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		result, err = run(tx, rules, account)
		if err != nil {
			return err
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		req.Result = string(data)
		return expectRows(tx.Create(&req), 1)
	})
	if err != nil {
		return zero, publicError(err)
	}
	return result, nil
}

func (s *Service) AdminSetExchangeRules(operator, key string, r ExchangeRules) (ExchangeRules, error) {
	r.ID = 1
	if !r.valid() {
		return ExchangeRules{}, ErrInvalid
	}
	return exchangeWrite(s, 0, operator, key, "admin_rules", r, func(tx *gorm.DB, old ExchangeRules, _ gameAccount) (ExchangeRules, error) {
		if old == r {
			return r, nil
		}
		return r, expectRows(tx.Model(&r).Select("MinPrice", "MaxPrice", "Hours", "MaxListings", "FeeBPS").Updates(r), 1)
	})
}

func (s *Service) AdminGrantItem(owner uint64, operator, key string, item int, quantity int64) (ItemStock, error) {
	if owner == 0 {
		return ItemStock{}, ErrUnauthorized
	}
	if quantity <= 0 || quantity > walletMaxAmount {
		return ItemStock{}, ErrInvalid
	}
	return exchangeWrite(s, owner, operator, key, "admin_grant", [2]int64{int64(item), quantity}, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (ItemStock, error) {
		if err := changeItem(tx, owner, item, quantity); err != nil {
			return ItemStock{}, err
		}
		var x Snapshot
		if err := x.loadInventory(tx, owner); err != nil {
			return ItemStock{}, err
		}
		return x.Items[item-NormalItem], nil
	})
}

func listingProduct(tx *gorm.DB, owner uint64, in ListingInput) (Product, error) {
	p := Product{Asset: in.Asset}
	if in.Kind == "item" {
		if in.InstanceID != 0 {
			return p, ErrInvalid
		}
		if err := checkTradable(tx, in.Item); err != nil {
			return p, err
		}
		n, err := availableItem(tx, owner, in.Item)
		if err != nil {
			return p, err
		}
		if n < in.Quantity {
			return p, ErrInvalid
		}
		return itemProduct(in.Item), nil
	}
	if in.Quantity != 1 || in.InstanceID == 0 || in.Item != 0 {
		return p, ErrInvalid
	}
	if err := checkUnlisted(tx, owner, in.Asset); err != nil {
		return p, err
	}
	q := tx.Where("id = ? AND owner_id = ? AND locked = ? AND player_id IS NULL", in.InstanceID, owner, false)
	switch in.Kind {
	case "card":
		var c gameCard
		if err := q.Take(&c).Error; err != nil {
			return p, assetError(err)
		}
		if c.Level < 1 || c.Level > 9 {
			return p, ErrInvalid
		}
		return cardProduct(tx, p.Asset, c.VersionID, c.Level, c.Experience)
	case "gear":
		var g gameGear
		if err := q.Take(&g).Error; err != nil {
			return p, assetError(err)
		}
		custom, err := loadGearAttributes(tx)
		if err != nil {
			return p, err
		}
		p = gearProduct(g, custom)
		if p.Name == "" || g.Level < 0 || g.Level > 9 {
			return p, ErrInvalid
		}
	default:
		return p, ErrInvalid
	}
	return p, nil
}

func cardProduct(tx *gorm.DB, a Asset, id uint64, level, experience int) (Product, error) {
	p := Product{Asset: a, Level: level, Experience: experience}
	v, err := lockCatalogVersion(tx, id)
	if err != nil {
		return p, err
	}
	p.VersionID, p.Name, p.Quality, p.Position = v.ID, v.Name, int(v.Quality), v.Position
	var profile gameVersionProfile
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("version_id = ?", v.ID).Take(&profile).Error; err != nil {
		return p, err
	}
	p.PositionCodes = strings.Join(profile.Positions, "/")
	row, err := versionAttributes(tx, id)
	if err != nil {
		return p, err
	}
	p.Attributes = row.Attributes
	var custom gameCustomGrowth
	if experience >= 1000 && configurableGrowth(v.Quality) {
		if err := tx.Where("version_id = ?", id).Find(&custom).Error; err != nil {
			return p, err
		}
	}
	p.GrowthPanel = growthPanel(p.Attributes, experience, level, growthFactor(v.Quality, custom.Factor))
	p.Stats, p.PortraitFile = p.Attributes.Summary(), profile.PortraitFile
	return p, nil
}

func (s *Service) CreateListing(owner uint64, key string, in ListingInput) (Listing, error) {
	return exchangeWrite(s, owner, "", key, "list", in, func(tx *gorm.DB, r ExchangeRules, _ gameAccount) (Listing, error) {
		var l Listing
		if in.UnitPrice < r.MinPrice || in.UnitPrice > r.MaxPrice || in.Quantity < 1 || in.Quantity > math.MaxInt64/in.UnitPrice {
			return l, ErrInvalid
		}
		var count int64
		if err := activeListings(tx, owner).Count(&count).Error; err != nil {
			return l, err
		}
		if count >= int64(r.MaxListings) {
			return l, ErrConflict
		}
		p, err := listingProduct(tx, owner, in)
		if err != nil {
			return l, err
		}
		now := time.Now()
		l = Listing{SellerID: owner, Product: p, UnitPrice: in.UnitPrice, Quantity: in.Quantity, Remaining: in.Quantity, FeeBPS: r.FeeBPS, Status: "active", CreatedAt: now.UnixMilli(), ExpiresAt: now.Add(time.Duration(r.Hours) * time.Hour).UnixMilli()}
		err = expectRows(tx.Create(&l), 1)
		return l, err
	})
}

func lockedListing(tx *gorm.DB, id uint64) (Listing, error) {
	var l Listing
	if id == 0 || id > math.MaxInt64 {
		return l, ErrInvalid
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&l).Error
	if err != nil {
		return l, catalogNotFound(err)
	}
	if l.Status != "active" || l.ExpiresAt <= time.Now().UnixMilli() {
		return l, ErrConflict
	}
	return l, nil
}

func (s *Service) CancelListing(owner uint64, key string, id uint64) (Listing, error) {
	return s.cancelListing(owner, "", key, id, "cancel")
}
func (s *Service) AdminCancelListing(operator, key string, id uint64) (Listing, error) {
	return s.cancelListing(0, operator, key, id, "admin_cancel")
}
func (s *Service) cancelListing(owner uint64, operator, key string, id uint64, op string) (Listing, error) {
	return exchangeWrite(s, owner, operator, key, op, id, func(tx *gorm.DB, _ ExchangeRules, account gameAccount) (Listing, error) {
		l, err := lockedListing(tx, id)
		if err != nil {
			return l, err
		}
		if op == "admin_cancel" {
			l.Status = "forced"
		} else if account.ID == l.SellerID {
			l.Status = "cancelled"
		} else {
			return l, ErrInvalid
		}
		return l, expectRows(tx.Model(&l).Where("status = ?", "active").Update("status", l.Status), 1)
	})
}
