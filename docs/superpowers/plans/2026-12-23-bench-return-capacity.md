# 体育场退回和扩充实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 按同名规格实现培养经验随卡、替补容量、付费扩充与空格展示。

**架构：** 复用 Apply 的账号锁、事务和请求回执。容量从已获基础额度与已购数量计算，服务端复核报价。后台与客户端只读取服务端规则。

**技术栈：** Go、GORM、Vue、Godot。

### 1. 接口和数据
- [ ] `server/internal/game/bench_test.go` 先测默认规则、旧替补超额保护、报价冲突和重复购买；运行 `go test ./internal/game -run Bench`，预期未实现时失败。
- [ ] `bench.go`、`models.go`、`account.go`、`actions.go`、`../api/api.go`、`../api/admin.go` 使用以下协议。管理 GET/PUT `/admin/api/bench` 直接返回规则对象，PUT 带旧 revision。所有配置为正整数，数量上限 1000，价格上限 100000000，initial+step<=maximum。
```json
{"initial":10,"step":1,"price":200,"maximum":50,"revision":1}
```
- [ ] 球队快照 `bench_capacity` 为规则加 `used,capacity`；卡片带 `experience,growth_level`。沿用 POST `/v1/actions`：
```json
{"kind":"expand_bench","revision":1,"capacity":10}
{"kind":"return_player","player_id":201,"revision":0}
```
- [ ] `lineup.go`、`team_lineup.go`、`actions.go` 恢复卡片经验，检查最终替补数，对首发退回及陈旧阵容拒绝。`stats.go` 排除勋章。运行 `go test ./internal/game ./internal/api -run 'Bench|Lineup|Gear|Wallet'` 预期通过。

### 2. 界面
- [ ] `admin/src/views/BenchPage.vue` 增加规则编辑、过期重载，测试错误价格、保存。`npm test`、`npm run build -- --outDir dist-check-bench` 无错误。
- [ ] `client/lineup.gd` 和 `main.gd` 接入扩充、退回、空格和勋章；`bag.gd` 和强化页警告经验损失。`--headless --path client --script res://tests/stadium.gd` 验证拖动、翻页和退回互不干扰。

### 3. 集成
- [ ] 用临时 SQLite 副本运行迁移并验证重启。执行 `go vet ./...`、`go test -timeout 10m ./...`，复查 Godot 输出无脚本错误，不重启正式服务。
