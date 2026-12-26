package api

import (
	"errors"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

type friendlyRewardRequest struct {
	ContestID uint64 `json:"contest_id"`
	Round     int    `json:"round"`
}

func failFriendly(c *gin.Context, err error) {
	if errors.Is(err, game.ErrInsufficientBalance) {
		c.AbortWithStatusJSON(409, gin.H{"error": "点券不足"})
		return
	}
	if errors.Is(err, game.ErrConflict) {
		c.AbortWithStatusJSON(409, gin.H{"error": "待领取的友谊赛奖励状态已变化，请刷新"})
		return
	}
	fail(c, err)
}

func registerFriendlyReward(v1 *gin.RouterGroup, s *game.Service) {
	v1.POST("/friendly/reward/pick", func(c *gin.Context) {
		var in struct {
			friendlyRewardRequest
			Slot *int `json:"slot"`
		}
		if !decode(c, &in) {
			return
		}
		if in.Slot == nil {
			fail(c, game.ErrInvalid)
			return
		}
		state, err := s.FriendlyPick(c.GetUint64("owner"), in.ContestID, in.Round, *in.Slot)
		if err != nil {
			failFriendly(c, err)
			return
		}
		c.JSON(200, state)
	})
	for op, action := range map[string]func(uint64, uint64, int) (game.FriendlyReward, error){
		"extra": s.FriendlyExtra, "finish": s.FriendlyFinish,
	} {
		v1.POST("/friendly/reward/"+op, func(c *gin.Context) {
			var in friendlyRewardRequest
			if !decode(c, &in) {
				return
			}
			state, err := action(c.GetUint64("owner"), in.ContestID, in.Round)
			if err != nil {
				failFriendly(c, err)
				return
			}
			c.JSON(200, state)
		})
	}
}
