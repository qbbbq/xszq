# 每周联赛第一批实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 将未上线的滚动赛程替换为北京周历，提供玩家报名和保密状态入口。

**架构：** 以赛季快照的周五分组日为排赛基准，不依赖补赛执行时间。玩家状态只返回白名单字段，联赛比赛留在独立表，不占用普通赛事记录编号。后续自动调度与结算以已公布标记为读取门槛。

**技术栈：** Go、GORM、Gin、Godot。按用户选择当前会话逐项执行，不提交、不改正式库。

### 1. 北京周历
- [ ] `server/internal/game/league_schedule_test.go` 用 2026-12-21 周一开季，断言周五 25 日 22:00 截止、26 日 09:00 首轮及 23:30 末轮，拒绝跨日排赛。`league_test.go` 用固定周一替代系统时钟。
- [ ] 在 server 运行 `go test -run TestLeague ./internal/game` 观察旧排期失败。
- [ ] `league_schedule.go` 按 `(int(day.Weekday())+6)%7` 回推周一，按 `start.Add(time.Duration(r*interval)*time.Minute)` 排轮；`league.go` 用 `time.Unix(season.GroupAt,0)` 作为日期依据。复跑应通过。

### 2. 玩家状态与报名
- [ ] `server/internal/game/league_test.go` 比较周六零点、赛中、完赛未公布、周日补赛的 JSON，必须为 `{"message":"比赛进行中"}`。测试周五截止及报名状态。
- [ ] `server/internal/api/competitions_test.go` 断言未登录拒绝、无赛季安全返回、不能伪造报名者。执行 `go test -run League ./internal/game ./internal/api`，确认缺失接口。
- [ ] `server/internal/game/league_player.go` 先判保密，再查本人报名，禁止序列化内部模型。`server/internal/api/competitions.go` 注册 `POST /v1/contests/league` 与 `/league/join`，只从会话取 owner。复跑通过。

### 3. 客户端与验收
- [ ] `client/tests/tactics.gd` 通过赛事中心打开联赛，检查未开启提示和保密页面唯一标签；显式设置 GODOT_BIN，执行 `go test -count=1 -run TestGodotFlow/tactics ./cmd/football`，先确认入口缺失。
- [ ] `client/competitions.gd` 增加联赛按钮，清空旧内容，默认只画服务器提示，仅报名期展示报名按钮。复跑客户端测试。
- [ ] `go vet ./...` 和 `go test -count=1 -p 1 -timeout 6m ./...`。下一批独立开发管理员开季、持久调度、逐场结算与周日榜单和回放；不得以仅到达周日替代真正的结算成功。
