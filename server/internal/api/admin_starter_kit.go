package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerAdminStarterKit(g *gin.RouterGroup, s *game.Service) {
	group := g.Group("/starter-kit", func(c *gin.Context) {
		if c.Request.URL.RawQuery != "" {
			adminFail(c, game.ErrInvalid)
		}
	})
	group.GET("/options", func(c *gin.Context) {
		out, err := s.StarterKitOptions()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
	group.GET("", func(c *gin.Context) {
		out, err := s.StarterKit()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
	group.PUT("", func(c *gin.Context) {
		var in game.StarterKit
		if !strictDecodeLimit(c, &in, adminFail, "初始背包请求体超过 128 KiB", 128<<10) {
			return
		}
		out, err := s.SaveStarterKit(in)
		if err == game.ErrConflict {
			c.AbortWithStatusJSON(409, gin.H{"error": "初始背包配置已更新，请刷新后重试"})
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
}
