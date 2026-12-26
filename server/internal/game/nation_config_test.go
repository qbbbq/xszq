package game

import (
	"testing"
	"time"
)

func TestNationCountry(t *testing.T) {
	db := database(t)
	svc := New(db, false)
	all, err := svc.Nations()
	check(t, err)
	s := all[0]
	if s.Country != "日本" || len(s.Players) != 7 {
		t.Fatal(s.Country, s.Players)
	}
	for _, country := range []string{"韩国", "", "日本队"} {
		check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", s.Players[2]).Update("country", country).Error)
		for _, action := range []string{"save", "publish"} {
			_, err = svc.SaveNation(action, s)
			wantError(t, err, ErrInvalid)
		}
	}
	check(t, db.Model(&gameVersionProfile{}).Where("version_id IN ?", s.Players).Update("country", "韩国").Error)
	s.Country = "韩国"
	_, err = svc.SaveNation("publish", s)
	check(t, err)
}

func TestNationConfigLifecycle(t *testing.T) {
	db := database(t)
	check(t, migrateNationConfig(db))
	check(t, migrateNationConfig(db))
	svc := New(db, false)
	all, err := svc.Nations()
	check(t, err)
	if len(all) != 1 || all[0].Status != "draft" || len(all[0].Levels) != 5 {
		t.Fatal(all)
	}
	now := time.Now().UnixMilli()
	s := all[0]
	_, err = nationHistorySeason(db, s.ID, now)
	wantError(t, err, ErrNotFound)
	_, err = nationHistorySeason(db, 0, now)
	wantError(t, err, ErrNotFound)
	s.Start, s.End = now+60000, now+120000
	scheduled, err := svc.SaveNation("publish", s)
	check(t, err)
	_, err = svc.SaveNation("save", s)
	wantError(t, err, ErrConflict)
	_, err = nationHistorySeason(db, s.ID, now)
	wantError(t, err, ErrNotFound)
	_, err = lockNation(db, 0, now)
	wantError(t, err, ErrNotFound)
	s.ID, s.Revision = 0, 0
	_, err = svc.SaveNation("publish", s)
	wantError(t, err, ErrConflict)
	s.Start, s.End = now-60000, scheduled.Start
	active, err := svc.SaveNation("publish", s)
	check(t, err)
	current, err := lockNation(db, 0, now)
	check(t, err)
	if current.ID != active.ID || current.Status != "active" {
		t.Fatal(current)
	}
	next, err := lockNation(db, 0, scheduled.Start)
	check(t, err)
	if next.ID != scheduled.ID {
		t.Fatal(next)
	}
	latestAtBoundary, err := nationHistorySeason(db, 0, scheduled.Start)
	check(t, err)
	if latestAtBoundary.ID != scheduled.ID {
		t.Fatal(latestAtBoundary)
	}
	latest, err := nationHistorySeason(db, 0, now)
	check(t, err)
	if latest.ID != active.ID {
		t.Fatal(latest)
	}
	draft, err := svc.SaveNation("withdraw", scheduled)
	check(t, err)
	if draft.Status != "draft" {
		t.Fatal(draft)
	}
	_, err = svc.SaveNation("withdraw", active)
	wantError(t, err, ErrConflict)
	teams, err := nationTeams(db, active)
	check(t, err)
	if len(teams) != 5 {
		t.Fatal(len(teams))
	}
	for i, team := range teams {
		expected, err := buildNation(db, active, i+1)
		check(t, err)
		if team.Shape.Name != expected.Formation || len(team.Shape.Slots) != 7 {
			t.Fatal("发布时阵型未冻结")
		}
		for j, p := range team.Squad {
			if p.Name == "" || p.Name != expected.Squad[j].Name || p.Stats != expected.Squad[j].Stats || p.Resistance != expected.Squad[j].Resistance {
				t.Fatal(i, j, p)
			}
		}
	}
	check(t, db.Model(&gameVersion{}).Where("id = ?", active.Players[0]).Update("name", "changed").Error)
	frozen, err := nationTeams(db, active)
	check(t, err)
	if frozen[0].Squad[0].Name != teams[0].Squad[0].Name || frozen[0].Players[0].Name != teams[0].Players[0].Name {
		t.Fatal("published squad changed with catalog")
	}
	active.Price = 1
	ended, err := svc.SaveNation("end", active)
	check(t, err)
	if ended.Status != "ended" || ended.Price != s.Price {
		t.Fatal(ended)
	}
	ids, err := dueNations(db, ended.End)
	check(t, err)
	if len(ids) != 1 || ids[0] != active.ID {
		t.Fatal(ids)
	}
	check(t, markNationSettled(db, active.ID))
	ids, err = dueNations(db, ended.End)
	check(t, err)
	if len(ids) != 0 {
		t.Fatal(ids)
	}
	history, err := nationHistorySeason(db, active.ID, ended.End)
	check(t, err)
	if history.Status != "settled" {
		t.Fatal(history)
	}
}

func TestNationConfigValidation(t *testing.T) {
	db := database(t)
	check(t, migrateNationConfig(db))
	svc := New(db, false)
	all, err := svc.Nations()
	check(t, err)
	coins := []QuestReward{{Kind: "coins", Amount: 1}}
	for i, change := range []func(*NationSeason){
		func(s *NationSeason) { s.Levels[0].First = coins },
		func(s *NationSeason) { s.Levels[4].Repeat = coins },
		func(s *NationSeason) { s.Ranks = []NationPrize{{1, 2, coins}} },
		func(s *NationSeason) { s.Ranks = []NationPrize{{1, 2, []QuestReward{}}, {2, 3, []QuestReward{}}} },
		func(s *NationSeason) { s.Free = 101 }, func(s *NationSeason) { s.Limit = -1 }, func(s *NationSeason) { s.Price = 0 },
		func(s *NationSeason) { s.Levels[2].Percent = 501 }, func(s *NationSeason) { s.Levels[1].Fixed = 1001 },
		func(s *NationSeason) { s.Levels[3].Skill = 0 }, func(s *NationSeason) { s.Levels[0].Enhance = 10 },
		func(s *NationSeason) { s.Players[0] = s.Players[1] },
		func(s *NationSeason) { s.Formation = "missing" },
		func(s *NationSeason) { s.Flag = "\n" },
		func(s *NationSeason) {
			s.Levels[0].First = []QuestReward{{Kind: "card", ID: s.Players[0], Level: 10, Amount: 1}}
		},
		func(s *NationSeason) { s.Levels[0].Repeat = []QuestReward{{Kind: "item", ID: 999999, Amount: 1}} },
	} {
		s := all[0]
		s.Levels = append([]NationLevel(nil), s.Levels...)
		s.Players = append([]uint64(nil), s.Players...)
		change(&s)
		if _, err := svc.SaveNation("save", s); err != ErrInvalid {
			t.Fatalf("case %d: %v", i, err)
		}
	}
	s := all[0]
	s.Free, s.Limit, s.Price = 100, 0, 1000000
	s.Levels[0].Fixed, s.Levels[0].Percent = 1000, 500
	s.Levels[0].First = []QuestReward{{Kind: WalletCurrencyVouchers, Amount: 1}, {Kind: "card", ID: s.Players[0], Level: 9, Amount: 1}, {Kind: "item", ID: NormalItem, Amount: 1}}
	saved, err := svc.SaveNation("save", s)
	check(t, err)
	_, err = svc.SaveNation("save", s)
	wantError(t, err, ErrConflict)
	loaded, err := svc.Nations()
	check(t, err)
	if loaded[0].Revision != saved.Revision || len(loaded[0].Levels[0].First) != 3 || loaded[0].Limit != 0 {
		t.Fatal(loaded)
	}
}
