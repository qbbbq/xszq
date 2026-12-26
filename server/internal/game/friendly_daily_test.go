package game

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func arenaFixture(t *testing.T) (*Service, time.Time) {
	t.Helper()
	s := New(walletFileDB(t), true)
	check(t, s.Register("friendly1", "example-password", "manager", "club"))
	now := time.Date(2026, 12, 24, 15, 59, 59, 0, time.UTC)
	s.contestNow = func() time.Time { return now }
	return s, now
}

func seedStarts(t *testing.T, s *Service, n int, at int64) {
	t.Helper()
	rows := make([]gameContest, n)
	for i := range rows {
		rows[i] = gameContest{OwnerID: 1, Kind: "friendly", StartedAt: at, Report: []byte(`{}`)}
	}
	check(t, s.db.CreateInBatches(&rows, 50).Error)
}

func assertPlayed(t *testing.T, s *Service, want int64) {
	t.Helper()
	q, err := s.FriendlyDaily(1)
	check(t, err)
	if q.Played != want || q.Limit != 500 {
		t.Fatal(q, want)
	}
}

func arenaTicket(t *testing.T, s *Service) uint64 {
	t.Helper()
	p, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	return p.ID
}

func TestArenaDay(t *testing.T) {
	s, now := arenaFixture(t)
	midnight := now.Unix() + 1
	arenaTicket(t, s)
	assertPlayed(t, s, 0)
	check(t, s.db.Create(&[]gameContest{
		{OwnerID: 1, Kind: "friendly", StartedAt: midnight - 86401},
		{OwnerID: 1, Kind: "friendly", StartedAt: midnight - 86400},
		{OwnerID: 1, Kind: "friendly", StartedAt: midnight - 1, Snapshot: []byte(`{}`)},
		{OwnerID: 2, Kind: "friendly", StartedAt: midnight - 1},
		{OwnerID: 1, Kind: "challenge", StartedAt: midnight - 1},
		{OwnerID: 1, Kind: "practice", StartedAt: midnight - 1},
	}).Error)
	assertPlayed(t, s, 2)
	q, err := s.FriendlyDaily(1)
	check(t, err)
	if q.ResetIn != 1 || q.Pending {
		t.Fatal(q)
	}
	s.contestNow = func() time.Time { return now.Add(time.Second) }
	assertPlayed(t, s, 0)
	seedStarts(t, s, 1, midnight)
	assertPlayed(t, s, 1)
}

func TestArenaRace(t *testing.T) {
	s, now := arenaFixture(t)
	a, b := arenaTicket(t, s), arenaTicket(t, s)
	seedStarts(t, s, 499, now.Unix()-1)
	assertPlayed(t, s, 499)
	type outcome struct {
		id  uint64
		err error
	}
	gate, results := make(chan struct{}), make(chan outcome, 2)
	for _, id := range []uint64{a, b} {
		go func() {
			<-gate
			_, err := s.StartContest(1, id)
			results <- outcome{id, err}
		}()
	}
	close(gate)
	win, lose := <-results, <-results
	if win.err != nil {
		win, lose = lose, win
	}
	check(t, win.err)
	if !errors.Is(lose.err, ErrConflict) || !strings.Contains(lose.err.Error(), "今日友谊赛已达上限") {
		t.Fatal(lose.err)
	}
	assertPlayed(t, s, 500)
	replay, err := s.ContestReplay(1, win.id)
	check(t, err)
	again, err := s.StartContest(1, win.id)
	check(t, err)
	if !reflect.DeepEqual(again, replay) {
		t.Fatal("重复请求更换战报")
	}
	s = New(s.db, true)
	s.contestNow = func() time.Time { return now }
	r, err := s.FriendlyReward(1)
	check(t, err)
	if r.State != "pending" || r.ContestID != win.id || r.Round != 1 {
		t.Fatal(r)
	}
	check(t, s.db.Exec("UPDATE game_accounts SET vouchers=10 WHERE id=1").Error)
	_, err = s.FriendlyPick(1, win.id, 1, 0)
	check(t, err)
	_, err = s.FriendlyExtra(1, win.id, 1)
	check(t, err)
	_, err = s.FriendlyPick(1, win.id, 2, 1)
	check(t, err)
	_, err = s.FriendlyFinish(1, win.id, 2)
	check(t, err)
	_, err = s.StartContest(1, lose.id)
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "今日友谊赛已达上限") {
		t.Fatal(err)
	}
	var st gameStamina
	check(t, s.db.Where("owner_id=1").Take(&st).Error)
	if st.Energy != 19 {
		t.Fatal(st)
	}
	q, err := s.FriendlyDaily(1)
	check(t, err)
	if q.Pending || q.Played != 500 {
		t.Fatal(q)
	}
	s.contestNow = func() time.Time { return now.Add(time.Second) }
	assertPlayed(t, s, 0)
	_, err = s.StartContest(1, win.id)
	check(t, err)
	assertPlayed(t, s, 0)
	_, err = s.StartContest(1, lose.id)
	check(t, err)
	assertPlayed(t, s, 1)
}

func TestArenaAtomic(t *testing.T) {
	s, id := friendlyFixture(t)
	check(t, s.db.Exec(`CREATE TRIGGER arena_fail BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	if _, err := s.StartContest(1, id); err == nil {
		t.Fatal("应失败")
	}
	var row gameContest
	check(t, s.db.First(&row, id).Error)
	if row.StartedAt != 0 || len(row.Report)+len(row.Snapshot)+len(row.Summary) != 0 {
		t.Fatal("残留开赛状态")
	}
	assertPlayed(t, s, 0)
	st, err := s.Stamina(1)
	check(t, err)
	if st.Energy != 20 {
		t.Fatal(st)
	}
	for _, model := range []any{&gameFriendlyCurrent{}, &gameFriendlyRound{}, &gameFriendlyRef{}, &gameTeamReference{}} {
		var n int64
		check(t, s.db.Model(model).Where("owner_id=1").Count(&n).Error)
		if n != 0 {
			t.Fatalf("残留 %T: %d", model, n)
		}
	}
	check(t, s.db.Exec("DROP TRIGGER arena_fail").Error)
	done := make(chan error, 2)
	for range 2 {
		go func() { _, e := s.StartContest(1, id); done <- e }()
	}
	check(t, <-done)
	check(t, <-done)
	assertPlayed(t, s, 1)
	st, err = s.Stamina(1)
	check(t, err)
	if st.Energy != 19 {
		t.Fatal(st)
	}
	var n int64
	check(t, s.db.Model(&gamePlayer{}).Where("owner_id=1 AND experience=100").Count(&n).Error)
	if n != 7 {
		t.Fatal(n)
	}
	check(t, s.db.Model(&gameMessage{}).Where("owner_id=1 AND category='match'").Count(&n).Error)
	if n != 1 {
		t.Fatal(n)
	}
}

// Reproduce the durable kickoff left by the former two-phase friendly flow.
func freezeLegacyFriendly(t *testing.T, s *Service, owner, id uint64) {
	t.Helper()
	check(t, s.db.Transaction(func(tx *gorm.DB) error {
		var row gameContest
		if err := tx.Where("owner_id=? AND id=?", owner, id).Take(&row).Error; err != nil {
			return err
		}
		teams, view, _, err := contestState(tx, &row, false)
		if err != nil {
			return err
		}
		at := s.contestNow().Unix()
		if err = startFriendlyReward(tx, owner, id, at); err != nil {
			return err
		}
		raw, err := freezeCurrentFixture(tx, "friendly", at, 42, teams)
		if err != nil {
			return err
		}
		view.StartedAt = at
		summary, err := json.Marshal(view.ContestSummary)
		if err != nil {
			return err
		}
		return tx.Model(&row).Updates(map[string]any{"started_at": at, "snapshot": raw, "summary": summary, "report": nil}).Error
	}))
}

func TestArenaLegacyAtLimit(t *testing.T) {
	s, now := arenaFixture(t)
	id := arenaTicket(t, s)
	seedStarts(t, s, 499, now.Unix()-1)
	freezeLegacyFriendly(t, s, 1, id)
	assertPlayed(t, s, 500)
	r, err := s.FriendlyReward(1)
	check(t, err)
	if r.ContestID != id || r.State != "pending" {
		t.Fatal(r)
	}
	_, err = s.ContestReplay(1, id)
	check(t, err)
	_, err = s.FriendlyPick(1, id, 1, 0)
	check(t, err)
	_, err = s.FriendlyFinish(1, id, 1)
	check(t, err)
	assertPlayed(t, s, 500)
}
