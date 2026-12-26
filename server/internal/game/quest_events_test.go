package game

import (
	"testing"
	"time"

	"football/internal/match"
	"gorm.io/gorm"
)

func questEventService(t *testing.T, metrics ...string) *Service {
	t.Helper()
	var tasks []QuestTask
	for _, metric := range metrics {
		tasks = append(tasks, QuestTask{ID: metric, Category: "achievement", Metric: metric, Target: 100})
	}
	db, _ := progressDB(t, tasks...)
	return New(db, true)
}

func checkQuestEvents(t *testing.T, s *Service, owner uint64, want map[string]int) {
	t.Helper()
	rows := progressState(t, s.db, owner, time.Now()).Tasks
	if len(rows) != len(want) {
		t.Fatalf("owner %d: unexpected tasks %+v", owner, rows)
	}
	for _, row := range rows {
		if n, ok := want[row.Metric]; !ok || row.Progress != n {
			t.Errorf("owner %d %s: got %d, want %d", owner, row.Metric, row.Progress, n)
		}
	}
}

func TestQuestEventsActions(t *testing.T) {
	s := questEventService(t, "recruit", "train", "enhance", "dismantle")
	id := register(t, s, "actions")
	x := snapshot(t, s, id)
	check(t, changeItem(s.db, id, ExperienceItem, 1))
	check(t, changeItem(s.db, id, StoneItem, 2))
	for range 2 {
		apply(t, s, id, "use", Action{Kind: "use", CardID: x.Cards[0].ID})
		apply(t, s, id, "xp", Action{Kind: "use_exp", PlayerID: x.Players[0].ID, ExpectedLevel: 1, Item: ExperienceItem})
		apply(t, s, id, "single", Action{Kind: "dismantle", CardID: x.Cards[1].ID, ExpectedLevel: 1})
	}
	a := Action{Kind: "enhance_gear", GearID: x.Equipment[0].ID, Item: StoneItem}
	apply(t, s, id, "gear", a)
	s.roll = func() (int, error) { return 9999, nil }
	a.ExpectedLevel = 1
	if apply(t, s, id, "miss", a).Success {
		t.Fatal("expected failed upgrade")
	}
	cards := []gameCard{{OwnerID: id, VersionID: 301, Level: 1}, {OwnerID: id, VersionID: 301, Level: 1}}
	check(t, s.db.Create(&cards).Error)
	apply(t, s, id, "card", Action{Kind: "enhance", CardID: cards[0].ID, MaterialID: cards[1].ID, ExpectedLevel: 1})
	batch := []DismantleBatchItem{{cards[0].ID, 2}, {cards[1].ID, 1}, {x.Cards[2].ID, x.Cards[2].Level}}
	for range 2 {
		result, err := s.DismantleBatch(id, "batch", batch)
		check(t, err)
		if len(result.Processed) != 2 || len(result.Skipped) != 1 {
			t.Fatal(result)
		}
	}
	checkQuestEvents(t, s, id, map[string]int{"recruit": 1, "train": 1, "enhance": 2, "dismantle": 3})
}

func TestQuestEventsLineup(t *testing.T) {
	s := questEventService(t, "lineup", "recruit")
	id := register(t, s, "lineup")
	x, err := s.Lineup(id)
	check(t, err)
	slots := x.Slots
	slots[1], slots[2] = slots[2], slots[1]
	in := LineupInput{FormationID: x.FormationID, Revision: x.Revision, Fingerprint: x.Fingerprint, Slots: slots[:], Bench: x.Bench}
	_, err = s.SaveLineup(id, in)
	check(t, err)
	_, err = s.SaveLineup(id, in)
	wantError(t, err, ErrConflict)
	checkQuestEvents(t, s, id, map[string]int{"lineup": 1, "recruit": 0})
	card := snapshot(t, s, id).Cards[0]
	for range 2 {
		apply(t, s, id, "from-bag", Action{Kind: "use", CardID: card.ID})
	}
	checkQuestEvents(t, s, id, map[string]int{"lineup": 1, "recruit": 1})
}

func TestQuestEventsMatch(t *testing.T) {
	s := questEventService(t, "match", "friendly", "win", "goal")
	id := register(t, s, "contest")
	_, err := s.BotBatch("test", BotInput{RequestID: "quest-events-bot-123", Quantity: 1, Low: 560, High: 560}, false)
	check(t, err)
	p, err := s.PreviewContest(id, "friendly", 0)
	check(t, err)
	check(t, s.db.Exec(`CREATE TRIGGER fail_message BEFORE INSERT ON game_messages BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	if _, err = s.StartContest(id, p.ID); err == nil {
		t.Fatal("expected settlement rollback")
	}
	checkQuestEvents(t, s, id, map[string]int{"match": 0, "friendly": 0, "win": 0, "goal": 0})
	check(t, s.db.Exec("DROP TRIGGER fail_message").Error)
	for range 2 {
		r, err := s.StartContest(id, p.ID)
		check(t, err)
		wins := 0
		if r.Score[0] > r.Score[1] {
			wins++
		}
		checkQuestEvents(t, s, id, map[string]int{"match": 1, "friendly": 1, "win": wins, "goal": r.Score[0]})
	}
	// progressDB seeds two humans and a bot. Use fixed scores to exercise both sides.
	check(t, s.db.Transaction(func(tx *gorm.DB) error {
		if err := finishMatch(tx, 2, 1, "league", match.Report{Score: [2]int{1, 3}}); err != nil {
			return err
		}
		return finishMatch(tx, 3, 2, "challenge", match.Report{Score: [2]int{2, 2}})
	}))
	checkQuestEvents(t, s, 1, map[string]int{"match": 1, "friendly": 0, "win": 1, "goal": 3})
	checkQuestEvents(t, s, 2, map[string]int{"match": 2, "friendly": 0, "win": 0, "goal": 3})
	var n int64
	check(t, s.db.Model(&gameQuestProgress{}).Where("owner_id IN (?)", s.db.Model(&gameAccount{}).Select("id").Where("is_bot = ?", true)).Count(&n).Error)
	if n != 0 {
		t.Fatal("bot received progress")
	}
}

func TestQuestEventsTrade(t *testing.T) {
	s := questEventService(t, "trade")
	seller := register(t, s, "seller")
	buyer := marketBuyer(t, s, "buyer")
	check(t, changeItem(s.db, seller, StoneItem, 3))
	l, err := s.CreateListing(seller, "list", ListingInput{Asset: Asset{Kind: "item", Item: StoneItem}, Quantity: 3, UnitPrice: 100})
	check(t, err)
	p := Purchase{ListingID: l.ID, Quantity: 2, UnitPrice: 100}
	check(t, s.db.Exec(`CREATE TRIGGER fail_progress BEFORE INSERT ON game_quest_progresses BEGIN SELECT RAISE(ABORT,'fail'); END`).Error)
	if _, err = s.BuyListing(buyer, "buy", p); err == nil {
		t.Fatal("trade committed despite failed quest write")
	}
	check(t, s.db.Exec("DROP TRIGGER fail_progress").Error)
	for range 2 {
		_, err = s.BuyListing(buyer, "buy", p)
		check(t, err)
	}
	_, err = s.BuyListing(buyer, "oversell", p)
	wantError(t, err, ErrConflict)
	for _, id := range []uint64{seller, buyer} {
		checkQuestEvents(t, s, id, map[string]int{"trade": 1})
	}
}
