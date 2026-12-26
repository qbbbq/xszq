package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerLineup(v1 *gin.RouterGroup, s *game.Service) {
	v1.GET("/lineup", func(c *gin.Context) {
		state, err := s.Lineup(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, state)
	})
	v1.POST("/lineup/recommend", func(c *gin.Context) {
		var in struct {
			FormationID  uint64 `json:"formation_id"`
			StartersOnly bool   `json:"starters_only"`
		}
		if !decode(c, &in) {
			return
		}
		result, err := s.RecommendLineup(c.GetUint64("owner"), in.FormationID, in.StartersOnly)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, result)
	})
	v1.POST("/lineup", func(c *gin.Context) {
		var in game.LineupInput
		if !decode(c, &in) {
			return
		}
		score, err := s.SaveLineup(c.GetUint64("owner"), in)
		switch err {
		case nil:
			c.JSON(200, gin.H{"score": score, "slots": in.Slots})
		case game.ErrConflict:
			c.JSON(409, gin.H{"error": "球队或阵型已变化，请重新同步后布阵"})
		case game.ErrInvalid:
			c.JSON(400, gin.H{"error": "请检查七名首发的归属、位置和重复球员"})
		default:
			fail(c, err)
		}
	})
}
