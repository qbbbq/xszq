package game

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestLeagueHonorsHistory(t *testing.T) {
	db := database(t)
	s := New(db, true)
	sun := time.Date(2026, 12, 27, 0, 0, 0, 0, beijing)
	const owner = 52
	_, err := s.leagueHistory(owner, 0, sun)
	wantError(t, err, ErrInvalid)
	read := func(who uint64, page int, at time.Time) LeagueHistory {
		out, err := s.leagueHistory(who, page, at)
		check(t, err)
		return out
	}
	empty := read(owner, 1, sun)
	if empty.Items == nil || empty.Honors != (LeagueHonors{}) || empty.Pages != 0 {
		t.Fatal(empty)
	}
	insert := func(id, who uint64, phase string, week, place int) {
		c := defaultLeagueConfig()
		c.Name = "同名联赛"
		c.Win = 5
		c.Draw = 2
		c.Loss = 1
		season := gameLeagueSeason{ID: id, Config: c, GroupAt: sun.AddDate(0, 0, -2+week*7).Add(22 * time.Hour).Unix(), Phase: phase, Groups: 2}
		check(t, db.Create(&season).Error)
		e := gameLeagueEntry{SeasonID: id, OwnerID: who, Club: "同名俱乐部", GroupNo: 2, Place: place, Points: 115, Wins: 20, Draws: 5, Losses: 5, Goals: 72, Against: 29}
		check(t, db.Create(&e).Error)
	}
	for i, rank := range []int{3, 4, 2, 1, 1, 7} {
		insert(uint64(i+1), owner, "rest", i-6, rank)
	}
	last := sun.Add(-time.Second)
	past := read(owner, 1, last)
	if past.Honors != (LeagueHonors{Seasons: 6, Champions: 2, RunnersUp: 1, Bronzes: 1, Best: 1, Wins: 120, Draws: 30, Losses: 30}) || past.Pages != 2 || len(past.Items) != 5 {
		t.Fatal(past)
	}
	for i, r := range past.Items {
		if r.SeasonID != uint64(6-i) || r.Group != 2 || r.Size != 16 || r.Name != "同名联赛" || r.Points != 115 || r.Against != 29 {
			t.Fatal(r)
		}
	}
	tail := read(owner, 2, last)
	if len(tail.Items) != 1 || tail.Items[0].SeasonID != 1 || tail.Honors != past.Honors {
		t.Fatal(tail)
	}
	insert(7, owner, "rest", 0, 1)
	insert(8, owner, "playing", -1, 1)
	insert(9, 99, "rest", -1, 1)
	insert(10, owner, "rest", 1, 1)
	if !reflect.DeepEqual(past, read(owner, 1, last)) || !reflect.DeepEqual(tail, read(owner, 2, last)) || !reflect.DeepEqual(empty, read(777, 1, sun)) {
		t.Fatal("history exposed a hidden season or other team")
	}
	first := read(owner, 1, sun)
	if first.Honors.Seasons != 7 || first.Honors.Champions != 3 || first.Items[0].SeasonID != 7 || len(read(owner, 1<<30, sun).Items) != 0 {
		t.Fatal(first)
	}
	if !reflect.DeepEqual(first, read(owner, 1, sun)) {
		t.Fatal("re-reading changed history")
	}
	for _, id := range []uint64{8, 9, 10} {
		_, err := s.leagueResults(owner, id, sun)
		wantError(t, err, ErrNotFound)
	}
	raw, err := json.Marshal(leagueGame{Round: 5, Home: "同名俱乐部", Away: "同名俱乐部", Score: [2]int{2, 3}})
	check(t, err)
	check(t, db.Create(&gameLeagueMatch{SeasonID: 7, GroupNo: 2, Round: 5, Ordinal: 1, Home: 99, Away: owner, Summary: raw, Done: true}).Error)
	out, err := s.leagueResults(owner, 0, sun)
	check(t, err)
	if out.SeasonID != 7 || out.Scoring != [3]int{5, 2, 1} || len(out.Games) != 1 || !out.Games[0].AwaySide {
		t.Fatal(out)
	}
}
