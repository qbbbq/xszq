# 隐藏抵抗、伤病与纪律实施计划

> 使用 executing-plans 在当前会话逐项执行；按约定不分派，不建 Git 仓库，不操作正式库。

**目标：** 隐藏抵抗值；单次技能按目标判定，整次最多一次处罚；无人也正常计时。

**架构：** 版本覆盖值单独存储，Snapshot 内部映射不序列化，fixtureStarter 保存开赛私有值。match 每场独立记录伤病、牌和离场，客户端只读实际事件。技术栈为 Go、GORM、Gin、Vue、Godot。

- [ ] `server/internal/game/resistance_test.go`、`internal/api/competitions_test.go` 检查 `50/200/300`、低品质、零覆盖、恢复、权限与快照无泄漏。`go test -run Resistance ./internal/game ./internal/api` 先红后绿。在 `resistance.go`、`models.go`、`account.go`、`practice.go`、`competition.go`、`fixture_snapshot.go` 关联版本和实战球员，`admin.go` 仅挂管理员路由。
- [ ] `server/internal/match/discipline_test.go` 用 0 与 10000 万分比断言目标状态与牌、技能冷却、门将离场、无人及重复开赛。`go test ./internal/match` 先红后绿。在 `effects.go` 和 `match.go` 先决定每目标是否跳过有害效果，再归并伤害并判牌；`crown.go` 和普通射门共用空门处理。
- [ ] `admin/src/views/PlayersPage.vue` 添加按版本查看和修改入口，百分比乘 100 四舍五入传整数，恢复默认单独提交。`npm test` 及 `npm run build -- --outDir <临时目录>`。
- [ ] `client/practice.gd` 与球场显示按比赛秒恢复罚牌和离场，兼容无事件的历史战报。用 Godot 隔离流程验证，运行 `go vet ./...`、`go test -count=1 -p 1 -timeout 6m ./...`。
