package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerPlayerImports(g *gin.RouterGroup, s *game.Service) {
	imports := g.Group("/player-imports", func(c *gin.Context) {
		if c.Request.URL.RawQuery != "" {
			adminFail(c, game.ErrInvalid)
		}
	})
	imports.GET("", func(c *gin.Context) {
		items, err := s.PlayerImports()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
	decode := func(c *gin.Context, in *game.PlayerImportRequest) bool {
		return strictDecodeLimit(c, in, adminFail, "导入请求体超过 1 MiB", 1<<20)
	}
	imports.POST("/preview", func(c *gin.Context) {
		var in game.PlayerImportRequest
		if !decode(c, &in) {
			return
		}
		items, err := s.PreviewPlayerImports(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
	imports.POST("", func(c *gin.Context) {
		var in game.PlayerImportRequest
		if !decode(c, &in) {
			return
		}
		result, err := s.ImportPlayers(in)
		if err == game.ErrConflict {
			c.AbortWithStatusJSON(409, gin.H{"error": "批次键已用于其他内容，或球员身份冲突，请重新预览"})
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, result)
	})
}
