package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"football/internal/api"
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

type godotFlow struct{ name, pass string }

func checkFirstLoginQuests(t *testing.T, service *game.Service, owner uint64, registered, loggedIn bool) {
	t.Helper()
	if registered || !loggedIn {
		t.Fatalf("首次登录 QuestReady 应从 false 变为 true，实际 %t -> %t", registered, loggedIn)
	}
	quests, err := service.Quests(owner, false)
	if err != nil {
		t.Fatal(err)
	}
	ready := map[string]bool{}
	for _, task := range quests.State.Tasks {
		if task.Metric == "login" && task.Progress == 1 && task.Target == 1 && !task.Locked && !task.Claimed {
			ready[task.ID] = true
		}
	}
	if !ready["daily_login"] || !ready["first_login"] {
		t.Fatal("每日签到和新手首次登录均应完成且可领取")
	}
}

func TestGodotAttributes(t *testing.T) {
	runGodotFlows(t, []godotFlow{{"attributes", "PASS: 十五项、主罚读回与毫秒回放"}})
}

func TestGodotLab(t *testing.T) {
	runGodotFlows(t, []godotFlow{{"lab", "PASS: 真实任务领取、绿卡培养与五卡合成"}})
}

// TestGodotFlow 只在指定 Godot 路径时启动，不占用启动器端口或复用玩家存档。
func TestGodotFlow(t *testing.T) {
	runGodotFlows(t, []godotFlow{
		{"normal", "PASS: 注册、首发"}, {"lineup-a", "PASS: A 版注册"},
		{"tactics", "PASS: 真实布阵"},
		{"preview", "PASS: 联网预览、定向发卡、状态刷新及返回隔离"},
		{"hover", "PASS: 真实 Go 快照悬浮、原网页卡面及只读资产隔离"},
		{"web-album", "PASS: unified 934/78, eight qualities, admin sync and unchanged assets"},
		{"wallet", "PASS: 真实钱包发放、扣减、超额拒绝与主城同步"},
		{"friendly", "PASS: 真实友谊赛两轮翻牌与回放"},
	})
}

func runGodotFlows(t *testing.T, flows []godotFlow) {
	bin := os.Getenv("GODOT_BIN")
	if bin == "" {
		t.Skip("设置 GODOT_BIN 后运行客户端联调")
	}
	for _, flow := range flows {
		t.Run(flow.name, func(t *testing.T) {
			db, err := openDemo(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if flow.name == "web-album" {
				// Pre-profile SQLite schema, before quality 7/8 and source bindings.
				for _, sql := range []string{
					`CREATE TABLE game_versions (id integer PRIMARY KEY CHECK(id>0),player_id integer NOT NULL CHECK(player_id>0),code text NOT NULL CHECK(code<>''),quality integer NOT NULL CHECK(quality BETWEEN 1 AND 6),name text NOT NULL,position text NOT NULL)`,
					`CREATE UNIQUE INDEX ux_game_player_code ON game_versions(player_id,code)`,
					`CREATE UNIQUE INDEX ux_game_exclusive ON game_versions(player_id) WHERE quality BETWEEN 2 AND 4`,
					`INSERT INTO game_versions VALUES
					(1,1,'base',1,'林川','GK'),(2,2,'base',1,'杨帆','DF'),(3,3,'base',1,'高远','DF'),
					(4,4,'base',1,'徐朗','MF'),(5,5,'base',1,'江平','MF'),(6,6,'base',1,'余海','MF'),(7,7,'base',1,'陆锋','FW'),
					(101,10,'legend-1',5,'梅西','FW'),(102,10,'legend-2',5,'梅西','FW'),(103,10,'classic',3,'梅西','FW'),
					(104,10,'peak',6,'梅西','FW'),(105,10,'world-champion',6,'梅西（世界冠军）','FW'),
					(201,201,'lineup-a',4,'阿兰·希勒','FW'),(202,202,'lineup-a',4,'维埃拉','MF'),(203,203,'lineup-a',4,'罗伊·基恩','MF'),
					(204,204,'lineup-a',3,'杰拉德','MF'),(205,205,'lineup-a',5,'巴雷西','DF'),(206,206,'lineup-a',4,'耶罗','DF'),
					(207,207,'lineup-a',4,'曾加','GK'),(208,208,'lineup-a',4,'多纳多尼','MF'),(209,209,'lineup-a',5,'普拉蒂尼','MF'),
					(210,210,'lineup-a',4,'科斯塔库塔','DF'),(211,211,'lineup-a',4,'保罗·罗西','FW'),(301,301,'legend-1',5,'马尔蒂尼','DF')`,
				} {
					if err := db.Exec(sql).Error; err != nil {
						t.Fatal(err)
					}
				}
				r, err := game.UpgradeUnifiedCatalog(db)
				if err != nil || r.AlreadyUnified || r.ExistingVersions != 24 || len(r.Replacements) != 24 || r.ExpectedActiveVersions != 926 {
					t.Fatalf("legacy upgrade: %v %+v", err, r.Conflicts)
				}
			}
			if err := game.Migrate(db); err != nil {
				t.Fatal(err)
			}
			gin.SetMode(gin.ReleaseMode)
			service := game.New(db, true)
			var walletAdminPassword string
			var router http.Handler = api.New(service)
			if flow.name == "wallet" {
				var secret [24]byte
				if _, err := rand.Read(secret[:]); err != nil {
					t.Fatal("生成临时管理员密码失败")
				}
				walletAdminPassword = hex.EncodeToString(secret[:])
				router = api.New(service, api.AdminOptions{Username: "wallet-admin", Password: walletAdminPassword})
			}
			var requestsMu sync.Mutex
			requests := map[string]int{}
			edits := 0
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// All home screens also read the authenticated manager directory.
				directory := r.Method == http.MethodPost && r.URL.Path == "/v1/contests/managers" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
				homeRead := r.Method == http.MethodGet && (r.URL.Path == "/v1/stamina" || r.URL.Path == "/v1/friendly/reward") && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
				if flow.name == "friendly" || flow.name == "attributes" {
					requestsMu.Lock()
					requests[r.Method+" "+r.URL.Path]++
					requestsMu.Unlock()
				}
				if flow.name == "wallet" {
					requestsMu.Lock()
					requests[r.Method+" "+r.URL.Path]++
					requestsMu.Unlock()
					allowed := directory || homeRead || (r.Method == http.MethodPost && r.URL.Path == "/v1/login") ||
						(r.Method == http.MethodGet && (r.URL.Path == "/v1/team" || r.URL.Path == "/v1/wallet")) ||
						strings.HasPrefix(r.URL.Path, "/admin/api/")
					if !allowed {
						t.Errorf("wallet 仅允许真实登录、只读钱包、同步及管理员接口，拒绝 %s %s", r.Method, r.URL.Path)
						http.Error(w, "wallet test route rejected", http.StatusForbidden)
						return
					}
				}
				if flow.name == "web-album" && !homeRead {
					requestsMu.Lock()
					requests[r.Method+" "+r.URL.Path]++
					requestsMu.Unlock()
					allowed := directory || (r.Method == http.MethodPost && r.URL.Path == "/v1/login") ||
						(r.Method == http.MethodGet && r.URL.Path == "/v1/team")
					if !allowed {
						t.Errorf("web-album 仅允许登录和只读快照，拒绝 %s %s", r.Method, r.URL.Path)
						http.Error(w, "read-only web album test", http.StatusForbidden)
						return
					}
					if r.URL.Path == "/v1/team" && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
						t.Error("web-album 快照必须使用真实登录令牌")
						return
					}
					// Finish the last read-only baseline before the independent admin edit.
					if r.URL.Path == "/v1/team" && r.Header.Get("Idempotency-Key") == "final-baseline" {
						baseline := httptest.NewRecorder()
						router.ServeHTTP(baseline, r)
						if baseline.Code != http.StatusOK {
							t.Errorf("baseline status %d", baseline.Code)
							return
						}
						requestsMu.Lock()
						defer requestsMu.Unlock()
						edits++
						p, err := service.CatalogPlayer(103)
						if err != nil || p.Rating != 92 {
							t.Errorf("admin baseline #103: %v", err)
							return
						}
						p.Rating = 93
						if _, err := service.UpdateCatalogPlayer(103, p.PlayerFields); err != nil {
							t.Error(err)
						}
						w.Header().Set("Content-Type", baseline.Header().Get("Content-Type"))
						w.Write(baseline.Body.Bytes())
						return
					}
				}
				// Returning home refreshes the read-only message list, never /messages/read.
				messageList := r.Method == http.MethodPost && r.URL.Path == "/v1/messages" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
				if flow.name == "hover" && !homeRead && !messageList {
					requestsMu.Lock()
					requests[r.Method+" "+r.URL.Path]++
					requestsMu.Unlock()
					allowed := directory || (r.Method == http.MethodPost && r.URL.Path == "/v1/login") ||
						(r.Method == http.MethodGet && r.URL.Path == "/v1/team") ||
						(r.Method == http.MethodPost && (r.URL.Path == "/v1/crown-drill" || r.URL.Path == "/v1/red-black-drill"))
					if !allowed {
						t.Errorf("hover 只允许登录、只读快照及显式演练，拒绝 %s %s", r.Method, r.URL.Path)
						http.Error(w, "read-only hover test", http.StatusForbidden)
						return
					}
				}
				if r.URL.Path == "/v1/crown-drill" || r.URL.Path == "/v1/red-black-drill" {
					body, err := io.ReadAll(r.Body)
					r.Body.Close()
					r.Body = io.NopCloser(bytes.NewReader(body))
					if err != nil || r.Method != http.MethodPost || string(body) != "{}" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
						t.Error("真实预览请求必须使用鉴权 POST 和空 JSON 对象")
					}
					requestsMu.Lock()
					requests[r.URL.Path]++
					requestsMu.Unlock()
				}
				router.ServeHTTP(w, r)
			}))
			defer srv.Close()
			host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
			if err != nil || host != "127.0.0.1" || port == "8080" || port == defaultPort {
				t.Fatalf("测试需要本机 IPv4 地址：%v", srv.Listener.Addr())
			}
			srv.Start()
			t.Setenv("CLUB_PORT", port)
			t.Setenv("CLUB_TEST_PORT", port)
			script := "res://tests/flow.gd"
			if flow.name == "tactics" {
				script = "res://tests/tactics.gd"
			}
			var password string
			var owner struct{ ID uint64 }
			var before game.Snapshot
			type grant struct{ OwnerID, VersionID uint64 }
			var grantsBefore []grant
			if flow.name == "preview" || flow.name == "hover" {
				requestsMu.Lock()
				clear(requests)
				requestsMu.Unlock()
				var secret [24]byte
				if _, err := rand.Read(secret[:]); err != nil {
					t.Fatal("生成临时测试密码失败")
				}
				password = hex.EncodeToString(secret[:])
				if err := service.RegisterWithLineup("whysss", password, "预览教练", "隔离训练队", true); err != nil {
					t.Fatal(err)
				}
				if err := db.Table("game_accounts").Select("id").Where("username = ?", "whysss").Take(&owner).Error; err != nil {
					t.Fatal(err)
				}
				before, err = service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if len(before.Cards) != 14 || len(before.Players) != 11 {
					t.Fatal("A 版注册应保留原有 14 张卡和 11 名球员，登录前不发预览卡")
				}
				script = "res://tests/preview_live.gd"
				if flow.name == "hover" {
					// Seed only this temporary account through real login; UI logins must not grant again.
					if _, err := service.Login("whysss", password); err != nil {
						t.Fatal(err)
					}
					before, err = service.Snapshot(owner.ID)
					if err != nil {
						t.Fatal(err)
					}
					if err := db.Table("game_preview_grants").Where("owner_id = ?", owner.ID).Order("version_id").Find(&grantsBefore).Error; err != nil {
						t.Fatal(err)
					}
					if len(before.Cards) != 16 || !reflect.DeepEqual(grantsBefore, []grant{{owner.ID, 105}, {owner.ID, 301}}) {
						t.Fatal("hover 初始真实快照应有 16 张卡和 105/301 两条发放登记")
					}
					script = "res://tests/hover_live.gd"
				}
			}
			if flow.name == "web-album" {
				var secret [24]byte
				if _, err := rand.Read(secret[:]); err != nil {
					t.Fatal("生成临时测试密码失败")
				}
				password = hex.EncodeToString(secret[:])
				if err := service.RegisterWithLineup("whysss", password, "网页资料教练", "隔离图鉴队", true); err != nil {
					t.Fatal(err)
				}
				if err := db.Table("game_accounts").Select("id").Where("username = ?", "whysss").Take(&owner).Error; err != nil {
					t.Fatal(err)
				}
				registered, err := service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if len(registered.Cards) != 14 || len(registered.Players) != 11 || len(registered.Versions) != 934 || len(registered.VersionProfiles) != 934 {
					t.Fatal("升级后 A 版注册必须保留真实 14 张卡、11 名球员和 934 个正式版本及资料")
				}
				if err := db.Table("game_preview_grants").Find(&grantsBefore).Error; err != nil || len(grantsBefore) != 0 {
					t.Fatalf("web-album 登录前不应有发卡登记：%v", err)
				}
				if _, err := service.Login("whysss", password); err != nil {
					t.Fatal(err)
				}
				before, err = service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if err := db.Table("game_preview_grants").Order("owner_id, version_id").Find(&grantsBefore).Error; err != nil {
					t.Fatal(err)
				}
				if len(before.Cards) != 16 || !reflect.DeepEqual(grantsBefore, []grant{{owner.ID, 105}, {owner.ID, 301}}) {
					t.Fatal("web-album bootstrap 登录应只有 16 张卡和 105/301 两条登记")
				}
				for i, version := range []uint64{105, 301} {
					card := before.Cards[len(registered.Cards)+i]
					if card.VersionID != version || card.Level != 9 || card.Locked || card.PlayerID != nil {
						t.Fatal("web-album bootstrap 必须发放两张未锁未佩戴 +9")
					}
				}
				withoutGrants := before
				withoutGrants.Cards = withoutGrants.Cards[:len(registered.Cards)]
				checkFirstLoginQuests(t, service, owner.ID, registered.QuestReady, before.QuestReady)
				registered.QuestReady = true
				if !reflect.DeepEqual(registered, withoutGrants) {
					t.Fatal("web-album bootstrap 不得改变原卡、球员、装备、钱包或目录")
				}
				script = "res://tests/web_album_live.gd"
			}
			if flow.name == "wallet" || flow.name == "friendly" || flow.name == "attributes" || flow.name == "lab" {
				var secret [24]byte
				if _, err := rand.Read(secret[:]); err != nil {
					t.Fatal("生成临时玩家密码失败")
				}
				password = hex.EncodeToString(secret[:])
				manager, club := "钱包联调教练", "隔离钱包队"
				if flow.name != "wallet" {
					manager, club = "友谊赛教练", "绿茵竞技队"
				}
				if err := service.RegisterWithLineup("whysss", password, manager, club, true); err != nil {
					t.Fatal(err)
				}
				if err := db.Table("game_accounts").Select("id").Where("username = ?", "whysss").Take(&owner).Error; err != nil {
					t.Fatal(err)
				}
				// Lab leaves the first login and its quest progress to the client.
				if flow.name != "lab" {
					if _, err := service.Login("whysss", password); err != nil {
						t.Fatal(err)
					}
				}
				if flow.name == "lab" {
					if _, err := service.AdjustWallet(owner.ID, "admin", "lab-seed", game.WalletAdjustment{
						Currency: "coins", Direction: "grant", Amount: 1000, Reason: "研究所联调",
					}); err != nil {
						t.Fatal(err)
					}
				} else if flow.name != "wallet" {
					_, err := service.AdjustWallet(owner.ID, "admin", "friendly-seed", game.WalletAdjustment{
						Currency: "vouchers", Direction: "grant", Amount: 10, Reason: "友谊赛联调",
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				before, err = service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if flow.name == "lab" {
					// Reuse the first five unequipped demo cards, keeping other qualities in the bag.
					var green uint64
					for _, v := range before.Versions {
						if v.Quality == 1 {
							green = v.ID
							break
						}
					}
					if green == 0 || len(before.Cards) < 5 {
						t.Fatal("缺少绿卡版本或合成素材")
					}
					for i, card := range before.Cards[:5] {
						level, exp := 1, 0
						if i == 0 {
							level, exp = 9, 28000
						}
						r := db.Exec(`UPDATE game_cards SET version_id=?, card_level=?, experience=? WHERE owner_id=? AND id=? AND player_id IS NULL AND locked=false`, green, level, exp, owner.ID, card.ID)
						if r.Error != nil || r.RowsAffected != 1 {
							t.Fatalf("研究所绿卡 #%d 初始化失败: %v", card.ID, r.Error)
						}
					}
				} else if len(before.Cards) != 16 || len(before.Players) != 11 {
					t.Fatal("联调初始 A 版账号应保留 16 张卡和 11 名球员")
				}
				script = "res://tests/" + flow.name + "_live.gd"
			}
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			args := []string{"--path", "../../../client", "--max-fps", "60", "--log-file", filepath.Join(t.TempDir(), "godot.log"), "--script", script}
			if os.Getenv("CLUB_SHOTS") == "" {
				args = append(args, "--headless")
			} else if flow.name == "friendly" || flow.name == "attributes" || flow.name == "lab" {
				args = append(args, "--windowed")
			}
			args = append(args, "--", "--live")
			if flow.name == "lineup-a" {
				args = append(args, "--lineup-a")
			}
			cmd := exec.CommandContext(ctx, bin, args...)
			cmd.Env = append(os.Environ(), "CLUB_TEST_PASSWORD="+password)
			if walletAdminPassword != "" {
				cmd.Env = append(cmd.Env, "CLUB_ADMIN_PASSWORD="+walletAdminPassword)
			}
			out, err := cmd.CombinedOutput()
			t.Logf("%s", out)
			if err != nil || !bytes.Contains(out, []byte(flow.pass)) || bytes.Contains(out, []byte("ERROR:")) {
				t.Errorf("客户端流程未通过：%v", err)
				// Preview also verifies the post-login database even on a rendering failure.
				if flow.name != "preview" {
					return
				}
			}
			if flow.name == "attributes" {
				requestsMu.Lock()
				defer requestsMu.Unlock()
				if requests["GET /v1/tactics"] != 2 || requests["POST /v1/tactics"] != 1 || requests["POST /v1/contests/start"] != 1 || requests["POST /v1/contests/replay"] != 1 {
					t.Fatalf("战术读写或比赛请求次数异常：%v", requests)
				}
			}
			if flow.name == "friendly" {
				after, err := service.Snapshot(owner.ID)
				if err != nil || len(after.Cards) != len(before.Cards)+2 || before.Wallet.Vouchers != 10 || after.Wallet.Vouchers != 0 {
					t.Fatalf("友谊赛结算异常 cards=%d wallet=%+v err=%v", len(after.Cards), after.Wallet, err)
				}
				st, err := service.Stamina(owner.ID)
				if err != nil || st.Energy != 19 {
					t.Fatalf("回放后体能异常：%+v %v", st, err)
				}
				reward, err := service.FriendlyReward(owner.ID)
				if err != nil || reward.State != "idle" {
					t.Fatalf("回放后仍有未领取奖励：%+v %v", reward, err)
				}
				ledger, err := service.Wallet(owner.ID, "vouchers", "expense", 1, 10)
				if err != nil || len(ledger.Items) != 1 || ledger.Items[0].Source != game.WalletSourceFriendlyExtra || ledger.Items[0].Delta != -10 {
					t.Fatalf("友谊赛扣费流水异常：%+v %v", ledger, err)
				}
				requestsMu.Lock()
				defer requestsMu.Unlock()
				for path, count := range map[string]int{
					"login": 1, "contests/preview": 1, "contests/start": 1,
					"friendly/reward/pick": 2, "friendly/reward/extra": 1, "friendly/reward/finish": 1,
					"contests/history": 1, "contests/replay": 1,
				} {
					if requests["POST /v1/"+path] != count {
						t.Fatalf("%s 请求次数异常：%v", path, requests)
					}
				}
				t.Logf("体能 20 -> %d，卡片 16 -> %d，点券 10 -> %d，奖励 %s：%v", st.Energy, len(after.Cards), after.Wallet.Vouchers, reward.State, requests)
			}
			if flow.name == "web-album" {
				after, err := service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				var grantsAfter []grant
				if err := db.Table("game_preview_grants").Order("owner_id, version_id").Find(&grantsAfter).Error; err != nil {
					t.Fatal(err)
				}
				requestsMu.Lock()
				defer requestsMu.Unlock()
				profile := before.VersionProfiles[103]
				profile.Rating = 93
				before.VersionProfiles[103] = profile
				if edits != 1 || !reflect.DeepEqual(before, after) || !reflect.DeepEqual(grantsBefore, grantsAfter) {
					t.Fatal("除后台修改 #103 评分外，完整快照和赠卡登记必须不变")
				}
				if requests["POST /v1/login"] != 2 || requests["GET /v1/team"] < 4 || requests["POST /v1/contests/managers"] < 1 || len(requests) != 3 {
					t.Fatalf("web-album 必须真实重复登录并读取快照，不能请求网页目录、演练或资产路由：%v", requests)
				}
				t.Logf("PASS: SQLite 24 -> 926 -> 934, admin #103 92 -> 93, 16 cards/11 players, grants unchanged: %v; requests %v", grantsAfter, requests)
			}
			if flow.name == "hover" {
				after, err := service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				var grantsAfter []grant
				if err := db.Table("game_preview_grants").Where("owner_id = ?", owner.ID).Order("version_id").Find(&grantsAfter).Error; err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(grantsBefore, grantsAfter) {
					t.Fatal("hover、只读选卡选人或重复登录改变了完整快照/赠卡登记")
				}
				requestsMu.Lock()
				defer requestsMu.Unlock()
				if requests["/v1/crown-drill"] != 1 || requests["/v1/red-black-drill"] != 1 || requests["POST /v1/login"] != 2 || requests["GET /v1/team"] < 3 {
					t.Fatalf("hover 必须经真实登录/快照及各一次显式演练：%v", requests)
				}
				t.Log("PASS: hover 独立临时库、随机非 8080 端口，真实鉴权演练各一次，完整快照及赠卡登记不变；无资产写请求")
			}
			if flow.name == "preview" {
				requestsMu.Lock()
				crown, redBlack := requests["/v1/crown-drill"], requests["/v1/red-black-drill"]
				requestsMu.Unlock()
				if crown != 3 || redBlack != 1 {
					t.Fatalf("背包两版本、第二页边界和图鉴 #105 应请求真实演练：crown=%d red-black=%d", crown, redBlack)
				}
				after, err := service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if len(after.Cards) != len(before.Cards)+2 {
					t.Fatal("首次登录只能增加两张卡，再次登录或预览不能重复发卡")
				}
				for i, version := range []uint64{105, 301} {
					card := after.Cards[len(before.Cards)+i]
					if card.VersionID != version || card.Level != 9 || card.Locked || card.PlayerID != nil {
						t.Fatalf("预览卡不符合未锁定未佩戴的 +9 规格：版本 %d", version)
					}
				}
				after.Cards = after.Cards[:len(before.Cards)]
				checkFirstLoginQuests(t, service, owner.ID, before.QuestReady, after.QuestReady)
				before.QuestReady = true
				if !reflect.DeepEqual(before, after) {
					t.Fatal("发卡或预览改变了旧 101/102 卡、A 版强化佩戴、装备、球员或钱包")
				}
				var grants int64
				if err := db.Table("game_preview_grants").Where("owner_id = ?", owner.ID).Count(&grants).Error; err != nil || grants != 2 {
					t.Fatalf("预览发放登记应恰好两条：%d，错误 %v", grants, err)
				}
				t.Log("PASS: 首次登录任务可领取，资产仅增加 105/301 各一张 +9，发放登记恰好两条")
			}
			if flow.name == "wallet" {
				after, err := service.Snapshot(owner.ID)
				if err != nil {
					t.Fatal(err)
				}
				if after.Wallet.Coins != before.Wallet.Coins+1050 || after.Wallet.Vouchers != before.Wallet.Vouchers+280 || after.Wallet.Films != before.Wallet.Films {
					t.Fatalf("钱包联调后的余额异常：before=%+v after=%+v", before.Wallet, after.Wallet)
				}
				expected := before
				expected.Wallet = after.Wallet
				expected.UnreadMessages += 4 // Two grants and two deductions; rejected overdraft sends nothing.
				if !reflect.DeepEqual(expected, after) {
					t.Fatal("钱包联调仅应改变余额并新增四条未读通知")
				}
				adminVouchers, err := service.AdminWalletLedger(owner.ID, game.WalletCurrencyVouchers, "all", 1, 50)
				if err != nil {
					t.Fatal(err)
				}
				if adminVouchers.Balances.Vouchers != after.Wallet.Vouchers {
					t.Fatalf("管理端点券余额与账号不符：%+v", adminVouchers.Balances)
				}
				adminEntries := 0
				for _, entry := range adminVouchers.Items {
					if entry.Reason == "超额扣减应被拒绝" {
						t.Fatal("被拒绝的超扣写入了流水")
					}
					if entry.Source == game.WalletSourceAdminGrant || entry.Source == game.WalletSourceAdminDeduct {
						adminEntries++
						if entry.Operator != "wallet-admin" {
							t.Fatalf("管理端流水操作人不符：%+v", entry)
						}
						if (entry.Source == game.WalletSourceAdminGrant && entry.Reason != "联调发放点券") ||
							(entry.Source == game.WalletSourceAdminDeduct && entry.Reason != "联调扣减点券") {
							t.Fatalf("管理端点券流水原因不符：%+v", entry)
						}
					}
				}
				if adminEntries != 2 {
					t.Fatalf("管理端点券发放/扣减流水应恰好两条：%+v", adminVouchers.Items)
				}
				playerVouchers, err := service.Wallet(owner.ID, game.WalletCurrencyVouchers, "all", 1, 50)
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range playerVouchers.Items {
					if entry.Operator != "" {
						t.Fatalf("玩家钱包响应泄露操作人：%+v", entry)
					}
					if entry.Reason == "超额扣减应被拒绝" {
						t.Fatal("玩家钱包出现被拒绝的超扣记录")
					}
				}
				requestsMu.Lock()
				adminLogin, adjustCount, walletReads, teamReads := requests["POST /admin/api/login"], 0, requests["GET /v1/wallet"], requests["GET /v1/team"]
				for route, count := range requests {
					if strings.HasPrefix(route, "POST /admin/api/wallets/") && strings.HasSuffix(route, "/adjust") {
						adjustCount += count
					}
				}
				requestsMu.Unlock()
				if adminLogin != 1 || adjustCount != 5 || walletReads < 6 || teamReads < 4 {
					t.Fatalf("钱包联调真实请求次数不符：adminLogin=%d adjust=%d walletReads=%d teamReads=%d requests=%v", adminLogin, adjustCount, walletReads, teamReads, requests)
				}
				t.Logf("PASS: 真实管理员发放/扣减与超额拒绝；余额 %d/%d，保护膜不变；walletReads=%d teamReads=%d adjust=%d", after.Wallet.Coins, after.Wallet.Vouchers, walletReads, teamReads, adjustCount)
			}
		})
	}
}
