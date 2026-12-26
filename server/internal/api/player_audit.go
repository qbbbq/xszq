package api

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

func playerAuditFail(c *gin.Context, err error) {
	switch err {
	case game.ErrConflict, game.ErrNotFound:
		c.AbortWithStatusJSON(409, gin.H{"error": "版本、身份或旧值已变化，整批未写入，请重新检测"})
	case game.ErrProtected:
		c.AbortWithStatusJSON(409, gin.H{"error": "存在受保护、交易占用或跨类型版本，整批未写入"})
	default:
		adminFail(c, err)
	}
}

func registerPlayerAudit(g *gin.RouterGroup, s *game.Service) {
	g.GET("/player-audit", func(c *gin.Context) {
		rows, err := s.PlayerAudit()
		if err != nil {
			playerAuditFail(c, err)
			return
		}
		c.JSON(200, gin.H{"items": rows})
	})
	// Keep just the latest successful batch. Never accept client-supplied restore values.
	var mu sync.Mutex
	var last []game.PlayerAuditChange
	var receipt, owner string
	g.POST("/player-audit", func(c *gin.Context) {
		var in struct {
			Items []game.PlayerAuditChange `json:"items"`
		}
		if !strictDecode(c, &in, playerAuditFail, "审查请求超过 32 KiB") {
			return
		}
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			adminFail(c, err)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if err := s.ApplyPlayerAudit(in.Items); err != nil {
			playerAuditFail(c, err)
			return
		}
		last, receipt, owner = in.Items, hex.EncodeToString(key[:]), c.GetString("adminToken")
		c.JSON(200, gin.H{"receipt": receipt})
	})
	g.POST("/player-audit/rollback", func(c *gin.Context) {
		var in struct {
			Receipt string `json:"receipt"`
		}
		if !strictDecode(c, &in, playerAuditFail, "回滚请求超过 32 KiB") {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if last == nil || receipt != in.Receipt || owner != c.GetString("adminToken") {
			c.AbortWithStatusJSON(409, gin.H{"error": "回滚凭据已失效，只允许撤销当前会话提交的全库最近一批"})
			return
		}
		if err := s.RollbackPlayerAudit(last); err != nil {
			playerAuditFail(c, err)
			return
		}
		last, receipt, owner = nil, "", ""
		c.Status(204)
	})
}
