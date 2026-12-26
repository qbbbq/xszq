package main

import (
	"football/internal/game"
	"football/internal/match"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAdminConfig(t *testing.T) {
	t.Setenv("ADMIN_USERNAME", "operator")
	t.Setenv("ADMIN_PASSWORD", "test-only-password")
	t.Setenv("ADMIN_WEB_DIR", "")
	options := adminOptions()
	if options.Username != "operator" || options.Password != "test-only-password" || options.WebDir != "../admin/dist" {
		t.Fatal("后台配置错误")
	}
	t.Setenv("ADMIN_WEB_DIR", "custom/dist")
	if adminOptions().WebDir != "custom/dist" {
		t.Fatal("后台目录配置无效")
	}
}

func TestLocalAddress(t *testing.T) {
	t.Setenv("CLUB_PORT", "")
	addr, err := localAddress()
	if err != nil || addr != "127.0.0.1:18080" {
		t.Fatal(addr, err)
	}
	t.Setenv("CLUB_PORT", "18081")
	addr, err = localAddress()
	if err != nil || addr != "127.0.0.1:18081" {
		t.Fatal(addr, err)
	}
	for _, bad := range []string{"0", "65536", "08080", "18080 ", "abc", "-1"} {
		t.Setenv("CLUB_PORT", bad)
		if _, err := localAddress(); err == nil {
			t.Fatal("invalid CLUB_PORT accepted", bad)
		}
	}
}

func TestPersistentAdminCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin-catalog.db")
	var assets map[string][]map[string]any
	var drill match.Report
	for pass := 0; pass < 2; pass++ {
		db, err := openDemo(path)
		if err != nil {
			t.Fatal(err)
		}
		pool, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := pool.Close(); err != nil {
				t.Error(err)
			}
		})
		if err := game.Migrate(db); err != nil {
			t.Fatal(err)
		}
		s := game.New(db, true)
		if pass == 0 {
			drill, err = s.CrownDrill()
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Register("catalog", "test-only-password", "教练", "球队"); err != nil {
				t.Fatal(err)
			}
		}
		token, err := s.Login("catalog", "test-only-password")
		if err != nil {
			t.Fatal(err)
		}
		owner, err := s.Authenticate(token)
		if err != nil {
			t.Fatal(err)
		}
		current := make(map[string][]map[string]any)
		for _, table := range []string{"game_accounts", "game_players", "game_cards", "game_gears"} {
			var rows []map[string]any
			if err := db.Table(table).Order("id").Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			current[table] = rows
		}
		if pass == 0 {
			assets = current
		} else if !reflect.DeepEqual(assets, current) {
			t.Fatal("资料编辑或迁移改变了资产数据库行")
		}
		if pass == 0 {
			p, err := s.CatalogPlayer(1)
			if err != nil {
				t.Fatal(err)
			}
			p.Name = "后台编辑门将"
			p.BaseAttributes = nil // Exercise the legacy edit without overriding it with the old distribution.
			p.BaseStats[0] = 222
			level := 9
			p.Skill, p.SkillLevel = "测试扑救", &level
			if _, err := s.UpdateCatalogPlayer(1, p.PlayerFields); err != nil {
				t.Fatal(err)
			}
		}
		snapshot, err := s.Snapshot(owner)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Players[0].BaseStats[0] != 222 || snapshot.Players[0].SkillLevel == nil || *snapshot.Players[0].SkillLevel != 9 {
			t.Fatalf("第 %d 次打开未保留编辑: %v", pass+1, snapshot.Players[0].BaseStats)
		}
		report, err := s.Practice(owner)
		if err != nil {
			t.Fatal(err)
		}
		want := snapshot.Players[0].Attributes
		// 2-3-1A applies its organization bonus before summarizing.
		want.BallControl = want.BallControl * 105 / 100
		want.Passing = want.Passing * 105 / 100
		want.Awareness = want.Awareness * 105 / 100
		if report.Players[0].Attributes != want || report.Players[0].Stats != want.Summary() || report.Players[0].Name != "后台编辑门将" {
			t.Fatal("实战未使用数据库资料")
		}
		if replay, err := s.CrownDrill(); err != nil || !reflect.DeepEqual(drill, replay) {
			t.Fatal("目录编辑改变了固定演练")
		}
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMySQLConfig(t *testing.T) {
	for k, v := range map[string]string{"DB_HOST": "db.example.com", "DB_PORT": "3306", "DB_USER": "game", "DB_PASSWORD": "test-only", "DB_NAME": "football_game_dev"} {
		t.Setenv(k, v)
	}
	cfg, err := mysqlConfig()
	if err != nil || cfg.TLSConfig != "true" || cfg.MultiStatements || cfg.Addr != "db.example.com:3306" {
		t.Fatal("数据库连接参数不正确")
	}
	t.Setenv("DB_HOST", "unix:/tmp/mysql.sock")
	if _, err := mysqlConfig(); err == nil {
		t.Fatal("不能同时指定套接字和 TCP 端口")
	}
	t.Setenv("DB_PORT", "")
	cfg, err = mysqlConfig()
	if err != nil || cfg.Net != "unix" || cfg.Addr != "/tmp/mysql.sock" || !cfg.ParseTime || cfg.MultiStatements {
		t.Fatal("本机套接字配置错误")
	}
	t.Setenv("DB_PASSWORD", "")
	if _, err := mysqlConfig(); err == nil {
		t.Fatal("缺失密码必须阻止启动")
	}
}

func TestPersistentDemo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "本机测试.db")
	for i := 0; i < 2; i++ {
		db, err := openDemo(path)
		if err != nil {
			t.Fatal(err)
		}
		pool, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		if err := game.Migrate(db); err != nil {
			t.Fatal(err)
		}
		s := game.New(db, true)
		if i == 0 {
			if err := s.Register("demo", "local-password", "教练", "飞鹰"); err != nil {
				t.Fatal(err)
			}
		}
		token, err := s.Login("demo", "local-password")
		if err != nil {
			t.Fatal(err)
		}
		owner, err := s.Authenticate(token)
		if err != nil {
			t.Fatal(err)
		}
		state, err := s.Snapshot(owner)
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Equipment) != 3 || len(state.Players) != 7 {
			t.Fatal("演示资产错误")
		}
		keeper, gloves := state.Players[0], state.Equipment[1]
		if i == 0 {
			_, err = s.Apply(owner, "wear-once", game.Action{Kind: "wear_gear", PlayerID: keeper.ID, GearID: gloves.ID})
			if err != nil {
				t.Fatal(err)
			}
		} else if gloves.PlayerID == nil || *gloves.PlayerID != keeper.ID || keeper.Stats[4] != keeper.BaseStats[4]+9 {
			t.Fatal("重开演示库后手套或守门加成未恢复")
		}
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
