package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type batchAPI struct {
	t      *testing.T
	s      *game.Service
	db     *gorm.DB
	router http.Handler
}

func newBatchAPI(t *testing.T) *batchAPI {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	s := game.New(db, true)
	return &batchAPI{t: t, s: s, db: db, router: New(s)}
}

func (b *batchAPI) requestKeys(method, path, token string, keys []string, body string) *httptest.ResponseRecorder {
	b.t.Helper()
	req := httptest.NewRequest(method, "/v1/"+path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, key := range keys {
		req.Header.Add("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	b.router.ServeHTTP(w, req)
	return w
}

func (b *batchAPI) request(method, path, token, key, body string) *httptest.ResponseRecorder {
	b.t.Helper()
	var keys []string
	if key != "" {
		keys = []string{key}
	}
	return b.requestKeys(method, path, token, keys, body)
}

func (b *batchAPI) registerAndLogin(username string) (string, uint64) {
	b.t.Helper()
	w := b.request(http.MethodPost, "register", "", "", fmt.Sprintf(`{"username":%q,"password":"example-password","manager":"coach","club":"city"}`, username))
	if w.Code != http.StatusCreated {
		b.t.Fatalf("register %s: %d %s", username, w.Code, w.Body.String())
	}
	w = b.request(http.MethodPost, "login", "", "", fmt.Sprintf(`{"username":%q,"password":"example-password"}`, username))
	if w.Code != http.StatusOK {
		b.t.Fatalf("login %s: %d %s", username, w.Code, w.Body.String())
	}
	var auth struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &auth); err != nil || auth.Token == "" {
		b.t.Fatalf("login token: %v %s", err, w.Body.String())
	}
	owner, err := b.s.Authenticate(auth.Token)
	if err != nil || owner == 0 {
		b.t.Fatalf("authenticate: %v", err)
	}
	return auth.Token, owner
}

func (b *batchAPI) snapshot(token string) game.Snapshot {
	b.t.Helper()
	w := b.request(http.MethodGet, "team", token, "", "")
	if w.Code != http.StatusOK {
		b.t.Fatalf("team: %d %s", w.Code, w.Body.String())
	}
	var x game.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &x); err != nil {
		b.t.Fatal(err)
	}
	return x
}

func batchBody(t *testing.T, items ...game.DismantleBatchItem) string {
	t.Helper()
	raw, err := json.Marshal(struct {
		Items []game.DismantleBatchItem `json:"items"`
	}{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestDismantleBatchEndpointSettlement(t *testing.T) {
	b := newBatchAPI(t)
	token, owner := b.registerAndLogin("batch-one")
	otherToken, otherOwner := b.registerAndLogin("batch-two")
	initial := b.snapshot(token)
	otherInitial := b.snapshot(otherToken)
	if len(initial.Cards) < 8 || len(otherInitial.Cards) == 0 {
		t.Fatalf("insufficient demo cards: %d/%d", len(initial.Cards), len(otherInitial.Cards))
	}
	valid1, valid2, locked, equipped := initial.Cards[0], initial.Cards[1], initial.Cards[2], initial.Cards[3]
	listed, changed, valid3 := initial.Cards[4], initial.Cards[5], initial.Cards[6]
	foreign := otherInitial.Cards[0]
	if err := b.db.Table("game_cards").Where("id = ? AND owner_id = ?", valid2.ID, owner).Update("card_level", 3).Error; err != nil {
		t.Fatal(err)
	}
	if err := b.db.Table("game_cards").Where("id = ? AND owner_id = ?", locked.ID, owner).Update("locked", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := b.db.Table("game_cards").Where("id = ? AND owner_id = ?", equipped.ID, owner).Update("player_id", initial.Players[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.CreateListing(owner, "api-batch-listing", game.ListingInput{Asset: game.Asset{Kind: "card", InstanceID: listed.ID}, Quantity: 1, UnitPrice: 10}); err != nil {
		t.Fatal(err)
	}
	if err := b.db.Table("game_cards").Where("id = ? AND owner_id = ?", changed.ID, owner).Update("card_level", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err := b.db.Table("game_cards").Where("id = ? AND owner_id = ?", valid3.ID, owner).Update("card_level", 9).Error; err != nil {
		t.Fatal(err)
	}
	before := b.snapshot(token)
	otherBefore := b.snapshot(otherToken)

	items := []game.DismantleBatchItem{
		{CardID: valid3.ID, ExpectedLevel: 9},
		{CardID: locked.ID, ExpectedLevel: 1},
		{CardID: foreign.ID, ExpectedLevel: foreign.Level},
		{CardID: valid1.ID, ExpectedLevel: 1},
		{CardID: changed.ID, ExpectedLevel: 1},
		{CardID: listed.ID, ExpectedLevel: 1},
		{CardID: valid2.ID, ExpectedLevel: 3},
		{CardID: equipped.ID, ExpectedLevel: 1},
		{CardID: 777777777, ExpectedLevel: 1},
	}
	w := b.request(http.MethodPost, "cards/dismantle-batch", token, "api-batch-main", batchBody(t, items...))
	if w.Code != http.StatusOK {
		t.Fatalf("batch: %d %s", w.Code, w.Body.String())
	}
	raw := w.Body.String()
	if strings.Contains(raw, `"processed":null`) || strings.Contains(raw, `"skipped":null`) {
		t.Fatalf("arrays must not be null: %s", raw)
	}
	var result game.DismantleBatchResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Kind != "dismantle_batch" || result.CoinsGained != 1300 || result.Balance != 1300 || len(result.Processed) != 3 || len(result.Skipped) != 6 {
		t.Fatalf("unexpected result: %+v", result)
	}
	wantDone := map[uint64]game.DismantleBatchDone{
		valid1.ID: {CardID: valid1.ID, Level: 1, CoinsGained: 100},
		valid2.ID: {CardID: valid2.ID, Level: 3, CoinsGained: 300},
		valid3.ID: {CardID: valid3.ID, Level: 9, CoinsGained: 900},
	}
	for i, done := range result.Processed {
		if want, ok := wantDone[done.CardID]; !ok || done != want {
			t.Fatalf("processed[%d] = %+v", i, done)
		}
		if i > 0 && result.Processed[i-1].CardID >= done.CardID {
			t.Fatalf("processed not sorted: %+v", result.Processed)
		}
	}
	wantSkipped := map[uint64]string{
		locked.ID:   "locked",
		equipped.ID: "equipped",
		listed.ID:   "listed",
		changed.ID:  "level_changed",
		foreign.ID:  "missing",
		777777777:   "missing",
	}
	for i, skip := range result.Skipped {
		if want, ok := wantSkipped[skip.CardID]; !ok || skip.Reason != want || skip.Message == "" {
			t.Fatalf("skipped[%d] = %+v", i, skip)
		}
		if i > 0 && result.Skipped[i-1].CardID >= skip.CardID {
			t.Fatalf("skipped not sorted: %+v", result.Skipped)
		}
	}
	after := b.snapshot(token)
	if after.Wallet.Coins != 1300 || len(after.Cards) != len(before.Cards)-3 {
		t.Fatalf("after snapshot coins=%d cards=%d", after.Wallet.Coins, len(after.Cards))
	}
	if !reflect.DeepEqual(otherBefore, b.snapshot(otherToken)) {
		t.Fatal("other account changed")
	}
	wallet, err := b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(wallet.Items) != 1 || wallet.Items[0].Source != "dismantle" || wallet.Items[0].Delta != 1300 ||
		wallet.Items[0].Reason != "批量分解 3 张球员卡" || wallet.Items[0].Operator != "" {
		t.Fatalf("wallet ledger: %+v", wallet.Items)
	}
	adminWallet, err := b.s.AdminWalletLedger(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(adminWallet.Items) != 1 || adminWallet.Items[0].Operator != "player" {
		t.Fatalf("admin wallet ledger: %+v", adminWallet.Items)
	}
	messages, err := b.s.Messages(owner, 1)
	if err != nil {
		t.Fatal(err)
	}
	if messages.Total != 1 || len(messages.Items) != 1 || messages.Items[0].Category != "wallet" ||
		messages.Items[0].Title != "金币收入" || !strings.Contains(messages.Items[0].Body, "批量分解 3 张球员卡") {
		t.Fatalf("wallet messages: %+v", messages)
	}

	reversed := make([]game.DismantleBatchItem, len(items))
	for i := range items {
		reversed[len(items)-1-i] = items[i]
	}
	replay := b.request(http.MethodPost, "cards/dismantle-batch", token, "api-batch-main", batchBody(t, reversed...))
	if replay.Code != http.StatusOK {
		t.Fatalf("replay: %d %s", replay.Code, replay.Body.String())
	}
	var replayResult game.DismantleBatchResult
	if err := json.Unmarshal(replay.Body.Bytes(), &replayResult); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(replayResult, result) || !reflect.DeepEqual(after, b.snapshot(token)) {
		t.Fatalf("replay mismatch: %+v", replayResult)
	}
	wallet, err = b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	messages, err = b.s.Messages(owner, 1)
	if err != nil || messages.Total != 1 || len(wallet.Items) != 1 {
		t.Fatalf("replay duplicated ledger/messages: wallet=%d messages=%d err=%v", len(wallet.Items), messages.Total, err)
	}

	conflictItems := append([]game.DismantleBatchItem(nil), items...)
	conflictItems[0].ExpectedLevel = 8
	conflict := b.request(http.MethodPost, "cards/dismantle-batch", token, "api-batch-main", batchBody(t, conflictItems...))
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict: %d %s", conflict.Code, conflict.Body.String())
	}
	if !reflect.DeepEqual(after, b.snapshot(token)) {
		t.Fatal("conflict changed account")
	}

	otherResult := b.request(http.MethodPost, "cards/dismantle-batch", otherToken, "api-batch-main", batchBody(t,
		game.DismantleBatchItem{CardID: foreign.ID, ExpectedLevel: foreign.Level}))
	if otherResult.Code != http.StatusOK {
		t.Fatalf("other account batch: %d %s", otherResult.Code, otherResult.Body.String())
	}
	if !strings.Contains(otherResult.Body.String(), `"skipped":[]`) {
		t.Fatalf("all processed skipped must be []: %s", otherResult.Body.String())
	}
	var otherDecoded game.DismantleBatchResult
	if err := json.Unmarshal(otherResult.Body.Bytes(), &otherDecoded); err != nil {
		t.Fatal(err)
	}
	if len(otherDecoded.Processed) != 1 || otherDecoded.Processed[0].CardID != foreign.ID || len(otherDecoded.Skipped) != 0 {
		t.Fatalf("other account result: %+v", otherDecoded)
	}
	otherWallet, err := b.s.Wallet(otherOwner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || len(otherWallet.Items) != 1 || len(wallet.Items) != 1 {
		t.Fatalf("cross-account ledger: other=%+v owner=%+v err=%v", otherWallet.Items, wallet.Items, err)
	}
}

func TestDismantleBatchReceiptEndpoint(t *testing.T) {
	b := newBatchAPI(t)
	token, owner := b.registerAndLogin("receipt-one")
	otherToken, otherOwner := b.registerAndLogin("receipt-two")
	before := b.snapshot(token)
	otherBefore := b.snapshot(otherToken)
	if len(before.Cards) == 0 {
		t.Fatal("missing demo cards")
	}
	receiptPath := "cards/dismantle-batch/receipt"
	if w := b.request(http.MethodGet, receiptPath, token, "missing-key", ""); w.Code != http.StatusNotFound {
		t.Fatalf("missing receipt: %d %s", w.Code, w.Body.String())
	}
	if w := b.request(http.MethodGet, receiptPath, token, "", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("receipt missing key: %d %s", w.Code, w.Body.String())
	}
	if w := b.request(http.MethodGet, receiptPath, token, "   ", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("receipt blank key: %d %s", w.Code, w.Body.String())
	}
	if w := b.request(http.MethodGet, receiptPath, token, strings.Repeat("k", 129), ""); w.Code != http.StatusBadRequest {
		t.Fatalf("receipt long key: %d %s", w.Code, w.Body.String())
	}
	if w := b.requestKeys(http.MethodGet, receiptPath, token, []string{"dup-a", "dup-b"}, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("receipt duplicate key: %d %s", w.Code, w.Body.String())
	}
	card := before.Cards[0]
	commitBody := batchBody(t, game.DismantleBatchItem{CardID: card.ID, ExpectedLevel: card.Level})
	if w := b.requestKeys(http.MethodPost, "cards/dismantle-batch", token, []string{"post-dup", "post-dup-2"}, commitBody); w.Code != http.StatusBadRequest {
		t.Fatalf("submit duplicate key: %d %s", w.Code, w.Body.String())
	}
	if after := b.snapshot(token); !reflect.DeepEqual(before, after) {
		t.Fatal("rejected header requests changed account")
	}

	commit := b.request(http.MethodPost, "cards/dismantle-batch", token, "receipt-key", commitBody)
	if commit.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", commit.Code, commit.Body.String())
	}
	var result game.DismantleBatchResult
	if err := json.Unmarshal(commit.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	afterCommit := b.snapshot(token)
	if len(afterCommit.Cards) != len(before.Cards)-1 || afterCommit.Wallet.Coins != result.CoinsGained {
		t.Fatalf("commit state: cards=%d coins=%d", len(afterCommit.Cards), afterCommit.Wallet.Coins)
	}
	walletBefore, err := b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	messagesBefore, err := b.s.Messages(owner, 1)
	if err != nil {
		t.Fatal(err)
	}

	got := b.request(http.MethodGet, receiptPath, token, "receipt-key", "")
	if got.Code != http.StatusOK {
		t.Fatalf("receipt: %d %s", got.Code, got.Body.String())
	}
	var decoded game.DismantleBatchResult
	if err := json.Unmarshal(got.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, result) || got.Body.String() != commit.Body.String() {
		t.Fatalf("receipt mismatch: %s vs %s", got.Body.String(), commit.Body.String())
	}
	if !reflect.DeepEqual(afterCommit, b.snapshot(token)) {
		t.Fatal("receipt query changed cards or wallet")
	}
	walletAfter, err := b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || walletAfter.Total != walletBefore.Total || !reflect.DeepEqual(walletAfter, walletBefore) {
		t.Fatalf("receipt query changed wallet: %+v err=%v", walletAfter, err)
	}
	messagesAfter, err := b.s.Messages(owner, 1)
	if err != nil || messagesAfter.Total != messagesBefore.Total || !reflect.DeepEqual(messagesAfter, messagesBefore) {
		t.Fatalf("receipt query changed messages: %+v err=%v", messagesAfter, err)
	}

	if w := b.request(http.MethodGet, receiptPath, token, "different-key", ""); w.Code != http.StatusNotFound {
		t.Fatalf("different key receipt: %d %s", w.Code, w.Body.String())
	}
	if w := b.request(http.MethodGet, receiptPath, otherToken, "receipt-key", ""); w.Code != http.StatusNotFound {
		t.Fatalf("foreign receipt: %d %s", w.Code, w.Body.String())
	}
	if !reflect.DeepEqual(otherBefore, b.snapshot(otherToken)) || !reflect.DeepEqual(afterCommit, b.snapshot(token)) {
		t.Fatal("receipt lookups changed account state")
	}
	otherWallet, err := b.s.Wallet(otherOwner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || otherWallet.Total != 0 {
		t.Fatalf("foreign receipt query touched other wallet: %+v err=%v", otherWallet, err)
	}
}

func TestDismantleBatchEndpointValidation(t *testing.T) {
	b := newBatchAPI(t)
	token, owner := b.registerAndLogin("batch-val")
	before := b.snapshot(token)
	if len(before.Cards) == 0 {
		t.Fatal("missing demo cards")
	}
	cardID := before.Cards[0].ID
	validBody := batchBody(t, game.DismantleBatchItem{CardID: cardID, ExpectedLevel: 1})

	if w := b.request(http.MethodPost, "cards/dismantle-batch", "", "no-auth", validBody); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized: %d %s", w.Code, w.Body.String())
	}
	if w := b.request(http.MethodPost, "cards/dismantle-batch", token, "", validBody); w.Code != http.StatusBadRequest {
		t.Fatalf("missing key: %d %s", w.Code, w.Body.String())
	}
	if w := b.requestKeys(http.MethodPost, "cards/dismantle-batch", token, []string{"dup-a", "dup-b"}, validBody); w.Code != http.StatusBadRequest {
		t.Fatalf("duplicate key: %d %s", w.Code, w.Body.String())
	}

	var tooMany strings.Builder
	tooMany.WriteString(`{"items":[`)
	for i := 0; i < 1001; i++ {
		if i > 0 {
			tooMany.WriteByte(',')
		}
		fmt.Fprintf(&tooMany, `{"card_id":%d,"expected_level":1}`, 1_000_000+i)
	}
	tooMany.WriteString(`]}`)
	duplicateItems := fmt.Sprintf(`{"items":[{"card_id":%d,"expected_level":1},{"card_id":%d,"expected_level":1}]}`, cardID, cardID)
	badBodies := []string{
		`{"items":[`,
		`{}`,
		`{"items":[]}`,
		`{"items":null}`,
		`{"items":[null]}`,
		`{"items":[{"card_id":0,"expected_level":1}]}`,
		`{"items":[{"card_id":1,"expected_level":0}]}`,
		`{"items":[{"card_id":1,"expected_level":10}]}`,
		`{"items":[],"items":[]}`,
		`{"items":[{"card_id":1,"card_id":2,"expected_level":1}]}`,
		`{"items":[{"card_id":` + fmt.Sprint(cardID) + `,"expected_level":1}],"total":100}`,
		`{"items":[{"card_id":` + fmt.Sprint(cardID) + `,"expected_level":1,"coins":100}]}`,
		`{"items":[{"card_id":` + fmt.Sprint(cardID) + `}]}`,
		`{"items":[{"card_id":"1","expected_level":1}]}`,
		`{"items":[{"card_id":-1,"expected_level":1}]}`,
		`{"items":[{"card_id":1,"expected_level":1.0}]}`,
		duplicateItems,
		`{"items":[{"card_id":9007199254740992,"expected_level":1}]}`,
		validBody + `{}`,
		tooMany.String(),
	}
	for i, body := range badBodies {
		w := b.request(http.MethodPost, "cards/dismantle-batch", token, fmt.Sprintf("bad-%d", i), body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("bad body %d (%s): %d %s", i, body, w.Code, w.Body.String())
		}
	}
	if after := b.snapshot(token); !reflect.DeepEqual(before, after) {
		t.Fatal("invalid requests changed account")
	}
	wallet, err := b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || wallet.Total != 0 {
		t.Fatalf("invalid requests wrote wallet: %+v err=%v", wallet, err)
	}
	messages, err := b.s.Messages(owner, 1)
	if err != nil || messages.Total != 0 {
		t.Fatalf("invalid requests wrote messages: %+v err=%v", messages, err)
	}

	var maxItems strings.Builder
	maxItems.WriteString(`{"items":[`)
	for i := 0; i < 1000; i++ {
		if i > 0 {
			maxItems.WriteByte(',')
		}
		fmt.Fprintf(&maxItems, `{"card_id":%d,"expected_level":1}`, 3_000_000+i)
	}
	maxItems.WriteString(`]}`)
	w := b.request(http.MethodPost, "cards/dismantle-batch", token, "max-1000", maxItems.String())
	if w.Code != http.StatusOK {
		t.Fatalf("max items: %d %s", w.Code, w.Body.String())
	}
	var maxResult game.DismantleBatchResult
	if err := json.Unmarshal(w.Body.Bytes(), &maxResult); err != nil {
		t.Fatal(err)
	}
	if maxResult.Processed == nil || len(maxResult.Processed) != 0 || len(maxResult.Skipped) != 1000 ||
		maxResult.CoinsGained != 0 || maxResult.Balance != before.Wallet.Coins ||
		!strings.Contains(w.Body.String(), `"processed":[]`) {
		t.Fatalf("max items result: %+v body=%s", maxResult, w.Body.String())
	}
	wallet, err = b.s.Wallet(owner, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || wallet.Total != 0 {
		t.Fatalf("all skipped wrote wallet: %+v err=%v", wallet, err)
	}
	messages, err = b.s.Messages(owner, 1)
	if err != nil || messages.Total != 0 {
		t.Fatalf("all skipped wrote messages: %+v err=%v", messages, err)
	}
	if after := b.snapshot(token); !reflect.DeepEqual(before, after) {
		t.Fatal("all skipped changed account")
	}
}
