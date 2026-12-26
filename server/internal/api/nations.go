package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"strconv"
)

func nationParam(c *gin.Context, key string) (uint64, error) {
	q, err := httpQuery(c)
	if err != nil || len(q) != 1 || len(q[key]) != 1 {
		return 0, game.ErrInvalid
	}
	id, err := strconv.ParseUint(q.Get(key), 10, 53)
	if err != nil {
		return 0, game.ErrInvalid
	}
	return id, nil
}

func registerNationAdmin(g *gin.RouterGroup, s *game.Service) {
	g.GET("/nations", func(c *gin.Context) {
		seasons, err := s.Nations()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"seasons": seasons})
	})
	g.PUT("/nations", func(c *gin.Context) {
		var in struct {
			Action string            `json:"action"`
			Season game.NationSeason `json:"season"`
		}
		if !strictDecodeLimit(c, &in, adminFail, "国家挑战赛配置过大", 512<<10) {
			return
		}
		out, err := s.SaveNation(in.Action, in.Season)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
	g.GET("/nations/records", func(c *gin.Context) {
		id, err := nationParam(c, "season")
		if err != nil || id == 0 {
			adminFail(c, game.ErrInvalid)
			return
		}
		out, err := s.NationHistory(0, id)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
}

func registerNations(g *gin.RouterGroup, s *game.Service) {
	g.GET("/nations", func(c *gin.Context) {
		out, err := s.Nation(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, out)
	})
	for _, action := range []string{"buy", "play"} {
		g.POST("/nations/"+action, func(c *gin.Context) {
			var in struct {
				Season     uint64 `json:"season"`
				Difficulty int    `json:"difficulty"`
			}
			if len(c.Request.Header.Values("Idempotency-Key")) != 1 {
				fail(c, game.ErrInvalid)
				return
			}
			if !strictDecode(c, &in, fail, "挑战请求过大") {
				return
			}
			out, err := s.NationAction(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"), action, in.Season, in.Difficulty)
			if err != nil {
				fail(c, err)
				return
			}
			c.JSON(200, out)
		})
	}
	g.GET("/nations/history", func(c *gin.Context) {
		id, err := nationParam(c, "season")
		if err != nil {
			fail(c, err)
			return
		}
		out, err := s.NationHistory(c.GetUint64("owner"), id)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, out)
	})
	g.GET("/nations/replay", func(c *gin.Context) {
		id, err := nationParam(c, "id")
		if err != nil || id == 0 {
			fail(c, game.ErrInvalid)
			return
		}
		out, err := s.NationReplay(c.GetUint64("owner"), id)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, out)
	})
}
