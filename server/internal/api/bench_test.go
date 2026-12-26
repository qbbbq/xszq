package api

import (
	"fmt"
	"testing"

	"football/internal/game"
)

func TestBenchReturnAPI(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"returntest","password":"example-password","manager":"coach","club":"city","lineup_a":true}`, "", 201, nil)
	c.login("returntest")
	var team game.Snapshot
	c.call("team", "", "", 200, &team)
	if team.BenchCapacity.Used != 4 || len(team.Lineup.Bench) != 4 {
		t.Fatal(team.BenchCapacity)
	}
	body := fmt.Sprintf(`{"kind":"return_player","player_id":%d,"revision":0}`, team.Lineup.Bench[0])
	var result game.Result
	for range 2 {
		c.call("actions", body, "back", 200, &result)
	}
	var after game.Snapshot
	c.call("team", "", "", 200, &after)
	if after.BenchCapacity.Used != 3 || len(after.Cards) != len(team.Cards)+1 || after.Cards[len(after.Cards)-1].ID != result.CardID {
		t.Fatal(after.BenchCapacity, result)
	}
}

func TestBenchAPI(t *testing.T) {
	c, s := adminFixture(t)
	const path = "/admin/api/bench"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	const body = `{"initial":10,"step":2,"price":250,"maximum":50,"revision":1}`
	adminCall(t, c.router, "PUT", path, token, `{"initial":10}`, 400)
	adminCall(t, c.router, "PUT", path, token, body, 200)
	adminCall(t, c.router, "PUT", path, token, body, 409)
	p, id := walletPlayerAccount(t, c.router, s, "benchuser", "coach", "club")
	if _, err := s.AdjustWallet(id, "admin", "credit", game.WalletAdjustment{Currency: "vouchers", Direction: "grant", Amount: 500, Reason: "credit"}); err != nil {
		t.Fatal(err)
	}
	p.call("actions", `{"kind":"expand_bench","revision":2}`, "bad", 400, nil)
	p.call("actions", `{"kind":"expand_bench","revision":1,"capacity":10}`, "expired", 409, nil)
	for range 2 {
		p.call("actions", `{"kind":"expand_bench","revision":2,"capacity":10}`, "purchase", 200, nil)
	}
	var team game.Snapshot
	p.call("team", "", "", 200, &team)
	if team.BenchCapacity.Capacity != 12 || team.Wallet.Vouchers != 250 {
		t.Fatal(team.BenchCapacity, team.Wallet)
	}
	p.call("actions", `{"kind":"return_player","player_id":1}`, "missing", 400, nil)
}
