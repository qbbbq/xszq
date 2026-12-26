package api

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func registerDraw(g *gin.RouterGroup, s *game.Service) {
	g.GET("/draw", func(c *gin.Context) {
		keys := c.Request.Header.Values("Idempotency-Key")
		if c.Request.URL.RawQuery != "" || len(keys) > 1 || (len(keys) == 1 && keys[0] == "") {
			fail(c, game.ErrInvalid)
			return
		}
		c.Header("Cache-Control", "no-store")
		state, err := s.DrawStateForKey(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, state)
	})
	for _, op := range []string{"single", "ten", "choose", "shown"} {
		g.POST("/draw/"+op, func(c *gin.Context) {
			if c.Request.URL.RawQuery != "" || len(c.Request.Header.Values("Idempotency-Key")) != 1 {
				fail(c, game.ErrInvalid)
				return
			}
			var body struct {
				Pool        string  `json:"pool"`
				Revision    uint64  `json:"revision"`
				RoundID     *uint64 `json:"round_id" optional:"true"`
				Slot        *int    `json:"slot" optional:"true"`
				LastRoundID *uint64 `json:"last_round_id" optional:"true"`
			}
			if !strictDecode(c, &body, fail, "抽卡请求过大") {
				return
			}
			if (op == "choose" || op == "shown") != (body.RoundID != nil) || (body.RoundID != nil && body.LastRoundID != nil) {
				fail(c, game.ErrInvalid)
				return
			}
			in := game.DrawInput{Op: op, Pool: body.Pool, Revision: body.Revision, Slot: body.Slot}
			if body.RoundID != nil {
				in.RoundID = *body.RoundID
			}
			if body.LastRoundID != nil {
				in.LastRoundID = *body.LastRoundID
			}
			out, err := s.Draw(c.GetUint64("owner"), c.GetHeader("Idempotency-Key"), in)
			if err != nil {
				fail(c, err)
				return
			}
			c.JSON(200, out)
		})
	}
}

func drawFilter(c *gin.Context) (game.DrawFilter, error) {
	f := game.DrawFilter{Page: 1, PageSize: 20}
	q, err := httpQuery(c)
	if err != nil {
		return f, game.ErrInvalid
	}
	for key, values := range q {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" || !utf8.ValidString(values[0]) {
			return f, game.ErrInvalid
		}
		v := values[0]
		switch key {
		case "pool":
			f.Pool = v
		case "club":
			f.Club = v
		case "username":
			f.Username = v
		case "revision", "owner_id", "page", "page_size", "from", "to":
			n, err := strconv.ParseUint(v, 10, 53)
			if err != nil || n == 0 && key != "from" {
				return f, game.ErrInvalid
			}
			switch key {
			case "revision":
				f.Revision = n
			case "owner_id":
				f.OwnerID = n
			case "page":
				f.Page = int(n)
			case "page_size":
				f.PageSize = int(n)
			case "from":
				f.From = int64(n)
			case "to":
				f.To = int64(n)
			}
		default:
			return f, game.ErrInvalid
		}
	}
	return f, nil
}

func registerDrawAdmin(g *gin.RouterGroup, s *game.Service, access string) {
	// Existing single-admin installations have write access unless explicitly restricted.
	write := access == "" || access == "write"
	group := g.Group("/draw", func(c *gin.Context) {
		if !write && (access != "read" || c.Request.Method != "GET") {
			c.AbortWithStatusJSON(403, gin.H{"error": "没有抽卡管理权限"})
		}
	})
	group.GET("", func(c *gin.Context) {
		if c.Request.URL.RawQuery != "" {
			adminFail(c, game.ErrInvalid)
			return
		}
		out, err := s.DrawAdmin()
		if err != nil {
			adminFail(c, err)
			return
		}
		out.CanWrite = write
		c.JSON(200, out)
	})
	group.PUT("", func(c *gin.Context) {
		if c.Request.URL.RawQuery != "" {
			adminFail(c, game.ErrInvalid)
			return
		}
		var in game.DrawConfig
		if !strictDecodeLimit(c, &in, adminFail, "抽卡配置超过 512 KiB", 512<<10) {
			return
		}
		out, err := s.PublishDraw(c.GetString("adminOperator"), in)
		switch err {
		case nil:
			c.JSON(200, out)
		case game.ErrConflict:
			c.AbortWithStatusJSON(409, gin.H{"error": "卡池配置版本已变化，请刷新后再发布"})
		case game.ErrPoolUnavailable:
			c.AbortWithStatusJSON(400, gin.H{"error": "卡池版本失效或正概率档为空"})
		default:
			adminFail(c, err)
		}
	})
	group.GET("/records", drawReport(s.DrawRecords))
	group.GET("/stats", drawReport(s.DrawStats))
	group.GET("/audit", drawReport(s.DrawAudit))
}

func drawReport[T any](read func(game.DrawFilter) (T, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		f, err := drawFilter(c)
		if err != nil {
			adminFail(c, err)
			return
		}
		out, err := read(f)
		if err != nil {
			adminFail(c, err)
			return
		}
		c.JSON(200, out)
	}
}
