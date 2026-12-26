package game

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"
)

func nationPlayFixture(t *testing.T) (*Service, uint64, NationSeason) {
	t.Helper()
	db := database(t)
	check(t, migrateNations(db))
	svc := New(db, true)
	owner := register(t, svc, "nationplay")
	seasons, err := svc.Nations()
	check(t, err)
	s := seasons[0]
	s.Start = time.Now().Add(-48 * time.Hour).UnixMilli()
	s.Free, s.Limit, s.Price = 1, 1, 50
	s.Levels[0].First = []QuestReward{{Kind: "item", ID: FilmItem, Amount: 1}, {Kind: "vouchers", Amount: 10}}
	s.Levels[0].Repeat = []QuestReward{{Kind: "vouchers", Amount: 2}}
	s.Ranks = []NationPrize{{From: 1, To: 2, Rewards: []QuestReward{{Kind: "vouchers", Amount: 12}}}}
	s, err = svc.SaveNation("publish", s)
	check(t, err)
	return svc, owner, s
}

func TestNationPlayActions(t *testing.T) {
	svc, owner, s := nationPlayFixture(t)
	db := svc.db
	_, err := svc.NationAction(owner, "skip", "play", s.ID, 2)
	wantError(t, err, ErrConflict)
	check(t, db.Model(&gameAccount{ID: owner}).Update("vouchers", 100).Error)
	check(t, db.Exec(`CREATE TRIGGER fail_buy BEFORE INSERT ON game_nation_plays BEGIN SELECT RAISE(ABORT,'rollback'); END`).Error)
	if _, err = svc.NationAction(owner, "buy", "buy", s.ID, 0); err == nil {
		t.Fatal("purchase committed")
	}
	check(t, db.Exec(`DROP TRIGGER fail_buy`).Error)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, e := svc.NationAction(owner, "buy", "buy", s.ID, 0); results <- e }()
	}
	check(t, <-results)
	check(t, <-results)
	a, err := loadAccount(db, owner)
	check(t, err)
	state, err := svc.Nation(owner)
	check(t, err)
	if a.Vouchers != 50 || state.Remaining != 2 || state.Bought != 1 || len(state.Teams) != 5 {
		t.Fatal(a.Vouchers, state.Remaining, state.Bought)
	}
	var charges []gameWalletEntry
	check(t, db.Where("owner_id=? AND source=?", owner, "nation").Find(&charges).Error)
	if len(charges) != 1 || charges[0].Delta != -50 || charges[0].BalanceAfter != 50 {
		t.Fatal(charges)
	}
	_, err = svc.NationAction(owner, "buy2", "buy", s.ID, 0)
	wantError(t, err, ErrConflict)
	_, err = svc.NationAction(owner, "buy", "play", s.ID, 1)
	wantError(t, err, ErrConflict)
	r, err := svc.NationAction(owner, "play", "play", s.ID, 1)
	check(t, err)
	h, err := svc.NationHistory(owner, 0)
	check(t, err)
	if len(h.Records) != 1 || r.Report == nil {
		t.Fatal("missing report")
	}
	id := h.Records[0].ID
	_, err = svc.NationReplay(owner+1, id)
	wantError(t, err, ErrNotFound)
	replay, err := svc.NationReplay(owner, id)
	check(t, err)
	var saved gameNationPlay
	check(t, db.First(&saved, id).Error)
	checkStoredMotionV1(t, []byte(saved.Report), replay)
	check(t, db.Model(&gameNationPlay{}).Where("owner_id=?", owner).Update("started_at", time.Now().Add(-24*time.Hour).UnixMilli()).Error)
	state, err = svc.Nation(owner)
	check(t, err)
	if state.Remaining != 1 || state.Bought != 0 {
		t.Fatal("stale quota")
	}
	_, err = svc.SaveNation("end", s)
	check(t, err)
	again, err := svc.NationAction(owner, "play", "play", s.ID, 1)
	check(t, err)
	want, _ := json.Marshal(r.Report)
	for _, v := range []any{again.Report, replay} {
		got, _ := json.Marshal(v)
		if string(got) != string(want) {
			t.Fatal("report changed")
		}
	}
	_, err = svc.NationAction(owner, "late", "play", s.ID, 1)
	wantError(t, err, ErrConflict)
}

func TestNationPlayMidnight(t *testing.T) {
	svc, owner, s := nationPlayFixture(t)
	midnight := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	before := midnight.Add(-time.Millisecond)
	for i, d := range []int{0, 1, 1} {
		check(t, svc.db.Create(&gameNationPlay{SeasonID: s.ID, OwnerID: owner, RequestHash: digest(fmt.Sprint(i)), StartedAt: before.UnixMilli(), Difficulty: d, Home: d}).Error)
	}
	old, err := nationProgress(svc.db, owner, s, before)
	check(t, err)
	next, err := nationProgress(svc.db, owner, s, midnight)
	check(t, err)
	if old.Remaining != 0 || old.Bought != 1 || next.Remaining != 1 || next.Bought != 0 || next.Cleared != 1 {
		t.Fatal(old.Remaining, old.Bought, next.Remaining, next.Bought, next.Cleared)
	}
	check(t, svc.db.Model(&gameNationPlay{}).Where("owner_id=?", owner).Update("started_at", time.Now().UnixMilli()).Error)
	_, err = svc.NationAction(owner, "extra", "play", s.ID, 1)
	wantError(t, err, ErrConflict)
	_, err = svc.SaveNation("end", s)
	check(t, err)
	s.ID, s.Revision, s.Start = 0, 0, time.Now().UnixMilli()
	_, err = svc.SaveNation("publish", s)
	check(t, err)
	state, err := svc.Nation(owner)
	check(t, err)
	if state.Remaining != 1 || state.Bought != 0 || state.Cleared != 0 {
		t.Fatal("progress leaked across seasons")
	}
}

func TestNationPlayRewards(t *testing.T) {
	svc, owner, s := nationPlayFixture(t)
	db := svc.db
	a, err := loadAccount(db, owner)
	check(t, err)
	for _, tc := range []struct {
		home, away, cleared int
		amount              int64
	}{{0, 1, 0, 0}, {1, 1, 0, 0}, {2, 1, 0, 10}, {1, 0, 1, 2}} {
		p := gameNationPlay{Difficulty: 1, Home: tc.home, Away: tc.away, SeasonID: s.ID, OwnerID: owner}
		check(t, db.Transaction(func(tx *gorm.DB) error { return p.reward(tx, a, s, tc.cleared, time.Now()) }))
		b, err := loadAccount(db, owner)
		check(t, err)
		if b.Vouchers-a.Vouchers != tc.amount || p.Mailed {
			t.Fatal(p.Rewards, b.Vouchers)
		}
		a = b
	}
	check(t, db.Model(&gameAccount{ID: owner}).Update("vouchers", walletMaxBalance).Error)
	a.Vouchers = walletMaxBalance
	p := gameNationPlay{Difficulty: 1, Home: 1, SeasonID: s.ID, OwnerID: owner}
	check(t, db.Transaction(func(tx *gorm.DB) error { return p.reward(tx, a, s, 0, time.Now()) }))
	b, err := loadAccount(db, owner)
	check(t, err)
	if !p.Mailed || a.Films != b.Films {
		t.Fatal("partial grant")
	}
	var m gameMessage
	check(t, db.Where("category=?", "quest").Take(&m).Error)
	if len(m.Attachments) != 2 {
		t.Fatal(m)
	}
}

func TestNationPlaySettlement(t *testing.T) {
	svc, owner, s := nationPlayFixture(t)
	db := svc.db
	other := register(t, svc, "nationother")
	n := 0
	add := func(o uint64, home, away int, at int64) uint64 {
		n++
		p := gameNationPlay{SeasonID: s.ID, OwnerID: o, Difficulty: 5, Home: home, Away: away, StartedAt: at, RequestHash: digest(fmt.Sprint(n))}
		check(t, db.Create(&p).Error)
		return p.ID
	}
	add(owner, 6, 5, 1)
	add(owner, 2, 0, 1)
	add(owner, 3, 1, 3)
	best := add(other, 3, 1, 2)
	add(owner, 3, 1, 2)
	add(other, 4, 4, 1)
	_, err := svc.SaveNation("end", s)
	check(t, err)
	check(t, db.Exec(`CREATE TRIGGER fail_mail BEFORE INSERT ON game_messages WHEN NEW.category='quest' BEGIN SELECT RAISE(ABORT,'retry'); END`).Error)
	if svc.SettleNations() == nil {
		t.Fatal("mail failure ignored")
	}
	check(t, db.Exec(`DROP TRIGGER fail_mail`).Error)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- svc.SettleNations() }()
	}
	check(t, <-results)
	check(t, <-results)
	check(t, svc.SettleNations())
	h, err := svc.NationHistory(owner, s.ID)
	check(t, err)
	if len(h.Records) != 4 || len(h.Board) != 2 || h.Board[0].ID != best || !h.Board[0].Mailed || len(h.Board[0].Rewards) != 1 {
		t.Fatal(h)
	}
	h, err = svc.NationHistory(0, s.ID)
	check(t, err)
	if len(h.Records) != 6 {
		t.Fatal(h)
	}
	var msgs []gameMessage
	check(t, db.Where("category=?", "quest").Find(&msgs).Error)
	if len(msgs) != 2 {
		t.Fatal(len(msgs))
	}
	payout, err := svc.RedeemQuest(owner, "mail", QuestRequest{Kind: "mail"})
	check(t, err)
	if len(payout.Rewards) != 1 || payout.Rewards[0].Amount != 12 {
		t.Fatal(payout)
	}
}
