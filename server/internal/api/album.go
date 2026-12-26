package api

import (
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerAlbum(v1 *gin.RouterGroup, s *game.Service) {
	v1.POST("/album", func(c *gin.Context) {
		if !strictDecode(c, &struct{}{}, fail, "图鉴请求过大") {
			return
		}
		view, err := s.Album(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, view)
	})
	v1.POST("/album/collect", func(c *gin.Context) {
		var in game.AlbumInput
		if !strictDecode(c, &in, fail, "入册请求过大") {
			return
		}
		if len(c.Request.Header.Values("Idempotency-Key")) != 1 {
			fail(c, game.ErrInvalid)
			return
		}
		out, err := s.CollectAlbum(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"), in)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, out)
	})
	v1.POST("/album/equip", func(c *gin.Context) {
		var in game.AlbumEquip
		if !strictDecode(c, &in, fail, "装备请求过大") {
			return
		}
		view, err := s.EquipAlbum(c.GetUint64("owner"), in)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, view)
	})
}

func registerAdminAlbum(g *gin.RouterGroup, s *game.Service) {
	g.GET("/album", func(c *gin.Context) {
		config, err := s.AlbumConfig()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, config)
	})
	g.PUT("/album", func(c *gin.Context) {
		var in game.AlbumConfig
		if !strictDecodeLimit(c, &in, adminFail, "收藏配置超过 1 MiB", 1<<20) {
			return
		}
		config, err := s.SaveAlbumConfig(in, c.GetString("adminOperator"))
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, config)
	})
	g.GET("/album/records", func(c *gin.Context) {
		owner, err := strconv.ParseUint(c.Query("owner"), 10, 64)
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		out, err := s.AlbumRecords(owner)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	})
	g.GET("/album/sources", func(c *gin.Context) {
		items, err := s.AlbumSources()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
	g.GET("/album/audits", func(c *gin.Context) {
		items, err := s.AlbumAudits()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
}
