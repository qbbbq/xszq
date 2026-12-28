package game

import (
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

var beijing = time.FixedZone("北京时间", 8*3600)

type LeagueConfig struct {
	Divisions *leagueDivisions `json:"divisions,omitempty"`
	Name      string           `json:"name"`
	GroupSize int              `json:"group_size"`
	Double    bool             `json:"double"`
	CloseTime string           `json:"close_time"`
	GroupTime string           `json:"group_time"`
	StartTime string           `json:"start_time"`
	Interval  int              `json:"interval_minutes"`
	Win       int              `json:"win"`
	Draw      int              `json:"draw"`
	Loss      int              `json:"loss"`
	Fill      bool             `json:"fill"`
	Generate  bool             `json:"generate"`
	Spread    int              `json:"spread"`
	AutoNext  bool             `json:"auto_next"`
}

func defaultLeagueConfig() LeagueConfig {
	return LeagueConfig{
		Name: "第1赛季联赛", GroupSize: 16, Double: true,
		CloseTime: "22:00", GroupTime: "22:05", StartTime: "09:00", Interval: 30,
		Win: 3, Draw: 1, Fill: true, Generate: true, Spread: 10, AutoNext: true,
	}
}

func (c LeagueConfig) validate() error {
	if strings.TrimSpace(c.Name) == "" || c.GroupSize < 2 || c.GroupSize > 256 || c.Spread < 0 || c.Spread > 100 || min(c.Win, c.Draw, c.Loss) < 0 || max(c.Win, c.Draw, c.Loss) > 10000 {
		return formationError(ErrInvalid, "请检查联赛名称、每组人数（2～256）、浮动比例和积分")
	}
	if c.Interval < 1 || c.Interval > 1440 || c.CloseTime >= c.GroupTime {
		return formationError(ErrInvalid, "请设置有效的轮次间隔，分组须晚于报名截止")
	}
	for _, clock := range []string{c.CloseTime, c.GroupTime, c.StartTime} {
		if _, err := time.Parse("15:04", clock); err != nil || len(clock) != 5 {
			return formationError(ErrInvalid, "请使用 HH:mm 时间格式")
		}
	}
	start, _ := time.Parse("15:04", c.StartTime)
	if start.Hour()*60+start.Minute()+(c.rounds()-1)*c.Interval >= 1440 {
		return formationError(ErrInvalid, "全部轮次必须排在周六，请缩短间隔或提前开赛")
	}
	return nil
}

func (c LeagueConfig) rounds() int {
	rounds := c.GroupSize + c.GroupSize%2 - 1
	if c.Double {
		rounds *= 2
	}
	return rounds
}

func leagueTime(day time.Time, clock string) time.Time {
	y, m, d := day.In(beijing).Date()
	t, _ := time.Parse("15:04", clock) // Config validated before season creation.
	return time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, beijing)
}

func (c LeagueConfig) deadlines(open time.Time) (time.Time, time.Time) {
	day := open.In(beijing)
	friday := day.AddDate(0, 0, 4-(int(day.Weekday())+6)%7)
	closeAt := leagueTime(friday, c.CloseTime)
	return closeAt, leagueTime(closeAt, c.GroupTime)
}

func splitLeagueGroups(ids []uint64, size int) [][]uint64 {
	ids = slices.Clone(ids)
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	groups := make([][]uint64, (len(ids)+size-1)/size)
	for i, id := range ids {
		g := i % len(groups)
		groups[g] = append(groups[g], id)
	}
	return groups
}

func leagueBounds(sum, count, spread int) (int, int) {
	den := count * 100
	return (sum*(100-spread) + den - 1) / den, sum * (100 + spread) / den
}

type gameLeagueMatch struct {
	SeasonID uint64 `gorm:"primaryKey;autoIncrement:false;index:league_pending,priority:1"`
	GroupNo  int    `gorm:"primaryKey;autoIncrement:false"`
	Round    int    `gorm:"primaryKey;autoIncrement:false"`
	Ordinal  int    `gorm:"primaryKey;autoIncrement:false"`
	Home     uint64
	Away     uint64
	DueAt    int64  `gorm:"index:league_pending,priority:3"`
	Done     bool   `gorm:"not null;default:false;index:league_pending,priority:2"`
	Snapshot []byte `gorm:"size:16777215"`
	Report   []byte `gorm:"size:16777215"`
	Summary  []byte
}

func leagueSchedule(season uint64, group int, ids []uint64, c LeagueConfig, grouped time.Time) []gameLeagueMatch {
	ring := slices.Clone(ids)
	if len(ring)%2 != 0 {
		ring = append(ring, 0) // Bye
	}
	n := len(ring)
	rounds := c.rounds()
	start := leagueTime(grouped.In(beijing).AddDate(0, 0, 1), c.StartTime)
	var games []gameLeagueMatch
	for r := 0; r < rounds; r++ {
		due := start.Add(time.Duration(r*c.Interval) * time.Minute).Unix()
		ordinal := 0
		for i := 0; i < n/2; i++ {
			a, b := ring[i], ring[n-1-i]
			if a == 0 || b == 0 {
				continue
			}
			if (r >= n-1) != (i == 0 && r%(n-1)%2 == 1) {
				a, b = b, a
			}
			ordinal++
			games = append(games, gameLeagueMatch{SeasonID: season, GroupNo: group, Round: r + 1, Ordinal: ordinal, Home: a, Away: b, DueAt: due})
		}
		last := ring[n-1]
		copy(ring[2:], ring[1:n-1])
		ring[1] = last
	}
	return games
}
