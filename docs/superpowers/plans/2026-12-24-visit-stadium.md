# 访客体育场与直接挑战实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 复用自己的体育场查看其他经理人，在指定目标后直接开赛。

**Architecture:** 服务端访客快照只返回首发公开数据。Godot 单独持有访客选择和分页，复用卡片、详情和首页经理头像；挑战沿用 preview → start → team。

**Tech Stack:** Godot 4.5.1、GDScript、Go、SQLite 隔离库。

---

- [ ] `client/tests/tactics.gd` 先断言 `away.find_child("SaveLineup",true,false)==null`、访客切换、`await wait_node(app.page,"Practice")`。在 server 运行 `go test -count=1 ./cmd/football -run '^TestGodotFlow$/^tactics$'`，确认旧页面缺少切换和直接开赛。
- [ ] `server/internal/game/team_detail.go` 从首发快照补充 `growth_level,card_level,skill_active`，不暴露物品实例。`go test ./internal/... -run 'Visit|Team|Competition'` 核对响应。
- [ ] `client/competitions.gd` 和 `client/home.gd`：指定对手检查 `quota.target>0 and quota.daily>0`，合法才 `await play(int(result.id),kind,false)`，失败不打开确认页。`client/tests/friendly_rewards.gd` 验证防连点、无额度和自动跳过。
- [ ] `client/lineup.gd` 的访客首发用 `member.slot.slot_id` 作局部编号，`field_players`、`card`、`details` 读取独立数据，禁用 `begin_drag` 及换装入口。`client/home.gd` 传入目标 ID 和当前页列表，访客切换时只更新本地数据，保留 `app.manager_page`。
- [ ] `client/tests/stadium.gd`、`hover.gd`、`quick_play.gd` 和 `tactics.gd` 回归。设置 `CLUB_CHECK=1` 和 `GODOT_BIN`，逐条核对输出、错误和重复请求；不改日常数据库。
