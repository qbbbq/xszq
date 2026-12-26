# 技能管理实施计划

> 在当前会话使用 executing-plans 执行，不分派、不建仓库、不写正式库。

**目标**：依据同名规格为实战提供按版本配置、独立冷却及概率伤害，保留教学和历史战报。

**架构**：Go 比赛层执行冻结规则；GORM 独立覆盖表按版本和身份绑定；Gin 管理员路由；Vue 编辑；Godot 显示实战说明。

- [ ] `server/internal/match/live_test.go` 验证 `EffectiveCooldown(3000,600)==2700`、2699/2700/5400 秒边界、伤退互斥和终场减益。运行 `go test -run Live ./internal/match` 先红后绿。在 `live.go`、`match.go`、`discipline.go` 接入独立抽样和 `max(2700,base-reduction)`，固定教学规则不变。
- [ ] `server/internal/game/skills_test.go` 对隔离图鉴核对十项首批绑定、原始级别、默认值、保存恢复和旧版本冲突。`go test -run Live ./internal/game`。在 `skills.go` 提供默认规则和版本覆盖，`models.go` 注册迁移，`account.go`、`stats.go`、`practice.go`、`competition.go` 加载并冻结实战规则。未实现技能仅显示说明。
- [ ] `server/internal/api/competitions_test.go` 验证匿名 401、非法冷却 400；`admin.go` 接入 GET/PUT `/skills` 和试用；`admin/src/views/SkillsPage.test.ts` 验证筛选和提交，`SkillsPage.vue`、`App.vue` 接菜单及参数表。执行 `npm test` 与隔离构建。`client/album.gd` 区分教学与实战。
- [ ] `skills_test.go` 同种子对比 10000 场并统计纪律、进球与冷却。执行 `go vet ./...` 和指定 Godot 的 `go test -count=1 -p 1 -timeout 6m ./...`；记录未覆盖版本。
