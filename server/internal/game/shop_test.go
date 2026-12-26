package game

import (
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestShopRefreshBuyOverlap(t *testing.T) {
	for _, first := range []string{"refresh", "buy"} {
		t.Run(first, func(t *testing.T) {
			s, _, _ := demoAccount(t)
			owner := marketBuyer(t, s, "overlap")
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			s.shopNow = func() time.Time { return now }
			f := ExchangeFilter{Status: "daily", Kind: "gear"}
			page, err := s.Shop(owner, f)
			check(t, err)
			p := page.Products[0]
			req := ShopPurchase{p.ID, 1, p.UnitPrice, p.QuoteVersion}
			// The first operation has the exchange lock when it reads the clock.
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			s.shopNow = func() time.Time { once.Do(func() { close(entered); <-release }); return now }
			bought, refreshed := make(chan error, 1), make(chan error, 1)
			buy := func() { _, err := s.BuyProduct(owner, "buy", req); bought <- err }
			refresh := func() { _, err := s.AdminRefreshShop("op", "refresh"); refreshed <- err }
			a, b := buy, refresh
			if first == "refresh" {
				a, b = b, a
			}
			go a()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				close(release)
				t.Fatal("first operation did not reach clock")
			}
			started := make(chan struct{})
			go func() { close(started); b() }()
			<-started
			close(release)
			check(t, <-refreshed)
			err = <-bought
			var sales int64
			if first == "refresh" {
				wantError(t, err, ErrConflict)
			} else {
				check(t, err)
				sales = 1
				_, err = s.BuyProduct(owner, "buy", req)
				check(t, err)
			}
			_, err = s.BuyProduct(owner, "late", req)
			wantError(t, err, ErrConflict)
			after, err := s.Shop(owner, f)
			check(t, err)
			h, err := s.ExchangeHistory(owner, ExchangeFilter{})
			check(t, err)
			if after.Batch.ID != page.Batch.ID+1 || after.Products[0].Stock != 1 || h.Total != sales || snapshot(t, s, owner).Wallet.Vouchers != 10000-sales*p.UnitPrice {
				t.Fatal(after, h)
			}
		})
	}
}

func TestShopStaleQuote(t *testing.T) {
	s, _, _ := demoAccount(t)
	owner := marketBuyer(t, s, "quote")
	card := catalogInput()
	_, err := s.CreateCatalogPlayer(card)
	check(t, err)
	input := ShopInput{Kind: "card", VersionID: card.ID, Level: 1, Stock: 3, UnitPrice: 50, Enabled: true}
	p, err := s.AdminSaveProduct("op", "create", input)
	check(t, err)
	order := ShopPurchase{ProductID: p.ID, Quantity: 1, UnitPrice: p.UnitPrice, QuoteVersion: p.QuoteVersion}
	input.QuoteVersion, input.StockVersion = p.QuoteVersion, p.StockVersion
	input.ID = p.ID
	input.Enabled = false
	off, err := s.AdminSaveProduct("op", "off", input)
	check(t, err)
	card.Name = "new name"
	_, err = s.UpdateCatalogPlayer(card.ID, card.PlayerFields)
	check(t, err)
	input.Enabled = true
	_, err = s.AdminSaveProduct("op", "old-edit", input)
	wantError(t, err, ErrConflict)
	input.QuoteVersion, input.StockVersion = off.QuoteVersion, off.StockVersion
	current, err := s.AdminSaveProduct("op", "on", input)
	check(t, err)
	if current.Name != card.Name {
		t.Fatal(current)
	}
	_, err = s.BuyProduct(owner, "stale", order)
	wantError(t, err, ErrConflict)
	if snapshot(t, s, owner).Wallet.Vouchers != 10000 {
		t.Fatal("charged stale quote")
	}
	order.QuoteVersion = current.QuoteVersion
	tr, err := s.BuyProduct(owner, "new", order)
	check(t, err)
	if tr.Name != card.Name {
		t.Fatal(tr)
	}
}

func TestShopStaleInventory(t *testing.T) {
	s, _, _ := demoAccount(t)
	owner := marketBuyer(t, s, "inventory")
	edit := ShopInput{Kind: "item", Item: 103, Stock: 4, UnitPrice: 10, Enabled: true}
	p, err := s.AdminSaveProduct("op", "create", edit)
	check(t, err)
	edit.ID = p.ID
	edit.QuoteVersion, edit.StockVersion = p.QuoteVersion, p.StockVersion
	order := ShopPurchase{ProductID: p.ID, Quantity: 1, UnitPrice: p.UnitPrice, QuoteVersion: p.QuoteVersion}
	for _, key := range []string{"first", "second"} {
		_, err = s.BuyProduct(owner, key, order)
		check(t, err)
	}
	edit.UnitPrice = 20
	_, err = s.AdminSaveProduct("op", "stale", edit)
	wantError(t, err, ErrConflict)
	edit.Enabled = false
	_, err = s.AdminSaveProduct("op", "disable", edit)
	wantError(t, err, ErrConflict)
	var current ShopProduct
	check(t, s.db.First(&current, p.ID).Error)
	if current.Stock != 2 || !current.Enabled || current.UnitPrice != 10 || current.QuoteVersion != p.QuoteVersion || current.StockVersion != p.StockVersion+2 {
		t.Fatal(current)
	}
	edit.StockVersion = current.StockVersion
	edit.Stock = current.Stock
	saved, err := s.AdminSaveProduct("op", "fresh", edit)
	check(t, err)
	if saved.Enabled || saved.Stock != 2 {
		t.Fatal(saved)
	}
}

func TestShopCatalogClock(t *testing.T) {
	s := New(database(t), true)
	now := time.Date(2001, 1, 1, 15, 59, 59, 0, time.UTC)
	s.shopNow = func() time.Time { return now }
	card := catalogInput()
	_, err := s.CreateCatalogPlayer(card)
	check(t, err)
	batch, err := s.AdminRefreshShop("op", "refresh")
	check(t, err)
	check(t, s.db.Create(&ShopProduct{BatchID: batch.ID, Product: Product{VersionID: card.ID, Asset: Asset{Kind: "card"}}, Enabled: true}).Error)
	p, err := s.CatalogPlayer(card.ID)
	check(t, err)
	if p.Deletable {
		t.Fatal("live batch not protected")
	}
	_, err = s.UpdateCatalogPlayer(card.ID, card.PlayerFields)
	wantError(t, err, ErrProtected)
	wantError(t, s.DeleteCatalogPlayer(card.ID), ErrProtected)
	now = now.Add(time.Second)
	check(t, s.DeleteCatalogPlayer(card.ID))
}

func TestShopRestartAndRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shop.db")
	open := func() *Service {
		db, err := gorm.Open(gormlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		check(t, err)
		pool, err := db.DB()
		check(t, err)
		t.Cleanup(func() { pool.Close() })
		check(t, Migrate(db))
		check(t, migrateCustomGrowth(db))
		return New(db, true)
	}
	s := open()
	check(t, s.db.Exec("ALTER TABLE game_shop_products DROP COLUMN quote_version").Error)
	check(t, s.db.Exec("ALTER TABLE game_shop_products DROP COLUMN stock_version").Error)
	check(t, Migrate(s.db))
	owner := marketBuyer(t, s, "restart")
	in := ShopInput{ID: 1, Kind: "item", Item: 101, UnitPrice: 30, Stock: 4, Enabled: true, QuoteVersion: 1, StockVersion: 1}
	product, err := s.AdminSaveProduct("op", "edit", in)
	check(t, err)
	page, err := s.Shop(owner, ExchangeFilter{})
	check(t, err)
	check(t, s.db.Exec(`CREATE TRIGGER fail_message BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	req := ShopPurchase{1, 2, 30, product.QuoteVersion}
	_, err = s.BuyProduct(owner, "buy", req)
	if err == nil {
		t.Fatal("expected rollback")
	}
	snap := snapshot(t, s, owner)
	if snap.Items[0].Available != 0 || snap.Wallet.Vouchers != 10000 {
		t.Fatal(snap.Items)
	}
	check(t, s.db.Exec(`DROP TRIGGER fail_message`).Error)
	tr, err := s.BuyProduct(owner, "buy", req)
	check(t, err)
	pool, err := s.db.DB()
	check(t, err)
	check(t, pool.Close())
	s = open()
	replay, err := s.BuyProduct(owner, "buy", req)
	check(t, err)
	if replay != tr {
		t.Fatal(replay)
	}
	after, err := s.Shop(owner, ExchangeFilter{Status: "permanent", Name: "普通强化卡"})
	check(t, err)
	if after.Batch != page.Batch || after.Total != 1 || after.Products[0].Stock != 2 || after.Products[0].UnitPrice != 30 || after.Products[0].QuoteVersion != product.QuoteVersion || after.Products[0].StockVersion != product.StockVersion+1 {
		t.Fatal(after)
	}
	var n int64
	for _, model := range []any{&Trade{}, &gameMessage{}, &gameWalletEntry{}} {
		check(t, s.db.Model(model).Count(&n).Error)
		if n != 1 {
			t.Fatalf("%T: %d", model, n)
		}
	}
}

func TestShopDaily(t *testing.T) {
	s, id, _ := demoAccount(t)
	now := time.Date(2026, 12, 22, 15, 59, 59, 0, time.UTC)
	s.shopNow = func() time.Time { return now }
	f := ExchangeFilter{Status: "daily", PageSize: 50}
	p, err := s.Shop(id, f)
	check(t, err)
	counts := map[int]int{}
	for _, v := range p.Products {
		counts[v.Quality]++
		if v.BatchID != p.Batch.ID || v.Kind == "card" && v.Level != 1 {
			t.Fatal(v)
		}
	}
	if !reflect.DeepEqual(counts, map[int]int{8: 1, 5: 3, 6: 3, 4: 4, 3: 4, 2: 5, 0: 4}) || p.Batch.ExpiresAt != now.Add(time.Second).UnixMilli() {
		t.Fatal(counts, p.Batch)
	}
	cfg, err := s.DailyConfig()
	check(t, err)
	for _, bad := range []int{1, 7} {
		cfg.Tiers[0].Quality = bad
		_, err = s.AdminSetDailyConfig("op", "bad", cfg)
		wantError(t, err, ErrInvalid)
	}
	cfg.Tiers[0].Quality = 8
	cfg.Tiers[0].Weights = []int64{0, 0, 0, 0, 0, 0, 0, 0, 1}
	cfg.Tiers[0].Multipliers[8] = 150
	_, err = s.AdminSetDailyConfig("op", "config", cfg)
	check(t, err)
	check(t, Migrate(s.db))
	again, err := s.Shop(id, f)
	check(t, err)
	if !reflect.DeepEqual(p, again) {
		t.Fatal("migration reset batch")
	}
	now = now.Add(time.Second)
	stale := func(v ShopProduct) {
		_, err := s.BuyProduct(id, "stale", ShopPurchase{v.ID, 1, v.UnitPrice, v.QuoteVersion})
		wantError(t, err, ErrConflict)
	}
	stale(p.Products[0])
	f.Quality = 8
	next, err := s.Shop(id, f)
	check(t, err)
	if next.Batch == p.Batch || next.Total != 1 || next.Products[0].Level != 9 || next.Products[0].UnitPrice != 7500 {
		t.Fatal(next)
	}
	b, err := s.AdminRefreshShop("op", "refresh")
	check(t, err)
	repeat, err := s.AdminRefreshShop("op", "refresh")
	check(t, err)
	if repeat != b || b == next.Batch {
		t.Fatal(b, repeat)
	}
	stale(next.Products[0])
}

func supplyPage(t *testing.T, s *Service, owner uint64) (ShopProduct, ShopProduct) {
	t.Helper()
	p, err := s.Shop(owner, ExchangeFilter{Status: "permanent", Kind: "item", PageSize: 50})
	check(t, err)
	var film, water ShopProduct
	for _, v := range p.Products {
		if v.BatchID != 0 || !v.Enabled || v.QuoteVersion < 1 || v.StockVersion < 1 {
			t.Fatal(v)
		}
		switch {
		case v.Kind == "item" && v.Item == FilmItem:
			film = v
		case v.Kind == "drink":
			water = v
		}
	}
	if p.Total != 4 || len(p.Products) != 4 || film.ID == 0 || water.ID == 0 || !film.Unlimited || !water.Unlimited ||
		film.UnitPrice != 50 || film.Name != "卡牌保护膜" || water.UnitPrice != 10 || water.Name != "体力水" || water.Item != 0 {
		t.Fatalf("常驻商品错误: %+v", p.Products)
	}
	return film, water
}

func TestShopSuppliesRotation(t *testing.T) {
	s, owner, _ := demoAccount(t)
	now := time.Date(2026, 12, 23, 15, 59, 59, 0, time.UTC)
	s.shopNow = func() time.Time { return now }
	f := ExchangeFilter{Status: "daily", PageSize: 50}
	first, err := s.Shop(owner, f)
	check(t, err)
	film, water := supplyPage(t, s, owner)
	same, err := s.Shop(owner, f)
	check(t, err)
	if !reflect.DeepEqual(first, same) {
		t.Fatal("常驻查询改动了当日批次")
	}
	now = now.Add(time.Second)
	next, err := s.Shop(owner, f)
	check(t, err)
	if next.Batch.ID == first.Batch.ID {
		t.Fatal("跨日未刷新")
	}
	for _, page := range []ShopPage{first, next} {
		if page.Total != 24 || len(page.Products) != 24 {
			t.Fatal(page.Total)
		}
		for _, v := range page.Products {
			if v.BatchID != page.Batch.ID || v.Kind == "drink" || v.Item == FilmItem {
				t.Fatal(v)
			}
		}
	}
	a, b := supplyPage(t, s, owner)
	if a != film || b != water {
		t.Fatal("轮换覆盖常驻报价")
	}
}

func TestShopSuppliesExisting(t *testing.T) {
	s, owner, _ := demoAccount(t)
	old, err := s.AdminSaveProduct("op", "existing-film", ShopInput{
		Kind: "item", Item: FilmItem, UnitPrice: 50, Stock: 7, Enabled: true,
	})
	check(t, err)
	film, water := supplyPage(t, s, owner)
	old.Unlimited = true
	if film != old {
		t.Fatal(film, old)
	}
	check(t, Migrate(s.db))
	check(t, CheckItemSchema(s.db))
	a, b := supplyPage(t, s, owner)
	if a != old || b != water {
		t.Fatal(a, b)
	}
}

func TestShopSuppliesReprice(t *testing.T) {
	s, _, _ := demoAccount(t)
	id := marketBuyer(t, s, "reprice")
	film, _ := supplyPage(t, s, id)
	edit := ShopInput{ID: film.ID, Kind: "item", Item: FilmItem, UnitPrice: 65, Enabled: true,
		QuoteVersion: film.QuoteVersion, StockVersion: film.StockVersion}
	updated, err := s.AdminSaveProduct("op", "reprice", edit)
	check(t, err)
	page, err := s.AdminShop(ExchangeFilter{Status: "permanent", Name: "保护膜"})
	check(t, err)
	if page.Total != 1 || page.Products[0].ID != film.ID || page.Products[0].UnitPrice != 65 {
		t.Fatal("调价后应保留原商品和新价格", page.Total)
	}
	_, err = s.BuyProduct(id, "stale", ShopPurchase{film.ID, 1, 50, film.QuoteVersion})
	wantError(t, err, ErrConflict)
	limited, err := s.AdminSaveProduct("op", "limited", ShopInput{Kind: "item", Item: FilmItem, UnitPrice: 50, Stock: 1, Enabled: true})
	check(t, err)
	_, err = s.BuyProduct(id, "new", ShopPurchase{updated.ID, 2, 65, updated.QuoteVersion})
	check(t, err)
	order := ShopPurchase{limited.ID, 1, 50, limited.QuoteVersion}
	_, err = s.BuyProduct(id, "last", order)
	check(t, err)
	_, err = s.BuyProduct(id, "sold", order)
	wantError(t, err, ErrConflict)
	if snapshot(t, s, id).Wallet.Vouchers != 9820 {
		t.Fatal("调价或限量扣款错误")
	}
}

func TestShopSuppliesDepleted(t *testing.T) {
	s, _, _ := demoAccount(t)
	id := marketBuyer(t, s, "depleted")
	film, water := supplyPage(t, s, id)
	check(t, s.db.Model(&ShopProduct{}).Where("id IN ?", []uint64{film.ID, water.ID}).Update("stock", 0).Error)
	for _, p := range []ShopProduct{film, water} {
		_, err := s.BuyProduct(id, p.Kind, ShopPurchase{p.ID, 2, p.UnitPrice, p.QuoteVersion})
		check(t, err)
	}
	a, b := supplyPage(t, s, id)
	if a.Stock != 0 || b.Stock != 0 || a.StockVersion != film.StockVersion || b.StockVersion != water.StockVersion {
		t.Fatal("无限商品不应改写库存")
	}
}

func TestShopSuppliesBuy(t *testing.T) {
	s, _, _ := demoAccount(t)
	id := marketBuyer(t, s, "supplies")
	film, water := supplyPage(t, s, id)
	before := snapshot(t, s, id)
	for _, p := range []ShopProduct{film, water} {
		req := ShopPurchase{p.ID, 2, p.UnitPrice, p.QuoteVersion}
		tr, err := s.BuyProduct(id, p.Kind, req)
		check(t, err)
		again, err := s.BuyProduct(id, p.Kind, req)
		check(t, err)
		if tr != again || tr.Total != 2*p.UnitPrice || tr.Remaining != -1 {
			t.Fatal(tr, again)
		}
		req.Quantity = 1
		_, err = s.BuyProduct(id, p.Kind, req)
		wantError(t, err, ErrConflict)
	}
	after := snapshot(t, s, id)
	i := FilmItem - NormalItem
	if after.Wallet.Vouchers != 9880 || after.Wallet.Films != before.Wallet.Films+2 ||
		after.Items[i].Available != before.Items[i].Available+2 || len(after.Items) != len(before.Items) {
		t.Fatal(after.Wallet, after.Items)
	}
	a, b := supplyPage(t, s, id)
	if a != film || b != water {
		t.Fatal(a, b)
	}
	h, err := s.ExchangeHistory(id, ExchangeFilter{Direction: "system", Kind: "item"})
	check(t, err)
	if h.Total != 2 || len(h.Trades) != 2 || h.Trades[0].Delta != -20 || h.Trades[1].Delta != -100 {
		t.Fatal(h)
	}
	st, err := s.Stamina(id)
	check(t, err)
	if st != (StaminaView{Energy: 20, Drinks: 5}) {
		t.Fatal(st)
	}
	for range 2 {
		used, err := s.Drink(id, "use-one")
		check(t, err)
		if used != (StaminaView{Energy: 25, Drinks: 4}) {
			t.Fatal(used)
		}
	}
	if snapshot(t, s, id).Wallet.Vouchers != 9880 {
		t.Fatal("使用再次扣款")
	}
}

func TestShopSuppliesRollback(t *testing.T) {
	s, _, _ := demoAccount(t)
	for _, kind := range []string{"item", "drink"} {
		id := marketBuyer(t, s, "reject"+kind)
		film, water := supplyPage(t, s, id)
		p := film
		if kind == "drink" {
			p = water
		}
		before := snapshot(t, s, id)
		st, err := s.Stamina(id)
		check(t, err)
		req := ShopPurchase{p.ID, 10000/p.UnitPrice + 1, p.UnitPrice, p.QuoteVersion}
		_, err = s.BuyProduct(id, "poor", req)
		wantError(t, err, ErrInsufficientBalance)
		req.Quantity = 1
		bad := req
		bad.UnitPrice++
		_, err = s.BuyProduct(id, "price", bad)
		wantError(t, err, ErrConflict)
		bad = req
		bad.QuoteVersion++
		_, err = s.BuyProduct(id, "quote", bad)
		wantError(t, err, ErrConflict)
		check(t, s.db.Exec(`CREATE TRIGGER fail_supply BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
		_, err = s.BuyProduct(id, "retry", req)
		if err == nil {
			t.Fatal("未回滚")
		}
		check(t, s.db.Exec(`DROP TRIGGER fail_supply`).Error)
		a, b := supplyPage(t, s, id)
		after := snapshot(t, s, id)
		got, err := s.Stamina(id)
		check(t, err)
		h, err := s.ExchangeHistory(id, ExchangeFilter{Direction: "system"})
		check(t, err)
		if h.Total != 0 || a != film || b != water || got != st ||
			!reflect.DeepEqual(before.Wallet, after.Wallet) || !reflect.DeepEqual(before.Items, after.Items) {
			t.Fatal(kind, h, got, after.Wallet)
		}
		_, err = s.BuyProduct(id, "retry", req)
		check(t, err)
	}
}

func TestShopSale(t *testing.T) {
	s, _, _ := demoAccount(t)
	a, b := marketBuyer(t, s, "buyer1"), marketBuyer(t, s, "buyer2")
	page, err := s.Shop(a, ExchangeFilter{Status: "permanent", PageSize: 10})
	check(t, err)
	if page.Total != 4 {
		t.Fatal(page)
	}
	price := map[int]int64{}
	for _, v := range page.Products {
		price[v.Item] = v.UnitPrice
		if v.Unlimited != (v.Kind == "drink" || v.Item == FilmItem) || !v.Unlimited && v.Stock != 10000 || v.Quality != 0 {
			t.Fatal(v)
		}
	}
	if price[101] != 100 || price[102] != 1000 {
		t.Fatal(price)
	}
	in := ShopInput{Kind: "item", Item: 109, UnitPrice: 500, Stock: 2, Enabled: true}
	v, err := s.AdminSaveProduct("op", "create", in)
	check(t, err)
	_, err = s.BuyProduct(a, "wrong", ShopPurchase{v.ID, 2, 499, v.QuoteVersion})
	wantError(t, err, ErrConflict)
	_, err = s.BuyProduct(a, "many", ShopPurchase{v.ID, 3, 500, v.QuoteVersion})
	wantError(t, err, ErrConflict)
	results := make(chan error, 2)
	buy := ShopPurchase{v.ID, 2, 500, v.QuoteVersion}
	for _, owner := range []uint64{a, b} {
		go func() { _, err := s.BuyProduct(owner, "sale", buy); results <- err }()
	}
	x, y := <-results, <-results
	if !(x == nil && y == ErrConflict || y == nil && x == ErrConflict) {
		t.Fatal(x, y)
	}
	h, err := s.AdminExchangeHistory(ExchangeFilter{Direction: "system"})
	check(t, err)
	if h.Total != 1 {
		t.Fatal(h)
	}
	tr := h.Trades[0]
	replay, err := s.BuyProduct(tr.BuyerID, "sale", buy)
	check(t, err)
	snap := snapshot(t, s, tr.BuyerID)
	if replay != tr || tr.Fee != 0 || tr.Delta != -1000 || snap.Items[8].Available != 2 || snap.Wallet.Vouchers != 9000 {
		t.Fatal(tr, snap.Items)
	}
	for _, in := range []ShopInput{{Kind: "card", Level: 8, VersionID: 103}, {Kind: "gear", GearKind: "boots"}} {
		in.Stock = 2
		in.Enabled = true
		in.UnitPrice = 20
		v, err := s.AdminSaveProduct("op", in.Kind, in)
		check(t, err)
		if in.Kind == "card" {
			wantError(t, s.DeleteCatalogPlayer(103), ErrProtected)
		}
		tr, err := s.BuyProduct(a, in.Kind, ShopPurchase{v.ID, 1, 20, v.QuoteVersion})
		check(t, err)
		if tr.InstanceID == 0 || tr.Level != in.Level {
			t.Fatal(tr)
		}
		in.ID = v.ID
		in.Stock, in.QuoteVersion, in.StockVersion = tr.Remaining, v.QuoteVersion, v.StockVersion+1
		in.Enabled = false
		_, err = s.AdminSaveProduct("op", "disable-"+in.Kind, in)
		check(t, err)
		_, err = s.BuyProduct(a, "disabled", ShopPurchase{v.ID, 1, 20, v.QuoteVersion})
		wantError(t, err, ErrConflict)
	}
}

func TestShopInstanceOrder(t *testing.T) {
	s, _, _ := demoAccount(t)
	owner := marketBuyer(t, s, "order")
	before := snapshot(t, s, owner)
	for _, in := range []ShopInput{{Kind: "card", Level: 9, VersionID: 101}, {Kind: "gear", GearKind: "boots"}} {
		in.Enabled = true
		in.Stock = 3
		in.UnitPrice = 55
		p, err := s.AdminSaveProduct("op", in.Kind, in)
		check(t, err)
		for range 2 {
			tr, err := s.BuyProduct(owner, in.Kind, ShopPurchase{p.ID, 3, 55, p.QuoteVersion})
			check(t, err)
			if tr.Total != 165 || tr.Quantity != 3 || tr.Remaining != 0 {
				t.Fatal(tr)
			}
		}
	}
	after := snapshot(t, s, owner)
	if len(after.Cards) != len(before.Cards)+3 || len(after.Equipment) != len(before.Equipment)+3 || after.Wallet.Vouchers != 9670 || after.UnreadMessages != before.UnreadMessages+2 {
		t.Fatal(after.Wallet, after.UnreadMessages)
	}
}
