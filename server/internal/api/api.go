package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"football/internal/game"
	"football/internal/match"
	"github.com/gin-gonic/gin"
)

func fail(c *gin.Context, err error) {
	code, message := http.StatusInternalServerError, "服务暂时不可用"
	switch {
	case errors.Is(err, game.ErrBenchFull):
		code, message = 409, "替补席已满，请扩充席位或退回球员"
	case errors.Is(err, game.ErrItemUnavailable):
		code, message = 409, "道具已锁定、可用数量不足或已变化，请刷新背包"
	case errors.Is(err, game.ErrPoolUnavailable):
		code, message = 409, "卡池为空或所选版本已失效，请刷新目录"
	case errors.Is(err, game.ErrInvalid):
		code, message = 400, "请求参数或卡片状态不符合要求"
	case errors.Is(err, game.ErrUnauthorized):
		code, message = 401, "账号密码错误或登录已失效"
	case errors.Is(err, game.ErrConflict):
		code, message = 409, "账号或操作编号冲突"
	case errors.Is(err, game.ErrNotFound):
		code, message = 404, "资源不存在"
	case errors.Is(err, game.ErrInsufficientBalance):
		code, message = 409, "余额不足，无法扣减"
	case errors.Is(err, game.ErrWalletFull):
		code, message = 409, "钱包余额超过上限"
	}
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func decode(c *gin.Context, dst any) bool {
	if c.ContentType() != "application/json" {
		fail(c, game.ErrInvalid)
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	d.DisallowUnknownFields()
	err := d.Decode(dst)
	if err == nil {
		err = d.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.AbortWithStatusJSON(413, gin.H{"error": "请求体过大"})
	} else {
		fail(c, game.ErrInvalid)
	}
	return false
}

type bulkMessageRequest struct{ ThroughID uint64 }

func (in *bulkMessageRequest) UnmarshalJSON(data []byte) error {
	// A repeated key must not silently replace the confirmed upper bound.
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return game.ErrInvalid
	}
	if key, err := d.Token(); err != nil || key != "through_id" {
		return game.ErrInvalid
	}
	if err := d.Decode(&in.ThroughID); err != nil || d.More() {
		return game.ErrInvalid
	}
	return nil
}

type actionRequest struct{ game.Action }

var itemActionFields = map[string][]string{
	"card_max":      {"kind", "card_id", "expected_level", "expected_cost"},
	"fuse":          {"kind", "card_ids", "card_states"},
	"expand_bench":  {"kind", "revision", "capacity"},
	"return_player": {"kind", "revision", "player_id"},
	"use_exp":       {"kind", "item", "player_id", "expected_level"},
	"enhance_gear":  {"kind", "item", "gear_id", "expected_level"},
	"redeem_random": {"kind", "item"},
	"redeem_choice": {"kind", "item", "version_id"},
	"open_pack":     {"kind", "item"},
	"open_all":      {"kind", "nice_count", "legend_count"},
}

func (a *actionRequest) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &a.Action); err != nil {
		return err
	}
	// Read keys separately so zero, false, null and repeated targets are visible.
	d := json.NewDecoder(bytes.NewReader(data))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return game.ErrInvalid
	}
	gear := a.Kind == "wear_gear" || a.Kind == "remove_gear"
	locking := a.Kind == "lock" || a.Kind == "unlock"
	seen := map[string]bool{}
	required := itemActionFields[a.Kind]
	count := 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := key.(string)
		if seen[name] || name != strings.ToLower(name) || string(value) == "null" {
			return game.ErrInvalid
		}
		seen[name] = true
		if required != nil {
			continue
		}
		if locking {
			if name != "kind" && name != "item" && name != "gear_id" && name != "card_id" && name != "player_id" {
				return game.ErrInvalid
			}
			continue
		}
		if gear {
			count++
			if name != "kind" && name != "player_id" && name != "gear_id" {
				return game.ErrInvalid
			}
			continue
		}
		switch name {
		case "item":
			if a.Kind != "enhance" || a.Item == 0 {
				return game.ErrInvalid
			}
		case "kind", "player_id":
		case "expected_level":
			if a.Kind != "dismantle" && (a.Kind != "enhance" || a.ExpectedLevel < 1 || a.ExpectedLevel > 8) {
				return game.ErrInvalid
			}
		case "starter_id":
			if a.Kind != "swap" {
				return game.ErrInvalid
			}
		case "card_id", "material_id", "film":
			if a.Kind == "swap" {
				return game.ErrInvalid
			}
		default:
			return game.ErrInvalid
		}
	}
	if required != nil {
		if a.Kind == "open_all" && (seen["orange_count"] || seen["veteran_count"]) {
			required = append(required[:len(required):len(required)], "orange_count", "veteran_count")
		}
		if len(seen) != len(required) {
			return game.ErrInvalid
		}
		for _, name := range required {
			if !seen[name] {
				return game.ErrInvalid
			}
		}
		return nil
	}
	if gear && count != 3 {
		return game.ErrInvalid
	}
	if a.Kind == "enhance" && !seen["expected_level"] {
		return game.ErrInvalid
	}
	if seen["item"] && seen["material_id"] {
		return game.ErrInvalid
	}
	if locking {
		n := 0
		for _, field := range []string{"item", "gear_id", "card_id"} {
			if seen[field] {
				n++
			}
		}
		if n != 1 {
			return game.ErrInvalid
		}
	}
	return nil
}

func New(s *game.Service, options ...AdminOptions) http.Handler {
	r := gin.New()
	r.Use(gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		if strings.HasPrefix(c.Request.URL.Path, "/admin/api") {
			adminFail(c, nil)
			return
		}
		fail(c, nil)
	}))
	var admin AdminOptions
	if len(options) > 0 {
		admin = options[0]
	}
	registerAdmin(r, s, admin)
	registerAdminStatic(r, admin.WebDir)
	v1 := r.Group("/v1", func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	registerPortraits(v1, s)
	registerLiveAnimations(v1, s)
	// Admin-only reverse proxies may not forward the game /v1 prefix.
	registerPortraits(r.Group("/admin/media"), s)
	v1.POST("/register", func(c *gin.Context) {
		var in struct {
			Username, Password, Manager, Club string
			LineupA                           bool `json:"lineup_a"`
		}
		if !decode(c, &in) {
			return
		}
		if err := s.RegisterWithLineup(in.Username, in.Password, in.Manager, in.Club, in.LineupA); err != nil {
			fail(c, err)
			return
		}
		c.JSON(201, gin.H{"created": true})
	})
	v1.POST("/login", func(c *gin.Context) {
		var in struct{ Username, Password string }
		if !decode(c, &in) {
			return
		}
		token, err := s.Login(in.Username, in.Password)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"token": token})
	})
	v1.Use(func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			fail(c, game.ErrUnauthorized)
			return
		}
		owner, err := s.Authenticate(token)
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("owner", owner)
	})
	registerLineup(v1, s)
	registerAlbum(v1, s)
	registerQuests(v1, s)
	registerDraw(v1, s)
	registerNations(v1, s)
	v1.GET("/tactics", func(c *gin.Context) {
		plan, err := s.Tactics(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, plan)
	})
	v1.POST("/tactics", func(c *gin.Context) {
		var plan match.SetPieces
		if !strictDecode(c, &plan, fail, "战术请求体超过 32 KiB") {
			return
		}
		if err := s.SaveTactics(c.GetUint64("owner"), plan); err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, plan)
	})
	registerExchange(v1.Group("/exchange"), s)
	v1.POST("/messages", func(c *gin.Context) {
		var in struct {
			Page int `json:"page"`
		}
		if !decode(c, &in) {
			return
		}
		page, err := s.Messages(c.GetUint64("owner"), in.Page)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, page)
	})
	v1.POST("/messages/read", func(c *gin.Context) {
		var in struct {
			ID uint64 `json:"id"`
		}
		if !decode(c, &in) {
			return
		}
		if err := s.MarkMessageRead(c.GetUint64("owner"), in.ID); err != nil {
			fail(c, err)
			return
		}
		c.Status(204)
	})
	bulkMessages := func(remove bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			var in bulkMessageRequest
			if !decode(c, &in) {
				return
			}
			if err := s.BulkMessages(c.GetUint64("owner"), in.ThroughID, remove); err != nil {
				fail(c, err)
				return
			}
			c.Status(204)
		}
	}
	v1.POST("/messages/read-all", bulkMessages(false))
	v1.POST("/messages/delete-all", bulkMessages(true))
	registerContests(v1.Group("/contests"), s)
	v1.GET("/friendly/reward", func(c *gin.Context) {
		state, err := s.FriendlyReward(c.GetUint64("owner"))
		if err != nil {
			failFriendly(c, err)
			return
		}
		c.JSON(200, state)
	})
	registerFriendlyReward(v1, s)
	v1.GET("/stamina", func(c *gin.Context) {
		state, err := s.Stamina(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, state)
	})
	v1.POST("/stamina/drink", func(c *gin.Context) {
		var input struct {
			RequestID string `json:"request_id"`
		}
		if !decode(c, &input) {
			return
		}
		state, err := s.Drink(c.GetUint64("owner"), input.RequestID)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, state)
	})
	v1.GET("/team", func(c *gin.Context) {
		state, err := s.Snapshot(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		if c.Query("snapshot") == "1" {
			c.JSON(200, compactTeam(state, c.Query("catalog")))
			return
		}
		c.JSON(200, state)
	})
	v1.GET("/wallet", func(c *gin.Context) {
		q, err := parseWalletLedgerQuery(c)
		if err != nil {
			fail(c, err)
			return
		}
		page, err := s.Wallet(c.GetUint64("owner"), q.Currency, q.Type, q.Page, q.PageSize)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, page)
	})
	emptyRequest := func(c *gin.Context) {
		var input *struct{}
		if !decode(c, &input) {
			return
		}
		if input == nil {
			fail(c, game.ErrInvalid)
		}
	}
	v1.POST("/skill-drill", emptyRequest, func(c *gin.Context) {
		c.JSON(200, game.SkillDrill())
	})
	v1.POST("/red-black-drill", emptyRequest, func(c *gin.Context) {
		report, err := s.RedBlackDrill()
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, report)
	})
	v1.POST("/crown-drill", emptyRequest, func(c *gin.Context) {
		report, err := s.CrownDrill()
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, report)
	})
	v1.POST("/practice", emptyRequest, func(c *gin.Context) {
		report, err := s.Practice(c.GetUint64("owner"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, report)
	})
	registerDismantleBatch(v1, s)
	v1.POST("/actions", func(c *gin.Context) {
		if len(c.Request.Header.Values("Idempotency-Key")) != 1 {
			fail(c, game.ErrInvalid)
			return
		}
		var in actionRequest
		if !decode(c, &in) {
			return
		}
		result, err := s.Apply(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"), in.Action)
		if err != nil {
			fail(c, err)
			return
		}
		if c.Query("snapshot") == "1" {
			if state, e := s.Snapshot(c.GetUint64("owner")); e == nil {
				c.JSON(200, struct {
					game.Result
					Team any `json:"team_snapshot"`
				}{result, compactTeam(state, c.Query("catalog"))})
				return
			}
		}
		c.JSON(200, result)
	})
	return r
}

// Client opts into a current snapshot, not a stored copy of an earlier receipt.
// A catalog change (including a portrait or stat edit) always sends both tables.
func compactTeam(x game.Snapshot, known string) any {
	data, err := json.Marshal([]any{x.Versions, x.VersionProfiles})
	if err != nil {
		return x
	}
	tag := fmt.Sprintf("%x", sha256.Sum256(data))
	if known == tag {
		return struct {
			game.Snapshot
			Versions *bool  `json:"versions,omitempty"`
			Profiles *bool  `json:"version_profiles,omitempty"`
			Reuse    string `json:"reuse_catalog"`
		}{Snapshot: x, Reuse: tag}
	}
	return struct {
		game.Snapshot
		Tag string `json:"catalog_tag"`
	}{x, tag}
}
