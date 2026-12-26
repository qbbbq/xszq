# 联赛时间与电脑资料实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 联赛显示完整时间，电脑资料可生成、预览、编辑和持久化。

**Architecture:** Go 负责赛程和资料变更，Godot 显示赛程与稳定头像，Vue 复用球队管理入口。SQLite 仅做一次受保护的三字段更新。

**Tech Stack:** Go/GORM、Vue/TypeScript、Godot 4、SQLite。

---

- [ ] 联赛：先修改 `server/internal/api/competitions_test.go` 和 `client/tests/tactics.gd` 断言 `message` 与独立 `schedule`，再在 `server/internal/game/league_player.go` 根据配置计算末轮 `start.Add(time.Duration((c.rounds()-1)*c.Interval)*time.Minute)`，在 `client/competitions.gd` 分行展示。`go test ./internal/... -run League` 和 Godot tactics 验证未排期、跨年、报名及结果。
- [ ] 生成和管理：在 `server/internal/game/bot_profile_test.go` 验证去重、真人拒绝、过期回滚，在 `bot_profile.go` 与新 `server/internal/api/bot_profiles.go` 实现 `POST /teams/profiles/preview {ids}` 返回 `{items:[{before,after}]}`，`PUT /teams/profiles {items}` 比对旧值更新，资料 `{id,manager,club,avatar_seed}`。`go test ./internal/... -run 'Bot|Team'`。
- [ ] 头像：`client/home.gd` 和 `admin/src/botAvatar.ts` 由 `seed` 生成同款 SVG，断言相同种子输出一致、多种子不同，保留普通账号原图。
- [ ] 后台：`admin/src/views/TeamsPage.vue` 增加单人编辑、批量预览与确认；用页面测试模拟取消、提交和冲突。`npm test -- --run`，`npm run build -- --outDir dist-check-league-bot`。
- [ ] 存档：`tools/refresh_bot_profiles.py` 用 SQLite backup 副本和共享 Go 生成器生成候选；以 `BEGIN IMMEDIATE` 和 `WHERE id=? AND is_bot=1` 校验旧值后写三列，逐表比较备份，异常回滚；提交后重开校验 `PRAGMA integrity_check` 及普通账号、历史和资产。
