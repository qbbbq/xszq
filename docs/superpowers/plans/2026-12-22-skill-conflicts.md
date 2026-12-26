# 特殊技能冲突实施计划

> 使用 executing-plans 在当前会话逐项执行，不分派、不部署、不建仓库。

**目标**：默认天外飞仙穿透领域且可被倒流，管理员可独立修改这两项。

**架构**：Go 比赛引擎共用进球裁决，版本资料决定机制，GORM 保存修订，开赛时复制到私有快照。Gin 管理接口、Vue 管理页、Godot 文字回放。

- [ ] `server/internal/match/conflicts_test.go` 枚举 `block_direct,immune` 四组合、普通进球和空门边界。`go test ./internal/match -run Conflict` 先失败，再在 `conflicts.go`、`match.go`、`discipline.go`、`crown.go` 将三处计分统一到 `finishGoal(a,keeper,end,direct)`。先拦领域，再按防守方序号检查倒流，最后一次提交。`client/practice.gd` 校验两种非得分结果。
- [ ] `server/internal/game/skills_test.go` 核对真实绑定数量与同名机制；`skill_templates.go` 仅解析完整子句，`skill_defaults.go` 附加版本专属机制。`go test ./internal/game -run Live` 验证。
- [ ] `server/internal/api/competitions_test.go` 验证 `/admin/api/skill-conflicts` 鉴权、严格输入与修订冲突。`internal/game/conflicts.go` 单行持久化，`models.go` 迁移，`practice.go`、`competition.go`、`league_run.go`、`fixture_snapshot.go` 冻结；`internal/api/admin.go` 挂 GET/PUT。`go test ./internal/api ./internal/game -run Conflict`。
- [ ] `admin/src/views/SkillsPage.vue` 与 `admin/src/components/SkillConflicts.vue` 独立调整、逐项恢复、示例试算、确认及离开保护；Vitest 验证请求和默认值。运行 `npm test`、临时目录构建、`go vet ./...` 和显式 Godot 隔离全量测试。
