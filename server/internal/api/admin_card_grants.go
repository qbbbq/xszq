package api

import (
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func cardGrantFail(c *gin.Context, err error) {
	switch err {
	case game.ErrNotFound:
		c.AbortWithStatusJSON(404, gin.H{"error": "真人账号不存在或球员版本不可发放"})
	case game.ErrConflict:
		c.AbortWithStatusJSON(409, gin.H{"error": "发卡请求编号已用于其他请求"})
	default:
		adminFail(c, err)
	}
}

func registerAdminCardGrants(g *gin.RouterGroup, s *game.Service) {
	const path = "/players/:id/card-grants"
	g.POST(path, func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		keys := c.Request.Header.Values("Idempotency-Key")
		if err != nil || len(keys) != 1 || c.Request.URL.RawQuery != "" {
			adminFail(c, game.ErrInvalid)
			return
		}
		var in game.CardGrantInput
		if !adminDecode(c, &in, []string{"version_id", "level", "quantity", "reason"}) {
			return
		}
		grant, err := s.AdminGrantCards(id, c.GetString("adminOperator"), keys[0], in)
		if err != nil {
			cardGrantFail(c, err)
			return
		}
		c.JSON(200, grant)
	})
	g.GET(path, func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		values, queryErr := httpQuery(c)
		if err != nil || queryErr != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		page, size := 1, 10
		for key, list := range values {
			n, err := strconv.Atoi(list[0])
			if len(list) != 1 || err != nil || (key != "page" && key != "page_size") {
				adminFail(c, game.ErrInvalid)
				return
			}
			if key == "page" {
				page = n
			} else {
				size = n
			}
		}
		result, err := s.AdminCardGrants(id, page, size)
		if err != nil {
			cardGrantFail(c, err)
			return
		}
		c.JSON(200, result)
	})
}
