package api

import (
	"football/internal/game"
	"github.com/gin-gonic/gin"
	"testing"
)

func TestPlayerAuditHTTP(t *testing.T) {
	_, s := adminFixture(t)
	_, err := s.CreateCatalogPlayer(game.CreatePlayerInput{ID: 80001, PlayerID: 80001, Code: "audit", PlayerFields: game.PlayerFields{Name: "audit", Quality: 1, Rating: 80, Country: "CN", Club: "club", Positions: []string{"CF"}, BaseStats: []int{1, 2, 3, 4, 5}}})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	registerPlayerAudit(r.Group("/"), s)
	const path = "/player-audit"
	adminCall(t, r, "GET", path, "", "", 200)
	adminCall(t, r, "POST", path, "", `{"items":[{}]}`, 400)
	const body = `{"items":[{"id":80001,"player_id":80001,"code":"audit","old_quality":1,"old_rating":80,"quality":2,"rating":80}]}`
	receipt := string(adminCall(t, r, "POST", path, "", body, 200))
	adminCall(t, r, "POST", path, "", body, 409)
	adminCall(t, r, "POST", path+"/rollback", "", `{"receipt":"wrong"}`, 409)
	adminCall(t, r, "POST", path+"/rollback", "", receipt, 204)
	adminCall(t, r, "POST", path+"/rollback", "", receipt, 409)
	p, err := s.CatalogPlayer(80001)
	if err != nil || p.Quality != 1 || p.Rating != 80 {
		t.Fatal(p, err)
	}
}
