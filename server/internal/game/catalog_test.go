package game

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func catalogInput() CreatePlayerInput {
	return CreatePlayerInput{ID: 9001, PlayerID: 900, Code: "admin-test", PlayerFields: PlayerFields{
		Name: "测试球员", Quality: 5, Positions: []string{"CF", "LW", "RW"}, Rating: 100, Level: intLevel(30), Country: "中国", Club: "测试队",
		BaseStats: []int{120, 80, 100, 110, 30}, Skill: "测试射门", SkillLevel: intLevel(7),
	}}
}

func TestCatalogIdentityGuard(t *testing.T) {
	s := New(database(t), true)
	p := catalogInput()
	p.PlayerID = 1
	p.Name = "连川普"
	_, err := s.CreateCatalogPlayer(p)
	wantError(t, err, ErrConflict)
	p.PlayerID = p.ID
	_, err = s.CreateCatalogPlayer(p)
	check(t, err)
	p.ID++
	p.Code = "alternate"
	p.Name = "罗文骏"
	_, err = s.CreateCatalogPlayer(p)
	wantError(t, err, ErrConflict)
	p.Name = "连川普（巅峰）"
	_, err = s.CreateCatalogPlayer(p)
	check(t, err)
	p.Name = "罗文骏"
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	wantError(t, err, ErrConflict)
}

func TestCatalogCRUD(t *testing.T) {
	s := New(database(t), true)
	input := catalogInput()
	created, err := s.CreateCatalogPlayer(input)
	check(t, err)
	if created.PositionAbbreviation != "CF / LW / RW" || created.LegacyPosition != "FW" || !created.Deletable {
		t.Fatal(created)
	}
	page, err := s.ListCatalogPlayers(CatalogQuery{Position: "RW", Page: 1, PageSize: 20})
	check(t, err)
	if page.Total != 1 || page.Items[0].ID != 9001 {
		t.Fatal(page)
	}
	input.Positions = []string{"CWP"}
	input.Name = " 已更新 "
	updated, err := s.UpdateCatalogPlayer(9001, input.PlayerFields)
	check(t, err)
	if updated.LegacyPosition != "FW" || updated.PositionAbbreviation != "CWP" || updated.Name != "已更新" {
		t.Fatal(updated)
	}
	got, err := s.CatalogPlayer(9001)
	check(t, err)
	if !reflect.DeepEqual(got, updated) {
		t.Fatal(got)
	}
	check(t, s.DeleteCatalogPlayer(9001))
	_, err = s.CatalogPlayer(9001)
	wantError(t, err, ErrNotFound)
	wantError(t, s.DeleteCatalogPlayer(9001), ErrNotFound)
}

func TestCatalogOptionalClub(t *testing.T) {
	s := New(database(t), true)
	wantError(t, s.Register("club-check", "test-password", "manager", "  "), ErrInvalid)
	p := catalogInput()
	p.Club = ""
	created, err := s.CreateCatalogPlayer(p)
	check(t, err)
	if created.Club != "" {
		t.Fatal(created.Club)
	}
	for _, invalid := range []string{strings.Repeat("队", 65), "队\x00", "\xff"} {
		p.Club = invalid
		_, err := s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
		wantError(t, err, ErrInvalid)
	}
	p.Club = " " + strings.Repeat("队", 64) + " "
	updated, err := s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	if updated.Club != strings.TrimSpace(p.Club) {
		t.Fatal(updated.Club)
	}
	p.Club = " \t "
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	check(t, Migrate(s.db))
	got, err := New(s.db, true).CatalogPlayer(p.ID)
	check(t, err)
	if got.Club != "" {
		t.Fatal(got.Club)
	}
}

func TestCatalogValidationAndConflicts(t *testing.T) {
	s := New(database(t), true)
	for name, change := range map[string]func(*CreatePlayerInput){
		"无位置":  func(p *CreatePlayerInput) { p.Positions = nil },
		"四位置":  func(p *CreatePlayerInput) { p.Positions = append(p.Positions, "CAM") },
		"重复":   func(p *CreatePlayerInput) { p.Positions = []string{"CF", "CF"} },
		"旧位置":  func(p *CreatePlayerInput) { p.Positions = []string{"FW"} },
		"少五维":  func(p *CreatePlayerInput) { p.BaseStats = p.BaseStats[:4] },
		"多五维":  func(p *CreatePlayerInput) { p.BaseStats = append(p.BaseStats, 0) },
		"负五维":  func(p *CreatePlayerInput) { p.BaseStats[0] = -1 },
		"空姓名":  func(p *CreatePlayerInput) { p.Name = " " },
		"空国籍":  func(p *CreatePlayerInput) { p.Country = "" },
		"大评分":  func(p *CreatePlayerInput) { p.Rating = 1000 },
		"零等级":  func(p *CreatePlayerInput) { p.Level = intLevel(0) },
		"无品质":  func(p *CreatePlayerInput) { p.Quality = 0 },
		"技能等级": func(p *CreatePlayerInput) { p.SkillLevel = intLevel(10) },
		"代码":   func(p *CreatePlayerInput) { p.Code = "含中文" },
		"编号":   func(p *CreatePlayerInput) { p.ID = 9007199254740992 },
	} {
		t.Run(name, func(t *testing.T) {
			p := catalogInput()
			change(&p)
			_, err := s.CreateCatalogPlayer(p)
			wantError(t, err, ErrInvalid)
		})
	}
	page, err := s.ListCatalogPlayers(CatalogQuery{Page: 1, PageSize: 50})
	check(t, err)
	if page.Total != 934 {
		t.Fatal("非法请求写入了数据", page.Total)
	}
	p := catalogInput()
	p.Quality = 2
	_, err = s.CreateCatalogPlayer(p)
	check(t, err)
	p.ID++
	p.Code = "other"
	p.Quality = 3
	_, err = s.CreateCatalogPlayer(p)
	check(t, err)
	p.Quality = 5
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	p.Quality = 4
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	p.ID = 9003
	p.Code = "admin-test"
	_, err = s.CreateCatalogPlayer(p)
	wantError(t, err, ErrConflict)
	for _, q := range []CatalogQuery{{Page: 0, PageSize: 20}, {Page: 1, PageSize: 100}, {Page: 1, PageSize: 20, Position: "FW"}, {Page: 1, PageSize: 20, Quality: 9}} {
		_, err = s.ListCatalogPlayers(q)
		wantError(t, err, ErrInvalid)
	}
}

func TestCatalogLiteralSearchAndPages(t *testing.T) {
	s := New(database(t), true)
	p := catalogInput()
	p.Name = "100%_!测试"
	_, err := s.CreateCatalogPlayer(p)
	check(t, err)
	for _, keyword := range []string{"%", "_", "!", "admin-test"} {
		page, err := s.ListCatalogPlayers(CatalogQuery{Keyword: keyword, Quality: 5, Position: "LW", Page: 1, PageSize: 10})
		check(t, err)
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != p.ID {
			t.Fatal(keyword, page)
		}
	}
	page, err := s.ListCatalogPlayers(CatalogQuery{Page: 94, PageSize: 10})
	check(t, err)
	if page.Total != 935 || len(page.Items) != 5 {
		t.Fatal(page)
	}
	page, err = s.ListCatalogPlayers(CatalogQuery{Page: 999, PageSize: 20})
	check(t, err)
	if len(page.Items) != 0 || page.Items == nil || page.Total != 935 {
		t.Fatal(page)
	}
}

func TestCatalogDeleteProtectionAndRollback(t *testing.T) {
	db := database(t)
	s := New(db, true)
	for _, id := range []uint64{1, 101, 105, 201, 301} {
		wantError(t, s.DeleteCatalogPlayer(id), ErrProtected)
	}
	p := catalogInput()
	_, err := s.CreateCatalogPlayer(p)
	check(t, err)
	owner := register(t, s, "catalog-owner")
	card := gameCard{OwnerID: owner, VersionID: p.ID, Level: 1}
	check(t, db.Create(&card).Error)
	wantError(t, s.DeleteCatalogPlayer(p.ID), ErrProtected)
	record, err := s.CatalogPlayer(p.ID)
	check(t, err)
	if record.Deletable || record.DeleteReason == "" {
		t.Fatal(record)
	}
	result, err := s.Apply(owner, "catalog-use", Action{Kind: "use", CardID: card.ID})
	check(t, err)
	wantError(t, s.DeleteCatalogPlayer(p.ID), ErrProtected)
	check(t, db.Delete(&gamePlayer{}, result.PlayerID).Error)
	check(t, s.DeleteCatalogPlayer(p.ID))
	check(t, db.Exec(`CREATE TRIGGER reject_profile BEFORE INSERT ON game_version_profiles BEGIN SELECT RAISE(ABORT,'private failure'); END`).Error)
	p.ID++
	p.Code = "rollback-new-code"
	_, err = s.CreateCatalogPlayer(p)
	if err == nil || errors.Is(err, ErrInvalid) {
		t.Fatal("未模拟写入失败", err)
	}
	var count int64
	check(t, db.Model(&gameVersion{}).Where("id = ?", p.ID).Count(&count).Error)
	if count != 0 {
		t.Fatal("版本未随资料回滚")
	}
}

func TestCatalogConcurrentRecruitAndDelete(t *testing.T) {
	db := database(t)
	s := New(db, true)
	p := catalogInput()
	_, err := s.CreateCatalogPlayer(p)
	check(t, err)
	owner := register(t, s, "catalog-concurrent")
	c := gameCard{OwnerID: owner, VersionID: p.ID, Level: 1}
	check(t, db.Create(&c).Error)
	var wg sync.WaitGroup
	start := make(chan struct{})
	var recruit Result
	var recruitErr, deleteErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		recruit, recruitErr = New(db, true).Apply(owner, "concurrent-use", Action{Kind: "use", CardID: c.ID})
	}()
	go func() { defer wg.Done(); <-start; deleteErr = New(db, true).DeleteCatalogPlayer(p.ID) }()
	close(start)
	wg.Wait()
	check(t, recruitErr)
	wantError(t, deleteErr, ErrProtected)
	if !recruit.Success || recruit.PlayerID == 0 {
		t.Fatal("并发招募未成功", recruit)
	}
	var cardsLeft, playersCreated int64
	check(t, db.Model(&gameCard{}).Where("id = ?", c.ID).Count(&cardsLeft).Error)
	check(t, db.Model(&gamePlayer{}).Where("id = ? AND version_id = ?", recruit.PlayerID, p.ID).Count(&playersCreated).Error)
	if cardsLeft != 0 || playersCreated != 1 {
		t.Fatal("并发招募资产不完整", cardsLeft, playersCreated)
	}
	var dangling int64
	check(t, db.Table("game_players p").Joins("LEFT JOIN game_versions v ON v.id=p.version_id").Where("v.id IS NULL").Count(&dangling).Error)
	if dangling != 0 {
		t.Fatal("出现悬空球员")
	}
	_, err = s.CatalogPlayer(p.ID)
	check(t, err)
}

func TestCatalogReservedIDsCannotBeCreated(t *testing.T) {
	db := database(t)
	s := New(db, true)
	for _, id := range []uint64{105, 201, 301} {
		// Simulate a dialect where SQLite-only seed versions are not installed.
		check(t, db.Delete(&gameVersionProfile{}, "version_id = ?", id).Error)
		check(t, db.Delete(&gameVersion{}, id).Error)
		input := catalogInput()
		input.ID = id
		_, err := s.CreateCatalogPlayer(input)
		wantError(t, err, ErrInvalid)
	}
}

func TestCatalogZeroStatsRemainPlayable(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "zero-stats")
	p, err := s.CatalogPlayer(1)
	check(t, err)
	p.BaseAttributes = nil // Exercise the legacy five-stat input.
	p.BaseStats = []int{0, 0, 0, 0, 0}
	_, err = s.UpdateCatalogPlayer(1, p.PlayerFields)
	check(t, err)
	report, err := s.Practice(owner)
	check(t, err)
	if report.Players[0].Stats != [5]int{} {
		t.Fatal("合法全零属性被替换")
	}
	check(t, db.Delete(&gameVersionProfile{}, "version_id = ?", 1).Error)
	_, err = s.Practice(owner)
	wantError(t, err, ErrInvalid)
}
