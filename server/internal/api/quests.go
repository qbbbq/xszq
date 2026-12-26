package api

import (
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerQuestAdmin(g *gin.RouterGroup, s *game.Service) {
	g.GET("/quests", func(c *gin.Context) {
		cfg, err := s.QuestConfig()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, cfg)
	})
	g.PUT("/quests", func(c *gin.Context) {
		var in game.QuestConfig
		if !strictDecodeLimit(c, &in, adminFail, "任务配置超过 512 KiB", 512<<10) {
			return
		}
		out, err := s.SaveQuestConfig(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
	g.GET("/quests/records", func(c *gin.Context) {
		q, err := httpQuery(c)
		if err != nil || len(q) != 1 || len(q["owner_id"]) != 1 {
			adminFail(c, game.ErrInvalid)
			return
		}
		id, err := strconv.ParseUint(q.Get("owner_id"), 10, 53)
		if err != nil || id == 0 {
			adminFail(c, game.ErrInvalid)
			return
		}
		history, err := s.Quests(id, true)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, history)
	})
}

func registerQuests(g *gin.RouterGroup, s *game.Service) {
	g.GET("/quests", func(c *gin.Context) {
		result, err := s.Quests(c.GetUint64("owner"), false)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, result.State)
	})
	redeem := func(c *gin.Context, in game.QuestRequest) {
		if len(c.Request.Header.Values("Idempotency-Key")) != 1 {
			fail(c, game.ErrInvalid)
			return
		}
		out, err := s.RedeemQuest(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"), in)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, out)
	}
	g.POST("/quests/claim", func(c *gin.Context) {
		var in struct {
			ID     string `json:"id"`
			Period string `json:"period"`
		}
		if strictDecode(c, &in, fail, "任务请求过大") {
			redeem(c, game.QuestRequest{Kind: "claim", ID: in.ID, Period: in.Period})
		}
	})
	g.POST("/quests/draw", func(c *gin.Context) {
		var in struct {
			Count  int `json:"count"`
			Offset int `json:"offset"`
		}
		if strictDecode(c, &in, fail, "抽卡请求过大") {
			redeem(c, game.QuestRequest{Kind: "draw", Count: in.Count, Offset: in.Offset})
		}
	})
	g.POST("/quests/mail", func(c *gin.Context) {
		var in struct {
			ID        uint64 `json:"id"`
			ThroughID uint64 `json:"through_id"`
		}
		if strictDecode(c, &in, fail, "附件请求过大") {
			redeem(c, game.QuestRequest{Kind: "mail", MailID: in.ID, ThroughID: in.ThroughID})
		}
	})
}
