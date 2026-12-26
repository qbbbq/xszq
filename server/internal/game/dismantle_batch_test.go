package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func batchMessages(t *testing.T, s *Service, owner uint64) []gameMessage {
	t.Helper()
	var rows []gameMessage
	check(t, s.db.Where("owner_id = ?", owner).Order("id ASC").Find(&rows).Error)
	return rows
}

func batchTicketCount(t *testing.T, s *Service, owner uint64) int64 {
	t.Helper()
	var n int64
	check(t, s.db.Model(&gameDismantleBatch{}).Where("owner_id = ?", owner).Count(&n).Error)
	return n
}

func TestDismantleBatchPartialSettlementAndReplay(t *testing.T) {
	s, owner, x := demoAccount(t)
	other := register(t, s, "batch-other")
	version := x.Cards[0].VersionID
	player := x.Players[0].ID
	mk := func(level int) gameCard {
		c := gameCard{OwnerID: owner, VersionID: version, Level: level}
		check(t, s.db.Create(&c).Error)
		return c
	}
	valid1 := mk(1)
	valid2 := mk(3)
	locked := mk(2)
	check(t, s.db.Model(&gameCard{}).Where("id = ?", locked.ID).Update("locked", true).Error)
	equipped := mk(4)
	check(t, s.db.Model(&gameCard{}).Where("id = ?", equipped.ID).Update("player_id", player).Error)
	listed := mk(5)
	_, err := s.CreateListing(owner, "batch-listing", ListingInput{Asset: Asset{Kind: "card", InstanceID: listed.ID}, Quantity: 1, UnitPrice: 10})
	check(t, err)
	changed := mk(2)
	unavailable := gameCard{OwnerID: owner, VersionID: 0, Level: 1}
	check(t, s.db.Create(&unavailable).Error)
	valid3 := mk(9)
	valid4 := mk(4)
	foreign := gameCard{OwnerID: other, VersionID: version, Level: 3}
	check(t, s.db.Create(&foreign).Error)
	gone := mk(1)
	check(t, expectRows(s.db.Delete(&gameCard{}, gone.ID), 1))

	before := snapshot(t, s, owner)
	otherBefore := snapshot(t, s, other)
	entriesBefore := len(walletEntries(t, s.db, owner))
	messagesBefore := len(batchMessages(t, s, owner))
	if entriesBefore != 0 || messagesBefore != 0 || before.Wallet.Coins != 0 {
		t.Fatalf("unexpected prior state: entries=%d messages=%d coins=%d", entriesBefore, messagesBefore, before.Wallet.Coins)
	}

	items := []DismantleBatchItem{
		{CardID: valid4.ID, ExpectedLevel: 4},
		{CardID: locked.ID, ExpectedLevel: 2},
		{CardID: valid1.ID, ExpectedLevel: 1},
		{CardID: foreign.ID, ExpectedLevel: 3},
		{CardID: changed.ID, ExpectedLevel: 1},
		{CardID: listed.ID, ExpectedLevel: 5},
		{CardID: valid3.ID, ExpectedLevel: 9},
		{CardID: equipped.ID, ExpectedLevel: 4},
		{CardID: gone.ID, ExpectedLevel: 1},
		{CardID: valid2.ID, ExpectedLevel: 3},
		{CardID: unavailable.ID, ExpectedLevel: 1},
	}
	result, err := s.DismantleBatch(owner, "batch-main", items)
	check(t, err)
	if result.Kind != "dismantle_batch" || result.CoinsGained != 1700 || result.Balance != 1700 {
		t.Fatalf("unexpected result: %+v", result)
	}
	wantDone := map[uint64]DismantleBatchDone{
		valid1.ID: {CardID: valid1.ID, Level: 1, CoinsGained: 100},
		valid2.ID: {CardID: valid2.ID, Level: 3, CoinsGained: 300},
		valid3.ID: {CardID: valid3.ID, Level: 9, CoinsGained: 900},
		valid4.ID: {CardID: valid4.ID, Level: 4, CoinsGained: 400},
	}
	if len(result.Processed) != len(wantDone) {
		t.Fatalf("processed: %+v", result.Processed)
	}
	for i, done := range result.Processed {
		if want, ok := wantDone[done.CardID]; !ok || done != want {
			t.Fatalf("processed[%d] = %+v, want %+v", i, done, want)
		}
		if i > 0 && result.Processed[i-1].CardID >= done.CardID {
			t.Fatalf("processed not sorted by card id: %+v", result.Processed)
		}
	}
	wantSkipped := map[uint64]string{
		locked.ID:      "locked",
		equipped.ID:    "equipped",
		listed.ID:      "listed",
		changed.ID:     "level_changed",
		unavailable.ID: "unavailable",
		foreign.ID:     "missing",
		gone.ID:        "missing",
	}
	if len(result.Skipped) != len(wantSkipped) {
		t.Fatalf("skipped: %+v", result.Skipped)
	}
	for i, skip := range result.Skipped {
		if want, ok := wantSkipped[skip.CardID]; !ok || skip.Reason != want || skip.Message == "" {
			t.Fatalf("skipped[%d] = %+v, want reason %q", i, skip, want)
		}
		if i > 0 && result.Skipped[i-1].CardID >= skip.CardID {
			t.Fatalf("skipped not sorted by card id: %+v", result.Skipped)
		}
	}

	for _, id := range []uint64{valid1.ID, valid2.ID, valid3.ID, valid4.ID} {
		var n int64
		check(t, s.db.Model(&gameCard{}).Where("id = ?", id).Count(&n).Error)
		if n != 0 {
			t.Fatalf("processed card %d survived", id)
		}
	}
	for _, id := range []uint64{locked.ID, equipped.ID, listed.ID, changed.ID, unavailable.ID, foreign.ID} {
		var n int64
		check(t, s.db.Model(&gameCard{}).Where("id = ?", id).Count(&n).Error)
		if n != 1 {
			t.Fatalf("skipped card %d count=%d", id, n)
		}
	}

	after := snapshot(t, s, owner)
	if after.Wallet.Coins != 1700 || len(after.Cards) != len(before.Cards)-len(wantDone) {
		t.Fatalf("snapshot after batch: coins=%d cards=%d", after.Wallet.Coins, len(after.Cards))
	}
	if !reflect.DeepEqual(otherBefore, snapshot(t, s, other)) {
		t.Fatal("other account changed by batch")
	}

	entries := walletEntries(t, s.db, owner)
	if len(entries) != 1 {
		t.Fatalf("want one wallet entry, got %d", len(entries))
	}
	entry := entries[0]
	if entry.Currency != WalletCurrencyCoins || entry.Delta != 1700 || entry.BalanceAfter != 1700 ||
		entry.Source != WalletSourceDismantle || entry.Reason != "批量分解 4 张球员卡" || entry.Operator != "" ||
		entry.CreatedAt <= 0 || entry.RequestKey != nil || entry.RequestHash != "" {
		t.Fatalf("unexpected wallet entry: %+v", entry)
	}
	messages := batchMessages(t, s, owner)
	if len(messages) != 1 {
		t.Fatalf("want one wallet message, got %+v", messages)
	}
	if messages[0].Category != "wallet" || messages[0].Title != "金币收入" ||
		!strings.Contains(messages[0].Body, "批量分解 4 张球员卡") ||
		!strings.Contains(messages[0].Body, "金币+1700") || !strings.Contains(messages[0].Body, "余额 1700") {
		t.Fatalf("unexpected wallet message: %+v", messages[0])
	}
	playerWallet, err := s.Wallet(owner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(playerWallet.Items) != 1 || playerWallet.Items[0].Source != WalletSourceDismantle || playerWallet.Items[0].Operator != "" {
		t.Fatalf("player wallet view: %+v", playerWallet.Items)
	}
	adminWallet, err := s.AdminWalletLedger(owner, WalletCurrencyCoins, "all", 1, 10)
	check(t, err)
	if len(adminWallet.Items) != 1 || adminWallet.Items[0].Operator != "player" {
		t.Fatalf("admin wallet view: %+v", adminWallet.Items)
	}
	if batchTicketCount(t, s, owner) != 1 {
		t.Fatal("batch receipt missing")
	}

	reversed := make([]DismantleBatchItem, len(items))
	for i := range items {
		reversed[len(items)-1-i] = items[i]
	}
	replay, err := New(s.db, false).DismantleBatch(owner, "batch-main", reversed)
	check(t, err)
	if !reflect.DeepEqual(replay, result) {
		t.Fatalf("replay mismatch: %+v vs %+v", replay, result)
	}
	if len(walletEntries(t, s.db, owner)) != 1 || len(batchMessages(t, s, owner)) != 1 ||
		!reflect.DeepEqual(after, snapshot(t, s, owner)) || batchTicketCount(t, s, owner) != 1 {
		t.Fatal("replay duplicated assets, ledger, message or receipt")
	}

	conflict := append([]DismantleBatchItem(nil), items...)
	conflict[0].ExpectedLevel++
	_, err = s.DismantleBatch(owner, "batch-main", conflict)
	wantError(t, err, ErrConflict)
	if len(walletEntries(t, s.db, owner)) != 1 || len(batchMessages(t, s, owner)) != 1 ||
		!reflect.DeepEqual(after, snapshot(t, s, owner)) || batchTicketCount(t, s, owner) != 1 {
		t.Fatal("conflicting payload changed state")
	}

	otherCard := otherBefore.Cards[0]
	otherResult, err := s.DismantleBatch(other, "batch-main", []DismantleBatchItem{{CardID: otherCard.ID, ExpectedLevel: otherCard.Level}})
	check(t, err)
	if len(otherResult.Processed) != 1 || otherResult.Skipped == nil || len(otherResult.Skipped) != 0 {
		t.Fatalf("other account batch: %+v", otherResult)
	}
	if len(walletEntries(t, s.db, other)) != 1 || len(batchMessages(t, s, other)) != 1 ||
		len(walletEntries(t, s.db, owner)) != 1 {
		t.Fatal("cross-account isolation failed")
	}
}

func TestDismantleBatchValidationAndAllSkipped(t *testing.T) {
	s, owner, x := demoAccount(t)
	card := x.Cards[0]
	base := snapshot(t, s, owner)
	item := func() DismantleBatchItem {
		return DismantleBatchItem{CardID: card.ID, ExpectedLevel: card.Level}
	}
	_, err := s.DismantleBatch(0, "key", []DismantleBatchItem{item()})
	wantError(t, err, ErrUnauthorized)
	_, err = s.DismantleBatch(owner, "   ", []DismantleBatchItem{item()})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, strings.Repeat("k", 129), []DismantleBatchItem{item()})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "nil-items", nil)
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "empty-items", []DismantleBatchItem{})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "dup", []DismantleBatchItem{item(), item()})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "zero-card", []DismantleBatchItem{{CardID: 0, ExpectedLevel: 1}})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "huge-card", []DismantleBatchItem{{CardID: 9007199254740992, ExpectedLevel: 1}})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "level-zero", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: 0}})
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatch(owner, "level-ten", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: 10}})
	wantError(t, err, ErrInvalid)
	tooMany := make([]DismantleBatchItem, 1001)
	for i := range tooMany {
		tooMany[i] = DismantleBatchItem{CardID: uint64(1_000_000 + i), ExpectedLevel: 1}
	}
	_, err = s.DismantleBatch(owner, "too-many", tooMany)
	wantError(t, err, ErrInvalid)
	if !reflect.DeepEqual(base, snapshot(t, s, owner)) || len(walletEntries(t, s.db, owner)) != 0 ||
		len(batchMessages(t, s, owner)) != 0 || batchTicketCount(t, s, owner) != 0 {
		t.Fatal("invalid batch changed state")
	}

	locked := x.Cards[1]
	check(t, s.db.Model(&gameCard{}).Where("id = ?", locked.ID).Update("locked", true).Error)
	missing := x.Cards[2]
	check(t, expectRows(s.db.Delete(&gameCard{}, missing.ID), 1))
	allSkip := []DismantleBatchItem{
		{CardID: missing.ID, ExpectedLevel: 1},
		{CardID: locked.ID, ExpectedLevel: locked.Level},
	}
	skipped, err := s.DismantleBatch(owner, "all-skipped", allSkip)
	check(t, err)
	if skipped.Kind != "dismantle_batch" || skipped.Processed == nil || len(skipped.Processed) != 0 ||
		len(skipped.Skipped) != 2 || skipped.Skipped[0].CardID != locked.ID || skipped.Skipped[0].Reason != "locked" ||
		skipped.Skipped[1].CardID != missing.ID || skipped.Skipped[1].Reason != "missing" ||
		skipped.CoinsGained != 0 || skipped.Balance != base.Wallet.Coins {
		t.Fatalf("all skipped result: %+v", skipped)
	}
	raw, err := json.Marshal(skipped)
	check(t, err)
	if !strings.Contains(string(raw), `"processed":[]`) || strings.Contains(string(raw), "null") {
		t.Fatalf("all skipped arrays must be []: %s", raw)
	}
	if len(walletEntries(t, s.db, owner)) != 0 || len(batchMessages(t, s, owner)) != 0 || batchTicketCount(t, s, owner) != 1 {
		t.Fatal("all skipped wrote ledger/message or missed receipt")
	}
	replay, err := s.DismantleBatch(owner, "all-skipped", []DismantleBatchItem{allSkip[1], allSkip[0]})
	check(t, err)
	if !reflect.DeepEqual(replay, skipped) || len(walletEntries(t, s.db, owner)) != 0 ||
		len(batchMessages(t, s, owner)) != 0 || batchTicketCount(t, s, owner) != 1 {
		t.Fatal("all skipped replay changed state")
	}

	maxItems := make([]DismantleBatchItem, 1000)
	for i := range maxItems {
		maxItems[i] = DismantleBatchItem{CardID: uint64(2_000_000 + i), ExpectedLevel: 1}
	}
	maxResult, err := s.DismantleBatch(owner, "max-items", maxItems)
	check(t, err)
	if maxResult.Processed == nil || len(maxResult.Processed) != 0 || len(maxResult.Skipped) != 1000 ||
		maxResult.CoinsGained != 0 || maxResult.Balance != base.Wallet.Coins {
		t.Fatalf("max items result: processed=%d skipped=%d coins=%d balance=%d",
			len(maxResult.Processed), len(maxResult.Skipped), maxResult.CoinsGained, maxResult.Balance)
	}
}

func TestDismantleBatchWalletLimitsAndRollback(t *testing.T) {
	s, owner, x := demoAccount(t)
	version := x.Cards[0].VersionID

	atLimit := gameCard{OwnerID: owner, VersionID: version, Level: 2}
	check(t, s.db.Create(&atLimit).Error)
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", owner).Update("coins", walletMaxBalance-200).Error)
	reached, err := s.DismantleBatch(owner, "reach-limit", []DismantleBatchItem{{CardID: atLimit.ID, ExpectedLevel: 2}})
	check(t, err)
	if reached.Kind != "dismantle_batch" || reached.CoinsGained != 200 || reached.Balance != walletMaxBalance ||
		len(reached.Processed) != 1 || reached.Processed[0] != (DismantleBatchDone{CardID: atLimit.ID, Level: 2, CoinsGained: 200}) ||
		reached.Skipped == nil || len(reached.Skipped) != 0 {
		t.Fatalf("reach limit result: %+v", reached)
	}
	raw, err := json.Marshal(reached)
	check(t, err)
	if !strings.Contains(string(raw), `"skipped":[]`) || strings.Contains(string(raw), "null") {
		t.Fatalf("all processed arrays must be []: %s", raw)
	}
	entries := walletEntries(t, s.db, owner)
	if len(entries) != 1 || entries[0].Delta != 200 || entries[0].BalanceAfter != walletMaxBalance ||
		entries[0].Reason != "批量分解 1 张球员卡" || len(batchMessages(t, s, owner)) != 1 {
		t.Fatalf("reach limit ledger: %+v", entries)
	}

	bob := register(t, s, "batch-bob")
	bob1 := gameCard{OwnerID: bob, VersionID: version, Level: 1}
	bob2 := gameCard{OwnerID: bob, VersionID: version, Level: 1}
	check(t, s.db.Create(&bob1).Error)
	check(t, s.db.Create(&bob2).Error)
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", bob).Update("coins", walletMaxBalance-199).Error)
	bobBefore := snapshot(t, s, bob)
	_, err = s.DismantleBatch(bob, "over-limit", []DismantleBatchItem{{CardID: bob1.ID, ExpectedLevel: 1}, {CardID: bob2.ID, ExpectedLevel: 1}})
	wantError(t, err, ErrWalletFull)
	if !reflect.DeepEqual(bobBefore, snapshot(t, s, bob)) || len(walletEntries(t, s.db, bob)) != 0 ||
		len(batchMessages(t, s, bob)) != 0 || batchTicketCount(t, s, bob) != 0 {
		t.Fatal("wallet full batch changed state")
	}
	var bobCards int64
	check(t, s.db.Model(&gameCard{}).Where("id IN ?", []uint64{bob1.ID, bob2.ID}).Count(&bobCards).Error)
	if bobCards != 2 {
		t.Fatal("wallet full batch deleted cards")
	}
	check(t, s.db.Model(&gameAccount{}).Where("id = ?", bob).Update("coins", 0).Error)
	retryBob, err := s.DismantleBatch(bob, "over-limit", []DismantleBatchItem{{CardID: bob1.ID, ExpectedLevel: 1}, {CardID: bob2.ID, ExpectedLevel: 1}})
	check(t, err)
	if retryBob.CoinsGained != 200 || retryBob.Balance != 200 || len(retryBob.Processed) != 2 ||
		len(walletEntries(t, s.db, bob)) != 1 || len(batchMessages(t, s, bob)) != 1 || batchTicketCount(t, s, bob) != 1 {
		t.Fatalf("retry after wallet full: %+v", retryBob)
	}

	carol := register(t, s, "batch-carol")
	r1 := gameCard{OwnerID: carol, VersionID: version, Level: 1}
	r2 := gameCard{OwnerID: carol, VersionID: version, Level: 2}
	check(t, s.db.Create(&r1).Error)
	check(t, s.db.Create(&r2).Error)
	carolBefore := snapshot(t, s, carol)
	check(t, s.db.Exec(fmt.Sprintf("CREATE TRIGGER reject_batch_message BEFORE INSERT ON game_messages WHEN NEW.owner_id = %d BEGIN SELECT RAISE(ABORT, 'rollback'); END", carol)).Error)
	_, err = s.DismantleBatch(carol, "rollback", []DismantleBatchItem{{CardID: r1.ID, ExpectedLevel: 1}, {CardID: r2.ID, ExpectedLevel: 2}})
	wantError(t, err, errInternal)
	check(t, s.db.Exec("DROP TRIGGER reject_batch_message").Error)
	if !reflect.DeepEqual(carolBefore, snapshot(t, s, carol)) || len(walletEntries(t, s.db, carol)) != 0 ||
		len(batchMessages(t, s, carol)) != 0 || batchTicketCount(t, s, carol) != 0 {
		t.Fatal("failed transaction did not roll back")
	}
	var carolCards int64
	check(t, s.db.Model(&gameCard{}).Where("id IN ?", []uint64{r1.ID, r2.ID}).Count(&carolCards).Error)
	if carolCards != 2 {
		t.Fatal("rollback lost cards")
	}
	retryCarol, err := s.DismantleBatch(carol, "rollback", []DismantleBatchItem{{CardID: r1.ID, ExpectedLevel: 1}, {CardID: r2.ID, ExpectedLevel: 2}})
	check(t, err)
	if retryCarol.CoinsGained != 300 || retryCarol.Balance != 300 || len(retryCarol.Processed) != 2 ||
		len(walletEntries(t, s.db, carol)) != 1 || len(batchMessages(t, s, carol)) != 1 || batchTicketCount(t, s, carol) != 1 {
		t.Fatalf("retry after rollback: %+v", retryCarol)
	}
	carolEntries := walletEntries(t, s.db, carol)
	if carolEntries[0].Delta != 300 || carolEntries[0].Reason != "批量分解 2 张球员卡" || carolEntries[0].Source != WalletSourceDismantle {
		t.Fatalf("rollback retry ledger: %+v", carolEntries)
	}
}

func TestDismantleBatchReceipt(t *testing.T) {
	s, owner, x := demoAccount(t)
	other := register(t, s, "receipt-other")
	_, err := s.DismantleBatchReceipt(owner, "missing-receipt")
	wantError(t, err, ErrNotFound)
	_, err = s.DismantleBatchReceipt(0, "missing-receipt")
	wantError(t, err, ErrUnauthorized)
	_, err = s.DismantleBatchReceipt(owner, "   ")
	wantError(t, err, ErrInvalid)
	_, err = s.DismantleBatchReceipt(owner, strings.Repeat("k", 129))
	wantError(t, err, ErrInvalid)

	card := x.Cards[0]
	result, err := s.DismantleBatch(owner, "receipt-key", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: card.Level}})
	check(t, err)
	after := snapshot(t, s, owner)
	entries := walletEntries(t, s.db, owner)
	messages := batchMessages(t, s, owner)
	if len(entries) != 1 || len(messages) != 1 || batchTicketCount(t, s, owner) != 1 {
		t.Fatalf("receipt fixture: entries=%d messages=%d tickets=%d", len(entries), len(messages), batchTicketCount(t, s, owner))
	}

	got, err := s.DismantleBatchReceipt(owner, "receipt-key")
	check(t, err)
	if !reflect.DeepEqual(got, result) {
		t.Fatalf("receipt mismatch: %+v vs %+v", got, result)
	}
	if !reflect.DeepEqual(after, snapshot(t, s, owner)) || len(walletEntries(t, s.db, owner)) != 1 ||
		len(batchMessages(t, s, owner)) != 1 || batchTicketCount(t, s, owner) != 1 {
		t.Fatal("receipt query changed account state")
	}
	_, err = s.DismantleBatchReceipt(owner, "other-key")
	wantError(t, err, ErrNotFound)
	_, err = s.DismantleBatchReceipt(other, "receipt-key")
	wantError(t, err, ErrNotFound)
	if len(walletEntries(t, s.db, other)) != 0 || len(batchMessages(t, s, other)) != 0 ||
		!reflect.DeepEqual(after, snapshot(t, s, owner)) {
		t.Fatal("cross-account receipt query changed state")
	}
}

func TestDismantleBatchConcurrency(t *testing.T) {
	newRace := func(t *testing.T) (*Service, uint64, Snapshot) {
		t.Helper()
		s := New(walletFileDB(t), true)
		owner := register(t, s, "race-owner")
		return s, owner, snapshot(t, s, owner)
	}
	requireSingleLedger := func(t *testing.T, s *Service, owner uint64, delta int64) {
		t.Helper()
		entries := walletEntries(t, s.db, owner)
		if len(entries) != 1 || entries[0].Delta != delta || entries[0].BalanceAfter != delta || entries[0].Source != WalletSourceDismantle {
			t.Fatalf("single ledger mismatch: %+v", entries)
		}
		messages := batchMessages(t, s, owner)
		if len(messages) != 1 || messages[0].Category != "wallet" {
			t.Fatalf("single wallet message mismatch: %+v", messages)
		}
	}
	cardCount := func(t *testing.T, s *Service, id uint64) int64 {
		t.Helper()
		var n int64
		check(t, s.db.Model(&gameCard{}).Where("id = ?", id).Count(&n).Error)
		return n
	}

	t.Run("same-card-lock", func(t *testing.T) {
		s, owner, x := newRace(t)
		card := x.Cards[0]
		start := make(chan struct{})
		var wg sync.WaitGroup
		var batch DismantleBatchResult
		var batchErr, actionErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			batch, batchErr = s.DismantleBatch(owner, "race-lock-batch", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: card.Level}})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, actionErr = s.Apply(owner, "race-lock-single", Action{Kind: "lock", CardID: card.ID})
		}()
		close(start)
		wg.Wait()
		if batchErr != nil {
			t.Fatal(batchErr)
		}
		if len(batch.Processed) == 1 {
			if !errors.Is(actionErr, ErrInvalid) {
				t.Fatalf("lock error: %v", actionErr)
			}
			if batch.CoinsGained != dismantlePerLevel*int64(card.Level) || len(batch.Skipped) != 0 || cardCount(t, s, card.ID) != 0 {
				t.Fatalf("batch won but state mismatch: %+v", batch)
			}
			requireSingleLedger(t, s, owner, batch.CoinsGained)
		} else {
			if actionErr != nil {
				t.Fatalf("lock failed after batch skip: %v", actionErr)
			}
			if len(batch.Processed) != 0 || len(batch.Skipped) != 1 || batch.Skipped[0].Reason != "locked" || batch.CoinsGained != 0 {
				t.Fatalf("lock won but batch result mismatch: %+v", batch)
			}
			var c gameCard
			check(t, s.db.First(&c, card.ID).Error)
			if !c.Locked || len(walletEntries(t, s.db, owner)) != 0 || len(batchMessages(t, s, owner)) != 0 {
				t.Fatalf("lock winner state: %+v", c)
			}
		}
	})

	t.Run("same-card-equip", func(t *testing.T) {
		s, owner, x := newRace(t)
		card := x.Cards[0]
		player := x.Players[0].ID
		start := make(chan struct{})
		var wg sync.WaitGroup
		var batch DismantleBatchResult
		var batchErr, actionErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			batch, batchErr = s.DismantleBatch(owner, "race-equip-batch", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: card.Level}})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, actionErr = s.Apply(owner, "race-equip-single", Action{Kind: "equip", CardID: card.ID, PlayerID: player})
		}()
		close(start)
		wg.Wait()
		if batchErr != nil {
			t.Fatal(batchErr)
		}
		if len(batch.Processed) == 1 {
			if !errors.Is(actionErr, ErrInvalid) || cardCount(t, s, card.ID) != 0 {
				t.Fatalf("equip race batch winner: %v", actionErr)
			}
			requireSingleLedger(t, s, owner, batch.CoinsGained)
		} else {
			if actionErr != nil {
				t.Fatalf("equip failed after batch skip: %v", actionErr)
			}
			if len(batch.Processed) != 0 || len(batch.Skipped) != 1 || batch.Skipped[0].Reason != "equipped" || batch.CoinsGained != 0 {
				t.Fatalf("equip winner batch mismatch: %+v", batch)
			}
			var c gameCard
			check(t, s.db.First(&c, card.ID).Error)
			if c.PlayerID == nil || len(walletEntries(t, s.db, owner)) != 0 || len(batchMessages(t, s, owner)) != 0 {
				t.Fatalf("equip winner state: %+v", c)
			}
		}
	})

	t.Run("same-card-single-dismantle", func(t *testing.T) {
		s, owner, x := newRace(t)
		card := x.Cards[0]
		gain := dismantlePerLevel * int64(card.Level)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var batch DismantleBatchResult
		var single Result
		var batchErr, singleErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			batch, batchErr = s.DismantleBatch(owner, "race-dismantle-batch", []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: card.Level}})
		}()
		go func() {
			defer wg.Done()
			<-start
			single, singleErr = s.Apply(owner, "race-dismantle-single", Action{Kind: "dismantle", CardID: card.ID, ExpectedLevel: card.Level})
		}()
		close(start)
		wg.Wait()
		if batchErr != nil {
			t.Fatal(batchErr)
		}
		batchWon := len(batch.Processed) == 1
		if batchWon == (singleErr == nil) {
			t.Fatalf("both or neither settled: batch=%+v single=%+v err=%v", batch, single, singleErr)
		}
		if batchWon {
			if !errors.Is(singleErr, ErrInvalid) || batch.CoinsGained != gain || batch.Skipped == nil || len(batch.Skipped) != 0 {
				t.Fatalf("batch winner: %+v err=%v", batch, singleErr)
			}
		} else {
			if single.CoinsGained != gain || len(batch.Processed) != 0 || len(batch.Skipped) != 1 ||
				batch.Skipped[0].Reason != "missing" || batch.CoinsGained != 0 || batch.Balance != gain {
				t.Fatalf("single winner: %+v %+v", batch, single)
			}
		}
		if cardCount(t, s, card.ID) != 0 || snapshot(t, s, owner).Wallet.Coins != gain {
			t.Fatal("contested card or balance mismatch")
		}
		requireSingleLedger(t, s, owner, gain)
	})

	t.Run("same-card-enhance", func(t *testing.T) {
		s, owner, x := newRace(t)
		mainCard, material := x.Cards[0], x.Cards[1]
		s.roll = func() (int, error) { return 0, nil }
		start := make(chan struct{})
		var wg sync.WaitGroup
		var batch DismantleBatchResult
		var batchErr, actionErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			batch, batchErr = s.DismantleBatch(owner, "race-enhance-batch", []DismantleBatchItem{{CardID: mainCard.ID, ExpectedLevel: mainCard.Level}})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, actionErr = s.Apply(owner, "race-enhance-single", Action{Kind: "enhance", CardID: mainCard.ID, MaterialID: material.ID, ExpectedLevel: mainCard.Level})
		}()
		close(start)
		wg.Wait()
		if batchErr != nil {
			t.Fatal(batchErr)
		}
		if actionErr == nil {
			if len(batch.Processed) != 0 || len(batch.Skipped) != 1 || batch.Skipped[0].Reason != "level_changed" ||
				batch.CoinsGained != 0 || cardCount(t, s, mainCard.ID) != 1 || cardCount(t, s, material.ID) != 0 {
				t.Fatalf("enhance winner mismatch: %+v", batch)
			}
			var c gameCard
			check(t, s.db.First(&c, mainCard.ID).Error)
			if c.Level != 2 || len(walletEntries(t, s.db, owner)) != 0 || len(batchMessages(t, s, owner)) != 0 {
				t.Fatalf("enhance winner state: %+v", c)
			}
		} else {
			if !errors.Is(actionErr, ErrInvalid) || len(batch.Processed) != 1 ||
				batch.CoinsGained != dismantlePerLevel*int64(mainCard.Level) ||
				cardCount(t, s, mainCard.ID) != 0 || cardCount(t, s, material.ID) != 1 ||
				len(batchMessages(t, s, owner)) != 1 {
				t.Fatalf("batch winner mismatch: %+v err=%v", batch, actionErr)
			}
			requireSingleLedger(t, s, owner, batch.CoinsGained)
		}
	})

	t.Run("two-batches-overlap", func(t *testing.T) {
		s, owner, x := newRace(t)
		a, bCard, c := x.Cards[0], x.Cards[1], x.Cards[2]
		start := make(chan struct{})
		var wg sync.WaitGroup
		var r1, r2 DismantleBatchResult
		var e1, e2 error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			r1, e1 = s.DismantleBatch(owner, "race-overlap-1", []DismantleBatchItem{
				{CardID: a.ID, ExpectedLevel: a.Level}, {CardID: bCard.ID, ExpectedLevel: bCard.Level},
			})
		}()
		go func() {
			defer wg.Done()
			<-start
			r2, e2 = s.DismantleBatch(owner, "race-overlap-2", []DismantleBatchItem{
				{CardID: bCard.ID, ExpectedLevel: bCard.Level}, {CardID: c.ID, ExpectedLevel: c.Level},
			})
		}()
		close(start)
		wg.Wait()
		if e1 != nil || e2 != nil {
			t.Fatalf("overlap errors: %v %v", e1, e2)
		}
		processed := map[uint64]bool{}
		skips := 0
		for _, r := range []DismantleBatchResult{r1, r2} {
			for _, done := range r.Processed {
				if processed[done.CardID] {
					t.Fatalf("duplicate processed card %d: %+v %+v", done.CardID, r1, r2)
				}
				processed[done.CardID] = true
			}
			skips += len(r.Skipped)
		}
		want := map[uint64]bool{a.ID: true, bCard.ID: true, c.ID: true}
		if !reflect.DeepEqual(processed, want) || skips != 1 || r1.CoinsGained+r2.CoinsGained != 300 {
			t.Fatalf("overlap results: r1=%+v r2=%+v", r1, r2)
		}
		if len(walletEntries(t, s.db, owner)) != 2 || len(batchMessages(t, s, owner)) != 2 ||
			snapshot(t, s, owner).Wallet.Coins != 300 || batchTicketCount(t, s, owner) != 2 {
			t.Fatal("overlap ledger, messages, balance or tickets mismatch")
		}
		for _, id := range []uint64{a.ID, bCard.ID, c.ID} {
			if cardCount(t, s, id) != 0 {
				t.Fatalf("card %d survived overlap", id)
			}
		}
	})

	t.Run("two-batches-same-key", func(t *testing.T) {
		s, owner, x := newRace(t)
		card := x.Cards[0]
		items := []DismantleBatchItem{{CardID: card.ID, ExpectedLevel: card.Level}}
		start := make(chan struct{})
		var wg sync.WaitGroup
		var r1, r2 DismantleBatchResult
		var e1, e2 error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			r1, e1 = s.DismantleBatch(owner, "race-same-key", items)
		}()
		go func() {
			defer wg.Done()
			<-start
			r2, e2 = s.DismantleBatch(owner, "race-same-key", items)
		}()
		close(start)
		wg.Wait()
		if e1 != nil || e2 != nil {
			t.Fatalf("same key errors: %v %v", e1, e2)
		}
		if !reflect.DeepEqual(r1, r2) || len(r1.Processed) != 1 || r1.CoinsGained != dismantlePerLevel*int64(card.Level) {
			t.Fatalf("same key results: %+v %+v", r1, r2)
		}
		if cardCount(t, s, card.ID) != 0 || batchTicketCount(t, s, owner) != 1 {
			t.Fatal("same key duplicated cards or tickets")
		}
		requireSingleLedger(t, s, owner, r1.CoinsGained)
	})
}

func TestDismantleBatchMigration(t *testing.T) {
	db := database(t)
	if !db.Migrator().HasTable(&gameDismantleBatch{}) {
		t.Fatal("migrate did not create batch receipt table")
	}
	check(t, db.Migrator().DropTable(&gameDismantleBatch{}))
	_, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	if !db.Migrator().HasTable(&gameDismantleBatch{}) {
		t.Fatal("UpgradeUnifiedCatalog did not migrate batch receipt table")
	}
}
