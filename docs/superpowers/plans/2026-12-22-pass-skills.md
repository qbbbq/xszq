# 传球与接触条件实施计划

> 当前会话按 executing-plans 逐项实施，非 Git 项目，不分派、不部署。

**目标**：方案 C 按版本限制真实接触，方案 A 优先保护已发动的传球；模板由管理员选择，不改写旧图鉴。

**架构**：Go 比赛引擎在判概率前选合法目标，在成功动作后结算；技能配置与全局策略复用已有版本修订和比赛冻结。Vue 提供编辑和试算，Godot 按战报显示控制。

- [ ] 在 `server/internal/match/play_test.go` 构造持球人与接球人分离、线路边界、无球与双方必发场景；执行 `go test -run Play ./internal/match` 确认失败。在 `play.go`、`match.go`、`conflicts.go` 引入 `PlayRule`、目标筛选和免抢断裁决；保留无条件旧随机序列。
- [ ] 同一测试文件覆盖静止、困惑、抵抗、助攻一次性消费；`discipline.go` 共用 activation，`effects.go`、`crown.go` 接入控制和助攻；运行 `go test ./internal/match`。
- [ ] `server/internal/game/skills_test.go`、`server/internal/api/competitions_test.go` 验证无球抢断拒绝、策略修订和旧字段兼容；`skill_defaults.go`、`skills.go`、`conflicts.go`、`internal/api/strict_json.go` 配置校验与存储。`go test -run 'Play|Conflict|Skill' ./internal/game ./internal/api`。
- [ ] `admin/src/views/SkillsPage.test.ts` 测试模板与独立开关；修改 `SkillsPage.vue`、`admin/src/components/SkillConflicts.vue`，新增 `PlayRules.vue`。`client/match_status.gd` 与 `client/tests/discipline.gd` 验证回放。运行 `npm test`、临时构建、显式 Godot 的 `go vet ./...` 和 `go test -count=1 -p 1 -timeout 6m ./...`。
