package game

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDivisionRules(t *testing.T) {
	c := defaultLeagueConfig()
	if c.movement(1, 1) != nil {
		t.Fatal("legacy promotion")
	}
	c.Divisions = &leagueDivisions{1, [3]int{2, 4, 5}}
	for _, test := range [][4]int{{1, 1, 1, 2}, {2, 2, 1, 2}, {2, 3, 1, 1}, {1, 16, 1, 1}, {3, 1, 2, 3}, {3, 2, 2, 3}, {3, 14, 2, 2}, {4, 15, 2, 1}, {4, 16, 2, 1}, {5, 1, 3, 3}, {5, 15, 3, 2}} {
		m := c.movement(test[0], test[1])
		if m == nil || m.Current != test[2] || m.Next != test[3] || m.Slots != 2 {
			t.Fatal(test, m)
		}
	}
	if c.movement(6, 1) != nil || c.movement(2, 0) != nil {
		t.Fatal("invalid result promoted")
	}
}
func TestDivisionHistoryAndBoard(t *testing.T) {
	db := database(t)
	s := New(db, true)
	mon := time.Date(2027, 1, 4, 0, 0, 0, 0, beijing)
	sun := mon.AddDate(0, 0, -1)
	c := defaultLeagueConfig()
	c.Divisions = &leagueDivisions{1, [3]int{1, 3, 4}}
	season := gameLeagueSeason{ID: 1, Phase: "rest", GroupAt: sun.AddDate(0, 0, -2).Add(22 * time.Hour).Unix(), Groups: 4, Config: c}
	check(t, db.Create(&season).Error)
	for i := 1; i <= 64; i++ {
		g := (i-1)/16 + 1
		place := (i-1)%16 + 1
		e := gameLeagueEntry{SeasonID: 1, OwnerID: uint64(i), GroupNo: g, Place: place, Points: 50 - place, Goals: 42, Against: 40, Club: fmt.Sprintf("队%d", i)}
		if i == 2 {
			e.Bot = true
		}
		check(t, db.Create(&e).Error)
	}
	_, err := s.leagueResults(32, 1, sun.Add(-time.Second))
	wantError(t, err, ErrNotFound)
	for _, id := range []uint64{17, 33, 20, 36, 21, 32, 48} {
		res, err := s.leagueResults(id, 1, sun)
		check(t, err)
		b := res.Board
		want := 2*((int(id)-1)%16) + 1
		if id >= 33 {
			want++
		}
		if b == nil || b.Rank != want || b.Total != 32 || len(b.Top) != 8 || b.Top[0].Club != "队17" || b.Top[1].Club != "队33" || res.Movement.Current != 2 {
			t.Fatal(id, want, b)
		}
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "owner_id") {
			t.Fatal("owner exposed")
		}
	}
	hist, err := s.leagueHistory(32, 1, sun)
	check(t, err)
	if hist.Items[0].Movement.Next != 1 {
		t.Fatal(hist)
	}
	next, err := s.openLeague(c, mon.AddDate(0, 0, 7))
	check(t, err)
	if next.Config.Divisions.Ends != [3]int{} {
		t.Fatal("copied previous group map")
	}
	ids := make([]uint64, 450)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	levels, err := leagueTiers(db, &next, ids)
	check(t, err)
	if levels[1] != 2 || levels[2] != 0 || levels[17] != 3 || levels[32] != 1 || levels[49] != 3 || levels[64] != 2 || levels[65] != 0 {
		t.Fatal(levels)
	}
	groups, err := drawByTier(db, &next, ids)
	check(t, err)
	seen := map[uint64]bool{}
	for i, group := range groups {
		for _, id := range group {
			if seen[id] || next.Config.movement(i+1, 1).Current != max(1, levels[id]) {
				t.Fatal("mixed group", i, id)
			}
			seen[id] = true
		}
	}
	if len(seen) != 450 {
		t.Fatal(len(seen))
	}
}
func TestDivisionActivationAndBotPlaces(t *testing.T) {
	db := database(t)
	s := New(db, true)
	mon := time.Date(2026, 12, 28, 0, 0, 0, 0, beijing)
	check(t, s.controlLeague("open", 0, 0, mon))
	admin, err := s.LeagueAdmin()
	check(t, err)
	if admin.Config.Divisions == nil || admin.Config.Divisions.Version != 1 {
		t.Fatal("GM opening must use divisions")
	}
	// Emulate a previously created ungraded season and an old champion.
	prior := defaultLeagueConfig()
	check(t, db.Model(&gameLeagueSeason{ID: admin.ID, Config: prior}).Select("Config").Updates(&gameLeagueSeason{Config: prior}).Error)
	check(t, db.Create(&gameLeagueEntry{SeasonID: admin.ID, OwnerID: 1, GroupNo: 1, Place: 1}).Error)
	v, err := s.leaguePlayer(1, mon)
	check(t, err)
	if v.Division != 0 {
		t.Fatal("existing season changed", v)
	}
	check(t, db.Model(&gameLeagueSeason{}).Where("id = ?", admin.ID).Update("phase", "rest").Error)
	next := mon.AddDate(0, 0, 7)
	check(t, s.TickLeague(next))
	v, err = s.leaguePlayer(1, next)
	check(t, err)
	if v.Division != 1 || v.Slots != 2 {
		t.Fatal("old results must not award promotion", v)
	}
	h, err := s.leagueHistory(1, 1, next)
	check(t, err)
	if len(h.Items) != 1 || h.Items[0].Movement != nil {
		t.Fatal("retroactive grading", h)
	}
	var season gameLeagueSeason
	check(t, db.Where("active = ?", true).Take(&season).Error)
	// Two bots in the promotion places, another in 16th. No sliding to 3rd or 14th.
	season.Config.Divisions.Ends = [3]int{0, 1, 1}
	season.Groups = 1
	season.Phase = "rest"
	check(t, db.Model(&season).Select("Config", "Groups", "Phase").Updates(&season).Error)
	for pos := 1; pos <= 16; pos++ {
		check(t, db.Create(&gameLeagueEntry{SeasonID: season.ID, OwnerID: uint64(pos), Bot: pos <= 2 || pos == 16, GroupNo: 1, Place: pos, Points: 48 - pos}).Error)
	}
	at := next.AddDate(0, 0, 6)
	res, err := s.leagueResults(3, season.ID, at)
	check(t, err)
	if res.Movement.Next != 2 || res.Board.Total != 16 || res.Board.Rank != 3 {
		t.Fatal("bots omitted from standings", res)
	}
	check(t, s.TickLeague(at.AddDate(0, 0, 1)))
	var fresh gameLeagueSeason
	check(t, db.Where("active = ?", true).Take(&fresh).Error)
	levels, err := leagueTiers(db, &fresh, []uint64{1, 2, 3, 14, 15, 16})
	check(t, err)
	if len(levels) != 3 || levels[3] != 2 || levels[14] != 2 || levels[15] != 1 {
		t.Fatal("slots moved or bots carried over", levels)
	}
}

func TestDivisionTwoSeasons(t *testing.T) {
	db := database(t)
	s := New(db, true)
	mon := time.Date(2026, 12, 28, 0, 0, 0, 0, beijing)
	c := defaultLeagueConfig()
	c.GroupSize = 4
	c.Divisions = &leagueDivisions{Version: 1}
	first, err := s.openLeague(c, mon)
	check(t, err)
	owners := []uint64{}
	for i := range 4 {
		id := register(t, s, fmt.Sprintf("week-d%d", i))
		owners = append(owners, id)
		check(t, s.joinLeague(first.ID, id, mon))
	}
	sat := mon.AddDate(0, 0, 5)
	sun := sat.AddDate(0, 0, 1)
	check(t, s.TickLeague(sat))
	before, err := s.leaguePlayer(owners[0], sat)
	check(t, err)
	check(t, s.TickLeague(sun.Add(-time.Second)))
	after, err := s.leaguePlayer(owners[0], sun.Add(-time.Second))
	check(t, err)
	if before != after || before.Division != 0 {
		t.Fatal("hidden state", before, after)
	}
	check(t, s.TickLeague(sun))
	check(t, s.TickLeague(sun))
	next := sun.AddDate(0, 0, 1)
	check(t, s.TickLeague(next))
	s = New(db, true)
	counts := [3]int{}
	expected := map[uint64]int{}
	for _, id := range owners {
		h, err := s.leagueHistory(id, 1, next)
		check(t, err)
		m := h.Items[0].Movement
		if m == nil || m.Current != 1 {
			t.Fatal(h)
		}
		v, err := s.leaguePlayer(id, next)
		check(t, err)
		if v.Division != m.Next || v.Slots != 1 {
			t.Fatal(v, m)
		}
		counts[m.Next]++
		expected[id] = m.Next
		check(t, s.joinLeague(v.SeasonID, id, next))
	}
	if counts != [3]int{0, 3, 1} {
		t.Fatal(counts)
	}
	check(t, s.TickLeague(next.AddDate(0, 0, 5)))
	var active gameLeagueSeason
	check(t, db.Where("active = ?", true).Take(&active).Error)
	if active.Config.Divisions.Ends != [3]int{1, 2, 2} || active.Groups != 2 {
		t.Fatal(active)
	}
	var members []gameLeagueEntry
	check(t, db.Where("season_id = ?", active.ID).Find(&members).Error)
	if len(members) != 8 {
		t.Fatal(len(members))
	}
	for _, m := range members {
		if !m.Bot && m.GroupNo != expected[m.OwnerID] {
			t.Fatal(m)
		}
	}
	check(t, s.TickLeague(sun.AddDate(0, 0, 7)))
	for _, id := range owners {
		h, err := s.leagueHistory(id, 1, sun.AddDate(0, 0, 7))
		check(t, err)
		if len(h.Items) != 2 || h.Items[0].Movement.Current != expected[id] || h.Items[1].Movement.Next != expected[id] {
			t.Fatal(h)
		}
	}
}
