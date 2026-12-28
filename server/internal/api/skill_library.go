package api

import (
	"errors"
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"slices"
)

func acceptSkillChoice(c *gin.Context, f *game.PlayerFields) bool {
	if f.SkillChoice == nil {
		return true
	}
	user := c.MustGet("adminIdentity").(adminIdentity)
	if !user.Root && !slices.Contains(user.Permissions, "skills.edit") {
		c.AbortWithStatusJSON(403, gin.H{"error": "复制或新建技能库配置需要技能编辑权限"})
		return false
	}
	f.SkillOperator = user.Username
	return true
}
func registerSkillLibrary(g *gin.RouterGroup, s *game.Service) {
	g.GET("/player-skill-options", func(c *gin.Context) {
		list, err := s.PlayerSkillOptions()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, list)
	})
	g.GET("/skill-library", func(c *gin.Context) {
		list, err := s.SkillLibrary()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, list)
	})
	g.POST("/skill-library", func(c *gin.Context) {
		var in game.SkillBlueprint
		if !strictDecodeLimit(c, &in, adminFail, "技能和动画合计不得超过 192 KiB", 192<<10) {
			return
		}
		saved, err := s.SaveBlueprint(in)
		if errors.Is(err, game.ErrConflict) {
			c.AbortWithStatusJSON(409, gin.H{"error": "技能库已有同名技能或版本已更新，请刷新后选择原技能。"})
			return
		}
		if issue, ok := err.(game.SkillValidationError); ok {
			directoryError(c, issue.Error())
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, saved)
	})
	g.GET("/skill-library/animation", func(c *gin.Context) {
		cfg := studioSettings()
		c.JSON(200, gin.H{"ai": cfg.endpoint != "", "provider": cfg.label, "book": game.AnimationBook{History: []game.AnimationDraft{}}})
	})
}
