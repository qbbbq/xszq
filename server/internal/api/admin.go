package api

import (
	"errors"
	"net/url"
	"strings"

	"football/internal/attributes"
	"football/internal/game"
	"football/internal/match"
	"github.com/gin-gonic/gin"
)

var adminPlayerFields = []string{"name", "quality", "positions", "rating", "level", "country", "club", "base_stats", "skill", "skill_level",
	"birthday", "birthday_note", "bio", "portrait_file", "portrait_default", "skill_description"}

func adminFail(c *gin.Context, err error) {
	code, message := 503, "管理服务暂不可用"
	switch {
	case errors.Is(err, game.ErrInvalid):
		code, message = 400, "参数不符合要求，请检查必填项、位置及数值范围"
	case errors.Is(err, game.ErrUnauthorized):
		code, message = 401, "管理员账号密码错误或登录已失效"
	case errors.Is(err, game.ErrNotFound):
		code, message = 404, "球员版本不存在"
	case errors.Is(err, game.ErrProtected):
		code, message = 409, "不能修改绑定技能或删除受保护的球员版本"
	case errors.Is(err, game.ErrConflict):
		code, message = 409, "版本编号、版本代码或同球员互斥品质冲突"
	case errors.Is(err, errAdminDisabled):
		message = "管理功能尚未配置，请设置管理员账号和密码"
	}
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func httpQuery(c *gin.Context) (url.Values, error) {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, game.ErrInvalid
	}
	return values, nil
}

func registerAdmin(r *gin.Engine, s *game.Service, options AdminOptions) {
	auth := newAdminAuth(options)
	auth.service = s
	g := r.Group("/admin/api", func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	g.POST("/login", func(c *gin.Context) {
		if !auth.enabled {
			adminFail(c, errAdminDisabled)
			return
		}
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if !adminDecode(c, &in, []string{"username", "password"}) {
			return
		}
		token, err := auth.login(in.Username, in.Password)
		if err != nil {
			adminFail(c, err)
			return
		}
		id, err := auth.identity(token, options.DrawAccess)
		if err != nil {
			auth.logout(token)
			adminFail(c, err)
			return
		}
		recordEvent(s, game.AdminEvent{Operator: id.Username, Action: "登录", Status: 200})
		c.JSON(200, gin.H{"token": token, "identity": id})
	})
	g.Use(func(c *gin.Context) {
		if !auth.enabled {
			adminFail(c, errAdminDisabled)
			return
		}
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			adminFail(c, game.ErrUnauthorized)
			return
		}
		auth.authorize(c, token, options.DrawAccess)
	})
	g.POST("/logout", func(c *gin.Context) { auth.logout(c.GetString("adminToken")); c.Status(204) })
	registerAdminDirectory(g, s, auth)
	registerAdminFormations(g, s)
	registerAdminTeams(g, s)
	registerAdminAlbum(g, s)
	equipment := func(c *gin.Context) {
		kind := c.Param("kind")
		if c.Request.Method == "PUT" {
			var in struct {
				Base attributes.Values `json:"base_attributes"`
			}
			if !strictDecode(c, &in, adminFail, "装备请求体超过 32 KiB") {
				return
			}
			if err := s.SetGearAttributes(kind, in.Base); err != nil {
				adminFail(c, err)
				return
			}
		}
		view, err := s.GearAttributes(kind)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, view)
	}
	g.GET("/equipment/:kind", equipment)
	g.PUT("/equipment/:kind", equipment)
	registerAdminContests(g, s)
	registerAdminWallets(g, s)
	registerAdminCardGrants(g, s)
	registerAdminStarterKit(g, s)
	registerAdminExchange(g.Group("/exchange"), s)
	g.POST("/announcements", func(c *gin.Context) {
		var in struct{ Title, Body string }
		if !adminDecode(c, &in, []string{"title", "body"}) {
			return
		}
		if len(c.Request.Header.Values("Idempotency-Key")) != 1 {
			adminFail(c, game.ErrInvalid)
			return
		}
		out, err := s.PublishAnnouncement(c.GetHeader("Idempotency-Key"), in.Title, in.Body, c.GetString("adminOperator"))
		if err == game.ErrConflict {
			c.AbortWithStatusJSON(409, gin.H{"error": "操作编号已用于其他公告"})
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		status := 201
		if out.Replayed {
			status = 200
		}
		c.JSON(status, out)
	})
	registerQuestAdmin(g, s)
	registerDrawAdmin(g, s, options.DrawAccess)
	registerNationAdmin(g, s)
	registerPlayerAudit(g, s)
	registerPlayerImports(g, s)
	registerAdminPortraits(g, s)
	g.GET("/bench", func(c *gin.Context) {
		rules, err := s.BenchRules()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, rules)
	})
	g.PUT("/bench", func(c *gin.Context) {
		var in game.BenchRules
		if !formationDecode(c, &in) {
			return
		}
		rules, err := s.SaveBenchRules(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, rules)
	})
	g.GET("/skill-conflicts", func(c *gin.Context) {
		p, err := s.SkillConflicts()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, p)
	})
	g.PUT("/skill-conflicts", func(c *gin.Context) {
		// Older editors send only the two goal settings. Preserve the pass rule.
		current, err := s.SkillConflicts()
		if err != nil {
			adminFail(c, err)
			return
		}
		in := match.ConflictPolicy{AllowTackle: current.AllowTackle}
		if !formationDecode(c, &in) {
			return
		}
		p, err := s.SaveSkillConflicts(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, p)
	})
	registerSkillLibrary(g, s)
	registerStudio(g, s)
	g.GET("/skills", func(c *gin.Context) {
		rows, err := s.Skills()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, rows)
	})
	editSkill := func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		var in game.SkillEdit
		failSkill := func(c *gin.Context, err error) {
			if validation, ok := err.(game.SkillValidationError); ok {
				c.AbortWithStatusJSON(400, gin.H{"error": validation.Error()})
				return
			}
			if errors.Is(err, game.ErrConflict) {
				c.AbortWithStatusJSON(409, gin.H{"error": "技能配置或球员技能资料已变更，请刷新后重新编辑"})
				return
			}
			if errors.Is(err, game.ErrInvalid) {
				c.AbortWithStatusJSON(400, gin.H{"error": "技能请求格式或版本编号无效，请重新打开技能编辑页。"})
				return
			}
			adminFail(c, err)
		}
		if !strictDecodeLimit(c, &in, failSkill, "技能配置超过 128 KiB", 128<<10) {
			return
		}
		if c.Request.Method == "POST" {
			result, err := s.SkillTrial(id, in)
			if err != nil {
				failSkill(c, err)
				return
			}
			c.JSON(200, result)
			return
		}
		if err := s.SaveSkill(id, in); err != nil {
			failSkill(c, err)
			return
		}
		c.JSON(200, gin.H{"saved": true})
	}
	g.PUT("/skills/:id", editSkill)
	g.POST("/skills/:id/trial", editSkill)
	resistance := func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		if c.Request.Method == "PUT" {
			var in struct {
				Rate  int  `json:"rate"`
				Reset bool `json:"reset"`
			}
			if !adminDecode(c, &in, []string{"rate", "reset"}) {
				return
			}
			if err := s.SetResistance(id, in.Rate, in.Reset); err != nil {
				adminFail(c, err)
				return
			}
		}
		view, err := s.Resistance(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, view)
	}
	g.GET("/players/:id/resistance", resistance)
	g.PUT("/players/:id/resistance", resistance)
	growth := func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		if c.Request.Method == "PUT" {
			var in struct {
				Factor int `json:"factor"`
			}
			if !adminDecode(c, &in, []string{"factor"}) {
				return
			}
			if err := s.SetCustomGrowth(id, in.Factor); err != nil {
				adminFail(c, err)
				return
			}
		}
		factor, err := s.CustomGrowth(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"factor": factor})
	}
	g.GET("/players/:id/growth", growth)
	g.PUT("/players/:id/growth", growth)
	g.GET("/positions", func(c *gin.Context) { c.JSON(200, gin.H{"items": game.PositionOptions()}) })
	g.GET("/player-countries", func(c *gin.Context) {
		items, next, err := s.CatalogCountries()
		if err != nil {
			adminFail(c, err)
			return
		}
		clubs, err := s.CatalogClubs()
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": items, "clubs": clubs, "next_id": next})
	})
	g.GET("/players", func(c *gin.Context) {
		q, err := adminQuery(c)
		if err != nil {
			adminFail(c, err)
			return
		}
		page, err := s.ListCatalogPlayers(q)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, page)
	})
	g.GET("/players/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, err)
			return
		}
		record, err := s.CatalogPlayer(id)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, record)
	})
	g.POST("/players", func(c *gin.Context) {
		var in game.CreatePlayerInput
		fields := append([]string{"id", "player_id", "code"}, adminPlayerFields...)
		if !adminDecode(c, &in, fields) {
			return
		}
		if !canChangePortrait(c) && (in.PortraitChange != nil || in.PortraitFile != "") {
			c.AbortWithStatusJSON(403, gin.H{"error": "未授权管理头像"})
			return
		}
		if !acceptSkillChoice(c, &in.PlayerFields) {
			return
		}
		record, err := s.CreateCatalogPlayer(in)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(201, record)
	})
	g.PUT("/players/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, err)
			return
		}
		var in game.PlayerFields
		if !adminDecode(c, &in, adminPlayerFields) {
			return
		}
		if !canChangePortrait(c) {
			if in.PortraitChange != nil {
				c.AbortWithStatusJSON(403, gin.H{"error": "未授权管理头像"})
				return
			}
			in.KeepPortrait = true
		}
		if !acceptSkillChoice(c, &in) {
			return
		}
		record, err := s.UpdateCatalogPlayer(id, in)
		if err == game.ErrConflict && in.PortraitChange != nil {
			c.AbortWithStatusJSON(409, gin.H{"error": "头像已变化，请刷新后重新确认"})
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, record)
	})
	g.DELETE("/players/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminFail(c, err)
			return
		}
		if err := s.DeleteCatalogPlayer(id); err != nil {
			adminFail(c, err)
			return
		}
		c.Status(204)
	})
}
