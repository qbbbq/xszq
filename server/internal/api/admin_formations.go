package api

import (
	"errors"
	"football/internal/attributes"
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func formationFail(c *gin.Context, err error) {
	var business *game.FormationError
	if errors.As(err, &business) {
		code := 400
		if errors.Is(err, game.ErrNotFound) {
			code = 404
		}
		if errors.Is(err, game.ErrConflict) {
			code = 409
		}
		c.AbortWithStatusJSON(code, gin.H{"error": business.Message})
		return
	}
	switch {
	case errors.Is(err, game.ErrInvalid):
		c.AbortWithStatusJSON(400, gin.H{"error": "阵型参数不符合要求，请检查站位、属性规则和请求格式"})
	case errors.Is(err, game.ErrNotFound):
		c.AbortWithStatusJSON(404, gin.H{"error": "阵型模板不存在"})
	case errors.Is(err, game.ErrConflict):
		c.AbortWithStatusJSON(409, gin.H{"error": "阵型名称或引用发生冲突，请刷新后重试"})
	default:
		adminFail(c, err)
	}
}

func registerAdminFormations(g *gin.RouterGroup, s *game.Service) {
	g.GET("/formations", func(c *gin.Context) {
		q := game.FormationQuery{Page: 1, PageSize: 20}
		values, err := httpQuery(c)
		if err != nil {
			formationFail(c, game.ErrInvalid)
			return
		}
		for key, list := range values {
			if len(list) != 1 {
				formationFail(c, game.ErrInvalid)
				return
			}
			value := list[0]
			switch key {
			case "keyword":
				q.Keyword = value
			case "enabled":
				if value != "true" && value != "false" {
					formationFail(c, game.ErrInvalid)
					return
				}
				b := value == "true"
				q.Enabled = &b
			case "page", "page_size":
				n, err := strconv.Atoi(value)
				if err != nil || n < 1 {
					formationFail(c, game.ErrInvalid)
					return
				}
				if key == "page" {
					q.Page = n
				} else {
					q.PageSize = n
				}
			default:
				formationFail(c, game.ErrInvalid)
				return
			}
		}
		result, err := s.ListFormations(q)
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(200, result)
	})
	g.GET("/formations/places", func(c *gin.Context) {
		c.JSON(200, gin.H{"items": game.FormationPlaces()})
	})
	g.GET("/formations/options", func(c *gin.Context) {
		result, err := s.FormationOptions()
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": result})
	})
	g.GET("/formations/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			formationFail(c, err)
			return
		}
		result, err := s.Formation(id)
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(200, result)
	})
	g.POST("/formations", func(c *gin.Context) {
		var input game.FormationInput
		if !formationDecode(c, &input) {
			return
		}
		result, err := s.SaveFormation(0, input)
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(201, result)
	})
	g.PUT("/formations/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			formationFail(c, err)
			return
		}
		var input game.FormationInput
		if !formationDecode(c, &input) {
			return
		}
		result, err := s.SaveFormation(id, input)
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(200, result)
	})
	g.POST("/formations/:id/copy", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			formationFail(c, err)
			return
		}
		var input struct{}
		if !formationDecode(c, &input) {
			return
		}
		result, err := s.CopyFormation(id)
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(201, result)
	})
	g.DELETE("/formations/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			formationFail(c, err)
			return
		}
		if err := s.DeleteFormation(id); err != nil {
			formationFail(c, err)
			return
		}
		c.Status(204)
	})
	g.POST("/formations/preview", func(c *gin.Context) {
		var input struct {
			LeftID         uint64             `json:"left_id"`
			RightID        uint64             `json:"right_id"`
			BaseStats      []int              `json:"base_stats" optional:"true"`
			BaseAttributes *attributes.Values `json:"base_attributes" optional:"true"`
		}
		if !formationDecode(c, &input) {
			return
		}
		var result game.FormationPreview
		var err error
		if input.BaseAttributes != nil && input.BaseStats == nil {
			result, err = s.PreviewFormationAttributes(input.LeftID, input.RightID, *input.BaseAttributes)
		} else if input.BaseAttributes == nil {
			result, err = s.PreviewFormations(input.LeftID, input.RightID, input.BaseStats)
		} else {
			err = game.ErrInvalid
		}
		if err != nil {
			formationFail(c, err)
			return
		}
		c.JSON(200, result)
	})
}
