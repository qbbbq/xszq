package game

import (
	"fmt"
	"testing"
)

func TestItemLegacyGuard(t *testing.T) {
	t.Run("versioned", func(t *testing.T) { testLegacyItems(t, false) })
	t.Run("missingVersions", func(t *testing.T) { testLegacyItems(t, true) })
}

func testLegacyItems(t *testing.T, missingVersions bool) {
	s, a, _ := demoAccount(t)
	db := s.db
	check(t, db.Exec("DROP TABLE IF EXISTS game_item_versions").Error)
	check(t, db.Exec("DROP TABLE IF EXISTS game_item_permissions").Error)
	check(t, db.Exec("DELETE FROM game_shop_products").Error)
	old := Product{Asset: Asset{Kind: "item", Item: 8}, Name: "至尊强化卡"}
	check(t, db.Create(&ShopProduct{Product: old, Enabled: true, Stock: 99, UnitPrice: 2500}).Error)
	if missingVersions {
		check(t, db.Exec("ALTER TABLE game_shop_products DROP COLUMN quote_version").Error)
		check(t, db.Exec("ALTER TABLE game_shop_products DROP COLUMN stock_version").Error)
	}
	for i := 1; i <= 9; i++ {
		check(t, db.Create(&gameItem{OwnerID: a, Item: i, Quantity: int64(i), Locked: i == 2}).Error)
	}
	l := Listing{Product: old, SellerID: a, Quantity: 10, Remaining: 7, Status: "active", ExpiresAt: 4102444800000}
	check(t, db.Create(&l).Error)
	check(t, db.Create(&Trade{Product: old, Quantity: 3, SellerID: a, ListingID: l.ID}).Error)
	if CheckItemSchema(db) != ErrItemUpgradeRequired || Migrate(db) != ErrItemUpgradeRequired {
		t.Fatal("legacy store started without confirmation")
	}
	check(t, db.Exec(`CREATE TRIGGER fail_seed BEFORE INSERT ON game_shop_products BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	if ConvertLegacyItems(db) == nil {
		t.Fatal("expected rollback")
	}
	if missingVersions && (db.Migrator().HasColumn(&ShopProduct{}, "QuoteVersion") || db.Migrator().HasColumn(&ShopProduct{}, "StockVersion")) {
		t.Fatal("shop schema changed despite rollback")
	}
	check(t, db.First(&l, l.ID).Error)
	if l.Status != "active" {
		t.Fatal(l)
	}
	check(t, db.Exec("DROP TRIGGER fail_seed").Error)
	for range 2 {
		check(t, ConvertLegacyItems(db))
		var seeded []ShopProduct
		check(t, db.Find(&seeded).Error)
		for _, p := range seeded {
			if p.QuoteVersion != 1 || p.StockVersion != 1 {
				t.Fatal("missing shop revisions before startup", p)
			}
		}
		check(t, Migrate(db))
		check(t, CheckItemSchema(db))
		y := snapshot(t, New(db, false), a)
		if y.Items[0].Available != 36 || !y.Items[0].Locked || y.Items[0].Frozen != 0 || y.Items[1].Available != 9 || y.Wallet.Films != 10 {
			t.Fatal(y.Items)
		}
		check(t, db.First(&l, l.ID).Error)
		var tr Trade
		check(t, db.First(&tr).Error)
		if l.Status != "forced" || l.Remaining != 7 || tr.Product != old {
			t.Fatal(l, tr)
		}
		var products []ShopProduct
		check(t, db.Order("id").Find(&products).Error)
		if len(products) != 3 || products[0].Enabled || products[1].Item != 101 || products[2].Item != 102 {
			t.Fatal(products)
		}
	}
}

func TestItemPermissionKeepsShopAndUse(t *testing.T) {
	s, _, _ := demoAccount(t)
	owner := marketBuyer(t, s, "shopper")
	product := func() ShopProduct {
		t.Helper()
		page, err := s.Shop(owner, ExchangeFilter{Status: "permanent", Name: "普通强化卡"})
		check(t, err)
		if len(page.Products) != 1 || page.Products[0].Item != NormalItem {
			t.Fatal(page)
		}
		return page.Products[0]
	}
	p := product()
	_, err := s.AdminSetItemPermission("admin", "off", ItemPermission{Item: NormalItem, Tradable: false})
	check(t, err)
	if after := product(); after != p {
		t.Fatal("permission changed shop", p, after)
	}
	_, err = s.BuyProduct(owner, "buy", ShopPurchase{p.ID, 2, p.UnitPrice, p.QuoteVersion})
	check(t, err)
	_, err = s.CreateListing(owner, "list", ListingInput{Asset: Asset{Kind: "item", Item: NormalItem}, Quantity: 1, UnitPrice: 100})
	wantError(t, err, ErrInvalid)
	x := snapshot(t, s, owner)
	r := apply(t, s, owner, "use", Action{Kind: "enhance", CardID: x.Cards[0].ID, Item: NormalItem, ExpectedLevel: 1})
	y := snapshot(t, s, owner)
	if !r.Success || !r.MaterialConsumed || y.Items[0].Tradable || y.Items[0].Available != 1 || y.Wallet.Vouchers != 9800 {
		t.Fatal(r, y.Items[0], y.Wallet)
	}
	p.Stock -= 2
	p.StockVersion++
	if after := product(); after != p {
		t.Fatal("unexpected shop change", p, after)
	}
}

func TestItemPermissionConcurrentBuy(t *testing.T) {
	s, seller, _ := demoAccount(t)
	buyer := marketBuyer(t, s, "buyer")
	_, err := s.AdminGrantItem(seller, "admin", "grant", NormalItem, 5)
	check(t, err)
	l, err := s.CreateListing(seller, "list", ListingInput{Asset: Asset{Kind: "item", Item: NormalItem}, Quantity: 5, UnitPrice: 100})
	check(t, err)
	start := make(chan struct{})
	buy, disable := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		_, err := s.BuyListing(buyer, "buy", Purchase{l.ID, 2, 100})
		buy <- err
	}()
	go func() {
		<-start
		_, err := s.AdminSetItemPermission("admin", "off", ItemPermission{Item: NormalItem, Tradable: false})
		disable <- err
	}()
	close(start)
	buyErr, offErr := <-buy, <-disable
	check(t, offErr)
	var sold int64
	if buyErr == nil {
		sold = 2
	} else {
		wantError(t, buyErr, ErrConflict)
	}
	x, y := snapshot(t, s, seller), snapshot(t, s, buyer)
	check(t, s.db.First(&l, l.ID).Error)
	if l.Status != "forced" || l.Remaining != 5-sold || x.Items[0].Tradable || x.Items[0].Frozen != 0 || x.Items[0].Available != 5-sold || y.Items[0].Available != sold || y.Items[0].Frozen != 0 {
		t.Fatal(l, x.Items[0], y.Items[0])
	}
	if x.Wallet.Vouchers != sold*95 || y.Wallet.Vouchers != 10000-sold*100 {
		t.Fatal("incorrect settlement after 5% fee", x.Wallet, y.Wallet)
	}
	_, err = s.AdminSetItemPermission("admin", "on", ItemPermission{Item: NormalItem, Tradable: true})
	check(t, err)
	_, err = s.BuyListing(buyer, "stale", Purchase{l.ID, 1, 100})
	wantError(t, err, ErrConflict)
}

func TestItemChances(t *testing.T) {
	s, a, x := demoAccount(t)
	s.roll = func() (int, error) { return 0, nil }
	for i, item := range []int{101, 102} {
		_, err := s.AdminGrantItem(a, "admin", fmt.Sprint(item), item, 8)
		check(t, err)
		for j, want := range []int{10000, 8500, 7000, 5500, 4000, 3000, 2000, 1000} {
			if item == 102 {
				want = min(10000, want+2000)
			}
			r := apply(t, s, a, fmt.Sprintf("%d:%d", item, j), Action{Kind: "enhance", CardID: x.Cards[i].ID, Item: item, ExpectedLevel: j + 1})
			if !r.Success || r.Chance != want {
				t.Fatal(item, j, r)
			}
		}
	}
}

func TestItemFilm(t *testing.T) {
	s, a, x := demoAccount(t)
	b := marketBuyer(t, s, "buyer")
	in := ListingInput{Asset: Asset{Kind: "item", Item: 106}, Quantity: int64(x.Wallet.Films), UnitPrice: 10}
	l, err := s.CreateListing(a, "film", in)
	check(t, err)
	_, err = s.BuyListing(b, "buy", Purchase{l.ID, 2, 10})
	check(t, err)
	act := Action{Kind: "enhance", CardID: x.Cards[0].ID, MaterialID: x.Cards[1].ID, Film: true, ExpectedLevel: 1}
	_, err = s.Apply(a, "blocked", act)
	wantError(t, err, ErrInvalid)
	y, z := snapshot(t, s, a), snapshot(t, s, b)
	if y.Wallet.Films != 8 || y.Items[5].Available != 0 || y.Items[5].Frozen != 8 || z.Wallet.Films != 12 || z.Items[5].Available != 12 {
		t.Fatal(y.Items, z.Items)
	}
	off := ItemPermission{Item: 106, Tradable: false}
	for range 2 {
		_, err = s.AdminSetItemPermission("op", "off", off)
		check(t, err)
	}
	stock, err := s.AdminGrantItem(a, "op", "gift", 106, 1)
	check(t, err)
	if stock.Frozen != 0 || stock.Available != 9 || stock.Tradable {
		t.Fatal(stock)
	}
	_, err = s.BuyListing(b, "again", Purchase{l.ID, 1, 10})
	wantError(t, err, ErrConflict)
	in.Quantity = 1
	_, err = s.CreateListing(a, "again", in)
	wantError(t, err, ErrInvalid)
	apply(t, s, a, "lock", Action{Kind: "lock", Item: 106})
	_, err = s.Apply(a, "locked", act)
	wantError(t, err, ErrInvalid)
	apply(t, s, a, "unlock", Action{Kind: "unlock", Item: 106})
	apply(t, s, a, "use", act)
	_, err = s.AdminSetItemPermission("op", "on", ItemPermission{Item: 106, Tradable: true})
	check(t, err)
	_, err = s.CreateListing(a, "open", in)
	check(t, err)
}
