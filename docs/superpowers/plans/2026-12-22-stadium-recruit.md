# 体育场拖卡招募实施计划

> 按已确认的当前会话执行方式，使用 executing-plans；不建仓库、不触碰正式存档。

**目标**：可招募卡与真实替补同栏展示，只在保存时消耗最终首发卡。

**架构**：Go/GORM 在阵容事务内复用 use，Gin 返回实际槽位。Godot 用负卡号表示仅存在于本地的候选项，保存时分离为 slots 和 recruits。

- [x] 在 `server/internal/game/lineup_recruit_test.go` 验证错误位置回滚、重复提交、卡号归属、双卡招募与成功换人；`lineup.go` 返回候选卡，复核指纹后在同一事务执行招募和 `saveTeamLineup`，`server/internal/api/lineup.go` 返回实际槽位。
- [x] `client/tests/tactics.gd` 验证翻页、拖卡、撤销与保存；`client/tactics.gd` 保持候选和真实替补分离，`lineup.gd` 合并展示，`main.gd` 保存后按服务器实例核对。真实联调先复现未显示候选卡，再通过。
- [x] 指定隔离 Godot 4.5.1，`go vet ./...` 和 `go test -count=1 -p 1 -timeout 6m ./...` 六包全部通过。
