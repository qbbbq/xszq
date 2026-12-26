package game

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

func TestMessageAudienceConcurrencyAndRestart(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, true)
	check(t, db.Create(&gameAccount{Username: "bot", IsBot: true}).Error)
	empty, err := s.PublishAnnouncement("empty", "title", "body", "admin")
	check(t, err)
	if empty.Sent != 0 {
		t.Fatal(empty)
	}
	owner := register(t, s, "human")
	results := make(chan AnnouncementResult, 8)
	for range 8 {
		go func() {
			res, err := s.PublishAnnouncement("same", "first", "body", "admin")
			if err != nil {
				t.Error(err)
			}
			results <- res
		}()
	}
	winners := 0
	for range 8 {
		res := <-results
		if res.Sent != 1 {
			t.Error(res)
		}
		if !res.Replayed {
			winners++
		}
	}
	if winners != 1 {
		t.Fatal(winners)
	}
	for i := range 10 {
		_, err := s.PublishAnnouncement(fmt.Sprint(i), fmt.Sprint(i), "body", "admin")
		check(t, err)
	}
	p, err := s.Messages(owner, 1)
	check(t, err)
	if len(p.Items) != 10 || p.Items[0].Title != "9" || p.Items[9].Title != "0" || p.Total != 11 || p.Unread != 11 {
		t.Fatal(p)
	}
	p, err = s.Messages(owner, 2)
	check(t, err)
	if len(p.Items) != 1 || p.Items[0].Title != "first" {
		t.Fatal(p)
	}
	check(t, s.MarkMessageRead(owner, p.Items[0].ID))
	var path string
	check(t, db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Row().Scan(&path))
	pool, err := db.DB()
	check(t, err)
	check(t, pool.Close())
	db, err = gorm.Open(gormlite.Open(path), &gorm.Config{Logger: db.Logger})
	check(t, err)
	reopened, err := db.DB()
	check(t, err)
	t.Cleanup(func() { reopened.Close() })
	check(t, Migrate(db))
	s = New(db, true)
	p, err = s.Messages(owner, 2)
	check(t, err)
	if p.Unread != 10 || !p.Items[0].Read {
		t.Fatal(p)
	}
	check(t, db.Delete(&gameAccount{}, owner).Error)
	late := register(t, s, "human")
	res, err := s.PublishAnnouncement("same", "first", "body", "admin")
	check(t, err)
	p, err = s.Messages(late, 1)
	check(t, err)
	if !res.Replayed || res.Sent != 1 || p.Total != 0 || p.Items == nil {
		t.Fatal(res, p)
	}
}

func TestMessageBulkSnapshot(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, true)
	a, b := register(t, s, "bulk-first"), register(t, s, "bulk-second")
	for _, owner := range []uint64{a, b} {
		_, err := s.AdjustWallet(owner, "admin", fmt.Sprint(owner), WalletAdjustment{Currency: "coins", Direction: "grant", Amount: 5, Reason: "test"})
		check(t, err)
	}
	for i := range 11 {
		_, err := s.PublishAnnouncement(fmt.Sprint(i), "title", "body", "admin")
		check(t, err)
	}
	page := func(owner uint64, n int) MessagePage {
		t.Helper()
		p, err := s.Messages(owner, n)
		check(t, err)
		return p
	}
	for _, owner := range []uint64{a, b} {
		p := page(owner, 2)
		if p.Total != 12 || len(p.Items) != 2 || p.ThroughID != page(owner, 1).Items[0].ID {
			t.Fatal(p)
		}
	}
	old := page(a, 2)
	check(t, db.Model(&gameMessage{}).Where("id = ?", old.Items[1].ID).UpdateColumn("read_at", 123).Error)
	_, err := s.PublishAnnouncement("late", "late", "body", "admin")
	check(t, err)
	other := page(b, 1)
	wallet, entries, assets := snapshot(t, s, a).Wallet, walletEntries(t, db, a), walletAssetRows(t, db)
	for _, remove := range []bool{false, true} {
		if s.BulkMessages(0, old.ThroughID, remove) != ErrInvalid || s.BulkMessages(a, 0, remove) != ErrInvalid || s.BulkMessages(a, 1<<53, remove) != ErrInvalid {
			t.Fatal("invalid message range accepted")
		}
		for range 2 {
			check(t, s.BulkMessages(a, old.ThroughID, remove))
		}
		p := page(a, 1)
		if p.Unread != 1 || p.Items[0].Title != "late" || p.Items[0].Read || !reflect.DeepEqual(page(b, 1), other) {
			t.Fatal(p)
		}
		if remove {
			if p.Total != 1 {
				t.Fatal(p)
			}
		} else if last := page(a, 2); p.Total != 13 || last.Items[2].ReadAt == nil || *last.Items[2].ReadAt != 123 {
			t.Fatal(last)
		}
	}
	replay, err := s.PublishAnnouncement("0", "title", "body", "admin")
	check(t, err)
	if !replay.Replayed || replay.Sent != 2 || !reflect.DeepEqual(wallet, snapshot(t, s, a).Wallet) ||
		!reflect.DeepEqual(entries, walletEntries(t, db, a)) || !reflect.DeepEqual(assets, walletAssetRows(t, db)) {
		t.Fatal("announcement or assets changed")
	}
}

func TestMessageMigrationAndRollback(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, true)
	a, b := register(t, s, "home"), register(t, s, "away")
	check(t, db.Migrator().DropTable(&gameMessage{}, &gameAnnouncement{}))
	check(t, db.Model(&gameAccount{}).Where("id = ?", a).Update("coins", 42).Error)
	check(t, Migrate(db))
	_, err := UpgradeUnifiedCatalog(db)
	check(t, err)
	if x := snapshot(t, s, a); x.Wallet.Coins != 42 || x.UnreadMessages != 0 || len(walletEntries(t, db, a)) != 1 {
		t.Fatal("opening")
	}
	_, err = s.Practice(a)
	check(t, err)
	p, err := s.PreviewContest(a, "challenge", b)
	check(t, err)
	check(t, db.Exec(`CREATE TRIGGER reject_message BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	input := WalletAdjustment{Currency: "coins", Direction: "deduct", Amount: 2, Reason: "test"}
	if _, err = s.AdjustWallet(a, "admin", "key", input); err == nil {
		t.Fatal("wallet committed")
	}
	if _, err = s.StartContest(a, p.ID); err == nil {
		t.Fatal("contest committed")
	}
	if _, err = s.PublishAnnouncement("key", "title", "body", "admin"); err == nil {
		t.Fatal("published")
	}
	check(t, db.Exec("DROP TRIGGER reject_message").Error)
	if x := snapshot(t, s, a); x.Wallet.Coins != 42 || x.UnreadMessages != 0 || len(walletEntries(t, db, a)) != 1 {
		t.Fatal("rollback")
	}
	for range 2 {
		_, err = s.AdjustWallet(a, "admin", "key", input)
		check(t, err)
		_, err = s.StartContest(a, p.ID)
		check(t, err)
	}
	page, err := s.Messages(a, 1)
	check(t, err)
	if page.Total != 2 || page.Items[0].Category != "match" || !strings.Contains(page.Items[1].Body, "-2") || snapshot(t, s, b).UnreadMessages != 1 {
		t.Fatal(page)
	}
	res, err := s.PublishAnnouncement("key", "title", "body", "admin")
	check(t, err)
	if res.Replayed || res.Sent != 2 {
		t.Fatal(res)
	}
}

func TestMessageFriendlyAndDismantle(t *testing.T) {
	s, id := friendlyFixture(t)
	_, err := s.StartContest(1, id)
	check(t, err)
	_, err = s.FriendlyPick(1, id, 1, 0)
	check(t, err)
	_, err = s.AdjustWallet(1, "admin", "fund", WalletAdjustment{Currency: "vouchers", Direction: "grant", Amount: 10, Reason: "test"})
	check(t, err)
	card := snapshot(t, s, 1).Cards[0]
	for range 2 {
		_, err = s.FriendlyExtra(1, id, 1)
		check(t, err)
		apply(t, s, 1, "sell", Action{Kind: "dismantle", CardID: card.ID, ExpectedLevel: card.Level})
	}
	p, err := s.Messages(1, 1)
	check(t, err)
	if p.Total != 4 || !strings.Contains(p.Items[0].Body, "分解") || !strings.Contains(p.Items[1].Body, "-10") || p.Items[3].Category != "match" {
		t.Fatal(p)
	}
}

func TestMessageAutomaticLeague(t *testing.T) {
	s := New(walletFileDB(t), true)
	mon := time.Date(2026, 12, 28, 0, 0, 0, 0, beijing)
	c := defaultLeagueConfig()
	c.GroupSize = 4
	season, err := s.openLeague(c, mon)
	check(t, err)
	for _, name := range []string{"one", "two"} {
		check(t, s.joinLeague(season.ID, register(t, s, name), mon))
	}
	for range 2 {
		check(t, s.TickLeague(mon.AddDate(0, 0, 6)))
	}
	var n int64
	check(t, s.db.Model(&gameMessage{}).Count(&n).Error)
	if n != 12 || snapshot(t, s, 1).UnreadMessages != 6 || snapshot(t, s, 2).UnreadMessages != 6 {
		t.Fatal(n)
	}
}

func TestMessagesAnnouncementPagingReadIsolationAndIdempotency(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, false)
	first := register(t, s, "message-first")
	second := register(t, s, "message-second")

	result, err := s.PublishAnnouncement("announcement-1", "维护通知", "今晚维护", "operator")
	check(t, err)
	if result.Sent != 2 || result.Replayed {
		t.Fatalf("first announcement = %+v", result)
	}
	replay, err := s.PublishAnnouncement("announcement-1", "维护通知", "今晚维护", "operator")
	check(t, err)
	if replay.Sent != 2 || !replay.Replayed {
		t.Fatalf("replayed announcement = %+v", replay)
	}
	if _, err := s.PublishAnnouncement("announcement-1", "其他标题", "其他正文", "operator"); err != ErrConflict {
		t.Fatalf("changed replay error = %v", err)
	}

	page, err := s.Messages(first, 1)
	check(t, err)
	if page.Total != 1 || page.Unread != 1 || len(page.Items) != 1 || page.Items[0].Title != "维护通知" || page.Items[0].ReadAt != nil {
		t.Fatalf("first page = %+v", page)
	}
	other, err := s.Messages(second, 1)
	check(t, err)
	if other.Total != 1 || other.Unread != 1 || other.Items[0].ID == page.Items[0].ID {
		t.Fatalf("second page leaked owner data = %+v", other)
	}
	if err := s.MarkMessageRead(first, page.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	page, err = s.Messages(first, 1)
	check(t, err)
	if page.Unread != 0 || page.Items[0].ReadAt == nil {
		t.Fatalf("read state = %+v", page)
	}
	if err := s.MarkMessageRead(first, page.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkMessageRead(second, page.Items[0].ID); err != ErrNotFound {
		t.Fatalf("cross-account read error = %v", err)
	}
}

func TestWalletNotificationExcludesOpeningAndSnapshotIncludesUnread(t *testing.T) {
	db := walletFileDB(t)
	s := New(db, false)
	owner := register(t, s, "message-wallet")
	page, err := s.Messages(owner, 1)
	check(t, err)
	if page.Total != 0 || page.Unread != 0 {
		t.Fatalf("opening generated message = %+v", page)
	}
	_, err = s.AdjustWallet(owner, "operator", "wallet-message-1", WalletAdjustment{
		Currency: WalletCurrencyCoins, Direction: "grant", Amount: 5, Reason: "测试发放",
	})
	check(t, err)
	page, err = s.Messages(owner, 1)
	check(t, err)
	if page.Total != 1 || page.Unread != 1 || page.Items[0].Category != "wallet" {
		t.Fatalf("wallet message = %+v", page)
	}
	snapshot := snapshot(t, s, owner)
	if snapshot.UnreadMessages != 1 {
		t.Fatalf("snapshot unread = %d", snapshot.UnreadMessages)
	}
}
