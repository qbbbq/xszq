package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"football/internal/match"
	"gorm.io/gorm"
)

func checkStoredMotionV1(t *testing.T, raw []byte, replay match.Report) {
	t.Helper()
	var stored match.Report
	check(t, json.Unmarshal(raw, &stored))
	if stored.Motion == nil {
		t.Fatal("stored report has no motion")
	}
	if stored.Motion.Version != 1 || len(stored.Motion.Segments) == 0 {
		t.Fatalf("want motion v1 with segments, got version=%d segments=%d", stored.Motion.Version, len(stored.Motion.Segments))
	}
	if !reflect.DeepEqual(replay.Motion, stored.Motion) {
		t.Fatal("replay motion differs from stored report")
	}
	if bin := os.Getenv("GODOT_BIN"); bin != "" {
		path := filepath.Join(t.TempDir(), "report.json")
		check(t, os.WriteFile(path, raw, 0600))
		cmd := exec.CommandContext(t.Context(), bin, "--headless", "--path", "../../../client", "--script", "res://tests/official_report.gd", "--", path)
		out, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("PASS: 正式战报")) || bytes.Contains(out, []byte("ERROR:")) {
			t.Fatalf("Godot: %v: %s", err, out)
		}
		t.Logf("%s", out)
	}
}

func TestContestRecoverWithoutID(t *testing.T) {
	for _, kind := range []string{"friendly", "challenge"} {
		t.Run(kind, func(t *testing.T) {
			db := walletFileDB(t)
			s := New(db, true)
			owner := register(t, s, "recover")
			var opponent uint64
			if kind == "challenge" {
				opponent = register(t, s, "other")
			}
			for _, late := range []bool{false, true} {
				p, err := s.PreviewContest(owner, kind, opponent)
				check(t, err)
				if kind == "friendly" {
					freezeLegacyFriendly(t, s, owner, p.ID)
				}
				check(t, db.Exec(`CREATE TRIGGER fail_notify BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
				if _, err = s.StartContest(owner, p.ID); err == nil {
					t.Fatal("expected failed settlement")
				}
				var frozen gameContest
				check(t, db.First(&frozen, p.ID).Error)
				check(t, s.SaveTactics(owner, match.SetPieces{CornerPlan: "near"}))
				if !late {
					check(t, db.Exec("DROP TRIGGER fail_notify").Error)
				}
				s = New(db, true)
				token, err := s.Login("recover", "test-password")
				check(t, err)
				uid, err := s.Authenticate(token)
				check(t, err)
				if late {
					check(t, db.Exec("DROP TRIGGER fail_notify").Error)
				} else {
					var settled int64
					check(t, db.Model(&gameContest{}).Where("id=? AND report IS NOT NULL", frozen.ID).Count(&settled).Error)
					if settled != 1 {
						t.Error("login did not resume frozen contest")
					}
				}
				if kind == "friendly" {
					r, err := s.FriendlyReward(uid)
					check(t, err)
					if r.State != "pending" || r.ContestID != frozen.ID {
						t.Fatalf("missing reward: %+v", r)
					}
					_, err = s.FriendlyPick(uid, r.ContestID, r.Round, 0)
					check(t, err)
					_, err = s.FriendlyFinish(uid, r.ContestID, r.Round)
					check(t, err)
				}
				h, err := s.ContestHistory(uid, kind, 1)
				check(t, err)
				if len(h) == 0 || h[0].ID != frozen.ID {
					t.Fatal("lost contest", h)
				}
				replay, err := s.ContestReplay(uid, h[0].ID)
				check(t, err)
				want, err := playFixture(frozen.Snapshot)
				check(t, err)
				if !reflect.DeepEqual(replay, want) {
					t.Fatal("recovery changed report")
				}
			}
			var n int64
			check(t, db.Model(&gamePlayer{}).Where("owner_id=? AND experience=200", owner).Count(&n).Error)
			if n != 7 {
				t.Fatal("duplicate or missing XP", n)
			}
			check(t, db.Model(&gameMessage{}).Where("owner_id=? AND category='match'", owner).Count(&n).Error)
			if n != 2 {
				t.Fatal("duplicate or missing messages", n)
			}
			if kind == "friendly" {
				st, err := s.Stamina(owner)
				check(t, err)
				if st.Energy != 18 {
					t.Fatal(st)
				}
			}
		})
	}
}

func TestContestFrozenRetry(t *testing.T) {
	for _, kind := range []string{"friendly", "challenge"} {
		t.Run(kind, func(t *testing.T) {
			db := walletFileDB(t)
			s := New(db, true)
			owner := register(t, s, "manager01")
			var opponent uint64
			if kind == "challenge" {
				opponent = register(t, s, "manager02")
			}
			p, err := s.PreviewContest(owner, kind, opponent)
			check(t, err)
			if kind == "friendly" {
				freezeLegacyFriendly(t, s, owner, p.ID)
			}
			check(t, db.Exec(`CREATE TRIGGER fail_finish BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
			if _, err = s.StartContest(owner, p.ID); err == nil {
				t.Fatal("finish succeeded")
			}
			var frozen gameContest
			check(t, db.First(&frozen, p.ID).Error)
			if frozen.StartedAt == 0 || len(frozen.Snapshot) == 0 || len(frozen.Report) != 0 {
				t.Fatal("missing frozen, unsettled contest")
			}
			want, err := playFixture(frozen.Snapshot)
			check(t, err)
			h, err := s.ContestHistory(owner, kind, 1)
			check(t, err)
			if len(h) != 0 {
				t.Fatal(h)
			}
			_, err = s.ContestDetails(p.ID)
			wantError(t, err, ErrNotFound)
			_, err = s.ContestReplay(owner, p.ID)
			wantError(t, err, ErrNotFound)
			if kind == "friendly" {
				_, err = s.FriendlyPick(owner, p.ID, 1, 0)
				wantError(t, err, ErrConflict)
			}
			check(t, db.Exec("DROP TRIGGER fail_finish").Error)
			check(t, db.Exec("UPDATE game_contests SET created_at=1 WHERE id=?", p.ID).Error)
			check(t, s.SaveTactics(owner, match.SetPieces{CornerPlan: "short"}))
			s = New(db, true)
			results := make(chan error, 2)
			for range 2 {
				go func() {
					got, err := s.StartContest(owner, p.ID)
					if err == nil && !reflect.DeepEqual(got, want) {
						err = errors.New("retry changed report")
					}
					results <- err
				}()
			}
			a, b := <-results, <-results
			check(t, a)
			check(t, b)
			var done gameContest
			check(t, db.First(&done, p.ID).Error)
			if !bytes.Equal(done.Snapshot, frozen.Snapshot) || done.StartedAt != frozen.StartedAt || len(done.Report) == 0 {
				t.Fatal("retry replaced snapshot")
			}
			var n int64
			check(t, db.Model(&gamePlayer{}).Where("owner_id=? AND experience=100", owner).Count(&n).Error)
			if n != 7 {
				t.Fatal(n)
			}
			if kind == "friendly" {
				st, err := s.Stamina(owner)
				check(t, err)
				if st.Energy != 19 {
					t.Fatal(st)
				}
				_, err = s.FriendlyPick(owner, p.ID, 1, 0)
				check(t, err)
			} else {
				q, err := challengeQuota(db, owner, opponent, time.Unix(done.StartedAt, 0))
				check(t, err)
				if q.Daily != 19 || q.Target != 2 {
					t.Fatal(q)
				}
			}
		})
	}
}

func TestBatchTeamScores(t *testing.T) {
	db := database(t)
	s := New(db, true)
	var accounts []gameAccount
	for i := 1; i <= 137; i++ {
		accounts = append(accounts, gameAccount{Username: fmt.Sprintf("team%d", i), IsBot: true})
	}
	check(t, db.CreateInBatches(accounts, 50).Error)
	var players []gamePlayer
	var lines []gameLineup
	for _, a := range accounts {
		line := gameLineup{OwnerID: a.ID, FormationID: 1, Revision: 1}
		for j := range line.Slots {
			id := uint64(len(players) + 1)
			players = append(players, gamePlayer{ID: id, OwnerID: a.ID, VersionID: uint64(j + 1), Starter: true})
			line.Slots[j] = id
		}
		if a.ID != 1 {
			line.Slots[1], line.Slots[6] = line.Slots[6], line.Slots[1]
		}
		lines = append(lines, line)
	}
	check(t, db.CreateInBatches(players, 100).Error)
	check(t, db.CreateInBatches(lines, 100).Error)
	first, err := currentLineup(db, 1)
	check(t, err)
	other, err := currentLineup(db, 2)
	check(t, err)
	queries, loaded := 0, int64(0)
	check(t, db.Callback().Query().After("gorm:query").Register("test:count_rosters", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "game_players") {
			queries++
			loaded += tx.RowsAffected
		}
	}))
	opp, err := friendlyOpponent(db, 999, first.Score)
	check(t, err)
	if opp != 1 || queries > 3 {
		t.Errorf("friendly opponent %d, roster queries %d", opp, queries)
	}
	loaded = 0
	page, err := s.ListTeams(TeamQuery{Page: 2, High: 6993})
	check(t, err)
	if page.Total != 137 || len(page.Items) != 20 || page.Items[0].ID != 117 || loaded > 20*7 {
		t.Errorf("admin page total %d, rows loaded %d", page.Total, loaded)
	}
	page, err = s.Opponents(999, TeamQuery{Page: 2, Low: other.Score, High: other.Score}, true)
	check(t, err)
	if page.Total != 136 || len(page.Items) != 7 || page.Items[0].ID != 9 || page.Items[6].ID != 15 {
		t.Fatal(page)
	}
	check(t, db.Where("owner_id > 0").Delete(&gameLineup{}).Error)
	page, err = s.Opponents(999, TeamQuery{Page: 20, Low: first.Score, High: first.Score, FormationID: 1}, false)
	check(t, err)
	if page.Total != 137 || len(page.Items) != 4 || page.Items[0].ID != 134 {
		t.Fatal(page)
	}
	check(t, db.Model(&gameAccount{}).Where("id >= ?", 130).Update("is_bot", false).Error)
	for _, desc := range []bool{true, false} {
		page, err = s.Opponents(999, TeamQuery{Page: 2, High: 6993}, desc)
		check(t, err)
		if len(page.Items) != 7 || page.Items[0].ID != 137 || page.Items[1].ID != 1 {
			t.Fatal(page)
		}
	}
	page, err = s.Managers(999, 2)
	check(t, err)
	if len(page.Items) != 6 || page.Items[0].ID != 136 || page.Items[1].ID != 137 || page.Items[2].ID != 1 {
		t.Fatal(page)
	}
	page, err = s.ListTeams(TeamQuery{Page: 1, High: 6993, Kind: "bot"})
	check(t, err)
	if page.Total != 129 || page.Items[0].ID != 129 {
		t.Fatal(page)
	}
}

func TestChallengeLimits(t *testing.T) {
	db := database(t)
	s := New(db, true)
	for _, name := range []string{"manager01", "manager02", "manager03"} {
		check(t, s.Register(name, "example-password", name, name+"队"))
	}
	for range 2 {
		p, err := s.PreviewContest(1, "challenge", 2)
		check(t, err)
		_, err = s.StartContest(1, p.ID)
		check(t, err)
		_, err = s.StartContest(1, p.ID)
		check(t, err)
	}
	a, err := s.PreviewContest(1, "challenge", 2)
	check(t, err)
	b, err := s.PreviewContest(1, "challenge", 2)
	check(t, err)
	if a.Quota.Target != 1 || b.Quota.Daily != 18 {
		t.Fatal(a.Quota, b.Quota)
	}
	results := make(chan error, 2)
	for _, id := range []uint64{a.ID, b.ID} {
		go func() { _, err := s.StartContest(1, id); results <- err }()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrInvalid) {
		t.Fatal(first, second)
	}
	reverse, err := s.PreviewContest(2, "challenge", 1)
	check(t, err)
	if reverse.Quota.Target != 3 || reverse.Quota.Daily != 20 {
		t.Fatal(reverse.Quota)
	}
	for i := range 17 {
		check(t, db.Create(&gameContest{OwnerID: 1, Opponent: uint64(10 + i), Kind: "challenge", StartedAt: time.Now().Unix()}).Error)
	}
	p, err := New(db, true).PreviewContest(1, "challenge", 3)
	check(t, err)
	_, err = s.StartContest(1, p.ID)
	wantError(t, err, ErrInvalid)
	q, err := challengeQuota(db, 1, 2, leagueTime(time.Now(), "00:00").AddDate(0, 0, 1))
	check(t, err)
	if q.Daily != 20 || q.Target != 3 {
		t.Fatal(q)
	}
}

func TestFriendlyRanges(t *testing.T) {
	for _, pair := range [][2]int{{0, 0}, {10, 0}, {11, 1}, {30, 1}, {31, 2}, {50, 2}, {51, 54}, {52, 55}} {
		if friendlyRank(700, 700-pair[0]) != pair[1] || friendlyRank(700, 700+pair[0]) != pair[1] {
			t.Fatal(pair)
		}
	}
}

func TestCompetitionLifecycle(t *testing.T) {
	db := database(t)
	s := New(db, true)
	for _, name := range []string{"coach1", "coach2", "coach3"} {
		check(t, s.Register(name, "example-password", name, name+"队"))
	}
	before := snapshot(t, s, 1)
	academy, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	if academy.Opponent != 0 || academy.Clubs[1] != "海风练习队" {
		t.Fatal(academy)
	}
	_, err = s.StartContest(1, academy.ID)
	check(t, err)
	_, err = s.PreviewContest(1, "challenge", 1)
	wantError(t, err, ErrInvalid)
	duel, err := s.PreviewContest(1, "challenge", 2)
	check(t, err)
	_, err = s.StartContest(2, duel.ID)
	wantError(t, err, ErrNotFound)
	check(t, db.Model(&gameAccount{}).Where("id = ?", 2).Update("club", "新球队").Error)
	_, err = s.StartContest(1, duel.ID)
	wantError(t, err, ErrConflict)
	duel, err = s.PreviewContest(1, "challenge", 2)
	check(t, err)
	first, err := s.StartContest(1, duel.ID)
	check(t, err)
	check(t, db.Model(&gameAccount{}).Where("id = ?", 2).Update("club", "更名后").Error)
	again, err := s.StartContest(1, duel.ID)
	check(t, err)
	if !reflect.DeepEqual(first, again) || first.Clubs[1] != "新球队" || len(first.Events) < 40 {
		t.Fatal("历史结果发生变化")
	}
	_, err = s.ContestReplay(3, duel.ID)
	wantError(t, err, ErrNotFound)
	var saved gameContest
	check(t, db.First(&saved, duel.ID).Error)
	replay, err := s.ContestReplay(1, duel.ID)
	check(t, err)
	checkStoredMotionV1(t, saved.Report, replay)
	history, err := s.ContestHistory(2, "challenge", 1)
	check(t, err)
	if len(history) != 1 || history[0].ID != duel.ID {
		t.Fatal(history)
	}
	bots, err := s.BotBatch("test", BotInput{RequestID: "contest-bots-12345", Quantity: 2, Low: 560, High: 560}, false)
	check(t, err)
	for _, b := range bots {
		if b.ID == 0 {
			t.Fatal(b)
		}
	}
	before.UnreadMessages += 2 // One friendly and one challenge, not the replay.
	before.QuestReady = true   // 比赛任务达标，未领取前资产不变。
	for i := range before.Players {
		if before.Players[i].Starter {
			before.Players[i].Experience += 200
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, s, 1)) {
		t.Fatal("未翻牌前资产变化")
	}
	_, err = s.FriendlyPick(1, academy.ID, 1, 0)
	check(t, err)
	_, err = s.FriendlyFinish(1, academy.ID, 1)
	check(t, err)
	before = snapshot(t, s, 1)
	friendly, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	_, err = s.StartContest(1, friendly.ID)
	check(t, err)
	next, err := s.PreviewContest(1, "friendly", 0)
	check(t, err)
	if friendly.Opponent == 0 || friendly.Opponent == next.Opponent {
		t.Fatal("未避开上次对手")
	}
	result, err := s.ManageBots([]uint64{friendly.Opponent}, true)
	check(t, err)
	before.UnreadMessages++
	for i := range before.Players {
		if before.Players[i].Starter {
			before.Players[i].Experience += 100
		}
	}
	if result[0].Error == "" || !reflect.DeepEqual(before, snapshot(t, s, 1)) {
		t.Fatal("历史引用未保护或资产变化")
	}
}
