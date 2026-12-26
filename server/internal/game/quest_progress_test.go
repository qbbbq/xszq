package game

import (
	"reflect"
	"testing"
	"time"

	"gorm.io/gorm"
)

func progressDB(t *testing.T, tasks ...QuestTask) (*gorm.DB, time.Time) {
	t.Helper()
	db := database(t)
	check(t, migrateQuestProgress(db))
	check(t, migrateQuestConfig(db))
	for i, name := range []string{"old", "new", "bot"} {
		check(t, db.Create(&gameAccount{ID: uint64(i + 1), Username: name, IsBot: i == 2}).Error)
	}
	check(t, registerQuestBeginner(db, 2))
	check(t, registerQuestBeginner(db, 3))
	c, err := readQuestConfig(db)
	check(t, err)
	for i := range tasks {
		q := &tasks[i]
		q.Enabled = true
		q.Name = q.ID
		q.Sort = i + 1
		if q.Stage == 0 {
			q.Stage = 1
		}
		if q.Target == 0 {
			q.Target = 1
		}
		q.Rewards = []QuestReward{{Kind: "vouchers", Amount: 10}}
	}
	c.Tasks = tasks
	_, err = New(db, false).SaveQuestConfig(c)
	check(t, err)
	return db, time.Date(2026, 12, 26, 15, 59, 59, 0, time.UTC)
}

func progressState(t *testing.T, db *gorm.DB, owner uint64, now time.Time) QuestState {
	t.Helper()
	s, err := questState(db, owner, now)
	check(t, err)
	return s
}

func TestQuestProgressPeriods(t *testing.T) {
	db, now := progressDB(t,
		QuestTask{ID: "day", Category: "daily", Metric: "login", Activity: 10},
		QuestTask{ID: "week", Category: "weekly", Metric: "login", Target: 2, Activity: 7},
		QuestTask{ID: "box", Category: "daily_chest", Metric: "activity", Target: 10},
		QuestTask{ID: "big", Category: "weekly_chest", Metric: "activity", Target: 27})
	for _, id := range []uint64{1, 1, 3} {
		check(t, questEvent(db, id, "login", 5, now))
	}
	if b := progressState(t, db, 3, now); b.Beginner || b.DailyActivity != 0 {
		t.Fatal(b)
	}
	s := progressState(t, db, 1, now)
	sunday := now.Add(time.Second)
	monday := sunday.Add(24 * time.Hour)
	if s.Beginner || s.DailyActivity != 10 || s.WeeklyActivity != 10 || s.DailyReset != sunday.UnixMilli() || s.WeeklyReset != monday.UnixMilli() {
		t.Fatal(s)
	}
	rows, err := questClaim(db, 1, "", "", now)
	check(t, err)
	if len(rows) != 2 || !rows[0].Claimed || !rows[1].Claimed {
		t.Fatal(rows)
	}
	check(t, questEvent(db, 1, "login", 1, sunday))
	_, err = questClaim(db, 1, rows[0].ID, rows[0].Period, sunday)
	wantError(t, err, ErrConflict)
	s = progressState(t, db, 1, sunday)
	if s.DailyActivity != 10 || s.WeeklyActivity != 27 {
		t.Fatal(s)
	}
	rows, err = questClaim(db, 1, "", "", sunday)
	check(t, err)
	if len(rows) != 4 {
		t.Fatal(rows)
	}
	s = progressState(t, db, 1, monday)
	if s.DailyActivity+s.WeeklyActivity != 0 {
		t.Fatal(s)
	}
}

func TestQuestProgressExpiredSnapshot(t *testing.T) {
	db, now := progressDB(t,
		QuestTask{ID: "timed", Category: "limited", Metric: "match", Start: 1000, End: 2000, Resend: true},
		QuestTask{ID: "skip", Category: "limited", Metric: "match", Start: 1000, End: 2000})
	now = time.UnixMilli(1000)
	check(t, questEvent(db, 1, "match", 1, now.Add(-time.Millisecond)))
	if s := progressState(t, db, 1, now); len(s.Tasks) != 2 || s.Tasks[0].Progress != 0 {
		t.Fatal(s)
	}
	check(t, questEvent(db, 1, "match", 1, now))
	c, err := readQuestConfig(db)
	check(t, err)
	c.Tasks = nil
	_, err = New(db, false).SaveQuestConfig(c)
	check(t, err)
	var earned gameQuestProgress
	check(t, db.Where("task_id = ?", "timed").Take(&earned).Error)
	if earned.Earned == nil || earned.Earned.Rewards[0].Amount != 10 {
		t.Fatal(earned)
	}
	for i := 0; i < 2; i++ {
		check(t, db.Transaction(func(tx *gorm.DB) error {
			_, err := questState(tx, 1, time.UnixMilli(2000))
			return err
		}))
	}
	var count int64
	check(t, db.Model(&gameMessage{}).Where("owner_id = ?", 1).Count(&count).Error)
	if count != 1 {
		t.Fatal(count)
	}
}

func TestQuestProgressUnavailablePool(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "start", Category: "beginner", Metric: "login"})
	c, err := readQuestConfig(db)
	check(t, err)
	c.Draw.Pool = []uint64{9007199254740991}
	check(t, db.Model(&gameQuestConfig{ID: 1}).Select("draw").Updates(gameQuestConfig{Draw: c.Draw}).Error)
	check(t, questEvent(db, 2, "login", 1, now))
	_, err = questClaim(db, 2, "", "", now)
	check(t, err)
	_, err = questDrawCards(db, 2, 1, 0, now)
	wantError(t, err, ErrPoolUnavailable)
	if s := progressState(t, db, 2, now); len(s.Cards) != 0 || s.Remaining != 5 || !s.Tasks[0].Claimed {
		t.Fatal(s)
	}
}

func TestQuestProgressChainRollback(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "two", Category: "achievement", Metric: "goal", Chain: "goals", Stage: 2, Target: 3}, QuestTask{ID: "one", Category: "achievement", Metric: "goal", Chain: "goals"})
	check(t, questEvent(db, 1, "goal", 3, now))
	s := progressState(t, db, 1, now)
	if s.Tasks[0].ID != "one" || !s.Tasks[1].Locked || s.Tasks[1].Progress != 3 {
		t.Fatal(s)
	}
	_, err := questClaim(db, 1, "two", s.Tasks[1].Period, now)
	wantError(t, err, ErrConflict)
	err = db.Transaction(func(tx *gorm.DB) error {
		rows, err := questClaim(tx, 1, "", "", now)
		check(t, err)
		if len(rows) != 2 || rows[0].ID != "one" {
			t.Fatal(rows)
		}
		return ErrInvalid
	})
	wantError(t, err, ErrInvalid)
	rows, err := questClaim(db, 1, "", "", now)
	check(t, err)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	_, err = questClaim(db, 1, "one", s.Tasks[0].Period, now)
	wantError(t, err, ErrConflict)
}

func TestQuestProgressBatch(t *testing.T) {
	db, now := progressDB(t, QuestTask{ID: "first", Category: "beginner", Metric: "match"}, QuestTask{ID: "last", Category: "beginner", Metric: "friendly"})
	for _, id := range []uint64{1, 2} {
		check(t, questEvent(db, id, "match", 1, now))
	}
	if s := progressState(t, db, 1, now); len(s.Tasks) != 0 || s.Remaining != 0 {
		t.Fatal(s)
	}
	for _, metric := range []string{"match", "friendly"} {
		check(t, questEvent(db, 2, metric, 1, now))
		if s := progressState(t, db, 2, now); s.Remaining != 0 {
			t.Fatal(s)
		}
		_, err := questClaim(db, 2, "", "", now)
		check(t, err)
	}
	first, err := questDrawCards(db, 2, 1, 0, now)
	check(t, err)
	_, err = questDrawCards(db, 2, 1, 0, now)
	wantError(t, err, ErrConflict)
	c, err := readQuestConfig(db)
	check(t, err)
	c.Draw.Count = 3
	c.Draw.Level = 7
	_, err = New(db, false).SaveQuestConfig(c)
	check(t, err)
	later := now.Add(30 * 24 * time.Hour)
	s := progressState(t, db, 2, later)
	if !reflect.DeepEqual(s.Cards, first) || s.Remaining != 4 {
		t.Fatal(s)
	}
	rest, err := questDrawCards(db, 2, 4, 1, later)
	check(t, err)
	s = progressState(t, db, 2, later)
	if s.Remaining != 0 || !reflect.DeepEqual(s.Cards, append(first, rest...)) {
		t.Fatal(s)
	}
	orange := false
	for _, card := range s.Cards {
		if card.Level != 1 {
			t.Fatal(card)
		}
		orange = orange || card.Quality == 3
	}
	if !orange {
		t.Fatal(s.Cards)
	}
}
