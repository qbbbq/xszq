package api

import (
	"fmt"
	"testing"

	"football/internal/game"
)

func TestExchangeFilterBoundsHTTP(t *testing.T) {
	c, s := adminFixture(t)
	p, _ := walletPlayerAccount(t, c.router, s, "filters", "coach", "club")
	token := adminLogin(t, c.router)
	for _, query := range []string{"quality=0", "level=0", "min_price=0", "max_price=0", "quality=9", "level=10", "min_price=-1", "max_price=9223372036854775808", "min_price=2&max_price=1", "page=0", "page_size=0", "page_size=51"} {
		t.Run(query, func(t *testing.T) {
			walletAdminRequest(t, c.router, "GET", "/v1/exchange/listings?"+query, p.token, "", "", "", 400)
			adminCall(t, c.router, "GET", "/admin/api/exchange/shop?"+query, token, "", 400)
		})
	}
	for _, query := range []string{"", "?quality=1&level=1&min_price=1&max_price=1&page_size=1", "?quality=8&level=9&page_size=50"} {
		p.call("exchange/history"+query, "", "", 200, nil)
	}
}

func TestExchangeReceiptsHTTP(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	seller, sid := walletPlayerAccount(t, c.router, s, "seller", "seller", "home")
	buyer, bid := walletPlayerAccount(t, c.router, s, "buyer", "buyer", "away")
	walletAdminRequest(t, c.router, "POST", fmt.Sprintf("/admin/api/wallets/%d/adjust", bid), token, "fund", "", walletAdjustBody("vouchers", "grant", 290, "test"), 200)
	walletAdminRequest(t, c.router, "POST", "/admin/api/exchange/grant", token, "items", "", fmt.Sprintf(`{"owner_id":%d,"item":109,"quantity":3}`, sid), 200)
	var l game.Listing
	seller.call("exchange/list", `{"kind":"item","item":109,"quantity":3,"unit_price":20}`, "list", 200, &l)
	buy := fmt.Sprintf(`{"listing_id":%d,"quantity":1,"unit_price":20}`, l.ID)
	cancel := fmt.Sprintf(`{"listing_id":%d}`, l.ID)
	var tr, shop game.Trade
	var cancelled game.Listing
	receipt := buyer.call("exchange/buy", buy, "buy", 200, &tr)
	if tr.ID == 0 || tr.Source != "player" || tr.BuyerID != bid || tr.SellerID != sid || tr.Remaining != 2 || tr.Fee != 1 || tr.Delta != -20 {
		t.Fatal(tr)
	}
	void := seller.call("exchange/cancel", cancel, "cancel", 200, &cancelled)
	if cancelled.Status != "cancelled" || cancelled.Remaining != 2 || cancelled.ID != l.ID {
		t.Fatal(cancelled)
	}
	if buyer.call("exchange/buy", buy, "buy", 200, nil) != receipt || seller.call("exchange/cancel", cancel, "cancel", 200, nil) != void {
		t.Fatal("receipt changed after cancellation")
	}
	buyer.call("exchange/buy", buy, "fresh", 409, nil)
	var page game.ShopPage
	path := "exchange/shop?status=permanent&kind=item&min_price=100&max_price=100"
	buyer.call(path, "", "", 200, &page)
	if len(page.Products) != 1 || page.Products[0].Item != 101 {
		t.Fatal(page)
	}
	product := page.Products[0]
	buyer.call("exchange/shop/buy", fmt.Sprintf(`{"product_id":%d,"quantity":2,"unit_price":100}`, product.ID), "missing", 400, nil)
	order := fmt.Sprintf(`{"product_id":%d,"quantity":2,"unit_price":100,"quote_version":%d}`, product.ID, product.QuoteVersion)
	first := buyer.call("exchange/shop/buy", order, "shop", 200, &shop)
	if shop.Source != "system" || shop.Fee != 0 || shop.Delta != -200 || shop.Remaining != product.Stock-2 || buyer.call("exchange/shop/buy", order, "shop", 200, nil) != first {
		t.Fatal(shop)
	}
	buyer.call("exchange/shop/buy", fmt.Sprintf(`{"product_id":%d,"quantity":1,"unit_price":100,"quote_version":%d}`, product.ID, product.QuoteVersion), "shop", 409, nil)
	body := fmt.Sprintf(`{"id":%d,"kind":"item","item":101,"unit_price":100,"stock":%d,"enabled":false,"quote_version":%d,"stock_version":%d}`, product.ID, product.Stock, product.QuoteVersion, product.StockVersion)
	walletAdminRequest(t, c.router, "POST", "/admin/api/exchange/product", token, "off", "", body, 409)
	buyer.call(path, "", "", 200, &page)
	var a, b game.Snapshot
	seller.call("team", "", "", 200, &a)
	buyer.call("team", "", "", 200, &b)
	var history game.TradePage
	buyer.call("exchange/history", "", "", 200, &history)
	if history.Total != 2 || page.Products[0].Stock != product.Stock-2 || a.Wallet.Vouchers != 19 || b.Wallet.Vouchers != 70 || a.Items[8].Available != 2 || a.Items[8].Frozen != 0 || b.Items[8].Available != 1 || b.Items[0].Available != 2 {
		t.Fatal(history, a.Wallet, b.Wallet, a.Items, b.Items)
	}
}

func TestExchangeHTTP(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	p, id := walletPlayerAccount(t, c.router, s, "trader", "coach", "club")
	admin := func(path, body, key string, want int) {
		walletAdminRequest(t, c.router, "POST", "/admin/api/exchange/"+path, token, key, "", body, want)
	}
	c.call("exchange/shop", "", "", 401, nil)
	adminCall(t, c.router, "GET", "/admin/api/exchange/listings", p.token, "", 401)
	grant := fmt.Sprintf(`{"owner_id":%d,"item":102,"quantity":3}`, id)
	admin("grant", grant, "", 400)
	admin("grant", grant, "gift", 200)
	admin("grant", grant, "gift", 200)
	p.call("actions", `{"kind":"lock","item":102}`, "l", 200, nil)
	p.call("actions", `{"kind":"unlock","item":102}`, "u", 200, nil)
	for _, body := range []string{`{"kind":"item","item":102,"quantity":1,"unit_price":2,"total":2}`, `{"kind":"item","item":102,"quantity":1,"unit_price":2,"item":102}`} {
		p.call("exchange/list", body, "bad", 400, nil)
	}
	var l game.Listing
	p.call("exchange/list", `{"kind":"item","item":102,"quantity":3,"unit_price":2}`, "list", 200, &l)
	var page game.ListingPage
	p.call("exchange/mine?kind=item&page_size=1", "", "", 200, &page)
	if page.Total != 1 {
		t.Fatal(page)
	}
	admin("cancel", fmt.Sprintf(`{"listing_id":%d}`, l.ID), "force", 200)
	p.call("exchange/shop?status=daily", "", "", 200, nil)
	p.call("exchange/shop?page=1&page=2", "", "", 400, nil)
	admin("refresh", `{}`, "refresh", 200)
	admin("product", `{"id":1,"kind":"item","item":101,"stock":1,"unit_price":20,"enabled":false,"quote_version":1}`, "missing-stock", 400)
	admin("product", `{"id":1,"kind":"item","item":101,"stock":1,"unit_price":20,"enabled":true,"stock_version":1}`, "missing-quote", 400)
	admin("item-permissions", `{"item":102}`, "missing", 400)
	admin("item-permissions", `{"item":9,"tradable":false}`, "old", 400)
	admin("item-permissions", `{"item":102,"tradable":false}`, "off", 200)
	admin("item-permissions", `{"item":102,"tradable":true}`, "off", 409)
	adminCall(t, c.router, "GET", "/admin/api/exchange/item-permissions", token, "", 200)
	admin("product", `{"kind":"gear","gear_kind":"boots","stock":1,"unit_price":20,"enabled":true,"quote_version":0,"stock_version":0}`, "product", 200)
	for _, path := range []string{"listings", "history?direction=sell", "rules", "shop?status=permanent", "daily", fmt.Sprintf("items/%d", id)} {
		data := adminCall(t, c.router, "GET", "/admin/api/exchange/"+path, token, "", 200)
		if path == "daily" || path == "rules" {
			admin(path, string(data), "save-"+path, 200)
		}
	}
	p.call("exchange/rules", "", "", 200, nil)
	p.call("exchange/listings", "", "", 200, nil)
	p.call("exchange/history?direction=system", "", "", 200, nil)
	p.call("exchange/shop/buy", `{"product_id":1,"quantity":1,"unit_price":100,"quote_version":1}`, "shop", 409, nil)
	p.call("actions", `{"kind":"enhance","card_id":1,"expected_level":2,"item":102}`, "stale", 409, nil)
	p.call("actions", `{"kind":"enhance","card_id":1,"expected_level":1,"item":102}`, "upgrade", 200, nil)
	p.call("actions", `{"kind":"enhance","card_id":1,"expected_level":2,"item":102,"material_id":2}`, "both", 400, nil)
	p.call("actions", `{"kind":"lock","gear_id":1}`, "lock-gear", 200, nil)
}
