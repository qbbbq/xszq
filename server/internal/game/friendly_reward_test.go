package game

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func friendlyFixture(t *testing.T) (*Service, uint64) {
	t.Helper()
	s := New(walletFileDB(t), true)
	check(t, s.Register("friendly1", "example-password", "manager", "club"))
	p, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	return s, p.ID
}

func TestFriendlyStart(t *testing.T) {
	s, id := friendlyFixture(t)
	p, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	done := make(chan error, 2)
	for _, key := range []uint64{id, p.ID} {
		go func() { _, err := s.StartContest(1, key); done <- err }()
	}
	a, b := <-done, <-done
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrConflict) || !strings.Contains(b.Error(), "待领取") {
		t.Fatal(a, b)
	}
	check(t, Migrate(s.db))
	h, err := s.ContestHistory(1, "friendly", 1)
	check(t, err)
	if len(h) != 1 {
		t.Fatal(h)
	}
	_, err = s.StartContest(1, h[0].ID)
	check(t, err)
	var saved gameContest
	check(t, s.db.First(&saved, h[0].ID).Error)
	replay, err := s.ContestReplay(1, h[0].ID)
	check(t, err)
	checkStoredMotionV1(t, saved.Report, replay)
	st, err := s.Stamina(1)
	check(t, err)
	if st.Energy != 19 || st.Remaining <= 0 || st.Remaining > 900 {
		t.Fatal(st)
	}
	var refs []gameFriendlyRef
	check(t, s.db.Find(&refs).Error)
	if len(refs) != 5 {
		t.Fatal(refs)
	}
	for _, ref := range refs {
		v, err := s.CatalogPlayer(ref.VersionID)
		check(t, err)
		if v.Deletable {
			t.Fatal(v)
		}
		v.Name = "changed"
		_, err = s.UpdateCatalogPlayer(v.ID, v.PlayerFields)
		wantError(t, err, ErrProtected)
		wantError(t, s.DeleteCatalogPlayer(v.ID), ErrProtected)
	}
}

func TestFriendlyMySQLSchema(t *testing.T) {
	db := walletMySQLDryRunDB(t)
	var ddl strings.Builder
	check(t, db.Callback().Raw().After("gorm:raw").Register("test:friendly_schema", func(tx *gorm.DB) {
		ddl.WriteString(tx.Statement.SQL.String())
	}))
	check(t, db.Migrator().CreateTable(&gameFriendlyCurrent{}, &gameFriendlyRound{}, &gameFriendlyRef{}))
	for _, key := range []string{"PRIMARY KEY (`owner_id`)", "PRIMARY KEY (`owner_id`,`contest_id`,`round`)", "PRIMARY KEY (`owner_id`,`contest_id`,`round`,`slot`)", "`candidates` text NOT NULL", "(`version_id`)"} {
		if !strings.Contains(ddl.String(), key) {
			t.Fatal(key, ddl.String())
		}
	}
}

func TestFriendlyEmptyPaidPool(t *testing.T) {
	s, id := friendlyFixture(t)
	_, err := s.StartContest(1, id)
	check(t, err)
	check(t, s.db.Exec("UPDATE game_accounts SET vouchers=10 WHERE id=1").Error)
	first, err := s.FriendlyPick(1, id, 1, 0)
	check(t, err)
	check(t, s.db.Exec("UPDATE game_versions SET tombstoned=1 WHERE quality=4").Error)
	if _, err = s.FriendlyExtra(1, id, 1); err == nil {
		t.Fatal("empty pool accepted")
	}
	state, err := New(s.db, true).FriendlyReward(1)
	check(t, err)
	page, err := s.Wallet(1, "vouchers", "expense", 1, 10)
	check(t, err)
	if !reflect.DeepEqual(first, state) || page.Total != 0 || page.Balances.Vouchers != 10 {
		t.Fatal(state, page)
	}
}

func TestFriendlyRejectedStart(t *testing.T) {
	s, id := friendlyFixture(t)
	check(t, s.db.Create(&gameStamina{OwnerID: 1, NextAt: time.Now().Unix() + 600}).Error)
	if _, err := s.StartContest(1, id); err == nil || !strings.Contains(err.Error(), "体能不足") {
		t.Fatal(err)
	}
	check(t, s.db.Model(&gameStamina{}).Where("owner_id = 1").Update("energy", 3).Error)
	check(t, s.db.Exec("UPDATE game_versions SET tombstoned=1 WHERE quality=4").Error)
	if _, err := s.StartContest(1, id); err == nil {
		t.Fatal("empty pool")
	}
	st, err := s.Stamina(1)
	check(t, err)
	h, err := s.ContestHistory(1, "friendly", 1)
	check(t, err)
	if st.Energy != 3 || len(h) != 0 {
		t.Fatal(st, h)
	}
}

func TestFriendlyPaidConcurrent(t *testing.T) {
	s, id := friendlyFixture(t)
	_, err := s.StartContest(1, id)
	check(t, err)
	before := snapshot(t, s, 1)
	_, err = s.AdjustWallet(1, "admin", "friendly_extra:1:1", WalletAdjustment{"vouchers", "grant", 10, "credit"})
	check(t, err)
	type result struct {
		state FriendlyReward
		err   error
	}
	done := make(chan result, 5)
	for round := 1; round <= 2; round++ {
		var saved gameFriendlyRound
		check(t, s.db.Where("owner_id = 1 AND contest_id = ? AND round = ?", id, round).Take(&saved).Error)
		for slot := range 5 {
			go func() {
				state, err := s.FriendlyPick(1, id, round, slot)
				done <- result{state, err}
			}()
		}
		var won FriendlyReward
		for i := range 5 {
			res := <-done
			check(t, res.err)
			if i == 0 {
				won = res.state
			}
			if won.Slot == nil || !reflect.DeepEqual(res.state, won) || !reflect.DeepEqual(won.Candidates, saved.Candidates[:]) {
				t.Fatal(res, won)
			}
		}
		var count int64
		check(t, s.db.Model(&gameFriendlyRef{}).Count(&count).Error)
		if count != 0 {
			t.Fatal("stale references", count)
		}
		if round == 1 {
			for range 5 {
				go func() {
					state, err := s.FriendlyExtra(1, id, 1)
					done <- result{state, err}
				}()
			}
			for range 5 {
				res := <-done
				check(t, res.err)
				if res.state.Round != 2 || res.state.State != "pending" || res.state.Vouchers != 0 || res.state.Candidates != nil {
					t.Fatal(res)
				}
			}
			check(t, Migrate(s.db))
			s = New(s.db, true)
		}
	}
	var rounds []gameFriendlyRound
	check(t, s.db.Order("round").Find(&rounds).Error)
	after := snapshot(t, s, 1)
	if len(rounds) != 2 || len(after.Cards) != len(before.Cards)+2 || !reflect.DeepEqual(before.Players, after.Players) {
		t.Fatal(rounds)
	}
	for _, r := range rounds {
		var card gameCard
		check(t, s.db.First(&card, *r.CardID).Error)
		if card.OwnerID != 1 || card.Level != 1 || card.Locked || card.PlayerID != nil || card.VersionID != r.Candidates[*r.Slot].VersionID {
			t.Fatal(card)
		}
	}
	st, err := s.Stamina(1)
	check(t, err)
	page, err := s.Wallet(1, "vouchers", "expense", 1, 10)
	check(t, err)
	admin, err := s.AdminWalletLedger(1, "vouchers", "expense", 1, 10)
	check(t, err)
	if st.Energy != 19 || page.Total != 1 || admin.Total != 1 || page.Items[0].ID != admin.Items[0].ID || admin.Items[0].Operator != "player" {
		t.Fatal(st, page, admin)
	}
	e := page.Items[0]
	if e.Delta != -10 || e.BalanceAfter != 0 || e.Source != "friendly_extra" || e.Reason != "友谊赛额外抽取" {
		t.Fatal(e)
	}
	check(t, s.db.Delete(&gameCard{}, *rounds[1].CardID).Error)
	_, err = s.FriendlyPick(1, id, 2, *rounds[1].Slot)
	check(t, err)
	if len(snapshot(t, s, 1).Cards) != len(before.Cards)+1 {
		t.Fatal("reissued card")
	}
}

func TestFriendlyRollbackAndRace(t *testing.T) {
	s, id := friendlyFixture(t)
	_, err := s.StartContest(1, id)
	check(t, err)
	check(t, s.db.Exec("UPDATE game_accounts SET vouchers=10 WHERE id=1").Error)
	for _, table := range []string{"game_cards", "game_wallet_entries", "game_messages", "game_friendly_rounds"} {
		before := snapshot(t, s, 1)
		check(t, s.db.Exec("CREATE TRIGGER reject_write BEFORE INSERT ON "+table+" BEGIN SELECT RAISE(ABORT, 'failed'); END").Error)
		if table == "game_cards" {
			_, err = s.FriendlyPick(1, id, 1, 4)
		} else {
			_, err = s.FriendlyExtra(1, id, 1)
		}
		if err == nil || !reflect.DeepEqual(before, snapshot(t, s, 1)) {
			t.Fatal(table, err)
		}
		check(t, s.db.Exec("DROP TRIGGER reject_write").Error)
		state, err := s.FriendlyReward(1)
		check(t, err)
		if state.Round != 1 || state.Vouchers != 10 || (state.State == "pending") != (table == "game_cards") {
			t.Fatal(state)
		}
		_, err = s.FriendlyPick(1, id, 1, 4)
		check(t, err)
	}
	done := make(chan error, 2)
	go func() { _, err := s.FriendlyExtra(1, id, 1); done <- err }()
	go func() { _, err := s.FriendlyFinish(1, id, 1); done <- err }()
	a, b := <-done, <-done
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrConflict) {
		t.Fatal(a, b)
	}
	state, err := s.FriendlyReward(1)
	check(t, err)
	page, err := s.Wallet(1, "vouchers", "expense", 1, 10)
	check(t, err)
	if state.State == "idle" && state.Vouchers == 10 && page.Total == 0 {
		return
	}
	if state.State != "pending" || state.Round != 2 || state.Vouchers != 0 || page.Total != 1 {
		t.Fatal(state, page)
	}
}

func TestFriendlyFreeAndStale(t *testing.T) {
	s, id := friendlyFixture(t)
	check(t, s.db.Exec("UPDATE game_contests SET created_at=1 WHERE id=?", id).Error)
	_, err := s.StartContest(1, id)
	wantError(t, err, ErrConflict)
	p, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	check(t, s.db.Exec("UPDATE game_accounts SET club='changed' WHERE id=1").Error)
	_, err = s.StartContest(1, p.ID)
	wantError(t, err, ErrConflict)
	st, err := s.Stamina(1)
	check(t, err)
	if st.Energy != 20 {
		t.Fatal(st)
	}
	before := snapshot(t, s, 1)
	p, err = s.PreviewContest(1, "friendly", 0)
	check(t, err)
	_, err = s.StartContest(1, p.ID)
	check(t, err)
	_, err = s.FriendlyPick(1, p.ID, 1, 2)
	check(t, err)
	_, err = s.FriendlyFinish(1, p.ID, 1)
	check(t, err)
	_, err = s.StartContest(1, p.ID)
	check(t, err)
	state, err := s.FriendlyReward(1)
	check(t, err)
	page, err := s.Wallet(1, "vouchers", "expense", 1, 10)
	check(t, err)
	if state.State != "idle" || page.Total != 0 || len(snapshot(t, s, 1).Cards) != len(before.Cards)+1 {
		t.Fatal(state, page)
	}
	next, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	_, err = s.StartContest(1, next.ID)
	check(t, err)
	_, err = s.FriendlyFinish(1, p.ID, 1)
	wantError(t, err, ErrConflict)
	_, err = s.FriendlyPick(1, p.ID, 1, 0)
	wantError(t, err, ErrConflict)
	state, err = s.FriendlyReward(1)
	check(t, err)
	if state.ContestID != next.ID || state.State != "pending" {
		t.Fatal(state)
	}
}
