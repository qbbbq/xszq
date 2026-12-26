# 球员图鉴实施计划

> 按已确认方案使用子代理分工、测试驱动和两轮审查；工作区无 Git。

**目标：** 从阵容打开可查未持有版本的图鉴。**技术：** Go 只读快照、Godot 4.5.1、SQLite 隔离联调。

- [x] 服务端 `server/internal/game/account.go`、`stats.go` 和 `server/internal/api` 测试：先断言 `GET /v1/team` 包含未持有版本基础资料，再实现 `version_profiles`，用 `go -C server test -count=1 ./internal/...` 回归。
- [x] 客户端 `client/tests/flow.gd`：先验证入口缺失，覆盖两类账号去重、同名异版、空结果、分页及详情。实现 `client/album.gd`，在 `client/lineup.gd` 接入，复用 `ui.gd` 素材与 `skill_fx.gd` 规则。
- [x] `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football`、离线测试、全套 Go 测试及 vet；对照实机图审查，再构建启动、更新说明。

验收：两类隔离 SQLite 账号图形联调通过（43.657 秒），进度 9/22 与 13/22，梅西 2/4。列表 12+10，验证第二页和搜索返回、希勒进攻 115、未持有红卡梅西进攻 145、缺资料提示、阵容状态和资产不变。两轮审查及空资料保护复核通过。Godot 离线流程、动作与双侧门将实绘、Go 全量测试、格式和 vet 均通过。已重建 `server/football.exe` 并通过 `启动游戏.cmd --check`。截图 `docs/club-album*.png`。未操作远程库。
