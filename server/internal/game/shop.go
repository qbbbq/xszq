package game

import (
	"football/internal/attributes"
	"math"

	"gorm.io/gorm"
)

type ShopProduct struct {
	QuoteVersion int64  `json:"quote_version" gorm:"not null;default:1"`
	StockVersion int64  `json:"stock_version" gorm:"not null;default:1"`
	ID           uint64 `json:"id"`
	BatchID      uint64 `json:"batch_id" gorm:"index"`
	Product      `gorm:"embedded"`
	Stock        int64 `json:"stock"`
	UnitPrice    int64 `json:"unit_price"`
	Enabled      bool  `json:"enabled"`
	Unlimited    bool  `json:"unlimited,omitempty" gorm:"-"`
}

func (ShopProduct) TableName() string { return "game_shop_products" }

type ShopInput struct {
	QuoteVersion int64  `json:"quote_version"`
	StockVersion int64  `json:"stock_version"`
	ID           uint64 `json:"id" optional:"true"`
	Kind         string `json:"kind"`
	VersionID    uint64 `json:"version_id" optional:"true"`
	Level        int    `json:"level" optional:"true"`
	GearKind     string `json:"gear_kind" optional:"true"`
	Item         int    `json:"item" optional:"true"`
	Stock        int64  `json:"stock"`
	UnitPrice    int64  `json:"unit_price"`
	Enabled      bool   `json:"enabled"`
}
type ShopPurchase struct {
	ProductID    uint64 `json:"product_id"`
	Quantity     int64  `json:"quantity"`
	UnitPrice    int64  `json:"unit_price"`
	QuoteVersion int64  `json:"quote_version"`
}
type ShopPage struct {
	ExchangePage
	Batch    ShopBatch     `json:"batch"`
	Products []ShopProduct `json:"products"`
}

func (s *Service) shopReference(tx *gorm.DB, id uint64, active bool) (bool, error) {
	current := tx.Model(&shopState{}).Select("batch_id").Where("batch_expires_at > ?", s.shopNow().UnixMilli())
	q := tx.Model(&ShopProduct{}).Where("version_id = ? AND (batch_id = 0 OR batch_id IN (?))", id, current)
	if active {
		q = q.Where("enabled = ?", true)
	}
	var n int64
	err := q.Count(&n).Error
	return n != 0, err
}

func itemProduct(i int) Product {
	return Product{Asset: Asset{Kind: "item", Item: i}, Name: itemCatalog[i-NormalItem].Name}
}

// The original permanent ID survives repricing and disabling. Later offers stay limited.
func supplyOffer(tx *gorm.DB, p ShopProduct) *gorm.DB {
	return tx.Model(&ShopProduct{}).Where("batch_id = 0 AND kind = ? AND item = ?", p.Kind, p.Item).Order("id ASC")
}

func ensureShopSupplies(tx *gorm.DB) (map[uint64]bool, error) {
	ids := make(map[uint64]bool, 2)
	for _, p := range []ShopProduct{
		{Product: itemProduct(FilmItem), UnitPrice: 50, Enabled: true},
		{Product: Product{Asset: Asset{Kind: "drink"}, Name: "体力水"}, UnitPrice: 10, Enabled: true},
	} {
		if err := supplyOffer(tx, p).FirstOrCreate(&p).Error; err != nil {
			return nil, err
		}
		ids[p.ID] = true
	}
	return ids, nil
}

func gearProduct(g gameGear, custom map[string]attributes.Values) Product {
	p := g.profile(custom)
	return Product{Asset: Asset{Kind: "gear", InstanceID: g.ID}, GearKind: g.Kind, Level: g.Level, Name: p.Name, Stats: p.Bonus, Attributes: p.Attributes}
}

func (s *Service) AdminSaveProduct(operator, key string, in ShopInput) (ShopProduct, error) {
	if in.ID == 0 && (in.QuoteVersion != 0 || in.StockVersion != 0) || in.ID != 0 && (in.QuoteVersion < 1 || in.StockVersion < 1) {
		return ShopProduct{}, ErrInvalid
	}
	return exchangeWrite(s, 0, operator, key, "admin_product", in, func(tx *gorm.DB, _ ExchangeRules, _ gameAccount) (ShopProduct, error) {
		p := ShopProduct{ID: in.ID, Stock: in.Stock, UnitPrice: in.UnitPrice, Enabled: in.Enabled}
		if in.Stock < 0 || in.Stock > walletMaxAmount || in.UnitPrice < 1 || in.UnitPrice > walletMaxBalance || in.ID > math.MaxInt64 {
			return p, ErrInvalid
		}
		switch {
		case in.Kind == "item" && validItem(in.Item) && in.VersionID == 0 && in.Level == 0 && in.GearKind == "":
			p.Product = itemProduct(in.Item)
		case in.Kind == "gear" && gearProfiles[in.GearKind].Name != "" && in.Item == 0 && in.VersionID == 0 && in.Level == 0:
			custom, err := loadGearAttributes(tx)
			if err != nil {
				return p, err
			}
			p.Product = gearProduct(gameGear{Kind: in.GearKind}, custom)
		case in.Kind == "card" && safeCatalogID(in.VersionID) && in.Level >= 1 && in.Level <= 9 && in.GearKind == "" && in.Item == 0:
			var err error
			p.Product, err = cardProduct(tx, Asset{Kind: "card"}, in.VersionID, in.Level, 0)
			if err != nil {
				return p, err
			}
		default:
			return p, ErrInvalid
		}
		if p.ID == 0 {
			err := expectRows(tx.Create(&p), 1)
			return p, err
		}
		var old ShopProduct
		if err := tx.First(&old, in.ID).Error; err != nil {
			return p, catalogNotFound(err)
		}
		// A stale confirmation must not buy a different asset at the same price.
		if old.BatchID != 0 || old.QuoteVersion != in.QuoteVersion || old.StockVersion != in.StockVersion || old.Asset != p.Asset || old.VersionID != p.VersionID || old.GearKind != p.GearKind || old.Level != p.Level {
			return p, ErrConflict
		}
		p.QuoteVersion, p.StockVersion = old.QuoteVersion, old.StockVersion
		if old == p {
			return p, nil
		}
		if old.Product != p.Product || old.Enabled != p.Enabled || old.UnitPrice != p.UnitPrice {
			if old.QuoteVersion == math.MaxInt64 {
				return p, ErrConflict
			}
			p.QuoteVersion++
		}
		if old.Stock != p.Stock {
			if old.StockVersion == math.MaxInt64 {
				return p, ErrConflict
			}
			p.StockVersion++
		}
		return p, saveShopChange(tx, old, p)
	})
}

// Match both revisions even for stock-only writes, including a sale.
func saveShopChange(tx *gorm.DB, old, next ShopProduct) error {
	q := tx.Model(&old).Where("quote_version = ? AND stock_version = ?", old.QuoteVersion, old.StockVersion)
	if old.QuoteVersion == next.QuoteVersion {
		q = q.Select("Stock", "StockVersion")
	} else {
		q = q.Select("*").Omit("ID")
	}
	write := q.Updates(next)
	if write.Error == nil && write.RowsAffected == 0 {
		return ErrConflict
	}
	return expectRows(write, 1)
}

func (s *Service) Shop(owner uint64, f ExchangeFilter) (ShopPage, error) {
	if owner == 0 {
		return ShopPage{}, ErrUnauthorized
	}
	return s.shop(owner, f)
}
func (s *Service) AdminShop(f ExchangeFilter) (ShopPage, error) { return s.shop(0, f) }
func (s *Service) shop(owner uint64, f ExchangeFilter) (ShopPage, error) {
	var page ShopPage
	if f.SellerID != 0 || f.BuyerID != 0 || f.Direction != "" {
		return page, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockExchange(tx); err != nil {
			return err
		}
		q := tx.Model(&ShopProduct{}).Where("kind <> 'item' OR item BETWEEN ? AND ?", NormalItem, VeteranPackItem)
		if owner != 0 {
			if _, err := loadAccount(tx.Where("is_bot = ?", false), owner); err != nil {
				return err
			}
			q = q.Where("enabled = ?", true)
		}
		var supplies map[uint64]bool
		var err error
		if f.Status == "permanent" || f.Status == "" {
			supplies, err = ensureShopSupplies(tx)
			if err != nil {
				return err
			}
		}
		now := s.shopNow()
		page.ServerTime = now.UnixMilli()
		batch, err := dailyBatch(tx, now, false)
		if err != nil {
			return err
		}
		page.Batch = batch
		switch f.Status {
		case "daily":
			q = q.Where("batch_id = ?", batch.ID)
		case "permanent":
			q = q.Where("batch_id = 0")
		case "":
			q = q.Where("batch_id IN ?", []uint64{0, batch.ID})
		default:
			return ErrInvalid
		}
		q, err = f.query(q, &page.ExchangePage)
		if err != nil {
			return err
		}
		if err := q.Find(&page.Products).Error; err != nil {
			return err
		}
		for i, p := range page.Products {
			page.Products[i].Unlimited = supplies[p.ID]
		}
		return nil
	})
	return page, publicError(err)
}

func (s *Service) BuyProduct(owner uint64, key string, in ShopPurchase) (Trade, error) {
	return exchangeWrite(s, owner, "", key, "shop_buy", in, func(tx *gorm.DB, _ ExchangeRules, buyer gameAccount) (Trade, error) {
		var t Trade
		if in.QuoteVersion < 1 || in.ProductID == 0 || in.ProductID > math.MaxInt64 || in.Quantity < 1 || in.UnitPrice < 1 || in.Quantity > math.MaxInt64/in.UnitPrice {
			return t, ErrInvalid
		}
		var p ShopProduct
		if err := tx.First(&p, in.ProductID).Error; err != nil {
			return t, catalogNotFound(err)
		}
		if !p.Enabled || p.QuoteVersion != in.QuoteVersion || p.UnitPrice != in.UnitPrice {
			return t, ErrConflict
		}
		if p.BatchID == 0 && (p.Kind == "item" && p.Item == FilmItem || p.Kind == "drink" && p.Item == 0) {
			var original ShopProduct
			if err := supplyOffer(tx, p).Select("id").Take(&original).Error; err != nil {
				return t, err
			}
			p.Unlimited = original.ID == p.ID
		}
		if !p.Unlimited && (p.StockVersion == math.MaxInt64 || p.Stock < in.Quantity) {
			return t, ErrConflict
		}
		if p.Kind != "item" && p.Kind != "drink" && in.Quantity > 100 {
			return t, ErrInvalid
		}
		now := s.shopNow().UnixMilli()
		if p.BatchID != 0 {
			var st shopState
			if err := tx.First(&st, 1).Error; err != nil {
				return t, err
			}
			if st.Batch.ID != p.BatchID || st.Batch.ExpiresAt <= now {
				return t, ErrConflict
			}
		}
		total := in.Quantity * p.UnitPrice
		if total > buyer.Vouchers {
			return t, ErrInsufficientBalance
		}
		t = Trade{Source: "system", ListingID: p.ID, BuyerID: owner, Product: p.Product, Quantity: in.Quantity, UnitPrice: p.UnitPrice, Total: total, Remaining: -1, CreatedAt: now, Direction: "system", Delta: -total}
		if !p.Unlimited {
			next := p
			next.Stock -= in.Quantity
			next.StockVersion++
			t.Remaining = next.Stock
			if err := saveShopChange(tx, p, next); err != nil {
				return t, err
			}
		}
		switch p.Kind {
		case "item":
			if err := changeItem(tx, owner, p.Item, in.Quantity); err != nil {
				return t, err
			}
		case "drink":
			if p.BatchID != 0 || p.Item != 0 {
				return t, ErrInvalid
			}
			st, err := loadStamina(tx, owner, now/1000)
			if err != nil {
				return t, err
			}
			if st.Drinks > math.MaxInt64-in.Quantity {
				return t, ErrInvalid
			}
			st.Drinks += in.Quantity
			if err := expectRows(tx.Save(&st), 1); err != nil {
				return t, err
			}
		case "card":
			cards := make([]gameCard, in.Quantity)
			for i := range cards {
				cards[i] = gameCard{OwnerID: owner, VersionID: p.VersionID, Level: p.Level}
			}
			if err := expectRows(tx.Create(&cards), len(cards)); err != nil {
				return t, err
			}
			if len(cards) == 1 {
				t.InstanceID = cards[0].ID
			}
		case "gear":
			gear := make([]gameGear, in.Quantity)
			for i := range gear {
				gear[i] = gameGear{OwnerID: owner, Kind: p.GearKind}
			}
			if err := expectRows(tx.Create(&gear), len(gear)); err != nil {
				return t, err
			}
			if len(gear) == 1 {
				t.InstanceID = gear[0].ID
			}
		default:
			return t, ErrInvalid
		}
		if err := expectRows(tx.Create(&t), 1); err != nil {
			return t, err
		}
		return t, tradeWallet(tx, buyer, t, -total, "shop_buy", "商城购买")
	})
}
