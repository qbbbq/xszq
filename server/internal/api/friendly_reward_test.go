package api

import (
	"fmt"
	"strings"
	"testing"

	"football/internal/game"
)

func TestArenaHTTP(t *testing.T) {
	c, s := adminFixture(t)
	const path = "contests/friendly-daily"
	anon := &testClient{t: t, router: c.router}
	anon.call(path, `{}`, "", 401, nil)
	a, _ := walletPlayerAccount(t, c.router, s, "arenaA", "经理甲", "球队甲")
	b, _ := walletPlayerAccount(t, c.router, s, "arenaB", "经理乙", "球队乙")
	a.call(path, `{"owner":2}`, "", 400, nil)
	verify := func(client *testClient, n int64, pending bool) {
		var q game.FriendlyDaily
		client.call(path, `{}`, "", 200, &q)
		if q.Played != n || q.Limit != 500 || q.ResetIn < 1 || q.ResetIn > 86400 || q.Pending != pending {
			t.Fatal(q)
		}
	}
	var p game.ContestPreview
	a.call("contests/preview", `{"kind":"friendly"}`, "", 200, &p)
	verify(a, 0, false)
	key := fmt.Sprintf(`{"id":%d}`, p.ID)
	first := a.call("contests/start", key, "", 200, nil)
	if a.call("contests/start", key, "", 200, nil) != first {
		t.Fatal("战报不一致")
	}
	verify(a, 1, true)
	verify(b, 0, false)
}

func TestFriendlyRewardHTTP(t *testing.T) {
	c, s := adminFixture(t)
	const path = "friendly/reward"
	anon := &testClient{t: t, router: c.router}
	anon.call(path, "", "", 401, nil)
	a, owner := walletPlayerAccount(t, c.router, s, "rewardA", "Manager A", "Club A")
	b, _ := walletPlayerAccount(t, c.router, s, "rewardB", "Manager B", "Club B")
	idle := a.call(path, "", "", 200, nil)
	if !strings.Contains(idle, `"state":"idle"`) || !strings.Contains(idle, `"vouchers":0`) {
		t.Fatal(idle)
	}
	var p game.ContestPreview
	a.call("contests/preview", `{"kind":"friendly"}`, "", 200, &p)
	a.call("contests/start", fmt.Sprintf(`{"id":%d}`, p.ID), "", 200, nil)
	var other game.ContestPreview
	a.call("contests/preview", `{"kind":"friendly"}`, "", 200, &other)
	if msg := a.call("contests/start", fmt.Sprintf(`{"id":%d}`, other.ID), "", 409, nil); !strings.Contains(msg, "待领取") {
		t.Fatal(msg)
	}
	first := fmt.Sprintf(`{"contest_id":%d,"round":1}`, p.ID)
	pick := first[:len(first)-1] + `,"slot":0}`
	for _, suffix := range []string{"/pick", "/extra", "/finish"} {
		anon.call(path+suffix, pick, "", 401, nil)
	}
	b.call(path+"/pick", pick, "", 409, nil)
	a.call(path+"/finish", first, "", 409, nil)
	a.call(path+"/extra", first, "", 409, nil)
	a.call(path+"/extra", pick, "", 400, nil)
	for _, body := range []string{first, strings.Replace(pick, `:0}`, `:5}`, 1), strings.Replace(pick, `:0}`, `:-1}`, 1), strings.Replace(pick, `:0}`, `:0,"quality":1}`, 1)} {
		a.call(path+"/pick", body, "", 400, nil)
	}
	for round := 1; round <= 2; round++ {
		a.login("rewardA")
		var pending map[string]any
		a.call(path, "", "", 200, &pending)
		if len(pending) != 4 || pending["state"] != "pending" || pending["round"] != float64(round) || pending["contest_id"] != float64(p.ID) || pending["vouchers"] != float64(0) {
			t.Fatal(pending)
		}
		body := strings.Replace(pick, `"round":1`, fmt.Sprintf(`"round":%d`, round), 1)
		var got map[string]any
		raw := a.call(path+"/pick", body, "", 200, &got)
		a.login("rewardA")
		if got["state"] != "picked" || got["slot"] != float64(0) || len(got["candidates"].([]any)) != 5 || a.call(path, "", "", 200, nil) != raw || a.call(path+"/pick", body, "", 200, nil) != raw {
			t.Fatal(got)
		}
		if round == 1 {
			_, err := s.AdjustWallet(owner, "admin", "reward-credit-9", game.WalletAdjustment{Currency: "vouchers", Direction: "grant", Amount: 9, Reason: "credit"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(a.call(path+"/extra", first, "", 409, nil), "点券不足") {
				t.Fatal("missing voucher message")
			}
			_, err = s.AdjustWallet(owner, "admin", "reward-credit-1", game.WalletAdjustment{Currency: "vouchers", Direction: "grant", Amount: 1, Reason: "credit"})
			if err != nil {
				t.Fatal(err)
			}
			a.call(path+"/extra", first, "", 200, nil)
			a.call(path+"/extra", first, "", 200, nil)
			a.call(path+"/finish", first, "", 409, nil)
		}
	}
	second := strings.Replace(first, `"round":1`, `"round":2`, 1)
	a.call(path+"/extra", second, "", 409, nil)
	for range 2 {
		if a.call(path+"/finish", second, "", 200, nil) != idle {
			t.Fatal("finish")
		}
	}
	a.call(path+"/extra", first, "", 409, nil)
}
