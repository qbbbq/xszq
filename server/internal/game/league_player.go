package game

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Do not serialize the season or query match counts in the player status path.
type LeaguePlayerView struct {
	Division int    `json:"division,omitempty"`
	Slots    int    `json:"slots,omitempty"`
	Message  string `json:"message"`
	Schedule string `json:"schedule"`
	SeasonID uint64 `json:"season_id,omitempty"`
}

func (c LeagueConfig) estimatedEnd(start time.Time) time.Time {
	return start.Add(time.Duration((c.rounds()-1)*c.Interval) * time.Minute)
}

func weeklyLeagueReference() string {
	c := defaultLeagueConfig()
	start, _ := time.Parse("15:04", c.StartTime)
	return fmt.Sprintf("常规周赛参考（北京时间，日期待定）\n报名：周一 00:00 至 周五 %s\n首轮开赛：周六 %s\n预计结束：周六 %s\n结果公布：周日 00:00",
		c.CloseTime, c.StartTime, c.estimatedEnd(start).Format("15:04"))
}

func (season gameLeagueSeason) releaseTime() time.Time {
	return leagueTime(time.Unix(season.GroupAt, 0), "00:00").AddDate(0, 0, 2)
}

func (season gameLeagueSeason) published(now time.Time) bool {
	return season.Phase == "rest" && !now.Before(season.releaseTime())
}

func (s *Service) leaguePlayer(owner uint64, now time.Time) (LeaguePlayerView, error) {
	var season gameLeagueSeason
	err := s.db.Where("active = ?", true).Take(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return LeaguePlayerView{Message: "联赛尚未开启", Schedule: weeklyLeagueReference()}, nil
	}
	if err != nil {
		return LeaguePlayerView{}, err
	}
	saturday := leagueTime(time.Unix(season.GroupAt, 0), "00:00").AddDate(0, 0, 1)
	start := leagueTime(saturday, season.Config.StartTime)
	const stamp = "2006-01-02 15:04"
	view := LeaguePlayerView{Schedule: fmt.Sprintf("北京时间\n报名：%s 至 %s\n首轮开赛：%s\n预计结束：%s\n结果公布：%s",
		time.Unix(season.OpenAt, 0).In(beijing).Format(stamp), time.Unix(season.CloseAt, 0).In(beijing).Format(stamp),
		start.Format(stamp), season.Config.estimatedEnd(start).Format(stamp), season.releaseTime().Format(stamp))}
	switch {
	case now.Unix() < season.OpenAt:
		view.Message = "联赛尚未开启"
	case season.published(now):
		view.Message = "联赛结果已公布"
	case !now.Before(saturday):
		view.Message = "比赛进行中"
	case now.Unix() >= season.CloseAt || season.Phase != "signup":
		view.Message = "报名已截止"
	case season.Paused:
		view.Message = "报名已暂停"
	default:
		var n int64
		if err := s.db.Model(&gameLeagueEntry{}).Where("season_id = ? AND owner_id = ?", season.ID, owner).Count(&n).Error; err != nil {
			return LeaguePlayerView{}, err
		}
		if season.Config.Divisions != nil {
			levels, err := leagueTiers(s.db, &season, []uint64{owner})
			if err != nil {
				return LeaguePlayerView{}, err
			}
			view.Division = max(1, levels[owner])
			view.Slots = min(2, season.Config.GroupSize/4)
		}
		view.Message = "已报名"
		if n == 0 {
			view.Message, view.SeasonID = "联赛报名", season.ID
		}
	}
	return view, nil
}

func (s *Service) LeaguePlayer(owner, joinID uint64) (LeaguePlayerView, error) {
	if joinID != 0 {
		if !safeCatalogID(joinID) {
			return LeaguePlayerView{}, ErrInvalid
		}
		if err := s.joinLeague(joinID, owner, time.Now()); err != nil && !errors.Is(err, ErrConflict) {
			return LeaguePlayerView{}, err
		}
	}
	return s.leaguePlayer(owner, time.Now())
}
