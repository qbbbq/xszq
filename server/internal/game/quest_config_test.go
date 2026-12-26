package game

import (
	"reflect"
	"testing"
)

func TestQuestConfigRevision(t *testing.T) {
	db := database(t)
	check(t, migrateQuestConfig(db))
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	if c.Revision != 1 || !reflect.DeepEqual(c.Draw, QuestDraw{Enabled: true, Count: 5, Rounds: 1, Level: 1, Mode: "independent", Quality: 3, Guarantees: 1, Repeat: true, Weights: []int{55, 35, 10, 0, 0, 0, 0, 0}, Positions: []int{}, Pool: []uint64{}}) {
		t.Fatal(c.Draw)
	}
	categories := map[string]bool{}
	want := map[string]int64{
		"daily_login": 10, "daily_lineup": 10, "daily_match": 15, "daily_goal": 15, "daily_chest_50": 20, "daily_chest_100": 30,
		"weekly_login": 30, "weekly_win": 50, "weekly_train": 30, "weekly_chest_300": 100,
		"first_login": 50, "first_match": 50, "first_friendly": 50, "opening_week": 100,
		"goals_10": 50, "goals_50": 100, "goals_100": 200,
	}
	var last QuestTask
	for _, task := range c.Tasks {
		if want[task.ID] == 0 || !reflect.DeepEqual(task.Rewards, []QuestReward{{Kind: "vouchers", Amount: want[task.ID]}}) {
			t.Fatal(task)
		}
		delete(want, task.ID)
		categories[task.Category] = true
		if task.Category == "beginner" {
			if !task.Enabled || task.Sort <= last.Sort || task.Target != 1 {
				t.Fatal(task)
			}
			switch task.Metric {
			case "login", "match", "goal", "friendly":
			default:
				t.Fatal(task)
			}
			last = task
		}
	}
	if len(want) != 0 || len(categories) != 7 || last.Metric != "friendly" {
		t.Fatal(categories, last)
	}
	c.Tasks[0].Name = "新任务"
	saved, err := s.SaveQuestConfig(c)
	check(t, err)
	if saved.Revision != 2 {
		t.Fatal(saved.Revision)
	}
	c.Tasks[0].Name = "过期"
	_, err = s.SaveQuestConfig(c)
	wantError(t, err, ErrConflict)
	check(t, migrateQuestConfig(db))
	got, err := readQuestConfig(db)
	check(t, err)
	if got.Revision != 2 || got.Tasks[0].Name != "新任务" {
		t.Fatal(got)
	}
}

func TestQuestLegacyConfig(t *testing.T) {
	db := database(t)
	s := New(db, false)
	c, err := s.QuestConfig()
	check(t, err)
	for i := range c.Tasks {
		q := &c.Tasks[i]
		switch q.ID {
		case "daily_login":
			q.Rewards = []QuestReward{{Kind: "coins", Amount: 987654}}
		case "daily_lineup":
			q.Rewards = []QuestReward{{Kind: "coins", Amount: 500}, {Kind: "vouchers", Amount: 77}}
		case "daily_match":
			q.Rewards = []QuestReward{{Kind: "coins", Amount: 500}, {Kind: "item", ID: NormalItem, Amount: 2}, {Kind: "card", ID: 105, Level: 3, Amount: 1}}
		case "daily_chest_50":
			q.Rewards = []QuestReward{{Kind: "item", ID: NormalItem, Amount: 1}}
		case "weekly_train":
			q.Rewards = []QuestReward{{Kind: "item", ID: ExperienceItem, Amount: 1}}
		case "daily_chest_100", "first_friendly":
			q.Rewards[0].Amount = 10
		case "weekly_chest_300":
			q.Rewards[0].Amount = 30
		case "opening_week":
			q.Rewards[0].Amount = 88
		}
	}
	check(t, db.Model(&gameQuestConfig{ID: 1}).Select("tasks", "revision").Updates(gameQuestConfig{Tasks: c.Tasks, Revision: 7}).Error)
	check(t, migrateQuestConfig(db))
	got, err := s.QuestConfig()
	check(t, err)
	if got.Revision != 7 || !reflect.DeepEqual(got.Draw, c.Draw) {
		t.Fatal(got.Revision, got.Draw)
	}
	for i, q := range got.Tasks {
		switch q.ID {
		case "daily_login", "daily_match":
			c.Tasks[i].Rewards[0] = QuestReward{Kind: "vouchers", Amount: questVoucherDefaults[q.ID]}
		case "daily_lineup":
			c.Tasks[i].Rewards = c.Tasks[i].Rewards[1:]
		}
		if !reflect.DeepEqual(q, c.Tasks[i]) {
			t.Fatal(q)
		}
	}
	saved, err := s.SaveQuestConfig(got)
	check(t, err)
	check(t, migrateQuestConfig(db))
	got, err = s.QuestConfig()
	check(t, err)
	if !reflect.DeepEqual(got, saved) {
		t.Fatal("custom vouchers changed after reload")
	}
}

func TestQuestConfigValidation(t *testing.T) {
	db := database(t)
	check(t, migrateQuestConfig(db))
	s := New(db, false)
	for i, mutate := range []func(*QuestTask){
		func(q *QuestTask) { q.ID = "Bad" }, func(q *QuestTask) { q.Name = " " }, func(q *QuestTask) { q.Category = "bad" },
		func(q *QuestTask) { q.Metric = "activity" }, func(q *QuestTask) { q.Category = "daily_chest"; q.Activity = 0 },
		func(q *QuestTask) { q.Target = 0 }, func(q *QuestTask) { q.Target = 1000001 }, func(q *QuestTask) { q.Activity = 1001 },
		func(q *QuestTask) { q.Category = "beginner"; q.Activity = 1 }, func(q *QuestTask) { q.Stage = 0 }, func(q *QuestTask) { q.Sort = 100001 },
		func(q *QuestTask) { q.Category = "limited"; q.Activity = 0; q.Start = 5; q.End = 5 }, func(q *QuestTask) { q.Rewards = nil },
		func(q *QuestTask) { q.Rewards[0] = QuestReward{Kind: "item", ID: 999, Amount: 1} },
		func(q *QuestTask) {
			q.Rewards[0] = QuestReward{Kind: "card", ID: 9007199254740991, Level: 1, Amount: 1}
		},
		func(q *QuestTask) { q.Rewards[0] = QuestReward{Kind: "card", ID: 105, Level: 10, Amount: 1} },
		func(q *QuestTask) { q.Rewards[0].Amount = 0 },
		func(q *QuestTask) { q.Rewards[0].Amount = walletMaxAmount + 1 },
		func(q *QuestTask) { q.Rewards[0].Kind = "coins" },
		func(q *QuestTask) { q.Rewards[0] = QuestReward{Kind: "card", ID: 105, Level: 1, Amount: 101} },
	} {
		c, err := s.QuestConfig()
		check(t, err)
		mutate(&c.Tasks[0])
		if _, err = s.SaveQuestConfig(c); err != ErrInvalid {
			t.Fatalf("case %d: %v", i, err)
		}
	}
	c, err := s.QuestConfig()
	check(t, err)
	c.Tasks = append(c.Tasks, c.Tasks[0])
	_, err = s.SaveQuestConfig(c)
	wantError(t, err, ErrInvalid)
	c.Tasks = c.Tasks[:1]
	q := &c.Tasks[0]
	q.Target = 1000000
	q.Activity = 1000
	q.Sort = 100000
	q.Rewards = []QuestReward{{Kind: "card", ID: 105, Level: 9, Amount: 100}, {Kind: "vouchers", Amount: walletMaxAmount}}
	_, err = s.SaveQuestConfig(c)
	check(t, err)
}
