package api

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func adminWalletFail(c *gin.Context, err error) {
	code, message := 503, "管理服务暂不可用"
	switch {
	case errors.Is(err, game.ErrInvalid):
		code, message = 400, "请求参数不符合要求，请检查必填项、方向、数量、原因及请求编号"
	case errors.Is(err, game.ErrUnauthorized):
		code, message = 401, "管理员账号密码错误或登录已失效"
	case errors.Is(err, game.ErrNotFound):
		code, message = 404, "玩家账号不存在"
	case errors.Is(err, game.ErrConflict):
		code, message = 409, "调账请求编号冲突，请更换请求编号"
	case errors.Is(err, game.ErrInsufficientBalance):
		code, message = 409, "余额不足，无法扣减"
	case errors.Is(err, game.ErrWalletFull):
		code, message = 409, "调账后余额超过上限"
	}
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func parseAdminWalletListQuery(c *gin.Context) (string, int, int, error) {
	keyword, page, pageSize := "", 1, 20
	values, err := httpQuery(c)
	if err != nil {
		return keyword, page, pageSize, err
	}
	for key, list := range values {
		if len(list) != 1 {
			return keyword, page, pageSize, game.ErrInvalid
		}
		value := list[0]
		switch key {
		case "keyword":
			keyword = value
		case "page", "page_size":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return keyword, page, pageSize, game.ErrInvalid
			}
			if key == "page" {
				page = n
			} else {
				if n > 50 {
					return keyword, page, pageSize, game.ErrInvalid
				}
				pageSize = n
			}
		default:
			return keyword, page, pageSize, game.ErrInvalid
		}
	}
	return keyword, page, pageSize, nil
}

func registerAdminWallets(g *gin.RouterGroup, s *game.Service) {
	g.GET("/wallets", func(c *gin.Context) {
		keyword, page, pageSize, err := parseAdminWalletListQuery(c)
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		result, err := s.AdminListWallets(keyword, page, pageSize)
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		c.JSON(200, result)
	})
	g.GET("/wallets/:id/ledger", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		q, err := parseWalletLedgerQuery(c)
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		result, err := s.AdminWalletLedger(id, q.Currency, q.Type, q.Page, q.PageSize)
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		c.JSON(200, result)
	})
	g.POST("/wallets/:id/adjust", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if key == "" || len(key) > 128 || !utf8.ValidString(key) {
			adminWalletFail(c, game.ErrInvalid)
			return
		}
		var in game.WalletAdjustment
		if !adminDecode(c, &in, []string{"currency", "direction", "amount", "reason"}) {
			return
		}
		result, err := s.AdjustWallet(id, c.GetString("adminOperator"), key, in)
		if err != nil {
			adminWalletFail(c, err)
			return
		}
		c.JSON(200, result)
	})
}
