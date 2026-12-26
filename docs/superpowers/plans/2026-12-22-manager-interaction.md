# 经理人互动实施计划

> 使用 executing-plans 在当前会话按顺序实施，不分派、不提交、不写正式库。

**目标：** 新增六套预设，主城六格经理人可查看公开球队或挑战，所有挑战入口共用额度。

**架构：** 保持原八套的旧库识别独立；以独立迁移标记追加模板。沿用比赛快照和账号锁，以已开赛记录为计数依据。只读视图复用球队球场和球员卡，不替换本人状态。

**技术栈：** Go/GORM、Gin、Godot、Vue。

- [ ] `server/internal/game/formation_layout_test.go` 先断言 `len(opts) == 14`、旧库保留两套自建后为 16；运行 `go test -run Formation ./internal/game` 观察旧数量失败。在 `formation_layout.go` 的旧布局升级后调用 `seedExtraFormations(tx)`，在 `formation_defaults.go` 新建六模板后按实际 ID 写入克制，复跑检查名称、槽位和幂等。
- [ ] `server/internal/game/competition_test.go` 先覆盖第 4、21 次拒绝、重复票据、跨日和反向。`competition.go` 在 `StartContest` 双方账号锁后按 `owner_id`、`kind`、`started_at` 统计，`PreviewContest` 给出剩余次数。`go test -run Challenge ./internal/game` 先红后绿。
- [ ] `server/internal/api/competitions_test.go` 测试六人分页、公开资料；`team_list.go` 按 `is_bot ASC, id ASC` 取六条，`competitions.go` 只返回七个首发及图鉴公开属性。`go test -run Manager ./internal/api` 先红后绿。
- [ ] `client/tests/tactics.gd` 和 `client/tests/flow.gd` 先验证头像内按钮、查看返回和挑战；在 `home.gd`、`lineup.gd`、`competitions.gd` 接入。显式设置 GODOT_BIN 后跑 `go test -run TestGodotFlow ./cmd/football`。
- [ ] `admin/src/App.test.ts` 断言经理人昵称，修改 `views/TeamsPage.vue`、`views/TeamDetail.vue`、`bot_generator.go`。执行 `npm test` 和临时目录构建，后端 `go vet ./...`、`go test -count=1 -p 1 -timeout 6m ./...`。
