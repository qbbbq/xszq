package game

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestQuestMailClaimableAcrossPages(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "day", Category: "daily", Metric: "match"})
	s := New(db, false)
	row := QuestRow{QuestTask: QuestTask{ID: "day", Rewards: []QuestReward{{Kind: "vouchers", Amount: 10}}}}
	check(t, sendQuestMail(db, 2, row, now))
	check(t, db.Create(&gameMessage{OwnerID: 1, Category: "quest", Attachments: []QuestReward{}}).Error)
	check(t, sendQuestMail(db, 1, row, now))
	for range 11 {
		check(t, db.Create(&gameMessage{OwnerID: 1, Category: "announcement"}).Error)
	}
	for _, want := range []bool{true, false} {
		for _, n := range []int{1, 2} {
			page, err := s.Messages(1, n)
			check(t, err)
			if page.HasClaimable != want {
				t.Fatalf("page %d: has_claimable=%v, want %v", n, page.HasClaimable, want)
			}
		}
		if want {
			_, err := s.RedeemQuest(1, "all", QuestRequest{Kind: "mail"})
			check(t, err)
		}
	}
}

func TestQuestMailClaimablePendingPrice(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "custom", Category: "daily", Metric: "login"})
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	c.Tasks[0].Rewards = []QuestReward{{Kind: "coins", Amount: 500}}
	check(t, db.Model(&gameQuestConfig{ID: 1}).Select("tasks").Updates(gameQuestConfig{Tasks: c.Tasks}).Error)
	pending := func() {
		t.Helper()
		check(t, db.Create(&gameMessage{OwnerID: 1, Category: "quest", QuestID: "custom", Attachments: c.Tasks[0].Rewards}).Error)
	}
	page := func(n int, want bool) MessagePage {
		t.Helper()
		p, err := s.Messages(1, n)
		check(t, err)
		if p.HasClaimable != want {
			t.Errorf("page %d: has_claimable=%v, want %v", n, p.HasClaimable, want)
		}
		return p
	}
	pending()
	if p := page(1, false); len(p.Items[0].Attachments) != 0 {
		t.Fatal(p)
	}
	normal := []QuestReward{{Kind: "vouchers", Amount: 10}}
	check(t, sendQuestMail(db, 1, QuestRow{QuestTask: QuestTask{ID: "day", Rewards: normal}}, now))
	for range 9 {
		check(t, db.Create(&gameMessage{OwnerID: 1, Category: "announcement"}).Error)
	}
	pending()
	page(2, true)
	p, err := s.RedeemQuest(1, "normal", QuestRequest{Kind: "mail", ThroughID: page(1, true).ThroughID})
	check(t, err)
	if !slices.Equal(p.Rewards, normal) {
		t.Fatal(p)
	}
	page(1, false)
	page(2, false)
	v := QuestReward{Kind: "vouchers", Amount: 23}
	c.Tasks[0].Rewards = []QuestReward{v}
	_, err = s.SaveQuestConfig(c)
	check(t, err)
	page(2, true)
	p, err = s.RedeemQuest(1, "priced", QuestRequest{Kind: "mail", ThroughID: page(1, true).ThroughID})
	check(t, err)
	if !slices.Equal(p.Rewards, []QuestReward{v, v}) {
		t.Fatal(p)
	}
	page(1, false)
}

func TestQuestMailThrough(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "day", Category: "daily", Metric: "match", Resend: true}, QuestTask{ID: "other", Category: "daily", Metric: "match", Resend: true})
	s := New(db, false)
	mail := func(id string, amount int64) {
		t.Helper()
		task := QuestTask{ID: id, Rewards: []QuestReward{{Kind: "vouchers", Amount: amount}}}
		check(t, sendQuestMail(db, 1, QuestRow{QuestTask: task}, now))
	}
	read := func(id uint64) gameMessage {
		t.Helper()
		var m gameMessage
		check(t, db.First(&m, id).Error)
		return m
	}
	other := gameMessage{OwnerID: 2, Category: "announcement"}
	check(t, db.Create(&other).Error)
	mail("day", 10)
	var notice gameMessage
	for range 12 {
		notice = gameMessage{OwnerID: 1, Category: "announcement"}
		check(t, db.Create(&notice).Error)
	}
	page, err := s.Messages(1, 2)
	check(t, err)
	if page.Total != 13 || page.ThroughID != notice.ID || page.Items[0].ID >= notice.ID {
		t.Fatal(page)
	}
	old := page.Items[len(page.Items)-1].ID
	in := QuestRequest{Kind: "mail", ThroughID: page.ThroughID}
	mail("other", 20)
	latest, err := s.Messages(1, 1)
	check(t, err)
	for _, bad := range []QuestRequest{{Kind: "mail", MailID: old, ThroughID: notice.ID}, {Kind: "mail", ThroughID: 1 << 53}} {
		_, err = s.RedeemQuest(1, "bad", bad)
		wantError(t, err, ErrInvalid)
	}
	check(t, db.Model(&gameAccount{ID: 1}).Update("vouchers", walletMaxBalance).Error)
	_, err = s.RedeemQuest(1, "snapshot", in)
	wantError(t, err, ErrWalletFull)
	var n int64
	check(t, unreadMessages(db, 1, &n))
	if m := read(old); n != 14 || m.AttachmentClaimed || len(m.Attachments) != 1 {
		t.Fatal(n, m)
	}
	check(t, db.Model(&gameAccount{ID: 1}).Update("vouchers", 0).Error)
	for range 2 {
		out, err := s.RedeemQuest(1, "snapshot", in)
		check(t, err)
		if len(out.Rewards) != 1 || out.Rewards[0].Amount != 10 {
			t.Fatal(out)
		}
	}
	_, err = s.RedeemQuest(1, "snapshot", QuestRequest{Kind: "mail", ThroughID: latest.ThroughID})
	wantError(t, err, ErrConflict)
	check(t, db.Model(&gameMessage{}).Where("owner_id=? AND id<=? AND read_at IS NULL", 1, notice.ID).Count(&n).Error)
	var account gameAccount
	check(t, db.First(&account, 1).Error)
	if n != 0 || !read(old).AttachmentClaimed || read(other.ID).ReadAt != nil || account.Vouchers != 10 {
		t.Fatal(n, account.Vouchers)
	}
	if m := read(latest.ThroughID); m.ReadAt != nil || m.AttachmentClaimed || len(m.Attachments) != 1 {
		t.Fatal(m)
	}
}

func TestQuestMailThroughEmptyAndSingle(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "day", Category: "daily", Metric: "match"})
	s := New(db, false)
	notice := gameMessage{OwnerID: 1, Category: "announcement"}
	check(t, db.Create(&notice).Error)
	m := gameMessage{OwnerID: 1, Category: "quest", RewardsCurrent: true, Attachments: []QuestReward{{Kind: "vouchers", Amount: 10}}}
	check(t, db.Create(&m).Error)
	_, err := s.RedeemQuest(1, "empty", QuestRequest{Kind: "mail", ThroughID: notice.ID})
	wantError(t, err, ErrConflict)
	_, err = s.RedeemQuest(1, "single", QuestRequest{Kind: "mail", MailID: m.ID})
	check(t, err)
	page, err := s.Messages(1, 1)
	check(t, err)
	if page.Total != 3 || page.Unread != 2 || page.Items[2].Read || !page.Items[1].AttachmentClaimed || page.Items[0].Category != "wallet" {
		t.Fatal(page)
	}
	// A voucher payout delivers another wallet notice inside the transaction.
	m.ID = 0
	check(t, db.Create(&m).Error)
	bound := m.ID
	legacy := QuestRequest{Kind: "mail"}
	_, err = s.RedeemQuest(1, "legacy", legacy)
	check(t, err)
	m.ID = 0
	check(t, db.Create(&m).Error)
	_, err = s.RedeemQuest(1, "legacy", legacy)
	check(t, err)
	page, err = s.Messages(1, 1)
	check(t, err)
	if page.Total != 6 || page.Unread != 2 || page.Items[1].Category != "wallet" {
		t.Fatal(page)
	}
	for _, item := range page.Items {
		if item.Read != (item.ID <= bound) || item.ID == m.ID && (item.AttachmentClaimed || len(item.Attachments) != 1) {
			t.Fatal(item)
		}
	}
}

func TestQuestMailLifecycle(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "day", Category: "daily", Metric: "match", Resend: true}, QuestTask{ID: "other", Category: "daily", Metric: "match", Resend: true})
	s := New(db, false)
	now = time.Now().Add(-48 * time.Hour)
	check(t, questEvent(db, 1, "match", 1, now))
	for range 2 {
		_, err := s.Quests(1, false)
		check(t, err)
	}
	page, err := s.Messages(1, 1)
	check(t, err)
	if page.Total != 2 || len(page.Items[0].Attachments) != 1 {
		t.Fatal(page)
	}
	check(t, s.BulkMessages(1, page.ThroughID, true))
	a := QuestRequest{Kind: "mail", MailID: page.Items[0].ID}
	_, err = s.RedeemQuest(2, "other", a)
	wantError(t, err, ErrConflict)
	for range 2 {
		p, err := s.RedeemQuest(1, "one", a)
		check(t, err)
		if len(p.Rewards) != 1 {
			t.Fatal(p)
		}
	}
	_, err = s.RedeemQuest(1, "again", a)
	wantError(t, err, ErrConflict)
	_, err = s.RedeemQuest(1, "all", QuestRequest{Kind: "mail"})
	check(t, err)
	page, err = s.Messages(1, 1)
	check(t, err)
	for _, m := range page.Items {
		if m.Category == "quest" && (!m.AttachmentClaimed || len(m.Attachments) > 0) {
			t.Fatal(m)
		}
	}
	check(t, s.BulkMessages(1, page.ThroughID, true))
	page, err = s.Messages(1, 1)
	check(t, err)
	if page.Total != 0 {
		t.Fatal(page)
	}
	account, err := loadAccount(db, 1)
	check(t, err)
	if account.Coins != 0 || account.Vouchers != 20 {
		t.Fatal(account.Coins, account.Vouchers)
	}
}

func TestQuestLegacySnapshotsAndMail(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "goals_10", Category: "achievement", Metric: "goal"}, QuestTask{ID: "goals_50", Category: "achievement", Metric: "goal"})
	s := New(db, false)
	cfg, err := s.QuestConfig()
	check(t, err)
	coins := []QuestReward{{Kind: "coins", Amount: 1000}}
	for i, q := range cfg.Tasks {
		q.Rewards = coins
		check(t, db.Create(&gameQuestProgress{OwnerID: 1, TaskID: q.ID, Period: q.Category, Metric: q.Metric, Progress: 1, Earned: &q, Claimed: i == 1}).Error)
	}
	check(t, db.Create(&gameMessage{OwnerID: 1, Category: "quest", QuestID: "daily_match", Attachments: coins}).Error)
	for _, kind := range []string{"claim", "mail"} {
		for range 2 {
			p, err := s.RedeemQuest(1, kind, QuestRequest{Kind: kind})
			check(t, err)
			if len(p.Rewards) != 1 || p.Rewards[0].Kind != "vouchers" {
				t.Fatal(p)
			}
		}
	}
	a, err := loadAccount(db, 1)
	check(t, err)
	if a.Coins != 0 || a.Vouchers != 65 {
		t.Fatal(a.Coins, a.Vouchers)
	}
	wantError(t, grantQuestRewards(db, a, coins, time.Now()), ErrInvalid)
}

func TestQuestLegacyChestSnapshot(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "daily_chest_50", Category: "daily_chest", Metric: "activity", Target: 50})
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	q := c.Tasks[0]
	old := QuestReward{Kind: "item", ID: NormalItem, Amount: 1}
	q.Rewards = []QuestReward{old}
	period, expires := questWindow(q, questClock(time.Now()))
	for _, owner := range []uint64{1, 2} {
		check(t, db.Create(&gameQuestProgress{OwnerID: owner, TaskID: q.ID, Period: period, Expires: expires, Progress: 50, Earned: &q, Claimed: owner == 2}).Error)
	}
	h, err := s.Quests(2, false)
	check(t, err)
	if !h.State.Tasks[0].Claimed || !slices.Equal(h.State.Tasks[0].Rewards, q.Rewards) {
		t.Fatal(h.State.Tasks)
	}
	h, err = s.Quests(1, false)
	check(t, err)
	want := []QuestReward{old}
	if !slices.Equal(h.State.Tasks[0].Rewards, want) {
		t.Errorf("display: %v", h.State.Tasks)
	}
	p, err := s.RedeemQuest(1, "chest", QuestRequest{Kind: "claim", ID: q.ID, Period: period})
	check(t, err)
	if !slices.Equal(p.Rewards, want) {
		t.Errorf("paid: %v", p)
	}
}

func TestQuestHistoricalMailDisplayAndPayout(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "custom", Category: "daily", Metric: "login"})
	s := New(db, false)
	item := QuestReward{Kind: "item", ID: NormalItem, Amount: 1}
	coins := QuestReward{Kind: "coins", Amount: 500}
	v := func(n int64) QuestReward { return QuestReward{Kind: "vouchers", Amount: n} }
	for _, tc := range []struct {
		id, category string
		claimed      bool
		before, want QuestReward
	}{
		{"daily_chest_50", "quest", false, item, item},
		{"daily_chest_100", "quest", false, v(10), v(10)},
		{"weekly_train", "quest", false, QuestReward{Kind: "item", ID: ExperienceItem, Amount: 1}, QuestReward{Kind: "item", ID: ExperienceItem, Amount: 1}},
		{"weekly_chest_300", "quest", false, v(30), v(30)},
		{"first_friendly", "quest", false, v(10), v(10)},
		{"daily_login", "quest", false, coins, v(10)},
		{"custom", "quest", false, coins, v(10)},
		{"daily_chest_50", "quest", false, v(73), v(73)},
		{"daily_chest_50", "quest", true, item, item},
		{"daily_chest_50", "announcement", false, item, item},
		{"nation:1", "quest", false, v(10), v(10)},
	} {
		m := gameMessage{OwnerID: 1, Category: tc.category, QuestID: tc.id, AttachmentClaimed: tc.claimed, Attachments: []QuestReward{tc.before}}
		check(t, db.Create(&m).Error)
		page, err := s.Messages(1, 1)
		check(t, err)
		want := []QuestReward{tc.want}
		if page.Items[0].ID != m.ID || !slices.Equal(page.Items[0].Attachments, want) {
			t.Errorf("%s displayed %v, want %v", tc.id, page.Items[0].Attachments, want)
		}
		var stored gameMessage
		check(t, db.First(&stored, m.ID).Error)
		if !slices.Equal(stored.Attachments, m.Attachments) {
			t.Fatal("inbox read changed stored attachments")
		}
		if tc.claimed || tc.category != "quest" {
			continue
		}
		for range 2 {
			p, err := s.RedeemQuest(1, fmt.Sprintf("mail-%d", m.ID), QuestRequest{Kind: "mail", MailID: m.ID})
			check(t, err)
			if !slices.Equal(p.Rewards, want) {
				t.Errorf("%s paid %v, want %v", tc.id, p.Rewards, want)
			}
		}
	}
	a, err := loadAccount(db, 1)
	check(t, err)
	if a.Coins != 0 || a.Vouchers != 153 {
		t.Fatal(a.Coins, a.Vouchers)
	}
}

func TestQuestMixedSnapshotAndMail(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "goals_10", Category: "achievement", Metric: "goal"})
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	q := c.Tasks[0]
	coin := QuestReward{Kind: "coins", Amount: 900}
	item := QuestReward{Kind: "item", ID: NormalItem, Amount: 2}
	card := QuestReward{Kind: "card", ID: 105, Level: 3, Amount: 1}
	q.Rewards = []QuestReward{coin, item, coin, card}
	want := []QuestReward{{Kind: "vouchers", Amount: 50}, item, card}
	check(t, db.Create(&gameQuestProgress{OwnerID: 1, TaskID: q.ID, Period: q.Category, Progress: 1, Earned: &q}).Error)
	h, err := s.Quests(1, false)
	check(t, err)
	if !slices.Equal(h.State.Tasks[0].Rewards, want) {
		t.Errorf("snapshot: %v", h.State.Tasks)
	}
	check(t, db.Create(&gameMessage{OwnerID: 1, Category: "quest", QuestID: q.ID, Attachments: q.Rewards, RewardsCurrent: true}).Error)
	page, err := s.Messages(1, 1)
	check(t, err)
	if !slices.Equal(page.Items[0].Attachments, want) {
		t.Errorf("mail: %v", page.Items)
	}
	for _, kind := range []string{"claim", "mail"} {
		p, err := s.RedeemQuest(1, kind, QuestRequest{Kind: kind})
		check(t, err)
		if !slices.Equal(p.Rewards, want) {
			t.Errorf("%s: %v", kind, p)
		}
	}
	if err := sendQuestMail(db, 1, QuestRow{QuestTask: q}, time.Now()); err != ErrInvalid {
		t.Fatal("raw coin resend accepted", err)
	}
}

func TestQuestCustomFormerDefaultSurvivesResend(t *testing.T) {
	db, _ := progressDB(t,
		QuestTask{ID: "login", Category: "daily", Metric: "login", Activity: 100},
		QuestTask{ID: "daily_chest_100", Category: "daily_chest", Metric: "activity", Target: 100, Resend: true})
	s := New(db, false)
	then := time.Now().Add(-48 * time.Hour)
	check(t, questEvent(db, 1, "login", 1, then))
	c, err := s.QuestConfig()
	check(t, err)
	c.Tasks[1].Rewards[0].Amount = 99
	_, err = s.SaveQuestConfig(c)
	check(t, err)
	want := []QuestReward{{Kind: "vouchers", Amount: 10}}
	for _, q := range progressState(t, db, 1, then).Tasks {
		if q.ID == "daily_chest_100" && !slices.Equal(q.Rewards, want) {
			t.Fatal(q)
		}
	}
	_, err = s.Quests(1, false)
	check(t, err)
	page, err := s.Messages(1, 1)
	check(t, err)
	if len(page.Items) != 1 || !slices.Equal(page.Items[0].Attachments, want) {
		t.Fatal(page)
	}
	p, err := s.RedeemQuest(1, "all", QuestRequest{Kind: "mail"})
	check(t, err)
	if !slices.Equal(p.Rewards, want) {
		t.Fatal(p)
	}
}

func TestQuestPendingCustomReward(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "custom", Category: "daily", Metric: "login", Resend: true})
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	c.Tasks[0].Rewards = []QuestReward{{Kind: "coins", Amount: 500}}
	check(t, db.Model(&gameQuestConfig{ID: 1}).Select("tasks").Updates(gameQuestConfig{Tasks: c.Tasks}).Error)
	check(t, db.Create(&gameQuestProgress{OwnerID: 1, TaskID: "custom", Period: "old", Expires: 1, Progress: 1, Earned: &c.Tasks[0]}).Error)
	priced := c.Tasks[0]
	priced.Rewards = []QuestReward{{Kind: "coins", Amount: 100}, {Kind: "vouchers", Amount: 7}, {Kind: "item", ID: NormalItem, Amount: 1}}
	check(t, db.Create(&gameQuestProgress{OwnerID: 1, TaskID: "custom", Period: "priced", Expires: 2, Progress: 1, Earned: &priced}).Error)
	for range 2 {
		_, err = s.Quests(1, false)
		check(t, err)
	}
	first, err := s.RedeemQuest(1, "priced", QuestRequest{Kind: "mail"})
	check(t, err)
	if !slices.Equal(first.Rewards, priced.Rewards[1:]) {
		t.Fatal("explicit voucher and item must be resent once", first)
	}
	c, err = s.QuestConfig()
	check(t, err)
	if c.Tasks[0].Enabled || len(c.Tasks[0].Rewards) != 0 {
		t.Fatal(c.Tasks)
	}
	c.Tasks[0].Rewards = []QuestReward{{Kind: "vouchers", Amount: 23}}
	_, err = s.SaveQuestConfig(c)
	check(t, err)
	_, err = s.Quests(1, false)
	check(t, err)
	p, err := s.RedeemQuest(1, "mail", QuestRequest{Kind: "mail"})
	check(t, err)
	if len(p.Rewards) != 1 || p.Rewards[0] != c.Tasks[0].Rewards[0] {
		t.Fatal(p)
	}
}

func TestQuestPendingMixedCustomMail(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "custom", Category: "daily", Metric: "login", Resend: true})
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	item := QuestReward{Kind: "item", ID: NormalItem, Amount: 1}
	c.Tasks[0].Rewards = []QuestReward{{Kind: "coins", Amount: 123}, item}
	check(t, db.Model(&gameQuestConfig{ID: 1}).Select("tasks").Updates(gameQuestConfig{Tasks: c.Tasks}).Error)
	m := gameMessage{OwnerID: 1, Category: "quest", QuestID: "custom", Attachments: c.Tasks[0].Rewards}
	check(t, db.Create(&m).Error)
	_, err = s.RedeemQuest(1, "pending", QuestRequest{Kind: "mail", MailID: m.ID})
	wantError(t, err, ErrInvalid)
	c, err = s.QuestConfig()
	check(t, err)
	c.Tasks[0].Rewards = []QuestReward{{Kind: "vouchers", Amount: 23}}
	_, err = s.SaveQuestConfig(c)
	check(t, err)
	p, err := s.RedeemQuest(1, "pending", QuestRequest{Kind: "mail", MailID: m.ID})
	check(t, err)
	if !slices.Equal(p.Rewards, []QuestReward{c.Tasks[0].Rewards[0], item}) {
		t.Fatal(p)
	}
}

func TestQuestLegacyAndRollback(t *testing.T) {
	db, _ := progressDB(t, QuestTask{ID: "start", Category: "beginner", Metric: "login"}, QuestTask{ID: "daily", Category: "daily", Metric: "login"})
	check(t, Migrate(db))
	s := New(db, false)
	check(t, questEvent(db, 1, "login", 1, time.Now()))
	state, err := s.Quests(1, false)
	check(t, err)
	if state.State.Beginner || len(state.State.Tasks) != 1 {
		t.Fatal(state.State)
	}
	_, err = s.RedeemQuest(1, "draw", QuestRequest{Kind: "draw", Count: 5})
	wantError(t, err, ErrConflict)
	check(t, db.Model(&gameAccount{ID: 1}).Update("vouchers", walletMaxBalance).Error)
	_, err = s.RedeemQuest(1, "full", QuestRequest{Kind: "claim"})
	wantError(t, err, ErrWalletFull)
	state, err = s.Quests(1, true)
	check(t, err)
	if state.State.Tasks[0].Claimed || len(state.Records) != 0 {
		t.Fatal(state)
	}
}
