package api

import (
	"encoding/json"
	"fmt"
	"testing"

	"football/internal/game"
)

func TestQuestMailThroughAPI(t *testing.T) {
	c, s := adminFixture(t)
	p, _ := walletPlayerAccount(t, c.router, s, "mailuser", "coach", "club")
	p.call("quests/mail", `{"id":0,"through_id":1}`, "empty", 409, nil)
	p.call("quests/mail", `{"id":1,"through_id":1}`, "single", 400, nil)
	p.call("quests/mail", `{"through_id":9007199254740992}`, "unsafe", 400, nil)
}

func TestQuestAPI(t *testing.T) {
	c, s := adminFixture(t)
	const path = "/admin/api/quests"
	adminCall(t, c.router, "GET", path, "", "", 401)
	token := adminLogin(t, c.router)
	var config game.QuestConfig
	if err := json.Unmarshal(adminCall(t, c.router, "GET", path, token, "", 200), &config); err != nil {
		t.Fatal(err)
	}
	if config.Revision != 1 || config.Draw.Count != 5 {
		t.Fatal(config.Draw)
	}
	config.Tasks = []game.QuestTask{{ID: "start", Name: "初来乍到", Category: "beginner", Enabled: true, Metric: "login", Target: 1, Stage: 1, Rewards: []game.QuestReward{{Kind: "coins", Amount: 50}, {Kind: "vouchers", Amount: 5}, {Kind: "item", ID: 101, Amount: 2}, {Kind: "card", ID: 105, Level: 3, Amount: 1}}}}
	b, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	adminCall(t, c.router, "PUT", path, token, string(b), 400)
	config.Tasks[0].Rewards = config.Tasks[0].Rewards[1:]
	b, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	adminCall(t, c.router, "PUT", path, token, string(b), 200)
	adminCall(t, c.router, "PUT", path, token, string(b), 409)
	c.call("quests", "", "", 401, nil)
	p, id := walletPlayerAccount(t, c.router, s, "questuser", "coach", "club")
	var state game.QuestState
	p.call("quests", "", "", 200, &state)
	if !state.Beginner || len(state.Tasks) != 1 || state.Tasks[0].Progress != 1 || state.Remaining != 0 {
		t.Fatal(state)
	}
	var before, after game.Snapshot
	p.call("team", "", "", 200, &before)
	if !before.QuestReady {
		t.Fatal("missing red dot")
	}
	const claim = `{"id":"start","period":"beginner"}`
	const first = `{"count":1,"offset":0}`
	p.call("quests/draw", first, "early", 409, nil)
	p.call("quests/claim", `{}`, "missing", 400, nil)
	p.call("quests/claim", claim, "", 400, nil)
	for range 2 {
		var paid game.QuestPayout
		p.call("quests/claim", claim, "ok", 200, &paid)
		if len(paid.Rewards) != 3 || paid.Rewards[0] != config.Tasks[0].Rewards[0] {
			t.Fatal(paid)
		}
	}
	p.call("quests/claim", claim, "duplicate", 409, nil)
	p.call("quests/draw", first, "ok", 409, nil)
	for range 2 {
		p.call("quests/draw", first, "first", 200, nil)
	}
	p.login("questuser")
	p.call("quests", "", "", 200, &state)
	if len(state.Cards) != 1 || state.Remaining != 4 {
		t.Fatal(state)
	}
	p.call("quests/draw", first, "again", 409, nil)
	p.call("quests/draw", `{"count":4,"offset":1}`, "rest", 200, nil)
	p.call("team", "", "", 200, &after)
	if after.QuestReady || len(after.Cards) != len(before.Cards)+6 || after.Wallet.Coins != before.Wallet.Coins || after.Wallet.Vouchers-before.Wallet.Vouchers != 5 || after.Items[0].Available-before.Items[0].Available != 2 {
		t.Fatal(after.QuestReady, len(after.Cards), after.Wallet, after.Items[0])
	}
	var history game.QuestHistory
	if err = json.Unmarshal(adminCall(t, c.router, "GET", fmt.Sprintf("%s/records?owner_id=%d", path, id), token, "", 200), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Records) != 3 || len(history.State.Cards) != 5 || history.State.Remaining != 0 {
		t.Fatal(history)
	}
	for _, card := range history.State.Cards {
		if card.Quality == 3 {
			return
		}
	}
	t.Fatal("missing orange")
}

func TestQuestClaimAllAPI(t *testing.T) {
	c, s := adminFixture(t)
	cfg, err := s.QuestConfig()
	if err != nil {
		t.Fatal(err)
	}
	for i := range cfg.Tasks {
		if cfg.Tasks[i].ID == "daily_chest_50" {
			cfg.Tasks[i].Target = 20
		}
	}
	if _, err = s.SaveQuestConfig(cfg); err != nil {
		t.Fatal(err)
	}
	p, _ := walletPlayerAccount(t, c.router, s, "batchuser", "coach", "club")
	var before, after game.Snapshot
	p.call("team", "", "", 200, &before)
	const all = `{"id":"","period":""}`
	for range 2 {
		var payout game.QuestPayout
		p.call("quests/claim", all, "batch", 200, &payout)
		if len(payout.Rewards) != 3 || len(payout.Cards) != 0 {
			t.Fatal(payout)
		}
	}
	p.call("quests/claim", all, "again", 409, nil)
	p.call("team", "", "", 200, &after)
	if after.QuestReady || after.Wallet.Coins != before.Wallet.Coins || after.Wallet.Vouchers-before.Wallet.Vouchers != 80 || len(after.Cards) != len(before.Cards) {
		t.Fatal(after.Wallet, after.QuestReady)
	}
}
