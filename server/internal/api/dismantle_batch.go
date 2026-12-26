package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"unicode/utf8"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

type dismantleBatchRequest struct {
	Items []game.DismantleBatchItem `json:"items"`
}

func decodeDismantleBatch(c *gin.Context) (dismantleBatchRequest, bool) {
	var in dismantleBatchRequest
	if c.ContentType() != "application/json" {
		fail(c, game.ErrInvalid)
		return in, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 128*1024))
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			c.AbortWithStatusJSON(413, gin.H{"error": "请求体过大"})
		} else {
			fail(c, game.ErrInvalid)
		}
		return in, false
	}
	if !utf8.Valid(raw) {
		fail(c, game.ErrInvalid)
		return in, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := strictJSONValue(d, reflect.TypeOf(in), 0); err != nil {
		fail(c, game.ErrInvalid)
		return in, false
	}
	if d.Decode(new(any)) != io.EOF {
		fail(c, game.ErrInvalid)
		return in, false
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		fail(c, game.ErrInvalid)
		return in, false
	}
	return in, true
}

func dismantleBatchKey(c *gin.Context) (string, bool) {
	values := c.Request.Header.Values("Idempotency-Key")
	if len(values) != 1 {
		fail(c, game.ErrInvalid)
		return "", false
	}
	return values[0], true
}

func registerDismantleBatch(v1 *gin.RouterGroup, s *game.Service) {
	v1.POST("/cards/dismantle-batch", func(c *gin.Context) {
		in, ok := decodeDismantleBatch(c)
		if !ok {
			return
		}
		key, ok := dismantleBatchKey(c)
		if !ok {
			return
		}
		result, err := s.DismantleBatch(c.GetUint64("owner"), key, in.Items)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, result)
	})
	v1.GET("/cards/dismantle-batch/receipt", func(c *gin.Context) {
		key, ok := dismantleBatchKey(c)
		if !ok {
			return
		}
		result, err := s.DismantleBatchReceipt(c.GetUint64("owner"), key)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, result)
	})
}
