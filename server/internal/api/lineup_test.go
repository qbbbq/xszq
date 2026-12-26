package api

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"football/internal/game"
)

func TestBenchOrder(t *testing.T) {
	c := newTestClient(t, true)
	c.call("register", `{"username":"benchuser","password":"example-password","manager":"coach","club":"city","lineup_a":true}`, "", 201, nil)
	c.login("benchuser")
	var state struct {
		FormationID  uint64 `json:"formation_id"`
		Revision     uint64
		Fingerprint  string
		Slots, Bench []uint64
	}
	var team struct {
		Lineup struct {
			Slots, Bench []uint64
			Valid        bool
		}
	}
	verify := func(revision uint64, want []uint64) {
		t.Helper()
		c.call("team", "", "", 200, &team)
		c.call("lineup", "", "", 200, &state)
		if state.Revision != revision || !team.Lineup.Valid || !slices.Equal(team.Lineup.Slots, state.Slots) || !slices.Equal(state.Bench, want) || !slices.Equal(team.Lineup.Bench, want) {
			t.Fatal(state, team)
		}
	}
	verify(0, []uint64{8, 9, 10, 11})
	payload := func(bench any) string {
		m := map[string]any{"formation_id": state.FormationID, "slots": state.Slots, "revision": state.Revision, "fingerprint": state.Fingerprint, "bench": bench}
		if bench == "omit" {
			delete(m, "bench")
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	for _, bad := range []any{nil, []int{}, []int{8, 9, 10}, []int{8, 8, 10, 11}, []int{8, 9, 10, 1}, []int{8, 9, 10, 999}} {
		c.call("lineup", payload(bad), "", 400, nil)
	}
	order := []uint64{11, 9, 10, 8}
	body := payload(order)
	c.call("lineup", body, "", 200, nil)
	c.call("lineup", body, "", 409, nil)
	c.login("benchuser")
	verify(1, order)
	c.call("lineup", payload("omit"), "", 200, nil)
	verify(2, order)
	state.Slots[6], order[0] = order[0], state.Slots[6]
	c.call("lineup", payload(order), "", 200, nil)
	verify(3, order)
}

func TestLineupEditor(t *testing.T) {
	c := newTestClient(t, true)
	c.call("lineup", "", "", 401, nil)
	c.call("register", `{"username":"coach123","password":"example-password","manager":"教练","club":"球队"}`, "", 201, nil)
	c.login("coach123")
	var state struct {
		FormationID uint64 `json:"formation_id"`
		Revision    uint64
		Fingerprint string
		Slots       []uint64
		Players     []any
		Formations  []any
		Recruits    json.RawMessage
	}
	c.call("lineup", "", "", 200, &state)
	if state.Recruits != nil {
		t.Error("阵容查询不应返回背包招募候选")
	}
	if state.FormationID == 0 || state.Revision != 0 || len(state.Players) != 7 || len(state.Slots) != 7 || len(state.Formations) != 14 || state.Fingerprint == "" {
		t.Fatal("旧首发未适配")
	}
	var best struct {
		Score int
		Slots []uint64
	}
	c.call("lineup/recommend", `{"formation_id":1}`, "", 200, &best)
	if best.Score == 0 || len(best.Slots) != 7 {
		t.Fatal(best)
	}
	payload := func(ids []uint64) string {
		b, _ := json.Marshal(map[string]any{"formation_id": state.FormationID, "revision": state.Revision, "slots": ids, "fingerprint": state.Fingerprint})
		return string(b)
	}
	c.call("lineup", payload(append(state.Slots, 8)), "", 400, nil)
	c.call("lineup", payload([]uint64{1, 2, 3, 4, 5, 6, 999}), "", 400, nil)
	valid := payload(state.Slots)
	var saved struct {
		Score int
		Slots []uint64
	}
	c.call("lineup", valid, "", 200, &saved)
	if saved.Score <= 0 || !slices.Equal(saved.Slots, state.Slots) {
		t.Fatal("保存应返回评分及已提交的七人", saved)
	}
	c.call("lineup", valid, "", 409, nil)
	c.call("lineup", "", "", 200, &state)
	if state.Revision != 1 {
		t.Fatal(state.Revision)
	}
}

func TestLineupRejectsLegacyRecruit(t *testing.T) {
	fixture, s := adminFixture(t)
	cfg, err := s.QuestConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Tasks = nil
	for _, metric := range []string{"lineup", "recruit"} {
		cfg.Tasks = append(cfg.Tasks, game.QuestTask{
			ID: metric, Name: metric, Metric: metric, Category: "achievement", Enabled: true,
			Target: 5, Stage: 1, Rewards: []game.QuestReward{{Kind: "vouchers", Amount: 1}},
		})
	}
	if _, err := s.SaveQuestConfig(cfg); err != nil {
		t.Fatal(err)
	}
	c, owner := walletPlayerAccount(t, fixture.router, s, "legacylineup", "教练", "球队")
	team, err := s.Snapshot(owner)
	if err != nil {
		t.Fatal(err)
	}
	var state game.LineupEditor
	c.call("lineup", "", "", 200, &state)
	// A valid outfield swap must not be applied even if the old client also
	// submits a recruit for the seventh slot or supplies seven valid starters.
	slots := state.Slots
	slots[1], slots[2] = slots[2], slots[1]
	for _, vacant := range []bool{true, false} {
		bench := []uint64{}
		slots[6] = state.Slots[6]
		if vacant {
			bench = append(bench, slots[6])
			slots[6] = 0
		}
		body, err := json.Marshal(map[string]any{
			"formation_id": state.FormationID, "revision": state.Revision, "fingerprint": state.Fingerprint,
			"slots": slots, "bench": bench, "recruits": []uint64{0, 0, 0, 0, 0, 0, team.Cards[0].ID},
		})
		if err != nil {
			t.Fatal(err)
		}
		c.call("lineup", string(body), "", 400, nil)
	}
	var latest game.LineupEditor
	c.call("lineup", "", "", 200, &latest)
	after, err := s.Snapshot(owner)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state, latest) || !reflect.DeepEqual(team, after) {
		t.Fatal("旧请求不得换人、增加修订、创建球员或消耗卡片")
	}
	var quests game.QuestState
	c.call("quests", "", "", 200, &quests)
	if len(quests.Tasks) != 2 || quests.Tasks[0].Progress != 0 || quests.Tasks[1].Progress != 0 {
		t.Fatal("拒绝旧请求不得增加保存或招募进度", quests.Tasks)
	}
}
