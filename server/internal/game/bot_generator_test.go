package game

import (
	"testing"

	"gorm.io/gorm"
)

func TestBotGeneration(t *testing.T) {
	db := database(t)
	pool, err := loadBotPool(db)
	check(t, err)
	var draft botDraft
	managers, clubs := map[string]bool{}, map[string]bool{}
	for i := range 100 {
		draft, err = pool.pick(560, 560, 0, botStyles[i%6], 0)
		check(t, err)
		managers[draft.Manager], clubs[draft.Club] = true, true
		if draft.Score != 560 || draft.Style != botStyles[i%6] {
			t.Fatal(draft)
		}
		seen := map[uint64]bool{}
		for _, p := range draft.Members {
			if p.PlayerID == 0 || seen[p.PlayerID] {
				t.Fatal(p)
			}
			seen[p.PlayerID] = true
		}
	}
	if len(managers) != 100 || len(clubs) != 100 {
		t.Fatalf("only %d managers and %d clubs in 100 drafts", len(managers), len(clubs))
	}
	if _, err := pool.pick(6993, 6993, 0, "", 0); err == nil {
		t.Fatal("不可达分数不应生成")
	}
	draft, err = pool.pick(540, 560, 5, "", 1)
	check(t, err)
	if draft.Score < 540 || draft.Score > 560 || draft.Formation.ID != 1 {
		t.Fatal(draft)
	}
	var id uint64
	commit := func(tx *gorm.DB) error {
		id, err = createBotTeam(tx, draft)
		return err
	}
	check(t, db.Transaction(commit))
	var a gameAccount
	check(t, db.First(&a, id).Error)
	if !a.IsBot || a.Club == "" || a.Manager == "" || a.AvatarSeed <= 0 {
		t.Fatal("电脑玩家身份错误")
	}
	var n int64
	check(t, db.Model(&gamePlayer{}).Where("owner_id = ? AND starter = ?", id, true).Count(&n).Error)
	if n != 7 {
		t.Fatal(n)
	}
	for _, model := range []any{&gameGear{}, &gameCard{}, &gameSession{}} {
		check(t, db.Model(model).Where("owner_id = ?", id).Count(&n).Error)
		if n != 0 {
			t.Fatal("生成了多余资产或会话")
		}
	}
	check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", draft.Members[0].ID).Update("rating", 999).Error)
	wantError(t, db.Transaction(commit), ErrConflict)
	check(t, db.Model(&gameAccount{}).Count(&n).Error)
	if n != 1 {
		t.Fatal("图鉴变化后留下残队")
	}
}

func TestBotProfileMigration(t *testing.T) {
	db := database(t)
	human := gameAccount{Username: "human", Manager: "经理人123456", Club: "星海竞技1234"}
	bot := gameAccount{Username: "bot", Manager: human.Manager, Club: human.Club, IsBot: true, Coins: 77}
	check(t, db.Create(&human).Error)
	check(t, db.Create(&bot).Error)
	contest := gameContest{OwnerID: human.ID, Opponent: bot.ID, Kind: "challenge", Snapshot: []byte(bot.Club), Report: []byte(bot.Manager)}
	check(t, db.Create(&contest).Error)
	check(t, db.Exec("ALTER TABLE game_accounts DROP COLUMN avatar_seed").Error)
	check(t, Migrate(db))
	var upgraded gameAccount
	check(t, db.First(&upgraded, bot.ID).Error)
	if upgraded.AvatarSeed <= 0 || upgraded.Manager == bot.Manager || upgraded.Club == bot.Club || upgraded.Coins != bot.Coins {
		t.Fatal(upgraded)
	}
	check(t, Migrate(db))
	for _, want := range []gameAccount{human, upgraded} {
		var got gameAccount
		check(t, db.First(&got, want.ID).Error)
		if got != want {
			t.Fatalf("profile changed: %v != %v", got, want)
		}
	}
	var saved gameContest
	check(t, db.First(&saved, contest.ID).Error)
	if string(saved.Snapshot) != bot.Club || string(saved.Report) != bot.Manager {
		t.Fatal("historical contest changed")
	}
	page, err := New(db, true).Managers(human.ID, 1)
	check(t, err)
	if len(page.Items) != 1 || page.Items[0].AvatarSeed != uint64(upgraded.AvatarSeed) {
		t.Fatal(page)
	}
}

func TestBotManagementProtection(t *testing.T) {
	db := database(t)
	s := New(db, true)
	check(t, s.Register("real-owner", "example-password", "真人", "真球队"))
	rows, err := s.BotBatch("isolated", BotInput{RequestID: "protect-teams-1234", Quantity: 2, Low: 560, High: 560}, false)
	check(t, err)
	a, b := rows[0].ID, rows[1].ID
	check(t, db.Create(&gameTeamReference{OwnerID: b, Source: "league:1"}).Error)
	for _, remove := range []bool{false, true} {
		result, err := s.ManageBots([]uint64{1, b}, remove)
		check(t, err)
		if len(result) != 2 || result[0].Error == "" || result[1].Error == "" {
			t.Fatal(result)
		}
	}
	check(t, db.Exec("CREATE TRIGGER no_updates BEFORE INSERT ON game_players BEGIN SELECT RAISE(ABORT,'rollback'); END").Error)
	result, err := s.ManageBots([]uint64{a}, false)
	check(t, err)
	if result[0].Error == "" {
		t.Fatal("重生成失败未报告")
	}
	check(t, db.Exec("DROP TRIGGER no_updates").Error)
	detail, err := s.TeamDetail(a)
	check(t, err)
	if len(detail.Members) != 7 || detail.Score != 560 {
		t.Fatal("原阵容丢失")
	}
	result, err = s.ManageBots([]uint64{a, b}, true)
	check(t, err)
	if result[0].Error != "" || result[1].Error == "" {
		t.Fatal(result)
	}
	_, err = s.TeamDetail(a)
	wantError(t, err, ErrNotFound)
	_, err = s.TeamDetail(b)
	check(t, err)
	_, err = s.Login("real-owner", "example-password")
	check(t, err)
}
