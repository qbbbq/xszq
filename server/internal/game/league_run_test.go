package game

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"testing"
	"time"

	"football/internal/match"
)

func TestLeagueControls(t *testing.T) {
	s := New(database(t), true)
	now := time.Date(2026, 12, 21, 1, 0, 0, 0, beijing)
	check(t, s.controlLeague("open", 0, 0, now))
	check(t, s.joinLeague(1, register(t, s, "admin-week"), now))
	check(t, s.controlLeague("close", 1, 0, now))
	check(t, s.controlLeague("group", 1, 0, now))
	check(t, s.controlLeague("pause", 1, 0, now))
	wantError(t, s.controlLeague("round", 1, 1, now), ErrConflict)
	check(t, s.controlLeague("resume", 1, 0, now))
	check(t, s.controlLeague("round", 1, 1, now))
	wantError(t, s.controlLeague("round", 1, 1, now), ErrConflict)
	wantError(t, s.controlLeague("settle", 1, 0, now), ErrConflict)
	status, err := s.LeagueAdmin()
	check(t, err)
	if status.Done != 8 || status.NextRound != 2 || status.Humans != 1 || status.Total != 240 {
		t.Fatal(status)
	}
}

func TestWeeklyLeagueRun(t *testing.T) {
	db := database(t)
	s := New(db, true)
	mon := time.Date(2026, 12, 28, 0, 0, 0, 0, beijing)
	check(t, s.TickLeague(mon))
	c := defaultLeagueConfig()
	c.GroupSize = 4
	season, err := s.openLeague(c, mon)
	check(t, err)
	owner := register(t, s, "weekly-run")
	check(t, s.joinLeague(season.ID, owner, mon))
	check(t, s.TickLeague(time.Unix(season.CloseAt, 0)))
	verify := func(phase string, done int64) {
		t.Helper()
		var cur gameLeagueSeason
		check(t, db.First(&cur, season.ID).Error)
		var n int64
		check(t, db.Model(&gameLeagueMatch{}).Where("done = ?", true).Count(&n).Error)
		if cur.Phase != phase || n != done {
			t.Fatal(cur.Phase, n)
		}
	}
	verify("closed", 0)
	sat := mon.AddDate(0, 0, 5)
	check(t, s.TickLeague(sat))
	verify("playing", 0)
	first := sat.Add(9 * time.Hour)
	check(t, s.TickLeague(first.Add(-time.Second)))
	verify("playing", 0)
	check(t, db.Exec(`CREATE TRIGGER fail_points BEFORE UPDATE OF points ON game_league_entries BEGIN SELECT RAISE(ABORT,'points'); END`).Error)
	if err := s.TickLeague(first); err == nil {
		t.Fatal("记分故障未中断")
	}
	verify("playing", 0)
	var frozen gameLeagueMatch
	check(t, db.Where("snapshot IS NOT NULL").Take(&frozen).Error)
	// Simulate a pre-upgrade fixture frozen before the failed settlement.
	var fields map[string]json.RawMessage
	check(t, json.Unmarshal(frozen.Snapshot, &fields))
	if len(frozen.Report) != 0 {
		t.Fatal("failed settlement persisted a report")
	}
	if string(fields["defense_model"]) != "4" {
		t.Errorf("before simulating upgrade: want defense_model 4, got %q", fields["defense_model"])
	}
	delete(fields, "defense_model")
	frozen.Snapshot, err = json.Marshal(fields)
	check(t, err)
	check(t, expectRows(db.Model(&frozen).Update("snapshot", frozen.Snapshot), 1))
	check(t, db.Exec("DROP TRIGGER fail_points").Error)
	check(t, db.Model(&gameAccount{}).Where("id = ?", frozen.Home).Update("club", "冻结后改名").Error)
	s = New(db, true)
	check(t, s.TickLeague(first))
	check(t, s.TickLeague(first))
	verify("playing", 2)
	check(t, s.scoreLeague(frozen))
	var rewarded int64
	check(t, db.Model(&gamePlayer{}).Where("experience = 100").Count(&rewarded).Error)
	if rewarded != 28 {
		t.Fatalf("two fixtures, including retries: %d participants rewarded once", rewarded)
	}
	var played gameLeagueMatch
	check(t, db.Where(&gameLeagueMatch{SeasonID: season.ID, GroupNo: 1, Round: 1, Ordinal: frozen.Ordinal}).Take(&played).Error)
	if !bytes.HasPrefix(played.Report, []byte{0x1f, 0x8b}) {
		t.Error("league report not compressed")
	}
	t.Logf("league snapshot=%d compressed report=%d", len(frozen.Snapshot), len(played.Report))
	if !bytes.Equal(frozen.Snapshot, played.Snapshot) || !bytes.Contains(frozen.Snapshot, []byte(`"rule_version":"attributes-v1"`)) {
		t.Fatal("重试改变开赛快照或丢失战报")
	}
	check(t, s.pauseLeague(season.ID, true))
	sun := sat.AddDate(0, 0, 1)
	check(t, s.TickLeague(sun))
	verify("playing", 2)
	check(t, s.pauseLeague(season.ID, false))
	check(t, s.TickLeague(sun.Add(-time.Second)))
	verify("playing", 12)
	_, err = s.leagueResults(owner, 0, sun)
	wantError(t, err, ErrNotFound)
	_, err = s.leagueReplay(owner, season.ID, 1, sun)
	wantError(t, err, ErrNotFound)
	view, err := s.leaguePlayer(owner, sun.Add(-time.Second))
	check(t, err)
	if view.Message != "比赛进行中" {
		t.Fatal(view)
	}
	check(t, s.TickLeague(sun))
	check(t, s.TickLeague(sun))
	verify("rest", 12)
	_, err = s.leagueResults(owner, 0, sun.Add(-time.Second))
	wantError(t, err, ErrNotFound)
	hidden, err := s.leagueHistory(owner, 1, sun.Add(-time.Second))
	check(t, err)
	published, err := s.leagueHistory(owner, 1, sun)
	check(t, err)
	if hidden.Honors.Seasons != 0 || published.Honors.Seasons != 1 || len(published.Items) != 1 || published.Items[0].SeasonID != season.ID || published.Honors.Wins+published.Honors.Draws+published.Honors.Losses != 6 {
		t.Fatal("honors must change only on publication", hidden, published)
	}
	results, err := s.leagueResults(owner, 0, sun)
	check(t, err)
	if len(results.Ranks) != 4 || len(results.Games) != 6 || results.Ranks[0].Place != 1 {
		t.Fatal(results)
	}
	var fresh gameLeagueMatch
	check(t, db.Where("season_id = ? AND group_no = ? AND `round` = ? AND ordinal <> ?", season.ID, played.GroupNo, played.Round, played.Ordinal).Take(&fresh).Error)
	for _, row := range []gameLeagueMatch{played, fresh} {
		z, err := gzip.NewReader(bytes.NewReader(row.Report))
		check(t, err)
		stored, err := io.ReadAll(z)
		check(t, err)
		check(t, z.Close())
		raw, err := s.leagueReplay(row.Home, season.ID, row.Round, sun)
		check(t, err)
		if !bytes.Equal(raw, stored) {
			t.Fatalf("fixture %d: replay differs from stored report", row.Ordinal)
		}
		var report match.Report
		check(t, json.Unmarshal(raw, &report))
		if row.Ordinal == frozen.Ordinal {
			if report.Motion != nil || len(report.Events) == 0 {
				t.Fatal("legacy recovery must produce events without motion")
			}
		} else {
			checkStoredMotionV1(t, stored, report)
		}
	}
	raw, err := s.leagueReplay(owner, season.ID, 1, sun)
	check(t, err)
	if !json.Valid(raw) || !bytes.Contains(raw, []byte(`"attributes-v1:`)) || bytes.Contains(raw, []byte(`"resistance"`)) {
		t.Fatal("缺少已公布回放")
	}
	_, err = s.leagueReplay(999, season.ID, 1, sun)
	wantError(t, err, ErrNotFound)
	legacy := []byte(`{"rules":"old","events":[{"kind":"end"}]}`)
	check(t, db.Model(&gameLeagueMatch{}).Where("season_id = ? AND `round` = 1 AND (home = ? OR away = ?)", season.ID, owner, owner).Update("report", legacy).Error)
	replay, err := s.leagueReplay(owner, season.ID, 1, sun)
	check(t, err)
	if !bytes.Equal(replay, legacy) {
		t.Fatal("legacy history modified")
	}
	var entries []gameLeagueEntry
	check(t, db.Order("place").Find(&entries).Error)
	goals, against, wins, losses := 0, 0, 0, 0
	for i, e := range entries {
		if e.Place != i+1 || e.Wins+e.Draws+e.Losses != 6 || e.Points != 3*e.Wins+e.Draws || i > 0 && entries[i-1].Points < e.Points {
			t.Fatal(entries)
		}
		goals += e.Goals
		against += e.Against
		wins += e.Wins
		losses += e.Losses
	}
	if len(entries) != 4 || goals != against || wins != losses {
		t.Fatal(entries)
	}
	check(t, s.TickLeague(mon.AddDate(0, 0, 7)))
	var next gameLeagueSeason
	check(t, db.Where("active = ?", true).Take(&next).Error)
	if next.ID == season.ID || next.Phase != "signup" || next.CloseAt != season.CloseAt+7*86400 {
		t.Fatal(next)
	}
	_, err = s.leagueResults(owner, 0, mon.AddDate(0, 0, 7))
	check(t, err)
}
