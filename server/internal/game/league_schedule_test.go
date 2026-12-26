package game

import (
	"testing"
	"time"
)

func TestLeagueCalendar(t *testing.T) {
	c := defaultLeagueConfig()
	check(t, c.validate())
	if c.GroupSize != 16 || !c.Double || c.Win != 3 || c.Draw != 1 || c.Loss != 0 || !c.Fill || !c.Generate || c.Spread != 10 || !c.AutoNext {
		t.Fatal(c)
	}
	for day := 21; day <= 27; day++ {
		start := time.Date(2026, 12, day, 0, 0, 0, 0, beijing)
		closeAt, groupAt := c.deadlines(start.UTC())
		want := time.Date(2026, 12, 25, 22, 0, 0, 0, beijing)
		if !closeAt.Equal(want) || !groupAt.Equal(want.Add(5*time.Minute)) {
			t.Fatal(closeAt, groupAt)
		}
	}
	for _, bad := range []string{"", "25:00", "09:30", "6:00"} {
		c.StartTime = bad
		if c.validate() == nil {
			t.Fatal(bad)
		}
	}
	c = defaultLeagueConfig()
	c.GroupSize = 17
	if c.validate() == nil {
		t.Fatal("奇数组轮空后不应跨入周日")
	}
	c.Interval = 20
	check(t, c.validate())
}

func TestLeagueGroupSizes(t *testing.T) {
	for n, want := range map[int][]int{0: {}, 1: {1}, 16: {16}, 17: {9, 8}, 100: {15, 15, 14, 14, 14, 14, 14}} {
		ids := make([]uint64, n)
		for i := range ids {
			ids[i] = uint64(i + 1)
		}
		groups := splitLeagueGroups(ids, 16)
		if len(groups) != len(want) {
			t.Fatal(n, groups)
		}
		seen := map[uint64]bool{}
		for i, group := range groups {
			if len(group) != want[i] {
				t.Fatal(n, i, group)
			}
			for _, id := range group {
				if seen[id] || id < 1 || int(id) > n {
					t.Fatal(id)
				}
				seen[id] = true
			}
		}
	}
	if lo, hi := leagueBounds(1401, 2, 10); lo != 631 || hi != 770 {
		t.Fatal(lo, hi)
	}
}

func TestLeagueRoundRobin(t *testing.T) {
	for _, size := range []int{2, 3, 5, 16, 17} {
		for _, double := range []bool{false, true} {
			c := defaultLeagueConfig()
			c.GroupSize, c.Double = size, double
			ids := make([]uint64, size)
			for i := range ids {
				ids[i] = uint64(i + 1)
			}
			start := time.Date(2026, 12, 25, 22, 5, 0, 0, beijing)
			if size == 17 {
				c.Interval = 20
			}
			games := leagueSchedule(1, 1, ids, c, start)
			legs := 1
			if double {
				legs = 2
			}
			if len(games) != size*(size-1)*legs/2 {
				t.Fatal(size, len(games))
			}
			pairs := map[[2]uint64]bool{}
			played := map[[2]int]bool{}
			for _, g := range games {
				pair := [2]uint64{g.Home, g.Away}
				if g.Home == g.Away || pairs[pair] || !double && pairs[[2]uint64{g.Away, g.Home}] {
					t.Fatal(g)
				}
				pairs[pair] = true
				for _, id := range pair {
					key := [2]int{g.Round, int(id)}
					if id == 0 || played[key] {
						t.Fatal(g)
					}
					played[key] = true
				}
			}
			if double && size == 16 && (games[0].DueAt != time.Date(2026, 12, 26, 9, 0, 0, 0, beijing).Unix() || games[239].DueAt != time.Date(2026, 12, 26, 23, 30, 0, 0, beijing).Unix()) {
				t.Fatal(games[0], games[239])
			}
		}
	}
}
