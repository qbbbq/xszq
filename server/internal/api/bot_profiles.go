package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerBotProfiles(g *gin.RouterGroup, s *game.Service) {
	fail := func(c *gin.Context, err error) {
		if err == game.ErrConflict {
			c.AbortWithStatusJSON(409, gin.H{"error": "电脑资料已变化或账号不可用，请刷新后重试"})
			return
		}
		adminFail(c, err)
	}
	g.POST("/teams/profiles/preview", func(c *gin.Context) {
		var in struct {
			IDs []uint64 `json:"ids"`
		}
		if !strictDecode(c, &in, adminFail, "请求体过大") {
			return
		}
		items, err := s.PreviewBotProfiles(in.IDs)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
	g.PUT("/teams/profiles", func(c *gin.Context) {
		var in struct {
			Items []game.BotProfileChange `json:"items"`
		}
		if !strictDecodeLimit(c, &in, adminFail, "请求体过大", 512<<10) {
			return
		}
		if err := s.UpdateBotProfiles(in.Items); err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"updated": len(in.Items)})
	})
}
