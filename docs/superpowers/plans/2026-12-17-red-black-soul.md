# 红黑之魂实施计划

> 使用 subagent-driven-development 分工，先测后写、规格和质量分开复核。非 Git 工作区不提交。

**目标**：演示目录新增传奇后卫 301，不发放实例；从图鉴可直接进入独立技能演练。

**架构**：Go 服务端生成统一版本规则与比赛战报。Godot 只消费战报，演练时隐藏而不销毁图鉴，结束后恢复原节点。

**技术**：Go、Gin、临时 SQLite、Godot 4.5.1。

### 1. 服务端判定、配置与演练

- [x] 在 `server/internal/{match,game,api}` 写测试。断言 `rule.DirectChance == 35`、`rule.Bonus == 0`、`rule.Cooldown == 900`，未佩戴、+8 均不激活，+9 激活。`go -C server test -count=1 ./internal/...` 先确认缺字段或缺接口。
- [x] `match/match.go`、`effects.go`：增加 `DirectChance int`（`direct_chance,omitempty`）；拦截在满足 `defensiveSkill != "" && rule.DirectChance > 0` 时才加一次判定；失败清除本次技能标记，走原普通判定。`canShoot` 原条件通过后才处理 `shot_chance` 负百分比，未抑制不取随机数。测试触发、未触发、冷却和状态区间，不改变旧战报摘要。
- [x] `game/models.go`、`stats.go`、`practice.go`、`api/api.go`：仅 SQLite 追加版本 301，规则 `red_black_soul`，己方 stat 1、3 各 +6% 900 秒，对方 `shot_chance` −8% 300 秒。`POST /v1/red-black-drill` 复用鉴权和空请求校验，固定种子真实演练。测试无资产变更，重跑上述命令应全部通过。

### 2. 客户端交互与表现

- [x] `client/tests/flow.gd` 先改进度为 9/23、13/23 与版本 301；检查两类账号搜索、演练、回放及返回，运行 `go -C server test -count=1 -run TestGodotFlow/normal -v ./cmd/football`（设置 GODOT_BIN），确认旧图鉴不支持专属演练。
- [x] `client/album.gd`、`lineup.gd`、`skill_fx.gd` 共享专属说明，校验 `direct_chance` 并显示试用规则。`main.gd`、`practice.gd` 复用请求及播放，演练以 `app.layer` 中图鉴为返回目标。`match_status.gd` 显示两队倒计时，`skill_fx.gd` 只在拦截发生后绘制波纹。测试 `client/tests/motion.gd` 检查时机和到期。

### 3. 验收

- [x] `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 使用临时数据库和 `CLUB_SHOTS` 实机截图；`go -C server test -count=1 -cover ./...`、`go -C server vet ./...`、Godot 启动、离线测试和门将实绘通过。复核截图与代码，更新两端 README。服务未运行时重新构建，端口空闲时 `启动游戏.cmd --check`。

验收：两类账号图形联调 46.360 秒，随后两轮无窗口联调 45.660 秒通过。固定种子 2338，第 251 秒红队 2 号发动，第 439 秒射门改为传球。旧演示库重复迁移和不发资产测试通过。一次随机练习赛门将抱球检查未通过，增加种子和时间诊断后未再复现，未改门将动画或放宽断言。服务端已重建并通过启动自检。
