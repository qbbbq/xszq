package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

const importPayload = `{"key":"ce91d54c-1bc3-4c99-8b2d-53f762211c7f","rows":[{"source":"CSV","external_id":"001","date":"2026-12-24","name":"示例","country":"日本","club":"示例队","positions":["CF"],"rating":80,"retired":false,"quality":3,"base_attributes":{"speed":80,"shooting":84,"free_kick":75,"aggression":66,"interference":52,"tackling":46,"ball_control":79,"passing":75,"awareness":76,"control":74,"stamina":82,"strength":80,"reaction":38,"positioning":21,"handling":22},"estimated":["speed"],"edited":false,"birthday":""}]}`

func TestPlayerImportAdminPayload(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/player-imports/preview", strings.NewReader(importPayload))
	c.Request.Header.Set("Content-Type", "application/json; charset=utf-8")
	var in game.PlayerImportRequest
	if !strictDecodeLimit(c, &in, adminFail, "", 1<<20) {
		t.Fatal("complete import payload rejected")
	}
	data, err := json.Marshal(in)
	if err != nil || string(data) != importPayload {
		t.Fatal(string(data), err)
	}
}

func TestPlayerImportStrictJSON(t *testing.T) {
	r := gin.New()
	registerPlayerImports(r.Group(""), &game.Service{})
	for _, path := range []string{"/player-imports/preview", "/player-imports"} {
		for _, pair := range [][2]string{
			{`"edited":false,`, ``}, {`"retired":false,`, ``}, {`"birthday":""`, `"birthday":null`},
			{`"speed":80,`, ``}, {`"speed":80`, `"Speed":80`}, {`"speed":80`, `"speed":80,"speed":80`},
			{`"rating":80`, `"rating":80.0`}, {`"name":`, `"original_name":"A","name":`},
			{`"estimated":["speed"]`, `"estimated":null`}, {`ce91d54c-1bc3-4c99-8b2d-53f762211c7f`, `bad-key`},
		} {
			adminCall(t, r, "POST", path, "", strings.Replace(importPayload, pair[0], pair[1], 1), 400)
		}
		adminCall(t, r, "POST", path, "", importPayload+`{}`, 400)
		adminCall(t, r, "POST", path, "", strings.Repeat(" ", 1<<20)+importPayload, 413)
	}
}
