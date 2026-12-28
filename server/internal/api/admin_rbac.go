package api

import (
	"errors"
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"log"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keys are Gin route templates, never user-supplied URL substrings. Unlisted routes are root-only.
var adminRoutes = map[string]string{
	"GET /players": "players.view teams.grant nations.view exchange.edit", "GET /players/:id": "players.view nations.view", "GET /positions": "players.view formations.view imports.view", "GET /player-countries": "players.view",
	"GET /players/:id/growth": "players.view", "GET /players/:id/resistance": "players.view", "PUT /players/:id/growth": "players.edit", "PUT /players/:id/resistance": "players.edit", "POST /players": "players.create", "PUT /players/:id": "players.edit", "DELETE /players/:id": "players.delete",
	"POST /portraits": "players.portrait", "POST /portrait-pairs": "players.portrait", "PUT /players/:id/portrait": "players.portrait",
	"GET /players/:id/card-grants": "teams.records", "POST /players/:id/card-grants": "teams.grant",
	"GET /teams": "teams.view", "GET /teams/:id": "teams.view", "POST /teams/regenerate": "teams.edit", "POST /teams/delete": "teams.delete", "POST /teams/generate": "teams.create", "POST /teams/reroll": "teams.create", "POST /teams/confirm": "teams.create", "POST /teams/profiles/preview": "teams.view", "PUT /teams/profiles": "teams.edit",
	"GET /formations": "formations.view nations.view", "GET /formations/options": "formations.view teams.view nations.view", "GET /formations/places": "formations.view teams.view nations.view", "GET /formations/:id": "formations.view nations.view", "POST /formations": "formations.create", "POST /formations/:id/copy": "formations.create", "POST /formations/preview": "formations.view", "PUT /formations/:id": "formations.edit", "DELETE /formations/:id": "formations.delete",
	"GET /league": "contests.view", "POST /league": "contests.edit", "GET /contests": "contests.view", "GET /contests/:id": "contests.view",
	"GET /wallets": "wallet.view", "GET /wallets/:id/ledger": "wallet.ledger", "POST /wallets/:id/adjust": "wallet.adjust",
	"GET /player-skill-options": "players.view players.create players.edit", "GET /skill-library": "skills.view", "POST /skill-library": "skills.edit",
	"GET /skill-library/animation": "skills.view", "POST /skill-library/animation/generate": "skills.edit",
	"GET /skills/:id/animation": "skills.view", "POST /skills/:id/animation/generate": "skills.edit", "PUT /skills/:id/animation": "skills.edit",
	"GET /skills": "skills.view", "GET /skill-conflicts": "skills.view", "PUT /skills/:id": "skills.edit", "POST /skills/:id/trial": "skills.view", "PUT /skill-conflicts": "skills.edit",
	"GET /player-imports": "imports.view", "POST /player-imports/preview": "imports.view", "POST /player-imports": "imports.edit", "GET /player-audit": "audit.view", "POST /player-audit": "audit.edit", "POST /player-audit/rollback": "audit.rollback",
	"GET /exchange/item-permissions": "items.view exchange.view album.view nations.view", "POST /exchange/item-permissions": "items.edit", "GET /equipment/:kind": "items.view", "PUT /equipment/:kind": "items.edit", "GET /exchange/items/:id": "items.view", "POST /exchange/grant": "items.grant",
	"GET /exchange/rules": "exchange.view", "GET /exchange/daily": "exchange.view", "GET /exchange/listings": "exchange.view", "GET /exchange/history": "exchange.view", "GET /exchange/shop": "exchange.view", "POST /exchange/rules": "exchange.edit", "POST /exchange/daily": "exchange.edit", "POST /exchange/product": "exchange.edit", "POST /exchange/refresh": "exchange.edit", "POST /exchange/cancel": "exchange.cancel",
	"POST /announcements": "announcements.edit", "GET /bench": "bench.view", "PUT /bench": "bench.edit", "GET /starter-kit": "starter.view", "GET /starter-kit/options": "starter.view", "PUT /starter-kit": "starter.edit",
	"GET /album": "album.view", "GET /album/records": "album.view", "GET /album/sources": "album.view", "GET /album/audits": "album.view", "PUT /album": "album.edit",
	"GET /draw": "draw.view", "GET /draw/records": "draw.view", "GET /draw/stats": "draw.view", "GET /draw/audit": "draw.view", "PUT /draw": "draw.edit",
	"GET /quests": "quests.view", "GET /quests/records": "quests.view", "PUT /quests": "quests.edit", "GET /nations": "nations.view", "GET /nations/records": "nations.view", "PUT /nations": "nations.edit",
}
var adminModules = map[string]string{"players": "球员信息", "teams": "玩家管理", "formations": "阵型模板", "wallet": "钱包管理", "skills": "技能管理", "contests": "赛事管理", "nations": "国家挑战赛", "imports": "球员数据中心", "audit": "球员品质检测", "items": "道具管理", "exchange": "交易所管理", "announcements": "公告发布", "album": "收藏与羁绊", "draw": "抽卡管理", "quests": "任务管理", "starter": "新手物品", "bench": "替补席规则"}

func permissionList() []string {
	out := []string{"announcements.view"}
	for _, values := range adminRoutes {
		out = append(out, strings.Fields(values)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
func adminData(s *game.Service) (game.AdminDirectory, map[string]string, error) {
	d, h, err := s.AdminDirectory()
	if err == nil && d.Revision == 0 {
		d.Roles = map[string][]string{"客服人员": {"teams.view"}, "财务管理员": {"wallet.view", "wallet.adjust", "wallet.ledger"}, "游戏运营": {}, "只读管理员": {}}
		for _, p := range permissionList() {
			module, action, _ := strings.Cut(p, ".")
			if action == "view" && module != "announcements" {
				d.Roles["只读管理员"] = append(d.Roles["只读管理员"], p)
			}
			if slices.Contains([]string{"players", "skills", "formations", "contests", "quests", "nations", "announcements"}, module) && action != "delete" {
				d.Roles["游戏运营"] = append(d.Roles["游戏运营"], p)
			}
		}
	}
	return d, h, err
}

type adminIdentity struct {
	Username    string   `json:"username"`
	Root        bool     `json:"root"`
	Permissions []string `json:"permissions"`
	Draw        string   `json:"draw"`
}

func (a *adminAuth) identity(token, draw string) (adminIdentity, error) {
	session, ok := a.session(token)
	if !ok {
		return adminIdentity{}, game.ErrUnauthorized
	}
	id := adminIdentity{session.Operator, session.Operator == a.operator, []string{}, draw}
	if id.Root {
		return id, nil
	}
	d, _, err := adminData(a.service)
	if err != nil {
		return id, err
	}
	for _, u := range d.Accounts {
		if u.Username == id.Username && u.Enabled && u.Version == session.Version {
			for _, role := range u.Roles {
				for _, p := range d.Roles[role] {
					if strings.HasPrefix(p, "draw.") && draw != "" && draw != "write" && !(draw == "read" && p == "draw.view") {
						continue
					}
					id.Permissions = append(id.Permissions, p)
				}
			}
			slices.Sort(id.Permissions)
			id.Permissions = slices.Compact(id.Permissions)
			return id, nil
		}
	}
	a.logout(token)
	return id, game.ErrUnauthorized
}
func canChangePortrait(c *gin.Context) bool {
	id := c.MustGet("adminIdentity").(adminIdentity)
	return id.Root || slices.Contains(id.Permissions, "players.portrait")
}
func recordEvent(s *game.Service, e game.AdminEvent) {
	if err := s.RecordAdminEvent(e); err != nil {
		log.Print("admin audit write failed")
	}
}
func (a *adminAuth) authorize(c *gin.Context, token, draw string) {
	id, err := a.identity(token, draw)
	if err != nil {
		adminFail(c, err)
		return
	}
	c.Set("adminToken", token)
	c.Set("adminOperator", id.Username)
	c.Set("adminIdentity", id)
	path := strings.TrimPrefix(c.FullPath(), "/admin/api")
	key := c.Request.Method + " " + path
	allowed := id.Root || key == "POST /logout" || key == "GET /me"
	for _, p := range strings.Fields(adminRoutes[key]) {
		if slices.Contains(id.Permissions, p) {
			allowed = true
			break
		}
	}
	if !allowed {
		c.AbortWithStatusJSON(403, gin.H{"error": "当前账号没有这项权限，请联系超级管理员"})
	} else {
		c.Next()
	}
	if !c.GetBool("directoryLogged") && key != "GET /me" && key != "GET /system/events" {
		recordEvent(a.service, game.AdminEvent{Operator: id.Username, Action: key, Target: c.Param("id"), Status: c.Writer.Status()})
	}
}
func directoryError(c *gin.Context, msg string) { c.AbortWithStatusJSON(400, gin.H{"error": msg}) }
func validName(v string) bool {
	return validAdminConfigUsername(v) && v == strings.TrimSpace(v) && utf8.RuneCountInString(v) <= 32
}
func registerAdminDirectory(g *gin.RouterGroup, s *game.Service, auth *adminAuth) {
	g.GET("/me", func(c *gin.Context) { c.JSON(200, c.MustGet("adminIdentity")) })
	g.GET("/system/permissions", func(c *gin.Context) {
		d, _, err := adminData(s)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, gin.H{"modules": adminModules, "permissions": permissionList(), "directory": d, "root": auth.operator})
	})
	g.GET("/system/events", func(c *gin.Context) {
		before, err := strconv.ParseUint(c.DefaultQuery("before", "0"), 10, 64)
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return
		}
		v, err := s.AdminEvents(before)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, v)
	})
	save := func(c *gin.Context, d game.AdminDirectory, h map[string]string, action, target string) {
		err := s.SaveAdminDirectory(d, h, game.AdminEvent{Operator: auth.operator, Action: action, Target: target, Status: 204})
		if errors.Is(err, game.ErrConflict) {
			c.AbortWithStatusJSON(409, gin.H{"error": "权限已被其他窗口更新，请刷新后重试"})
			return
		}
		if err != nil {
			adminFail(c, err)
			return
		}
		c.Set("directoryLogged", true)
		c.Status(204)
	}
	g.POST("/system/accounts", func(c *gin.Context) {
		var in struct {
			Revision                  uint64
			Username, Password, Label string
			Roles                     []string
			Enabled, Create           bool
		}
		if !adminDecode(c, &in, []string{"revision", "username", "password", "label", "roles", "enabled", "create"}) {
			return
		}
		if !validName(in.Username) || strings.EqualFold(in.Username, strings.TrimSpace(auth.operator)) || in.Label != "" && !validName(in.Label) {
			directoryError(c, "账号和备注限 32 字，不可使用超级管理员账号")
			return
		}
		d, h, err := adminData(s)
		if err != nil {
			adminFail(c, err)
			return
		}
		if d.Revision != in.Revision {
			c.AbortWithStatusJSON(409, gin.H{"error": "数据已变更，请刷新"})
			return
		}
		for _, r := range in.Roles {
			if _, ok := d.Roles[r]; !ok {
				directoryError(c, "角色不存在")
				return
			}
		}
		idx := slices.IndexFunc(d.Accounts, func(u game.AdminAccount) bool { return strings.EqualFold(u.Username, in.Username) })
		action := "修改管理员"
		if in.Create {
			if idx >= 0 {
				directoryError(c, "账号已存在")
				return
			}
			idx = len(d.Accounts)
			d.Accounts = append(d.Accounts, game.AdminAccount{Username: in.Username})
			action = "新增管理员"
		} else if idx < 0 || d.Accounts[idx].Username != in.Username {
			directoryError(c, "账号不存在")
			return
		}
		u := &d.Accounts[idx]
		if !in.Create && u.Enabled != in.Enabled {
			if in.Enabled {
				action = "启用管理员"
			} else {
				action = "禁用管理员"
			}
		}
		if in.Create || in.Password != "" {
			if utf8.RuneCountInString(strings.TrimSpace(in.Password)) < 12 || len(in.Password) > 72 {
				directoryError(c, "密码至少 12 个字符，最多 72 字节")
				return
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if err != nil {
				adminFail(c, err)
				return
			}
			h[in.Username] = string(hash)
			if !in.Create {
				action += "并重置密码"
			}
		}
		u.Label = in.Label
		u.Enabled = in.Enabled
		u.Roles = in.Roles
		u.Version++
		save(c, d, h, action, in.Username)
	})
	g.POST("/system/roles", func(c *gin.Context) {
		var in struct {
			Revision       uint64
			Name, Original string
			Permissions    []string
			Remove         bool
		}
		if !adminDecode(c, &in, []string{"revision", "name", "original", "permissions", "remove"}) {
			return
		}
		if !validName(in.Name) || in.Name == "超级管理员" {
			directoryError(c, "请输入有效角色名（不能使用超级管理员）")
			return
		}
		d, h, err := adminData(s)
		if err != nil {
			adminFail(c, err)
			return
		}
		if d.Revision != in.Revision {
			c.AbortWithStatusJSON(409, gin.H{"error": "数据已变更，请刷新"})
			return
		}
		_, exists := d.Roles[in.Original]
		_, taken := d.Roles[in.Name]
		if in.Original != "" && !exists || taken && in.Name != in.Original || in.Remove && (!exists || in.Name != in.Original) {
			directoryError(c, "角色不存在或名称重复")
			return
		}
		all := permissionList()
		for _, p := range in.Permissions {
			if !slices.Contains(all, p) {
				directoryError(c, "权限无效")
				return
			}
			module, _, _ := strings.Cut(p, ".")
			in.Permissions = append(in.Permissions, module+".view")
		}
		slices.Sort(in.Permissions)
		action := "新增角色"
		if exists {
			action = "修改角色"
			for i, u := range d.Accounts {
				for j, r := range u.Roles {
					if r == in.Original {
						if in.Remove {
							directoryError(c, "该角色仍有账号使用，请先解除分配")
							return
						}
						d.Accounts[i].Roles[j] = in.Name
					}
				}
			}
			delete(d.Roles, in.Original)
		}
		if in.Remove {
			action = "删除角色"
		} else {
			d.Roles[in.Name] = slices.Compact(in.Permissions)
		}
		save(c, d, h, action, in.Name)
	})
}
