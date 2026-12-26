package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"football/internal/game"
)

func walletPlayerAccount(t *testing.T, h http.Handler, s *game.Service, username, manager, club string) (*testClient, uint64) {
	t.Helper()
	pc := &testClient{t: t, router: h}
	body, err := json.Marshal(struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Manager  string `json:"manager"`
		Club     string `json:"club"`
	}{username, "example-password", manager, club})
	if err != nil {
		t.Fatal(err)
	}
	pc.call("register", string(body), "", 201, nil)
	pc.login(username)
	id, err := s.Authenticate(pc.token)
	if err != nil {
		t.Fatal(err)
	}
	return pc, id
}

func TestStaminaHTTP(t *testing.T) {
	c, s := adminFixture(t)
	anon := &testClient{t: t, router: c.router}
	anon.call("stamina", "", "", 401, nil)
	anon.call("stamina/drink", `{"request_id":"use-1"}`, "", 401, nil)
	a, _ := walletPlayerAccount(t, c.router, s, "energyA", "Manager A", "Club A")
	b, _ := walletPlayerAccount(t, c.router, s, "energyB", "Manager B", "Club B")
	var got game.StaminaView
	for _, body := range []string{`{}`, `{"request_id":"bad key"}`, `{"request_id":"UPPER"}`, `{"request_id":"` + strings.Repeat("a", 65) + `"}`} {
		a.call("stamina/drink", body, "", 400, nil)
	}
	for i := 0; i < 2; i++ {
		a.call("stamina/drink", `{"request_id":"use-1"}`, "", 200, &got)
		if got.Energy != 25 || got.Drinks != 2 {
			t.Fatal(got)
		}
	}
	b.call("stamina", "", "", 200, &got)
	if got.Energy != 20 || got.Drinks != 3 {
		t.Fatal(got)
	}
	b.call("stamina/drink", `{"request_id":"use-1"}`, "", 200, &got)
	if got.Energy != 25 || got.Drinks != 2 {
		t.Fatal(got)
	}
}

func walletAdjustBody(currency, direction string, amount int64, reason string) string {
	data, _ := json.Marshal(struct {
		Currency  string `json:"currency"`
		Direction string `json:"direction"`
		Amount    int64  `json:"amount"`
		Reason    string `json:"reason"`
	}{currency, direction, amount, reason})
	return string(data)
}

func walletAdminRequest(t *testing.T, h http.Handler, method, path, token, key, contentType, body string, want int) []byte {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType == "" {
		contentType = "application/json"
	}
	r.Header.Set("Content-Type", contentType)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	if strings.HasPrefix(path, "/admin/api") && w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("管理响应可缓存")
	}
	return w.Body.Bytes()
}

func TestPlayerWalletHTTP(t *testing.T) {
	c, s := adminFixture(t)
	anon := &testClient{t: t, router: c.router}
	anon.call("wallet", "", "", 401, nil)
	bad := &testClient{t: t, router: c.router, token: strings.Repeat("0", 64)}
	bad.call("wallet", "", "", 401, nil)

	a, idA := walletPlayerAccount(t, c.router, s, "playerA", "Manager A", "Club A")
	_, idB := walletPlayerAccount(t, c.router, s, "playerB", "Manager B", "Club B")

	var coinGrant, coinDeduct, coinGrant2, voucherGrant, voucherDeduct uint64
	for _, step := range []struct {
		key    string
		in     game.WalletAdjustment
		target *uint64
	}{
		{"player-a-coin-grant", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "A金币收入"}, &coinGrant},
		{"player-a-coin-deduct", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "deduct", Amount: 30, Reason: "A金币支出"}, &coinDeduct},
		{"player-a-coin-grant2", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "grant", Amount: 50, Reason: "A金币再收入"}, &coinGrant2},
		{"player-a-voucher-grant", game.WalletAdjustment{Currency: game.WalletCurrencyVouchers, Direction: "grant", Amount: 20, Reason: "A点券收入"}, &voucherGrant},
		{"player-a-voucher-deduct", game.WalletAdjustment{Currency: game.WalletCurrencyVouchers, Direction: "deduct", Amount: 5, Reason: "A点券支出"}, &voucherDeduct},
	} {
		res, err := s.AdjustWallet(idA, "operator", step.key, step.in)
		if err != nil {
			t.Fatal(err)
		}
		*step.target = res.Entry.ID
	}
	if _, err := s.AdjustWallet(idB, "operator", "player-b-seed", game.WalletAdjustment{
		Currency: game.WalletCurrencyCoins, Direction: "grant", Amount: 999, Reason: "B专属流水",
	}); err != nil {
		t.Fatal(err)
	}

	var team game.Snapshot
	a.call("team", "", "", 200, &team)
	if team.Wallet.Coins != 120 || team.Wallet.Vouchers != 15 || team.Wallet.Films != 10 {
		t.Fatalf("team wallet: %+v", team.Wallet)
	}

	req := httptest.NewRequest("GET", "/v1/wallet", nil)
	req.Header.Set("Authorization", "Bearer "+a.token)
	w := httptest.NewRecorder()
	c.router.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("GET /v1/wallet: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("玩家钱包响应可缓存")
	}
	raw := w.Body.String()
	var page game.WalletPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Balances != (game.WalletBalances{Coins: 120, Vouchers: 15}) ||
		page.Currency != game.WalletCurrencyCoins || page.Type != "all" ||
		page.Page != 1 || page.PageSize != 10 || page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("player wallet page: %+v", page)
	}
	if page.Items[0].ID != coinGrant2 || page.Items[1].ID != coinDeduct || page.Items[2].ID != coinGrant {
		t.Fatalf("player wallet order: %+v", page.Items)
	}
	if page.Items[0].Direction != "income" || page.Items[0].Delta != 50 || page.Items[0].BalanceAfter != 120 ||
		page.Items[1].Direction != "expense" || page.Items[1].Delta != -30 || page.Items[1].BalanceAfter != 70 ||
		page.Items[2].Direction != "income" || page.Items[2].Delta != 100 || page.Items[2].BalanceAfter != 100 {
		t.Fatalf("player wallet entries: %+v", page.Items)
	}
	if strings.Contains(raw, `"operator"`) || strings.Contains(raw, "operator") ||
		strings.Contains(raw, "B专属流水") || strings.Contains(raw, "playerB") {
		t.Fatalf("玩家钱包泄露数据: %s", raw)
	}

	var income game.WalletPage
	a.call("wallet?currency=coins&type=income&page=1&page_size=1", "", "", 200, &income)
	if income.Total != 2 || len(income.Items) != 1 || income.Items[0].ID != coinGrant2 ||
		income.Currency != game.WalletCurrencyCoins || income.Type != "income" ||
		income.Page != 1 || income.PageSize != 1 || income.Balances != (game.WalletBalances{Coins: 120, Vouchers: 15}) {
		t.Fatalf("income page1: %+v", income)
	}
	var income2 game.WalletPage
	a.call("wallet?currency=coins&type=income&page=2&page_size=1", "", "", 200, &income2)
	if income2.Total != 2 || len(income2.Items) != 1 || income2.Items[0].ID != coinGrant {
		t.Fatalf("income page2: %+v", income2)
	}
	var expense game.WalletPage
	a.call("wallet?type=expense", "", "", 200, &expense)
	if expense.Total != 1 || len(expense.Items) != 1 || expense.Items[0].ID != coinDeduct ||
		expense.Items[0].Delta != -30 || expense.Items[0].BalanceAfter != 70 {
		t.Fatalf("expense filter: %+v", expense)
	}
	var vouchers game.WalletPage
	a.call("wallet?currency=vouchers", "", "", 200, &vouchers)
	if vouchers.Currency != game.WalletCurrencyVouchers || vouchers.Type != "all" ||
		vouchers.Total != 2 || len(vouchers.Items) != 2 ||
		vouchers.Balances != (game.WalletBalances{Coins: 120, Vouchers: 15}) {
		t.Fatalf("voucher wallet: %+v", vouchers)
	}
	if vouchers.Items[0].ID != voucherDeduct || vouchers.Items[0].Direction != "expense" ||
		vouchers.Items[0].Delta != -5 || vouchers.Items[0].BalanceAfter != 15 ||
		vouchers.Items[1].ID != voucherGrant || vouchers.Items[1].Direction != "income" ||
		vouchers.Items[1].Delta != 20 || vouchers.Items[1].BalanceAfter != 20 {
		t.Fatalf("voucher entries: %+v", vouchers.Items)
	}
	var page2 game.WalletPage
	a.call("wallet?page=2&page_size=2", "", "", 200, &page2)
	if page2.Total != 3 || page2.Page != 2 || page2.PageSize != 2 || len(page2.Items) != 1 || page2.Items[0].ID != coinGrant {
		t.Fatalf("wallet pagination: %+v", page2)
	}

	for _, query := range []string{
		"owner_id=1",
		"currency=coins&owner_id=1",
		"currency=coins&currency=vouchers",
		"type=all&type=income",
		"page=1&page=1",
		"page_size=10&page_size=10",
		"currency=",
		"type=",
		"page=",
		"page_size=",
		"page=0",
		"page=-1",
		"page=abc",
		"page_size=0",
		"page_size=51",
		"page_size=abc",
		"currency=films",
		"type=x",
		"foo=1",
		"currency=%ZZ",
	} {
		body := a.call("wallet?"+query, "", "", 400, nil)
		if strings.Contains(body, "B专属流水") || strings.Contains(body, "playerB") {
			t.Fatalf("非法查询泄露数据 %q: %s", query, body)
		}
	}

	empty, _ := walletPlayerAccount(t, c.router, s, "playerEmpty", "Manager E", "Club E")
	var emptyPage game.WalletPage
	emptyRaw := empty.call("wallet", "", "", 200, &emptyPage)
	if emptyPage.Balances != (game.WalletBalances{}) || emptyPage.Currency != game.WalletCurrencyCoins ||
		emptyPage.Type != "all" || emptyPage.Page != 1 || emptyPage.PageSize != 10 ||
		emptyPage.Total != 0 || emptyPage.Items == nil || len(emptyPage.Items) != 0 {
		t.Fatalf("empty wallet: %+v", emptyPage)
	}
	if !strings.Contains(emptyRaw, `"items":[]`) {
		t.Fatalf("empty items must be []: %s", emptyRaw)
	}
}

func TestAdminWalletListAndLedgerHTTP(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)

	walletAdminRequest(t, New(s), "GET", "/admin/api/wallets", "", "", "", "", 503)
	walletAdminRequest(t, c.router, "GET", "/admin/api/wallets", "", "", "", "", 401)

	alphaClient, alphaID := walletPlayerAccount(t, c.router, s, "WalletAlpha", "Alpha Manager", "Red Club")
	_, betaID := walletPlayerAccount(t, c.router, s, "wallet_beta", "Beta Manager", "Blue Club")
	_, gammaID := walletPlayerAccount(t, c.router, s, "gamma", "经理%星", "特殊_club")
	_, deltaID := walletPlayerAccount(t, c.router, s, "delta", "Delta Manager", "Green Club")
	_, bangID := walletPlayerAccount(t, c.router, s, "bang!user", "Bang Manager", "Flash Club")
	_, plainID := walletPlayerAccount(t, c.router, s, "banguser", "Plain Manager", "Other Club")

	for _, ep := range []struct{ method, path, key, body string }{
		{"GET", "/admin/api/wallets", "", ""},
		{"GET", fmt.Sprintf("/admin/api/wallets/%d/ledger", alphaID), "", ""},
		{"POST", fmt.Sprintf("/admin/api/wallets/%d/adjust", alphaID), "player-token-key", walletAdjustBody("coins", "grant", 1, "ok")},
	} {
		walletAdminRequest(t, c.router, ep.method, ep.path, alphaClient.token, ep.key, "", ep.body, 401)
	}

	rawList := string(walletAdminRequest(t, c.router, "GET", "/admin/api/wallets", token, "", "", "", 200))
	var page game.WalletAccountPage
	if err := json.Unmarshal([]byte(rawList), &page); err != nil {
		t.Fatal(err)
	}
	if page.Page != 1 || page.PageSize != 20 || page.Total != 6 || len(page.Items) != 6 {
		t.Fatalf("admin wallet default page: %+v", page)
	}
	for i, item := range page.Items {
		if item.ID == 0 || item.Username == "" || item.Manager == "" || item.Club == "" {
			t.Fatalf("admin wallet item: %+v", item)
		}
		if i > 0 && page.Items[i-1].ID <= item.ID {
			t.Fatal("admin wallet list not ordered by id desc")
		}
	}
	for _, secret := range []string{"password", "hash", "is_bot", "films", "robot"} {
		if strings.Contains(rawList, secret) {
			t.Fatalf("admin wallet list leaked %q: %s", secret, rawList)
		}
	}

	search := func(keyword string, wantIDs ...uint64) {
		t.Helper()
		data := walletAdminRequest(t, c.router, "GET", "/admin/api/wallets?keyword="+url.QueryEscape(keyword), token, "", "", "", 200)
		var result game.WalletAccountPage
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		if result.Total != int64(len(wantIDs)) || len(result.Items) != len(wantIDs) {
			t.Fatalf("keyword %q: %+v", keyword, result)
		}
		if len(wantIDs) == 0 && (result.Items == nil || !strings.Contains(string(data), `"items":[]`)) {
			t.Fatalf("empty search items must be []: %s", data)
		}
		got := map[uint64]bool{}
		for _, item := range result.Items {
			got[item.ID] = true
		}
		for _, id := range wantIDs {
			if !got[id] {
				t.Fatalf("keyword %q missing id %d: %+v", keyword, id, result)
			}
		}
	}
	search("WalletAlpha", alphaID)
	search("alpha manager", alphaID)
	search("blue club", betaID)
	search(fmt.Sprint(alphaID), alphaID)
	search("  WalletAlpha  ", alphaID)
	search("%", gammaID)
	search("_", betaID, gammaID)
	search("bang!user", bangID)
	search("banguser", plainID)
	search("no-such-player")
	_ = deltaID

	walletAdminRequest(t, c.router, "GET", "/admin/api/wallets?keyword=", token, "", "", "", 200)
	for _, query := range []string{
		"unknown=1",
		"page=0",
		"page=-1",
		"page=abc",
		"page=999999999999999999999",
		"page_size=0",
		"page_size=51",
		"page_size=abc",
		"page=1&page=2",
		"keyword=a&keyword=b",
		"keyword=" + strings.Repeat("x", 65),
		"keyword=" + url.QueryEscape(strings.Repeat("测", 65)),
		"keyword=%ZZ",
	} {
		walletAdminRequest(t, c.router, "GET", "/admin/api/wallets?"+query, token, "", "", "", 400)
	}

	var p1, p2, p3, p4 game.WalletAccountPage
	for i, target := range []*game.WalletAccountPage{&p1, &p2, &p3, &p4} {
		data := walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets?page=%d&page_size=2", i+1), token, "", "", "", 200)
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	if p1.Total != 6 || len(p1.Items) != 2 || p1.Page != 1 || p1.PageSize != 2 ||
		p2.Total != 6 || len(p2.Items) != 2 || p2.Page != 2 || p2.PageSize != 2 ||
		p3.Total != 6 || len(p3.Items) != 2 || p3.Page != 3 || p3.PageSize != 2 ||
		p4.Total != 6 || p4.Items == nil || len(p4.Items) != 0 || p4.Page != 4 {
		t.Fatalf("admin wallet pagination: %+v %+v %+v %+v", p1, p2, p3, p4)
	}
	if p1.Items[1].ID <= p2.Items[0].ID || p2.Items[1].ID <= p3.Items[0].ID {
		t.Fatal("admin wallet pagination not descending")
	}

	var coinGrant, coinDeduct, coinGrant2, voucherGrant, voucherDeduct uint64
	for _, step := range []struct {
		key    string
		in     game.WalletAdjustment
		target *uint64
	}{
		{"ledger-coin-grant", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "grant", Amount: 100, Reason: "金币收入"}, &coinGrant},
		{"ledger-coin-deduct", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "deduct", Amount: 30, Reason: "金币支出"}, &coinDeduct},
		{"ledger-coin-grant2", game.WalletAdjustment{Currency: game.WalletCurrencyCoins, Direction: "grant", Amount: 50, Reason: "金币再收入"}, &coinGrant2},
		{"ledger-voucher-grant", game.WalletAdjustment{Currency: game.WalletCurrencyVouchers, Direction: "grant", Amount: 20, Reason: "点券收入"}, &voucherGrant},
		{"ledger-voucher-deduct", game.WalletAdjustment{Currency: game.WalletCurrencyVouchers, Direction: "deduct", Amount: 5, Reason: "点券支出"}, &voucherDeduct},
	} {
		res, err := s.AdjustWallet(alphaID, "operator", step.key, step.in)
		if err != nil {
			t.Fatal(err)
		}
		*step.target = res.Entry.ID
	}

	ledgerRaw := string(walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets/%d/ledger", alphaID), token, "", "", "", 200))
	var ledger game.AdminWalletPage
	if err := json.Unmarshal([]byte(ledgerRaw), &ledger); err != nil {
		t.Fatal(err)
	}
	if ledger.Account.ID != alphaID || ledger.Account.Username != "WalletAlpha" ||
		ledger.Account.Manager != "Alpha Manager" || ledger.Account.Club != "Red Club" ||
		ledger.Balances != (game.WalletBalances{Coins: 120, Vouchers: 15}) ||
		ledger.Currency != game.WalletCurrencyCoins || ledger.Type != "all" ||
		ledger.Page != 1 || ledger.PageSize != 10 || ledger.Total != 3 || len(ledger.Items) != 3 {
		t.Fatalf("admin ledger default: %+v", ledger)
	}
	if ledger.Items[0].ID != coinGrant2 || ledger.Items[1].ID != coinDeduct || ledger.Items[2].ID != coinGrant ||
		ledger.Items[0].Operator != "operator" || ledger.Items[1].Operator != "operator" {
		t.Fatalf("admin ledger items: %+v", ledger.Items)
	}
	if !strings.Contains(ledgerRaw, `"operator":"operator"`) {
		t.Fatalf("admin ledger missing operator: %s", ledgerRaw)
	}
	for _, secret := range []string{"password", "hash", "is_bot", "films"} {
		if strings.Contains(ledgerRaw, secret) {
			t.Fatalf("admin ledger leaked %q: %s", secret, ledgerRaw)
		}
	}

	var voucherLedger game.AdminWalletPage
	data := walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets/%d/ledger?currency=vouchers", alphaID), token, "", "", "", 200)
	if err := json.Unmarshal(data, &voucherLedger); err != nil {
		t.Fatal(err)
	}
	if voucherLedger.Currency != game.WalletCurrencyVouchers || voucherLedger.Type != "all" ||
		voucherLedger.Total != 2 || len(voucherLedger.Items) != 2 ||
		voucherLedger.Items[0].ID != voucherDeduct || voucherLedger.Items[1].ID != voucherGrant ||
		voucherLedger.Balances != (game.WalletBalances{Coins: 120, Vouchers: 15}) {
		t.Fatalf("admin voucher ledger: %+v", voucherLedger)
	}
	var incomeLedger game.AdminWalletPage
	data = walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets/%d/ledger?currency=coins&type=income&page=2&page_size=1", alphaID), token, "", "", "", 200)
	if err := json.Unmarshal(data, &incomeLedger); err != nil {
		t.Fatal(err)
	}
	if incomeLedger.Total != 2 || incomeLedger.Page != 2 || incomeLedger.PageSize != 1 ||
		incomeLedger.Type != "income" || len(incomeLedger.Items) != 1 || incomeLedger.Items[0].ID != coinGrant {
		t.Fatalf("admin income ledger page2: %+v", incomeLedger)
	}
	var expenseLedger game.AdminWalletPage
	data = walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets/%d/ledger?type=expense", alphaID), token, "", "", "", 200)
	if err := json.Unmarshal(data, &expenseLedger); err != nil {
		t.Fatal(err)
	}
	if expenseLedger.Total != 1 || len(expenseLedger.Items) != 1 || expenseLedger.Items[0].ID != coinDeduct {
		t.Fatalf("admin expense ledger: %+v", expenseLedger)
	}

	for _, query := range []string{
		"unknown=1",
		"keyword=x",
		"currency=",
		"type=",
		"page=",
		"page_size=",
		"currency=films",
		"type=x",
		"page=0",
		"page=-1",
		"page=abc",
		"page_size=0",
		"page_size=51",
		"page_size=abc",
		"currency=coins&currency=vouchers",
		"type=all&type=income",
		"page=1&page=2",
		"page_size=10&page_size=20",
		"currency=%ZZ",
	} {
		walletAdminRequest(t, c.router, "GET", fmt.Sprintf("/admin/api/wallets/%d/ledger?%s", alphaID, query), token, "", "", "", 400)
	}
	for _, id := range []string{"abc", "0", "-1", "9007199254740992", "999999999999999999999999"} {
		walletAdminRequest(t, c.router, "GET", "/admin/api/wallets/"+id+"/ledger", token, "", "", "", 400)
	}
	notFound := walletAdminRequest(t, c.router, "GET", "/admin/api/wallets/999999/ledger", token, "", "", "", 404)
	if !strings.Contains(string(notFound), "玩家账号不存在") {
		t.Fatalf("unknown ledger error: %s", notFound)
	}
}

func TestAdminWalletAdjustHTTP(t *testing.T) {
	c, s := adminFixture(t)
	token := adminLogin(t, c.router)
	a, idA := walletPlayerAccount(t, c.router, s, "adjustA", "Manager A", "Club A")
	_, idB := walletPlayerAccount(t, c.router, s, "adjustB", "Manager B", "Club B")
	adjustPath := func(id uint64) string { return fmt.Sprintf("/admin/api/wallets/%d/adjust", id) }
	ledgerPath := func(id uint64, query string) string {
		return fmt.Sprintf("/admin/api/wallets/%d/ledger%s", id, query)
	}

	walletAdminRequest(t, c.router, "POST", adjustPath(idA), "", "no-token-key", "", walletAdjustBody("coins", "grant", 1, "ok"), 401)
	walletAdminRequest(t, c.router, "POST", adjustPath(idA), a.token, "player-key", "", walletAdjustBody("coins", "grant", 1, "ok"), 401)

	var first game.WalletAdjustResult
	raw := walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-grant-coins", "", walletAdjustBody("coins", "grant", 500, "  测试发放  "), 200)
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatal(err)
	}
	if first.Replayed || first.Entry.ID == 0 || first.Entry.Currency != game.WalletCurrencyCoins ||
		first.Entry.Direction != "income" || first.Entry.Delta != 500 || first.Entry.BalanceAfter != 500 ||
		first.Entry.Source != game.WalletSourceAdminGrant || first.Entry.Reason != "测试发放" ||
		first.Entry.Operator != "operator" || first.Entry.CreatedAt <= 0 ||
		first.Balances != (game.WalletBalances{Coins: 500, Vouchers: 0}) {
		t.Fatalf("first adjust: %+v", first)
	}
	if !strings.Contains(string(raw), `"operator":"operator"`) || !strings.Contains(string(raw), `"source":"admin_grant"`) {
		t.Fatalf("first adjust response: %s", raw)
	}

	var second game.WalletAdjustResult
	raw = walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-grant-vouchers", "", walletAdjustBody("vouchers", "grant", 300, "点券发放"), 200)
	if err := json.Unmarshal(raw, &second); err != nil {
		t.Fatal(err)
	}
	if second.Replayed || second.Entry.Direction != "income" || second.Entry.Delta != 300 ||
		second.Entry.BalanceAfter != 300 || second.Entry.Source != game.WalletSourceAdminGrant ||
		second.Entry.Operator != "operator" || second.Balances != (game.WalletBalances{Coins: 500, Vouchers: 300}) {
		t.Fatalf("voucher grant: %+v", second)
	}

	var third game.WalletAdjustResult
	raw = walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-deduct-vouchers", "", walletAdjustBody("vouchers", "deduct", 100, "点券扣减"), 200)
	if err := json.Unmarshal(raw, &third); err != nil {
		t.Fatal(err)
	}
	if third.Entry.Direction != "expense" || third.Entry.Delta != -100 || third.Entry.BalanceAfter != 200 ||
		third.Entry.Source != game.WalletSourceAdminDeduct || third.Entry.Operator != "operator" ||
		third.Balances != (game.WalletBalances{Coins: 500, Vouchers: 200}) {
		t.Fatalf("voucher deduct: %+v", third)
	}

	var fourth game.WalletAdjustResult
	raw = walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-deduct-coins", "", walletAdjustBody("coins", "deduct", 50, "金币扣减"), 200)
	if err := json.Unmarshal(raw, &fourth); err != nil {
		t.Fatal(err)
	}
	if fourth.Entry.Direction != "expense" || fourth.Entry.Delta != -50 || fourth.Entry.BalanceAfter != 450 ||
		fourth.Entry.Source != game.WalletSourceAdminDeduct || fourth.Entry.Operator != "operator" ||
		fourth.Balances != (game.WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("coin deduct: %+v", fourth)
	}

	ledgerFor := func(id uint64, currency string) game.AdminWalletPage {
		t.Helper()
		data := walletAdminRequest(t, c.router, "GET", ledgerPath(id, "?currency="+currency+"&page_size=50"), token, "", "", "", 200)
		var p game.AdminWalletPage
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if coins := ledgerFor(idA, "coins"); coins.Total != 2 || coins.Balances.Coins != 450 || coins.Balances.Vouchers != 200 {
		t.Fatalf("coins ledger after adjusts: %+v", coins)
	}
	if vouchers := ledgerFor(idA, "vouchers"); vouchers.Total != 2 || vouchers.Balances.Coins != 450 || vouchers.Balances.Vouchers != 200 {
		t.Fatalf("vouchers ledger after adjusts: %+v", vouchers)
	}

	var replay game.WalletAdjustResult
	raw = walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-grant-coins", "", walletAdjustBody("coins", "grant", 500, "  测试发放  "), 200)
	if err := json.Unmarshal(raw, &replay); err != nil {
		t.Fatal(err)
	}
	if !replay.Replayed || replay.Entry.ID != first.Entry.ID || replay.Entry.Delta != 500 ||
		replay.Entry.BalanceAfter != 500 || replay.Entry.Operator != "operator" ||
		replay.Balances != (game.WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("replay adjust: %+v", replay)
	}
	if coins := ledgerFor(idA, "coins"); coins.Total != 2 || coins.Balances.Coins != 450 {
		t.Fatalf("replay changed ledger: %+v", coins)
	}

	for _, body := range []string{
		walletAdjustBody("coins", "grant", 600, "测试发放"),
		walletAdjustBody("coins", "grant", 500, "不同原因"),
		walletAdjustBody("vouchers", "grant", 500, "测试发放"),
	} {
		resp := walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-a-grant-coins", "", body, 409)
		if !strings.Contains(string(resp), "调账请求编号冲突，请更换请求编号") {
			t.Fatalf("conflict message: %s", resp)
		}
	}
	resp := walletAdminRequest(t, c.router, "POST", adjustPath(idB), token, "adjust-a-grant-coins", "", walletAdjustBody("coins", "grant", 500, "测试发放"), 409)
	if !strings.Contains(string(resp), "调账请求编号冲突，请更换请求编号") {
		t.Fatalf("cross-owner conflict message: %s", resp)
	}
	if b := ledgerFor(idB, "coins"); b.Total != 0 || b.Items == nil || len(b.Items) != 0 || b.Balances != (game.WalletBalances{}) {
		t.Fatalf("conflict wrote target ledger: %+v", b)
	}

	resp = walletAdminRequest(t, c.router, "POST", adjustPath(idA), token, "adjust-over-deduct", "", walletAdjustBody("coins", "deduct", 451, "超额扣减"), 409)
	if !strings.Contains(string(resp), "余额不足，无法扣减") {
		t.Fatalf("insufficient message: %s", resp)
	}
	if coins := ledgerFor(idA, "coins"); coins.Total != 2 || coins.Balances != (game.WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("insufficient deduct changed coins ledger: %+v", coins)
	}
	if vouchers := ledgerFor(idA, "vouchers"); vouchers.Total != 2 || vouchers.Balances != (game.WalletBalances{Coins: 450, Vouchers: 200}) {
		t.Fatalf("insufficient deduct changed vouchers ledger: %+v", vouchers)
	}
	var team game.Snapshot
	a.call("team", "", "", 200, &team)
	if team.Wallet.Coins != 450 || team.Wallet.Vouchers != 200 || team.Wallet.Films != 10 {
		t.Fatalf("failed deduct changed assets: %+v", team.Wallet)
	}

	for i := range 9 {
		body := walletAdjustBody("coins", "grant", 1_000_000_000, "上限测试")
		walletAdminRequest(t, c.router, "POST", adjustPath(idB), token, fmt.Sprintf("max-grant-%d", i), "", body, 200)
	}
	var atLimit game.WalletAdjustResult
	raw = walletAdminRequest(t, c.router, "POST", adjustPath(idB), token, "max-grant-at-limit", "", walletAdjustBody("coins", "grant", 999_999_999, "上限测试"), 200)
	if err := json.Unmarshal(raw, &atLimit); err != nil {
		t.Fatal(err)
	}
	if atLimit.Balances.Coins != 9_999_999_999 {
		t.Fatalf("at limit balances: %+v", atLimit.Balances)
	}
	if b := ledgerFor(idB, "coins"); b.Total != 10 || b.Balances.Coins != 9_999_999_999 {
		t.Fatalf("at limit ledger: %+v", b)
	}
	resp = walletAdminRequest(t, c.router, "POST", adjustPath(idB), token, "max-grant-over", "", walletAdjustBody("coins", "grant", 1, "超上限"), 409)
	if !strings.Contains(string(resp), "调账后余额超过上限") {
		t.Fatalf("wallet full message: %s", resp)
	}
	if b := ledgerFor(idB, "coins"); b.Total != 10 || b.Balances.Coins != 9_999_999_999 {
		t.Fatalf("wallet full changed ledger: %+v", b)
	}

	fresh, idC := walletPlayerAccount(t, c.router, s, "adjustC", "Manager C", "Club C")
	for i, tc := range []struct {
		body string
		key  string
	}{
		{"null", "bad-json-null"},
		{`{"currency":"coins","direction":"grant","amount":1,"reason":"ok","operator":"attacker"}`, "bad-json-operator"},
		{`{"currency":"coins","direction":"grant","amount":1,"reason":"ok","owner":1}`, "bad-json-owner"},
		{`{"currency":"coins","currency":"vouchers","direction":"grant","amount":1,"reason":"ok"}`, "bad-json-dup-currency"},
		{`{"currency":"coins","direction":"grant","amount":1,"amount":2,"reason":"ok"}`, "bad-json-dup-amount"},
		{`{"Currency":"coins","direction":"grant","amount":1,"reason":"ok"}`, "bad-json-case"},
		{`{"currency":"coins","direction":"grant","amount":null,"reason":"ok"}`, "bad-json-null-amount"},
		{`{"currency":"coins","direction":"grant","amount":1,"reason":null}`, "bad-json-null-reason"},
		{`{"currency":"coins","direction":"grant","amount":1.5,"reason":"ok"}`, "bad-json-decimal"},
		{`{"currency":"coins","direction":"grant","amount":1.0,"reason":"ok"}`, "bad-json-decimal-zero"},
		{`{"currency":"coins","direction":"grant","amount":1}`, "bad-json-missing-reason"},
		{`{"direction":"grant","amount":1,"reason":"ok"}`, "bad-json-missing-currency"},
		{walletAdjustBody("coins", "grant", 0, "ok"), "bad-json-amount-zero"},
		{walletAdjustBody("coins", "grant", -1, "ok"), "bad-json-amount-negative"},
		{walletAdjustBody("coins", "grant", 1_000_000_001, "ok"), "bad-json-amount-big"},
		{walletAdjustBody("films", "grant", 1, "ok"), "bad-json-currency"},
		{walletAdjustBody("coins", "other", 1, "ok"), "bad-json-direction"},
		{walletAdjustBody("coins", "grant", 1, ""), "bad-json-reason-empty"},
		{walletAdjustBody("coins", "grant", 1, "   "), "bad-json-reason-blank"},
		{walletAdjustBody("coins", "grant", 1, strings.Repeat("测", 101)), "bad-json-reason-long"},
		{walletAdjustBody("coins", "grant", 1, "bad\nreason"), "bad-json-reason-newline"},
		{walletAdjustBody("coins", "grant", 1, "ok") + " {}", "bad-json-trailing"},
	} {
		resp := walletAdminRequest(t, c.router, "POST", adjustPath(idC), token, tc.key, "", tc.body, 400)
		var errResp struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(resp, &errResp); err != nil || errResp.Error == "" {
			t.Fatalf("invalid case %d: %s", i, resp)
		}
	}
	validBody := walletAdjustBody("coins", "grant", 1, "ok")
	walletAdminRequest(t, c.router, "POST", adjustPath(idC), token, "", "", validBody, 400)
	walletAdminRequest(t, c.router, "POST", adjustPath(idC), token, "   ", "", validBody, 400)
	walletAdminRequest(t, c.router, "POST", adjustPath(idC), token, strings.Repeat("k", 129), "", validBody, 400)
	walletAdminRequest(t, c.router, "POST", adjustPath(idC), token, "bad-content-type", "text/plain", validBody, 400)
	for _, id := range []string{"abc", "0", "-1", "9007199254740992", "9223372036854775808"} {
		walletAdminRequest(t, c.router, "POST", "/admin/api/wallets/"+id+"/adjust", token, "bad-id-key", "", validBody, 400)
	}
	resp = walletAdminRequest(t, c.router, "POST", adjustPath(999999), token, "unknown-player-key", "", validBody, 404)
	if !strings.Contains(string(resp), "玩家账号不存在") {
		t.Fatalf("unknown player message: %s", resp)
	}

	data := walletAdminRequest(t, c.router, "GET", ledgerPath(idC, "?page_size=50"), token, "", "", "", 200)
	var cLedger game.AdminWalletPage
	if err := json.Unmarshal(data, &cLedger); err != nil {
		t.Fatal(err)
	}
	if cLedger.Account.ID != idC || cLedger.Total != 0 || cLedger.Items == nil || len(cLedger.Items) != 0 ||
		cLedger.Balances != (game.WalletBalances{}) {
		t.Fatalf("invalid requests wrote ledger: %+v", cLedger)
	}
	var freshTeam game.Snapshot
	fresh.call("team", "", "", 200, &freshTeam)
	if freshTeam.Wallet.Coins != 0 || freshTeam.Wallet.Vouchers != 0 || freshTeam.Wallet.Films != 10 {
		t.Fatalf("invalid requests changed assets: %+v", freshTeam.Wallet)
	}
}
