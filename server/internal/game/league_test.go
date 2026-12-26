package game

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestLeaguePlayerPrivacy(t *testing.T) {
	db := database(t)
	s := New(db, true)
	monday := time.Date(2026, 12, 28, 0, 0, 0, 0, beijing)
	owner := register(t, s, "weekly-player")
	c := defaultLeagueConfig()
	c.GroupSize, c.Double, c.StartTime, c.Interval, c.CloseTime = 5, false, "07:15", 17, "21:45"
	season, err := s.openLeague(c, monday.UTC())
	check(t, err)
	view := func(at time.Time, want string) {
		t.Helper()
		v, err := s.leaguePlayer(owner, at.UTC())
		check(t, err)
		raw, err := json.Marshal(v)
		check(t, err)
		var fields map[string]json.RawMessage
		check(t, json.Unmarshal(raw, &fields))
		var schedule string
		check(t, json.Unmarshal(fields["schedule"], &schedule))
		delete(fields, "schedule")
		status, err := json.Marshal(fields)
		check(t, err)
		if string(status) != want || schedule != "北京时间\n报名：2026-12-28 00:00 至 2027-01-01 21:45\n首轮开赛：2027-01-02 07:15\n预计结束：2027-01-02 08:23\n结果公布：2027-01-03 00:00" {
			t.Fatalf("%v: %s", at, raw)
		}
	}
	view(monday.Add(-time.Second), `{"message":"联赛尚未开启"}`)
	view(monday, `{"message":"联赛报名","season_id":1}`)
	check(t, db.Model(&season).Update("paused", true).Error)
	view(monday, `{"message":"报名已暂停"}`)
	check(t, db.Model(&season).Update("paused", false).Error)
	check(t, s.joinLeague(season.ID, owner, monday))
	view(monday, `{"message":"已报名"}`)
	saturday := monday.AddDate(0, 0, 5)
	view(time.Unix(season.CloseAt-1, 0), `{"message":"已报名"}`)
	view(time.Unix(season.CloseAt, 0), `{"message":"报名已截止"}`)
	const hidden = `{"message":"比赛进行中"}`
	view(saturday, hidden)
	check(t, s.closeLeague(season.ID))
	check(t, s.groupLeague(season.ID, saturday.AddDate(0, 0, 1)))
	var first gameLeagueMatch
	check(t, db.Order("due_at").First(&first).Error)
	if first.DueAt != saturday.Add(7*time.Hour+15*time.Minute).Unix() {
		t.Fatal("延迟分组改变了比赛周历")
	}
	view(saturday.Add(12*time.Hour), hidden)
	sunday := saturday.AddDate(0, 0, 1)
	view(sunday, hidden)
	check(t, db.Model(&season).Updates(map[string]any{"phase": "rest", "paused": true}).Error)
	view(sunday.Add(-time.Second), hidden)
	view(sunday, `{"message":"联赛结果已公布"}`)
}

func TestLeagueEnrollment(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "league-coach")
	start := time.Date(2026, 12, 21, 10, 0, 0, 0, beijing)
	c := defaultLeagueConfig()
	c.GroupSize = 3
	c.Generate = false
	season, err := s.openLeague(c, start)
	check(t, err)
	_, err = s.openLeague(c, start)
	wantError(t, err, ErrConflict)
	deadline := time.Unix(season.CloseAt, 0)
	wantError(t, s.joinLeague(season.ID, owner, deadline), ErrConflict)
	check(t, s.joinLeague(season.ID, owner, deadline.Add(-time.Second)))
	wantError(t, s.joinLeague(season.ID, owner, start), ErrConflict)
	team, score, err := competitionTeam(db, owner)
	check(t, err)
	f := team.Formation.FormationInput
	f.Enabled = false
	_, err = s.SaveFormation(team.Formation.ID, f)
	check(t, err)
	state, err := s.Lineup(owner)
	check(t, err)
	if state.FormationID == team.Formation.ID || len(state.Missing) != 0 {
		t.Fatal("legacy fallback failed")
	}
	_, err = s.SaveLineup(owner, LineupInput{FormationID: state.FormationID, Slots: state.Slots[:], Fingerprint: state.Fingerprint})
	check(t, err)
	f = state.Formations[0].FormationInput
	f.Enabled = false
	_, err = s.SaveFormation(state.FormationID, f)
	wantError(t, err, ErrConflict)
	bot := func(key string) uint64 {
		batch, err := s.BotBatch("test", BotInput{RequestID: key, Quantity: 1, Low: score, High: score}, false)
		check(t, err)
		if batch[0].ID == 0 {
			t.Fatal(batch)
		}
		return batch[0].ID
	}
	first := bot("league-existing-001")
	wantError(t, s.joinLeague(season.ID, first, start), ErrInvalid)
	check(t, s.closeLeague(season.ID))
	groupAt := time.Unix(season.GroupAt, 0)
	wantError(t, s.groupLeague(season.ID, groupAt), ErrConflict)
	var count int64
	check(t, db.Model(&gameLeagueMatch{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("补位未完成便创建赛程")
	}
	check(t, db.Model(&gameLeagueEntry{}).Count(&count).Error)
	if count != 2 {
		t.Fatal("补位进度未保存", count)
	}
	result, err := s.ManageBots([]uint64{first}, true)
	check(t, err)
	if result[0].Error == "" {
		t.Fatal("已参赛球队被删除")
	}
	bot("league-existing-002")
	check(t, Migrate(db))
	s = New(db, true)
	check(t, s.groupLeague(season.ID, groupAt))
	wantError(t, s.groupLeague(season.ID, groupAt), ErrConflict)
	check(t, db.Model(&gameLeagueMatch{}).Count(&count).Error)
	if count != 6 {
		t.Fatal(count)
	}
}

func TestLeagueHundred(t *testing.T) {
	db := database(t)
	s := New(db, true)
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, beijing)
	season, err := s.openLeague(defaultLeagueConfig(), now)
	check(t, err)
	for i := range 100 {
		name := fmt.Sprintf("coach%03d", i)
		a := gameAccount{Username: name, Manager: name, Club: name, PasswordHash: "!"}
		check(t, db.Create(&a).Error)
		for _, p := range starters {
			check(t, db.Create(&gamePlayer{OwnerID: a.ID, VersionID: p.ID, Starter: true}).Error)
		}
		check(t, s.joinLeague(season.ID, a.ID, now))
	}
	check(t, s.closeLeague(season.ID))
	check(t, s.groupLeague(season.ID, time.Unix(season.GroupAt, 0)))
	var bots int64
	check(t, db.Model(&gameAccount{}).Where("is_bot = ?", true).Count(&bots).Error)
	if bots != 12 {
		t.Fatal(bots)
	}
	for group := 1; group <= 7; group++ {
		var entries []gameLeagueEntry
		check(t, db.Where("group_no = ?", group).Find(&entries).Error)
		var count int64
		check(t, db.Model(&gameLeagueMatch{}).Where("group_no = ?", group).Count(&count).Error)
		if len(entries) != 16 || count != 240 {
			t.Fatal(group, len(entries), count)
		}
	}
}

func TestLeagueCannotStartIncomplete(t *testing.T) {
	for _, signup := range []bool{false, true} {
		t.Run(fmt.Sprint(signup), func(t *testing.T) {
			db := database(t)
			s := New(db, true)
			c := defaultLeagueConfig()
			c.Fill = !signup
			now := time.Date(2026, 12, 21, 0, 0, 0, 0, beijing)
			season, err := s.openLeague(c, now)
			check(t, err)
			if signup {
				check(t, s.joinLeague(season.ID, register(t, s, "coach-empty"), now))
			}
			check(t, s.closeLeague(season.ID))
			wantError(t, s.groupLeague(season.ID, now), ErrConflict)
			var n int64
			check(t, db.Model(&gameLeagueMatch{}).Count(&n).Error)
			if n != 0 {
				t.Fatal(n)
			}
			check(t, db.Model(&gameAccount{}).Where("is_bot = ?", true).Count(&n).Error)
			if n != 0 {
				t.Fatal(n)
			}
		})
	}
}

func TestLeagueScheduleRollback(t *testing.T) {
	db := database(t)
	s := New(db, true)
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, beijing)
	season, err := s.openLeague(defaultLeagueConfig(), now)
	check(t, err)
	check(t, s.joinLeague(season.ID, register(t, s, "coach-retry"), now))
	check(t, s.closeLeague(season.ID))
	check(t, db.Exec(`CREATE TRIGGER reject_late_round BEFORE INSERT ON game_league_matches
		WHEN NEW.round = 29 BEGIN SELECT RAISE(ABORT, 'simulated failure'); END`).Error)
	if err := s.groupLeague(season.ID, now); err == nil {
		t.Fatal("未触发写入故障")
	}
	var n int64
	check(t, db.Model(&gameLeagueMatch{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("残留未完成赛程", n)
	}
	check(t, db.Exec("DROP TRIGGER reject_late_round").Error)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- s.groupLeague(season.ID, now) }()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatal(first, second)
	}
	check(t, db.Model(&gameLeagueMatch{}).Count(&n).Error)
	if n != 240 {
		t.Fatal(n)
	}
	check(t, db.Model(&gameAccount{}).Where("is_bot = ?", true).Count(&n).Error)
	if n != 15 {
		t.Fatal("重复生成电脑队", n)
	}
}
