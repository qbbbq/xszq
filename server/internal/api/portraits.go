package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerAdminPortraits(g *gin.RouterGroup, s *game.Service) {
	g.POST("/portrait-pairs", func(c *gin.Context) {
		var in game.PortraitPairUpload
		if !strictDecodeLimit(c, &in, adminFail, "双版头像请求体超过 768 KiB", 768<<10) {
			return
		}
		pair, err := s.UploadPortraitPair(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, pair)
	})
	g.POST("/portraits", func(c *gin.Context) {
		var in game.PortraitUpload
		if !strictDecodeLimit(c, &in, adminFail, "头像请求体超过 384 KiB", 384<<10) {
			return
		}
		file, err := s.UploadPortrait(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"file": file})
	})
	g.PUT("/players/:id/portrait", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, err)
			return
		}
		var in struct {
			File            string  `json:"file"`
			Previous        string  `json:"previous"`
			PreviousDefault *bool   `json:"previous_default" optional:"true"`
			PairID          *string `json:"pair_id" optional:"true"`
			PreviousPairID  *string `json:"previous_pair_id" optional:"true"`
		}
		if !strictDecodeLimit(c, &in, adminFail, "请求体过大", 8192) {
			return
		}
		if in.PairID != nil || in.PreviousPairID != nil || in.PreviousDefault != nil {
			if in.PairID == nil || in.PreviousPairID == nil {
				adminFail(c, game.ErrInvalid)
				return
			}
			err = s.SetPlayerPortraitChoice(id, in.File, game.PortraitChange{Previous: in.Previous, PreviousDefault: in.PreviousDefault, PairID: *in.PairID, PreviousPairID: *in.PreviousPairID})
		} else {
			err = s.SetPlayerPortrait(id, in.File, in.Previous)
		}
		if err != nil {
			if err == game.ErrConflict {
				c.AbortWithStatusJSON(409, gin.H{"error": "头像已变化，请刷新后重新确认"})
				return
			}
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"file": in.File})
	})
}

func registerPortraits(g *gin.RouterGroup, s *game.Service) {
	g.GET("/portraits/:file", func(c *gin.Context) {
		data, _, err := s.Portrait(c.Param("file"))
		if err != nil {
			fail(c, err)
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(200, "image/png", data)
	})
	g.GET("/portrait-credits/:file", func(c *gin.Context) {
		_, credits, err := s.Portrait(c.Param("file"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, credits)
	})
}
