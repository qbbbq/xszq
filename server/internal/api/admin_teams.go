package api

import (
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerAdminTeams(g *gin.RouterGroup, s *game.Service) {
	registerBotProfiles(g, s)
	manage := func(remove bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			var in struct {
				IDs []uint64 `json:"ids"`
			}
			if !adminDecode(c, &in, []string{"ids"}) {
				return
			}
			rows, err := s.ManageBots(in.IDs, remove)
			if err != nil {
				adminFail(c, err)
				return
			}
			c.JSON(200, gin.H{"items": rows})
		}
	}
	g.POST("/teams/regenerate", manage(false))
	g.POST("/teams/delete", manage(true))
	g.GET("/teams/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, err)
			return
		}
		detail, err := s.TeamDetail(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, detail)
	})
	g.POST("/teams/reroll", func(c *gin.Context) {
		var in struct {
			RequestID string `json:"request_id"`
			Index     int    `json:"index"`
		}
		if !adminDecode(c, &in, []string{"request_id", "index"}) {
			return
		}
		rows, err := s.RerollBot(c.GetString("adminToken"), in.RequestID, in.Index)
		if err != nil {
			if err == game.ErrConflict || err == game.ErrNotFound {
				c.JSON(409, gin.H{"error": "预览已失效或已保存，请重新生成"})
			} else {
				formationFail(c, err)
			}
			return
		}
		c.JSON(200, gin.H{"items": rows})
	})
	g.GET("/teams", func(c *gin.Context) {
		q := game.TeamQuery{Page: 1, High: 6993}
		values, err := httpQuery(c)
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		for key, list := range values {
			if len(list) != 1 {
				adminFail(c, game.ErrInvalid)
				return
			}
			switch key {
			case "page":
				q.Page, err = strconv.Atoi(list[0])
			case "low":
				q.Low, err = strconv.Atoi(list[0])
			case "high":
				q.High, err = strconv.Atoi(list[0])
			case "formation_id":
				q.FormationID, err = adminID(list[0])
			case "kind":
				q.Kind = list[0]
			case "keyword":
				q.Keyword = list[0]
			default:
				err = game.ErrInvalid
			}
			if err != nil {
				adminFail(c, game.ErrInvalid)
				return
			}
		}
		page, err := s.ListTeams(q)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, page)
	})
	batch := func(confirm bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			fields := []string{"request_id"}
			if !confirm {
				fields = append(fields, "low", "high", "tolerance", "quantity", "style", "formation_id", "manager", "club", "preview")
			}
			var in game.BotInput
			if !adminDecode(c, &in, fields) {
				return
			}
			items, err := s.BotBatch(c.GetString("adminToken"), in, confirm)
			if err != nil {
				if err == game.ErrConflict || err == game.ErrNotFound {
					c.JSON(409, gin.H{"error": "本批次已失效或参数已变化，请重新生成"})
				} else {
					adminFail(c, err)
				}
				return
			}
			c.JSON(200, gin.H{"items": items})
		}
	}
	g.POST("/teams/generate", batch(false))
	g.POST("/teams/confirm", batch(true))
}
