package game

import (
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func marketBuyer(t *testing.T, s *Service, name string) uint64 {
	id := register(t, s, name)
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", id).Update("vouchers", 10000).Error)
	return id
}

func TestExchangeInactiveAccount(t *testing.T) {
	for _, state := range []string{"deleted", "bot"} {
		t.Run(state, func(t *testing.T) {
			s, seller, _ := demoAccount(t)
			buyer := marketBuyer(t, s, "buyer")
			invalidate := func(id uint64) {
				if state == "deleted" {
					check(t, expectRows(s.db.Delete(&gameAccount{}, id), 1))
				} else {
					check(t, expectRows(s.db.Model(&gameAccount{}).Where("id = ?", id).Update("is_bot", true), 1))
				}
			}
			_, err := s.AdminGrantItem(seller, "admin", "grant", 105, 3)
			check(t, err)
			in := ListingInput{Asset: Asset{Kind: "item", Item: 105}, Quantity: 3, UnitPrice: 100}
			l, err := s.CreateListing(seller, "list", in)
			check(t, err)
			_, err = s.CancelListing(seller, "cancel", l.ID)
			check(t, err)
			active, err := s.CreateListing(seller, "relist", in)
			check(t, err)
			p := Purchase{ListingID: active.ID, Quantity: 1, UnitPrice: 100}
			trade, err := s.BuyListing(buyer, "buy", p)
			check(t, err)
			invalidate(seller)
			page, err := s.Listings(buyer, ExchangeFilter{SellerID: seller})
			check(t, err)
			if page.Total != 0 || len(page.Listings) != 0 {
				t.Error("inactive seller still in player listings", page)
			}
			_, err = s.BuyListing(buyer, "new", p)
			wantError(t, err, ErrUnauthorized)
			replay, err := s.BuyListing(buyer, "buy", p)
			check(t, err)
			if replay != trade || snapshot(t, s, buyer).Wallet.Vouchers != 9900 {
				t.Fatal("valid buyer lost receipt or was charged again")
			}
			invalidate(buyer)
			reject := func(op string, err error) {
				t.Helper()
				if err != ErrUnauthorized {
					t.Errorf("%s: got %v, want unauthorized", op, err)
				}
			}
			_, err = s.BuyListing(buyer, "buy", p)
			reject("buyer replay", err)
			_, err = s.CreateListing(seller, "relist", in)
			reject("listing replay", err)
			_, err = s.CancelListing(seller, "cancel", l.ID)
			reject("cancel replay", err)
			_, err = s.AdminGrantItem(seller, "admin", "grant", 105, 3)
			reject("grant replay", err)
			_, err = s.CancelListing(seller, "fresh", active.ID)
			reject("new cancellation", err)
			admin, err := s.AdminListings(ExchangeFilter{Status: "active", SellerID: seller})
			check(t, err)
			if admin.Total != 1 || admin.Listings[0].Remaining != 2 {
				t.Fatal("admin lost listing", admin)
			}
			for range 2 {
				forced, err := s.AdminCancelListing("admin", "force", active.ID)
				check(t, err)
				if forced.Status != "forced" {
					t.Fatal(forced)
				}
			}
		})
	}
}

func TestExchangeSplit(t *testing.T) {
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "market.db"))
	open := func() *Service {
		db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		check(t, err)
		pool, err := db.DB()
		check(t, err)
		t.Cleanup(func() { pool.Close() })
		check(t, Migrate(db))
		check(t, migrateCustomGrowth(db))
		return New(db, true)
	}
	s := open()
	a := register(t, s, "seller")
	b := marketBuyer(t, s, "buyer")
	for range 2 {
		_, err := s.AdminGrantItem(a, "admin", "grant", 105, 10)
		check(t, err)
	}
	in := ListingInput{Asset: Asset{Kind: "item", Item: 105}, Quantity: 10, UnitPrice: 800}
	l, err := s.CreateListing(a, "list", in)
	check(t, err)
	p := Purchase{ListingID: l.ID, Quantity: 3, UnitPrice: 800}
	_, err = s.BuyListing(a, "self", p)
	wantError(t, err, ErrInvalid)
	_, err = s.BuyListing(b, "price", Purchase{l.ID, 3, 801})
	wantError(t, err, ErrConflict)
	_, err = s.BuyListing(b, "overflow", Purchase{l.ID, math.MaxInt64, 800})
	if err == nil {
		t.Fatal("overflow")
	}
	check(t, s.db.Exec(`CREATE TRIGGER reject_sale BEFORE INSERT ON game_messages WHEN NEW.owner_id=1 BEGIN SELECT RAISE(ABORT,'rollback'); END`).Error)
	_, err = s.BuyListing(b, "buy", p)
	wantError(t, err, errInternal)
	check(t, s.db.Exec("DROP TRIGGER reject_sale").Error)
	if snapshot(t, s, b).Wallet.Vouchers != 10000 {
		t.Fatal("partial payment")
	}
	r, err := s.BuyListing(b, "buy", p)
	check(t, err)
	if r.Total != 2400 || r.Fee != 120 || r.Net != 2280 || r.Remaining != 7 {
		t.Fatal(r)
	}
	pool, err := s.db.DB()
	check(t, err)
	check(t, pool.Close())
	s = open()
	again, err := s.BuyListing(b, "buy", p)
	check(t, err)
	if again != r {
		t.Fatal(again)
	}
	p.Quantity = 1
	_, err = s.BuyListing(b, "buy", p)
	wantError(t, err, ErrConflict)
	x, y := snapshot(t, s, a), snapshot(t, s, b)
	if x.Items[4].Available != 0 || x.Items[4].Frozen != 7 || y.Items[4].Available != 3 || x.Wallet.Vouchers != 2280 || y.Wallet.Vouchers != 7600 || x.UnreadMessages != 1 || y.UnreadMessages != 1 {
		t.Fatal(x.Items, y.Items, x.Wallet, y.Wallet, x.UnreadMessages, y.UnreadMessages)
	}
	page, err := s.MyListings(a, ExchangeFilter{Name: "强化石", Kind: "item"})
	check(t, err)
	if page.Total != 1 || page.Listings[0].Remaining != 7 {
		t.Fatal(page)
	}
	h, err := s.ExchangeHistory(a, ExchangeFilter{Direction: "sell"})
	check(t, err)
	if h.Total != 1 || h.Trades[0].Delta != 2280 {
		t.Fatal(h)
	}
	_, err = s.CancelListing(b, "other", l.ID)
	if err == nil {
		t.Fatal("foreign cancel")
	}
	_, err = s.CancelListing(a, "cancel", l.ID)
	check(t, err)
	if snapshot(t, s, a).Items[4].Available != 7 {
		t.Fatal("release")
	}
}

func TestExchangeRulesAndRounding(t *testing.T) {
	s, a, x := demoAccount(t)
	b := register(t, s, "buyer")
	_, err := s.AdminGrantItem(a, "admin", "grant", 102, 3)
	check(t, err)
	in := ListingInput{Asset: Asset{Kind: "item", Item: 102}, Quantity: 3, UnitPrice: 7}
	l, err := s.CreateListing(a, "sell", in)
	check(t, err)
	if l.ExpiresAt-l.CreatedAt != 72*3600000 {
		t.Fatal(l)
	}
	r := ExchangeRules{MinPrice: 8, MaxPrice: 100, FeeBPS: 0, MaxListings: 1, Hours: 2}
	_, err = s.AdminSetExchangeRules("admin", "config", r)
	check(t, err)
	_, err = s.CreateListing(a, "cheap", in)
	wantError(t, err, ErrInvalid)
	gear := ListingInput{Asset: Asset{Kind: "gear", InstanceID: x.Equipment[0].ID}, Quantity: 1, UnitPrice: 8}
	_, err = s.CreateListing(a, "full", gear)
	wantError(t, err, ErrConflict)
	_, err = s.BuyListing(b, "poor", Purchase{l.ID, 1, 7})
	wantError(t, err, ErrInsufficientBalance)
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", b).Update("vouchers", 29).Error)
	for i, fee := range []int64{0, 0, 1} {
		trade, err := s.BuyListing(b, fmt.Sprint(i), Purchase{l.ID, 1, 7})
		check(t, err)
		if trade.Fee != fee {
			t.Fatal(trade)
		}
	}
	l, err = s.CreateListing(a, "boots", gear)
	check(t, err)
	if l.FeeBPS != 0 || l.ExpiresAt-l.CreatedAt != 7200000 {
		t.Fatal(l)
	}
	_, err = s.BuyListing(b, "boots", Purchase{l.ID, 1, 8})
	check(t, err)
	var g gameGear
	check(t, s.db.First(&g, gear.InstanceID).Error)
	if g.OwnerID != b || g.Kind != "boots" {
		t.Fatal(g)
	}
	h, err := s.ExchangeHistory(b, ExchangeFilter{Page: 2, PageSize: 2})
	check(t, err)
	if h.Total != 4 || len(h.Trades) != 2 || h.Trades[0].Delta != -7 {
		t.Fatal(h)
	}
}

func TestExchangeCatalogSnapshot(t *testing.T) {
	s, a, _ := demoAccount(t)
	b := marketBuyer(t, s, "buyer")
	p := catalogInput()
	_, err := s.CreateCatalogPlayer(p)
	check(t, err)
	c := gameCard{OwnerID: a, VersionID: p.ID, Level: 9, Experience: 4321}
	check(t, s.db.Create(&c).Error)
	l, err := s.CreateListing(a, "sell", ListingInput{Asset: Asset{Kind: "card", InstanceID: c.ID}, Quantity: 1, UnitPrice: 10})
	check(t, err)
	page, err := s.Listings(b, ExchangeFilter{Position: "LW", Level: 9, MinPrice: 10, MaxPrice: 10})
	check(t, err)
	if page.Total != 1 {
		t.Errorf("missing secondary position: %+v", page)
	} else if page.Listings[0].Experience != c.Experience {
		t.Fatal("listing missing training experience")
	}
	p.Name = "改名"
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	wantError(t, err, ErrProtected)
	_, err = s.BuyListing(b, "buy", Purchase{l.ID, 1, 10})
	check(t, err)
	var bought gameCard
	check(t, s.db.Where("owner_id = ?", b).First(&bought, c.ID).Error)
	if bought.Experience != c.Experience {
		t.Fatal("trade changed card experience", bought)
	}
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	apply(t, s, b, "consume", Action{Kind: "dismantle", CardID: c.ID, ExpectedLevel: 9})
	wantError(t, s.DeleteCatalogPlayer(p.ID), ErrProtected)
	h, err := s.ExchangeHistory(b, ExchangeFilter{Position: "LW"})
	check(t, err)
	if h.Total != 1 || h.Trades[0].Name != l.Name || h.Trades[0].Level != 9 || h.Trades[0].Experience != c.Experience {
		t.Fatal(h)
	}
}

func TestExchangeRace(t *testing.T) {
	s, a, x := demoAccount(t)
	b, c := marketBuyer(t, s, "buyer"), marketBuyer(t, s, "other")
	for i := 0; i < 2; i++ {
		id := x.Cards[i].ID
		l, err := s.CreateListing(a, fmt.Sprint(i), ListingInput{Asset: Asset{Kind: "card", InstanceID: id}, Quantity: 1, UnitPrice: 10})
		check(t, err)
		for _, act := range []Action{{Kind: "use", CardID: id}, {Kind: "dismantle", CardID: id, ExpectedLevel: 1}, {Kind: "lock", CardID: id}, {Kind: "enhance", CardID: x.Cards[3].ID, MaterialID: id, ExpectedLevel: 1}} {
			_, err = s.Apply(a, "blocked", act)
			wantError(t, err, ErrInvalid)
		}
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for _, owner := range []uint64{b, c} {
			wg.Add(1)
			go func(owner uint64) {
				defer wg.Done()
				key := fmt.Sprintf("race%d", i)
				var err error
				if i == 1 && owner == c {
					_, err = s.CancelListing(a, key, l.ID)
				} else {
					_, err = s.BuyListing(owner, key, Purchase{l.ID, 1, 10})
				}
				results <- err
			}(owner)
		}
		wg.Wait()
		e1, e2 := <-results, <-results
		if (e1 == nil) == (e2 == nil) {
			t.Fatal(e1, e2)
		}
		var card gameCard
		check(t, s.db.First(&card, id).Error)
		if i == 0 && card.OwnerID == a || card.VersionID != x.Cards[i].VersionID {
			t.Fatal(card)
		}
	}
}

func TestExchangeLocksAndEnhance(t *testing.T) {
	s, a, x := demoAccount(t)
	id := x.Cards[0].ID
	q := 101
	for i := 101; i <= 109; i++ {
		_, err := s.AdminGrantItem(a, "admin", fmt.Sprint(i), i, 2)
		check(t, err)
	}
	apply(t, s, a, "lock", Action{Kind: "lock", Item: q})
	for _, i := range []int{q, 103, 9} {
		_, err := s.Apply(a, "no", Action{Kind: "enhance", Item: i, CardID: id, ExpectedLevel: 1})
		wantError(t, err, ErrInvalid)
	}
	apply(t, s, a, "unlock", Action{Kind: "unlock", Item: q})
	apply(t, s, a, "ok", Action{Kind: "enhance", Item: q, CardID: id, ExpectedLevel: 1})
	s.roll = func() (int, error) { return 9999, nil }
	r := apply(t, s, a, "boost", Action{Kind: "enhance", Item: 102, CardID: id, ExpectedLevel: 2})
	if !r.Success || r.Chance != 10000 {
		t.Fatal(r)
	}
	r = apply(t, s, a, "film", Action{Kind: "enhance", Item: 102, CardID: id, Film: true, ExpectedLevel: 3})
	if !r.FilmConsumed || r.MaterialConsumed || r.Level != 3 || r.Chance != 9000 {
		t.Fatal(r)
	}
	apply(t, s, a, "fail", Action{Kind: "enhance", Item: 102, CardID: id, ExpectedLevel: 3})
	y := snapshot(t, s, a)
	if y.Items[1].Available != 0 || y.Items[0].Available != 1 || y.Wallet.Films != x.Wallet.Films+2-1 {
		t.Fatal(y.Items)
	}
	gear := x.Equipment[1].ID
	apply(t, s, a, "gear", Action{Kind: "lock", GearID: gear})
	in := ListingInput{Asset: Asset{Kind: "gear", InstanceID: gear}, Quantity: 1, UnitPrice: 100}
	_, err := s.CreateListing(a, "locked", in)
	wantError(t, err, ErrInvalid)
	apply(t, s, a, "free", Action{Kind: "unlock", GearID: gear})
	l, err := s.CreateListing(a, "gear1", in)
	check(t, err)
	_, err = s.Apply(a, "wear", Action{Kind: "wear_gear", GearID: gear, PlayerID: x.Players[0].ID})
	wantError(t, err, ErrInvalid)
	_, err = s.AdminCancelListing("admin", "force", l.ID)
	check(t, err)
	l, err = s.CreateListing(a, "gear2", in)
	check(t, err)
	check(t, s.db.Model(&l).Update("expires_at", 1).Error)
	_, err = s.BuyListing(marketBuyer(t, s, "late"), "late", Purchase{l.ID, 1, 100})
	wantError(t, err, ErrConflict)
	expired, err := s.AdminListings(ExchangeFilter{Status: "expired"})
	check(t, err)
	if expired.Total != 1 || expired.Listings[0].ID != l.ID || expired.Listings[0].Status != "expired" {
		t.Fatal(expired)
	}
	if snapshot(t, s, a).Equipment[1].Frozen {
		t.Fatal("expired")
	}
	apply(t, s, a, "relock", Action{Kind: "lock", GearID: gear})
}

func TestExchangeLegacyUpgrade(t *testing.T) {
	db := legacyTestDatabase(t)
	owner := legacyTestAccount(t, db, false)
	check(t, db.Exec("ALTER TABLE game_gears DROP COLUMN locked").Error)
	_, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	check(t, migrateCustomGrowth(db))
	s := New(db, false)
	x := snapshot(t, s, owner)
	if len(x.Items) != 11 || len(x.Equipment) != 3 || x.Equipment[1].Locked || !x.Cards[2].Locked || x.Wallet.Coins != 12345 {
		t.Fatal("old inventory changed")
	}
	check(t, db.Exec("ALTER TABLE game_gears DROP COLUMN locked").Error)
	check(t, Migrate(db))
	apply(t, s, owner, "lock", Action{Kind: "lock", GearID: x.Equipment[1].ID})
	check(t, Migrate(db))
	if !snapshot(t, s, owner).Equipment[1].Locked {
		t.Fatal("lock lost on restart")
	}
}

func TestExchangePartialReservation(t *testing.T) {
	s, a, x := demoAccount(t)
	_, err := s.AdminGrantItem(a, "admin", "give", 102, 4)
	check(t, err)
	_, err = s.AdminGrantItem(a, "admin", "give", 102, 5)
	wantError(t, err, ErrConflict)
	input := ListingInput{Asset: Asset{Kind: "item", Item: 102}, Quantity: 3, UnitPrice: 30}
	l, err := s.CreateListing(a, "one", input)
	check(t, err)
	again, err := s.CreateListing(a, "one", input)
	check(t, err)
	if again != l {
		t.Fatal(again)
	}
	_, err = s.CreateListing(a, "two", input)
	wantError(t, err, ErrInvalid)
	_, err = s.Apply(a, "lock", Action{Kind: "lock", Item: 102})
	wantError(t, err, ErrInvalid)
	act := Action{Kind: "enhance", CardID: x.Cards[0].ID, Item: 102, ExpectedLevel: 1}
	apply(t, s, a, "last", act)
	act.ExpectedLevel = 2
	_, err = s.Apply(a, "empty", act)
	wantError(t, err, ErrInvalid)
	items, err := s.AdminItems(a)
	check(t, err)
	if items[1].Available != 0 || items[1].Frozen != 3 {
		t.Fatal(items)
	}
	_, err = s.AdminCancelListing("admin", "force", l.ID)
	check(t, err)
	items, err = s.AdminItems(a)
	check(t, err)
	if items[1].Available != 3 || items[1].Frozen != 0 {
		t.Fatal(items)
	}
}
