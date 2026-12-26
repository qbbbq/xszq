package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"football/internal/api"
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type bagCardRow struct {
	ID        uint64  `gorm:"primaryKey;autoIncrement"`
	OwnerID   uint64  `gorm:"column:owner_id;not null"`
	VersionID uint64  `gorm:"column:version_id;not null"`
	Level     int     `gorm:"column:card_level;not null"`
	Locked    bool    `gorm:"column:locked;not null"`
	PlayerID  *uint64 `gorm:"column:player_id"`
}

func (bagCardRow) TableName() string { return "game_cards" }

type bagCardState struct {
	VersionID uint64
	Level     int
	Locked    bool
	Frozen    bool
	HasPlayer bool
	PlayerID  uint64
}

type bagBatchFixture struct {
	InitialLocked      uint64   `json:"initial_locked"`
	InitialListed      uint64   `json:"initial_listed"`
	InitialEquipped    uint64   `json:"initial_equipped"`
	ValidP1            uint64   `json:"valid_p1"`
	ValidP1b           uint64   `json:"valid_p1b"`
	ValidP2a           uint64   `json:"valid_p2a"`
	ValidP2b           uint64   `json:"valid_p2b"`
	EquipTarget        uint64   `json:"equip_target"`
	EquipPlayerID      uint64   `json:"equip_player_id"`
	BlueIDs            []uint64 `json:"blue_ids"`
	PurpleIDs          []uint64 `json:"purple_ids"`
	LockTarget         uint64   `json:"lock_target"`
	LevelTarget        uint64   `json:"level_target"`
	LevelMaterial      uint64   `json:"level_material"`
	UseTarget          uint64   `json:"use_target"`
	ListTarget         uint64   `json:"list_target"`
	ExpectedSelected   int      `json:"expected_selected"`
	ExpectedEstimate   int64    `json:"expected_estimate"`
	ExpectedProcessed  int      `json:"expected_processed"`
	ExpectedCoins      int64    `json:"expected_coins"`
	ExpectedSkipped    int      `json:"expected_skipped"`
	InitialCards       int      `json:"initial_cards"`
	InitialVisible     int      `json:"initial_visible"`
	InitialAvailable   int      `json:"initial_available"`
	InitialLockedCount int      `json:"initial_locked_count"`
	Page2Visible       int      `json:"page2_visible"`
	ProcessedIDs       []uint64 `json:"processed_ids"`
	RemainingCards     int      `json:"remaining_cards"`
	RemainingVisible   int      `json:"remaining_visible"`
	RemainingLocked    int      `json:"remaining_locked"`
	OtherUsername      string   `json:"other_username"`
	OtherVisible       int      `json:"other_visible"`
}

func insertBagCard(t *testing.T, db *gorm.DB, owner, version uint64, level int, locked bool) bagCardRow {
	t.Helper()
	row := bagCardRow{OwnerID: owner, VersionID: version, Level: level, Locked: locked}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("创建临时卡片失败: %v", err)
	}
	if row.ID == 0 {
		t.Fatal("创建临时卡片未返回实例编号")
	}
	return row
}

func bagCardMap(s game.Snapshot) map[uint64]bagCardState {
	cards := make(map[uint64]bagCardState, len(s.Cards))
	for _, card := range s.Cards {
		state := bagCardState{VersionID: card.VersionID, Level: card.Level, Locked: card.Locked, Frozen: card.Frozen}
		if card.PlayerID != nil {
			state.HasPlayer = true
			state.PlayerID = *card.PlayerID
		}
		cards[card.ID] = state
	}
	return cards
}

func samePlayer(a, b bagCardState) bool {
	return a.HasPlayer == b.HasPlayer && (!a.HasPlayer || a.PlayerID == b.PlayerID)
}

func TestGodotBagBatch(t *testing.T) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行背包批量分解实机联调")
	}
	dir := t.TempDir()
	db, err := openDemo(filepath.Join(dir, "bag-batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := game.Migrate(db); err != nil {
		t.Fatal(err)
	}
	service := game.New(db, true)
	password := rand.Text()
	if err := service.RegisterWithLineup("whysss", password, "背包联调教练", "隔离背包队", true); err != nil {
		t.Fatal(err)
	}
	var ownerA uint64
	if err := db.Table("game_accounts").Select("id").Where("username = ?", "whysss").Scan(&ownerA).Error; err != nil || ownerA == 0 {
		t.Fatalf("临时主账号查询失败: %v", err)
	}
	if _, err := service.Login("whysss", password); err != nil {
		t.Fatal(err)
	}
	initial, err := service.Snapshot(ownerA)
	if err != nil {
		t.Fatal(err)
	}
	quality := make(map[uint64]int)
	versions := make(map[int]uint64)
	for _, v := range initial.Versions {
		q := int(v.Quality)
		quality[v.ID] = q
		if versions[q] == 0 {
			versions[q] = v.ID
		}
	}
	if quality[4] != 1 || quality[5] != 1 || versions[7] == 0 || versions[2] == 0 {
		t.Fatal("临时版本目录缺少绿、蓝或紫卡")
	}
	// Give a substitute the same green version as the pending equip target.
	if res := db.Table("game_players").Where("owner_id = ? AND version_id = ?", ownerA, 208).Update("version_id", 4); res.Error != nil || res.RowsAffected != 1 {
		t.Fatalf("设置绿卡替补失败: %v", res.Error)
	}
	var initialEquipped uint64
	var seeds []uint64
	for _, card := range initial.Cards {
		if card.PlayerID != nil {
			if initialEquipped != 0 {
				t.Fatal("初始临时账号应只有一张佩戴卡")
			}
			initialEquipped = card.ID
		}
		if len(seeds) < 4 && card.PlayerID == nil && !card.Locked && !card.Frozen && card.Level == 1 {
			seeds = append(seeds, card.ID)
		}
	}
	if initialEquipped == 0 || len(seeds) != 4 {
		t.Fatal("初始临时账号缺少佩戴卡或可分解卡")
	}

	for i, version := range []uint64{4, versions[7], versions[7], versions[2]} {
		if err := db.Model(&bagCardRow{ID: seeds[i]}).Update("version_id", version).Error; err != nil {
			t.Fatal(err)
		}
	}
	validP1 := seeds[0]
	initialLocked := insertBagCard(t, db, ownerA, 4, 5, true)
	initialListed := insertBagCard(t, db, ownerA, 4, 4, false)
	if _, err := service.CreateListing(ownerA, "bag-batch-fixture-list", game.ListingInput{
		Asset: game.Asset{Kind: "card", InstanceID: initialListed.ID}, Quantity: 1, UnitPrice: 10,
	}); err != nil {
		t.Fatal(err)
	}
	validP1b := insertBagCard(t, db, ownerA, 4, 2, false)
	equipTarget := insertBagCard(t, db, ownerA, 4, 3, false)
	validP2a := insertBagCard(t, db, ownerA, 4, 4, false)
	validP2b := insertBagCard(t, db, ownerA, 4, 6, false)
	lockTarget := insertBagCard(t, db, ownerA, 4, 7, false)
	levelTarget := insertBagCard(t, db, ownerA, 4, 1, false)
	useTarget := insertBagCard(t, db, ownerA, 5, 1, false)
	listTarget := insertBagCard(t, db, ownerA, 4, 4, false)
	// Unlock only after confirmation opens, so the material is not a sixth skip.
	levelMaterial := insertBagCard(t, db, ownerA, 4, 1, true)

	before, err := service.Snapshot(ownerA)
	if err != nil {
		t.Fatal(err)
	}
	beforeCards := bagCardMap(before)
	visibleIDs := make([]uint64, 0, len(before.Cards))
	availableVisible := 0
	lockedVisible := 0
	available := make(map[int][]uint64)
	for _, card := range before.Cards {
		if card.PlayerID != nil || card.Frozen {
			continue
		}
		visibleIDs = append(visibleIDs, card.ID)
		if card.Locked {
			lockedVisible++
		} else {
			availableVisible++
			q := quality[card.VersionID]
			available[q] = append(available[q], card.ID)
		}
	}
	if len(before.Cards) != 27 || len(visibleIDs) != 25 || availableVisible != 23 || lockedVisible != 2 ||
		len(visibleIDs)-18 != 7 {
		t.Fatalf("夹具数量异常: cards=%d visible=%d available=%d locked=%d page2=%d",
			len(before.Cards), len(visibleIDs), availableVisible, lockedVisible, len(visibleIDs)-18)
	}
	if _, ok := beforeCards[initialEquipped]; !ok || !beforeCards[initialEquipped].HasPlayer {
		t.Fatal("夹具缺少初始佩戴卡")
	}
	if state, ok := beforeCards[initialListed.ID]; !ok || !state.Frozen {
		t.Fatal("夹具缺少初始上架冻结卡")
	}
	if state, ok := beforeCards[initialLocked.ID]; !ok || !state.Locked {
		t.Fatal("夹具缺少初始锁定卡")
	}
	var equipPlayerID uint64
	for _, player := range before.Players {
		if player.VersionID == equipTarget.VersionID {
			equipPlayerID = player.ID
			break
		}
	}
	if equipPlayerID == 0 {
		t.Fatal("夹具找不到绿卡对应球员")
	}
	for _, card := range before.Cards {
		if card.PlayerID != nil && *card.PlayerID == equipPlayerID {
			t.Fatal("绿卡对应球员已佩戴卡片")
		}
	}
	selectedPage1 := []uint64{validP1, validP1b.ID, equipTarget.ID}
	selectedPage2 := []uint64{validP2a.ID, validP2b.ID, lockTarget.ID, levelTarget.ID, useTarget.ID, listTarget.ID}
	selectedIDs := append(append([]uint64{}, selectedPage1...), selectedPage2...)
	if !reflect.DeepEqual(available[1], selectedIDs) || !reflect.DeepEqual(available[7], seeds[1:3]) || !reflect.DeepEqual(available[2], seeds[3:]) {
		t.Fatalf("全包品质候选异常: %v", available)
	}
	validIDs := []uint64{validP1, validP1b.ID, validP2a.ID, validP2b.ID}
	page1 := make(map[uint64]bool)
	page2 := make(map[uint64]bool)
	for i, id := range visibleIDs {
		if i < 18 {
			page1[id] = true
		} else {
			page2[id] = true
		}
	}
	for _, id := range selectedPage1 {
		if !page1[id] {
			t.Fatalf("夹具卡片 #%d 不在第一页", id)
		}
	}
	for _, id := range selectedPage2 {
		if !page2[id] {
			t.Fatalf("夹具卡片 #%d 不在第二页", id)
		}
	}
	var expectedEstimate, expectedCoins int64
	for _, id := range selectedIDs {
		state, ok := beforeCards[id]
		if !ok {
			t.Fatalf("夹具缺少已选卡片 #%d", id)
		}
		expectedEstimate += 100 * int64(state.Level)
	}
	for _, id := range validIDs {
		state, ok := beforeCards[id]
		if !ok {
			t.Fatalf("夹具缺少合法卡片 #%d", id)
		}
		expectedCoins += 100 * int64(state.Level)
	}
	if expectedEstimate != 2900 || expectedCoins != 1300 {
		t.Fatalf("夹具收益异常: estimate=%d coins=%d", expectedEstimate, expectedCoins)
	}
	processedIDs := append([]uint64(nil), validIDs...)
	sort.Slice(processedIDs, func(i, j int) bool { return processedIDs[i] < processedIDs[j] })

	if err := service.RegisterWithLineup("riverside", password, "隔离教练", "另一支球队", true); err != nil {
		t.Fatal(err)
	}
	var ownerB uint64
	if err := db.Table("game_accounts").Select("id").Where("username = ?", "riverside").Scan(&ownerB).Error; err != nil || ownerB == 0 {
		t.Fatalf("临时另一账号查询失败: %v", err)
	}
	if _, err := service.Login("riverside", password); err != nil {
		t.Fatal(err)
	}
	otherBefore, err := service.Snapshot(ownerB)
	if err != nil {
		t.Fatal(err)
	}
	otherVisible := 0
	for _, card := range otherBefore.Cards {
		if card.PlayerID == nil && !card.Frozen {
			otherVisible++
		}
	}
	if otherVisible != 13 {
		t.Fatalf("临时另一账号可见卡片应为 13 张，实际 %d", otherVisible)
	}

	fixture := bagBatchFixture{
		InitialLocked:      initialLocked.ID,
		InitialListed:      initialListed.ID,
		InitialEquipped:    initialEquipped,
		ValidP1:            validP1,
		ValidP1b:           validP1b.ID,
		ValidP2a:           validP2a.ID,
		ValidP2b:           validP2b.ID,
		EquipTarget:        equipTarget.ID,
		EquipPlayerID:      equipPlayerID,
		BlueIDs:            available[7],
		PurpleIDs:          available[2],
		LockTarget:         lockTarget.ID,
		LevelTarget:        levelTarget.ID,
		LevelMaterial:      levelMaterial.ID,
		UseTarget:          useTarget.ID,
		ListTarget:         listTarget.ID,
		ExpectedSelected:   len(selectedIDs),
		ExpectedEstimate:   expectedEstimate,
		ExpectedProcessed:  len(validIDs),
		ExpectedCoins:      expectedCoins,
		ExpectedSkipped:    5,
		InitialCards:       len(before.Cards),
		InitialVisible:     len(visibleIDs),
		InitialAvailable:   availableVisible,
		InitialLockedCount: lockedVisible,
		Page2Visible:       len(visibleIDs) - 18,
		ProcessedIDs:       processedIDs,
		RemainingCards:     len(before.Cards) - len(validIDs) - 2,
		RemainingVisible:   len(visibleIDs) - len(validIDs) - 4,
		RemainingLocked:    lockedVisible, // One material unlocked and one candidate locked.
		OtherUsername:      "riverside",
		OtherVisible:       otherVisible,
	}
	encoded, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.ReleaseMode)
	router := api.New(service)
	var mu sync.Mutex
	requests := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.Method+" "+r.URL.Path]++
		mu.Unlock()
		router.ServeHTTP(w, r)
	}))
	defer srv.Close()
	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil || host != "127.0.0.1" || port == "8080" || port == defaultPort || port == "18080" {
		t.Fatalf("需要独立的本机临时端口: %s %v", srv.Listener.Addr(), err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--path", "../../../client", "--windowed", "--resolution", "1280x720",
		"--max-fps", "60", "--log-file", filepath.Join(dir, "godot.log"),
		"--script", "res://tests/bag_batch_live.gd", "--", "--live")
	cmd.Env = append(os.Environ(), "CLUB_PORT="+port, "CLUB_TEST_PORT="+port,
		"CLUB_TEST_PASSWORD="+password, "CLUB_BAG_FIXTURE="+string(encoded))
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("PASS: live bag batch")) || bytes.Contains(out, []byte("ERROR:")) {
		if logData, logErr := os.ReadFile(filepath.Join(dir, "godot.log")); logErr == nil {
			out = append(append(out, []byte("\n--- godot.log ---\n")...), logData...)
		}
		out = bytes.ReplaceAll(out, []byte(password), []byte("[redacted]"))
		t.Fatalf("背包批量分解实机联调失败: %v\n%s", err, out)
	}
	t.Logf("%s", out)

	if shots := os.Getenv("CLUB_SHOTS"); shots != "" {
		for _, name := range []string{"club-bag-quality.png", "club-bag-quality-page2.png", "club-bag-quality-options.png", "club-bag-quality-confirm.png", "club-bag-quality-confirm-details.png", "club-bag-quality-result.png"} {
			info, err := os.Stat(filepath.Join(shots, name))
			if err != nil || info.Size() == 0 {
				t.Fatalf("截图缺失或为空: %s (%v)", name, err)
			}
		}
	}

	mu.Lock()
	batchRequests := requests["POST /v1/cards/dismantle-batch"]
	actionRequests := requests["POST /v1/actions"]
	listRequests := requests["POST /v1/exchange/list"]
	mu.Unlock()
	if batchRequests != 1 || actionRequests != 5 || listRequests != 1 {
		t.Fatalf("真实接口请求次数异常: batch=%d actions=%d list=%d all=%v", batchRequests, actionRequests, listRequests, requests)
	}

	after, err := service.Snapshot(ownerA)
	if err != nil {
		t.Fatal(err)
	}
	wantCards := make(map[uint64]bagCardState, len(beforeCards)-6)
	for id, state := range beforeCards {
		wantCards[id] = state
	}
	for _, id := range append(append([]uint64{}, validIDs...), levelMaterial.ID, useTarget.ID) {
		delete(wantCards, id)
	}
	equipState := wantCards[equipTarget.ID]
	equipState.HasPlayer, equipState.PlayerID = true, equipPlayerID
	wantCards[equipTarget.ID] = equipState
	lockState := wantCards[lockTarget.ID]
	lockState.Locked = true
	wantCards[lockTarget.ID] = lockState
	levelState := wantCards[levelTarget.ID]
	levelState.Level = 2
	wantCards[levelTarget.ID] = levelState
	listState := wantCards[listTarget.ID]
	listState.Frozen = true
	wantCards[listTarget.ID] = listState
	afterCards := bagCardMap(after)
	if len(afterCards) != len(wantCards) || len(after.Cards) != fixture.RemainingCards {
		t.Fatalf("批量分解后卡片数量异常: cards=%d want=%d map=%d", len(after.Cards), len(wantCards), len(afterCards))
	}
	for id, want := range wantCards {
		got, ok := afterCards[id]
		if !ok || got.VersionID != want.VersionID || got.Level != want.Level || got.Locked != want.Locked ||
			got.Frozen != want.Frozen || !samePlayer(got, want) {
			t.Fatalf("批量分解后卡片 #%d 状态异常: got=%+v want=%+v", id, got, want)
		}
	}
	if after.Wallet.Coins != expectedCoins || after.Wallet.Vouchers != before.Wallet.Vouchers || after.Wallet.Films != before.Wallet.Films {
		t.Fatalf("批量分解后钱包异常: before=%+v after=%+v", before.Wallet, after.Wallet)
	}
	if after.UnreadMessages != 0 {
		t.Fatalf("批量分解消息未标记已读: unread=%d", after.UnreadMessages)
	}
	if after.Manager != before.Manager || after.Club != before.Club {
		t.Fatalf("批量分解改变了经理人或俱乐部: before=%q/%q after=%q/%q", before.Manager, before.Club, after.Manager, after.Club)
	}
	if !reflect.DeepEqual(before.Items, after.Items) {
		t.Fatalf("批量分解改变了道具库存: before=%+v after=%+v", before.Items, after.Items)
	}
	if !reflect.DeepEqual(before.Equipment, after.Equipment) {
		t.Fatalf("批量分解改变了装备: before=%+v after=%+v", before.Equipment, after.Equipment)
	}
	var createdID, createdVersion uint64
	var createdStarter bool
	newPlayers := 0
	for _, now := range after.Players {
		oldFound := false
		for _, old := range before.Players {
			if old.ID != now.ID {
				continue
			}
			oldFound = true
			if now.ID == equipPlayerID {
				if now.VersionID != old.VersionID || now.Starter != old.Starter {
					t.Fatalf("联调佩戴改变了球员基础归属: before=%+v after=%+v", old, now)
				}
			} else if !reflect.DeepEqual(old, now) {
				t.Fatalf("批量分解或联调改变了无关球员: before=%+v after=%+v", old, now)
			}
			break
		}
		if !oldFound {
			newPlayers++
			createdID, createdVersion, createdStarter = now.ID, now.VersionID, now.Starter
		}
	}
	if len(after.Players) != len(before.Players)+1 || newPlayers != 1 || createdVersion != useTarget.VersionID || createdStarter {
		t.Fatalf("单卡使用生成的替补球员异常: before=%d after=%d new=%d version=%d starter=%v",
			len(before.Players), len(after.Players), newPlayers, createdVersion, createdStarter)
	}
	if before.Lineup == nil || after.Lineup == nil ||
		!reflect.DeepEqual(before.Lineup.Formation, after.Lineup.Formation) ||
		!reflect.DeepEqual(before.Lineup.Slots, after.Lineup.Slots) ||
		before.Lineup.Score != after.Lineup.Score || before.Lineup.Valid != after.Lineup.Valid ||
		len(after.Lineup.Bench) != len(before.Lineup.Bench)+1 ||
		!reflect.DeepEqual(before.Lineup.Bench, after.Lineup.Bench[:len(before.Lineup.Bench)]) ||
		after.Lineup.Bench[len(before.Lineup.Bench)] != createdID {
		t.Fatalf("单卡使用新增替补后的阵容草稿异常: before=%+v after=%+v", before.Lineup, after.Lineup)
	}
	if !reflect.DeepEqual(before.Versions, after.Versions) {
		t.Fatal("批量分解改变了版本目录")
	}
	if !reflect.DeepEqual(before.VersionProfiles, after.VersionProfiles) {
		t.Fatal("批量分解改变了版本资料")
	}
	if before.EnhancementChances != after.EnhancementChances || before.DismantlePerLevel != after.DismantlePerLevel {
		t.Fatal("批量分解改变了强化概率或分解单价")
	}

	ledger, err := service.Wallet(ownerA, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if ledger.Total != 1 || len(ledger.Items) != 1 || ledger.Balances.Coins != expectedCoins {
		t.Fatalf("金币流水异常: %+v", ledger)
	}
	entry := ledger.Items[0]
	if entry.Source != game.WalletSourceDismantle || entry.Direction != "income" || entry.Delta != expectedCoins ||
		entry.BalanceAfter != expectedCoins || entry.Reason != "批量分解 4 张球员卡" || entry.Operator != "" || entry.CreatedAt <= 0 {
		t.Fatalf("批量分解流水字段异常: %+v", entry)
	}
	adminLedger, err := service.AdminWalletLedger(ownerA, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if adminLedger.Total != 1 || len(adminLedger.Items) != 1 || adminLedger.Items[0].Operator != "player" {
		t.Fatalf("管理端批量分解流水映射异常: %+v", adminLedger)
	}
	messages, err := service.Messages(ownerA, 1)
	if err != nil {
		t.Fatal(err)
	}
	if messages.Total != 1 || messages.Unread != 0 || len(messages.Items) != 1 {
		t.Fatalf("钱包消息统计异常: %+v", messages)
	}
	message := messages.Items[0]
	if message.Category != "wallet" || message.Title != "金币收入" || !message.Read ||
		!strings.Contains(message.Body, "批量分解 4 张球员卡") ||
		!strings.Contains(message.Body, "金币+1300") || !strings.Contains(message.Body, "余额 1300") {
		t.Fatalf("批量分解消息内容异常: %+v", message)
	}
	var ticketCount int64
	if err := db.Table("game_dismantle_batches").Where("owner_id = ?", ownerA).Count(&ticketCount).Error; err != nil || ticketCount != 1 {
		t.Fatalf("批量分解幂等票据数量异常: count=%d err=%v", ticketCount, err)
	}

	otherAfter, err := service.Snapshot(ownerB)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(otherBefore, otherAfter) {
		t.Fatal("另一账号在批量分解联调期间发生变化")
	}
	otherLedger, err := service.Wallet(ownerB, game.WalletCurrencyCoins, "all", 1, 10)
	if err != nil || otherLedger.Total != 0 || otherLedger.Balances.Coins != 0 || len(otherLedger.Items) != 0 {
		t.Fatalf("另一账号金币流水被污染: %+v %v", otherLedger, err)
	}
	otherMessages, err := service.Messages(ownerB, 1)
	if err != nil || otherMessages.Total != 0 || otherMessages.Unread != 0 || len(otherMessages.Items) != 0 {
		t.Fatalf("另一账号消息被污染: %+v %v", otherMessages, err)
	}
	t.Logf("PASS: 临时 SQLite/随机端口，蓝紫取消，跨页绿卡 4 分解 5 跳过，金币 %d，单笔流水与消息，两账号隔离及重登持久化",
		after.Wallet.Coins)
}
