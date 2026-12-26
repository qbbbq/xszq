# 真实属性转移实施计划

> 使用 executing-plans，当前会话逐项执行，不分派、不建仓库、不部署。

**目标**：按实际扣减点数分配，保留原动作及附加效果，历史回放不重判。

**架构**：Go 独立维护掠夺记录，按比赛秒计算不含转入的可用额度。Gin 和 Vue 复用技能配置、修订与冻结；Godot 回放只读有符号点数区间。

- [ ] 在 `server/internal/match/transfer_test.go` 覆盖 `1000→900,700→800`、同源刷新、叠加、抵抗、离场、到期与未来查询；`go test -run Transfer ./internal/match` 先失败，再在 `transfer.go`、`effects.go`、`match.go`、`discipline.go` 实现最大余数分配、按源扣减、点数区间和读时叠加。
- [ ] `server/internal/game/skills_test.go` 核验 14 个版本；`skill_templates.go` 只解析完整原文，`skill_defaults.go`、`skills.go` 提供校验、试算与实战说明。`go test -run 'Transfer|LiveCoverage' ./internal/game ./internal/api`。
- [ ] `admin/src/views/SkillsPage.vue`、`admin/src/components/TransferRules.vue` 配置目标、属性、倍率与时间，`client/practice.gd`、`client/match_status.gd` 校验与显示带符号点数。在 `SkillsPage.test.ts` 和 `client/tests/discipline.gd` 做回归。
- [ ] 显式指定隔离 Godot，执行 `go vet ./...`、`go test -count=1 -p 1 -timeout 6m ./...`、`npm test` 和临时目录构建。新增防守动作独立审阅，不改变本批数值。
