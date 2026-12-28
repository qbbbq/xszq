package api

import (
	"errors"
	"strconv"

	"football/internal/game"
	"football/internal/match"
	"github.com/gin-gonic/gin"
)

func registerAdminContests(g *gin.RouterGroup, s *game.Service) {
	status := func(c *gin.Context) {
		view, err := s.LeagueAdmin()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, view)
	}
	g.GET("/league", status)
	g.POST("/league", func(c *gin.Context) {
		var in struct {
			ID      uint64 `json:"id"`
			Action  string `json:"action"`
			Round   int    `json:"round"`
			Confirm bool   `json:"confirm"`
		}
		if !adminDecode(c, &in, []string{"id", "action", "round", "confirm"}) {
			return
		}
		if !in.Confirm {
			adminFail(c, game.ErrInvalid)
			return
		}
		if err := s.ControlLeague(in.Action, in.ID, in.Round); err != nil {
			var business *game.FormationError
			switch {
			case errors.As(err, &business):
				c.JSON(409, gin.H{"error": business.Message})
			case errors.Is(err, game.ErrConflict):
				c.JSON(409, gin.H{"error": "当前联赛状态或时间不允许此操作，请刷新"})
			default:
				adminFail(c, err)
			}
			return
		}
		status(c)
	})
	g.GET("/contests", func(c *gin.Context) {
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil {
			fail(c, game.ErrInvalid)
			return
		}
		rows, err := s.ContestHistory(0, c.Query("kind"), page)
		contestResponse(c, gin.H{"items": rows}, err)
	})
	g.GET("/contests/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			fail(c, game.ErrInvalid)
			return
		}
		result, err := s.ContestDetails(id)
		contestResponse(c, result, err)
	})
}

func contestResponse(c *gin.Context, data any, err error) {
	var business *game.FormationError
	switch {
	case err == nil:
		c.JSON(200, data)
	case errors.As(err, &business) && errors.Is(err, game.ErrConflict):
		c.JSON(409, gin.H{"error": business.Message})
	case errors.Is(err, game.ErrConflict):
		c.JSON(409, gin.H{"error": "赛前信息已变化或过期，请重新查看对手"})
	case errors.Is(err, game.ErrNotFound):
		c.JSON(404, gin.H{"error": "比赛或球队不存在"})
	case errors.As(err, &business):
		c.JSON(400, gin.H{"error": business.Message})
	default:
		fail(c, err)
	}
}

func registerContests(g *gin.RouterGroup, s *game.Service) {
	g.POST("/friendly-daily", func(c *gin.Context) {
		if !decode(c, &struct{}{}) {
			return
		}
		c.Header("Cache-Control", "no-store")
		q, err := s.FriendlyDaily(c.GetUint64("owner"))
		contestResponse(c, q, err)
	})
	g.POST("/managers", func(c *gin.Context) {
		var in struct {
			Page int `json:"page"`
		}
		if decode(c, &in) {
			page, err := s.Managers(c.GetUint64("owner"), in.Page)
			contestResponse(c, page, err)
		}
	})
	g.POST("/visit", func(c *gin.Context) {
		var in struct {
			ID uint64 `json:"id"`
		}
		if decode(c, &in) {
			team, err := s.VisitTeam(c.GetUint64("owner"), in.ID)
			contestResponse(c, team, err)
		}
	})
	g.POST("/league/history", func(c *gin.Context) {
		var in struct {
			Page int `json:"page"`
		}
		if !decode(c, &in) {
			return
		}
		c.Header("Cache-Control", "no-store")
		out, err := s.LeagueHistory(c.GetUint64("owner"), in.Page)
		contestResponse(c, out, err)
	})
	g.POST("/league/results", func(c *gin.Context) {
		var in struct {
			SeasonID uint64 `json:"season_id"`
		}
		if !decode(c, &in) {
			return
		}
		out, err := s.LeagueResults(c.GetUint64("owner"), in.SeasonID)
		if errors.Is(err, game.ErrNotFound) {
			c.JSON(404, gin.H{"error": "暂无已公布的参赛记录"})
			return
		}
		contestResponse(c, out, err)
	})
	g.POST("/league/replay", func(c *gin.Context) {
		var in struct {
			SeasonID uint64 `json:"season_id"`
			Round    int    `json:"round"`
		}
		if !decode(c, &in) {
			return
		}
		raw, err := s.LeagueReplay(c.GetUint64("owner"), in.SeasonID, in.Round)
		if err != nil {
			contestResponse(c, nil, err)
			return
		}
		c.Data(200, "application/json", raw)
	})
	league := func(c *gin.Context, joinID uint64) {
		c.Header("Cache-Control", "no-store")
		view, err := s.LeaguePlayer(c.GetUint64("owner"), joinID)
		contestResponse(c, view, err)
	}
	g.POST("/league", func(c *gin.Context) {
		if decode(c, &struct{}{}) {
			league(c, 0)
		}
	})
	g.POST("/league/join", func(c *gin.Context) {
		var in struct {
			SeasonID uint64 `json:"season_id"`
		}
		if !decode(c, &in) {
			return
		}
		if in.SeasonID == 0 {
			fail(c, game.ErrInvalid)
			return
		}
		league(c, in.SeasonID)
	})
	g.POST("/opponents", func(c *gin.Context) {
		var in struct {
			Page    int    `json:"page"`
			Keyword string `json:"keyword"`
			Kind    string `json:"kind"`
			Low     int    `json:"low"`
			High    int    `json:"high"`
			Desc    bool   `json:"desc"`
		}
		if !decode(c, &in) {
			return
		}
		page, err := s.Opponents(c.GetUint64("owner"), game.TeamQuery{Page: in.Page, Low: in.Low, High: in.High, Keyword: in.Keyword, Kind: in.Kind}, in.Desc)
		contestResponse(c, page, err)
	})
	g.POST("/preview", func(c *gin.Context) {
		var in struct {
			Kind     string `json:"kind"`
			Opponent uint64 `json:"opponent"`
		}
		if !decode(c, &in) {
			return
		}
		result, err := s.PreviewContest(c.GetUint64("owner"), in.Kind, in.Opponent)
		contestResponse(c, result, err)
	})
	g.POST("/history", func(c *gin.Context) {
		var in struct {
			Page int    `json:"page"`
			Kind string `json:"kind"`
		}
		if !decode(c, &in) {
			return
		}
		rows, err := s.ContestHistory(c.GetUint64("owner"), in.Kind, in.Page)
		contestResponse(c, gin.H{"items": rows}, err)
	})
	for _, op := range []string{"start", "replay"} {
		g.POST("/"+op, func(c *gin.Context) {
			var in struct {
				ID uint64 `json:"id"`
			}
			if !decode(c, &in) {
				return
			}
			if op == "start" {
				result, err := s.StartContest(c.GetUint64("owner"), in.ID)
				// Only opt-in clients consume the post-settlement roster. A failed
				// read must not turn a committed kickoff into a retryable write.
				if err == nil && c.Query("snapshot") == "1" {
					if state, readErr := s.Snapshot(c.GetUint64("owner")); readErr == nil {
						c.JSON(200, struct {
							match.Report
							Team any `json:"team_snapshot"`
						}{result, compactTeam(state, c.Query("catalog"))})
						return
					}
				}
				contestResponse(c, result, err)
			} else {
				result, err := s.ContestReplay(c.GetUint64("owner"), in.ID)
				contestResponse(c, result, err)
			}
		})
	}
}
