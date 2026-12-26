# 永久收藏与球星羁绊实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 以已批准的 `docs/superpowers/specs/2026-12-25-album-bonds-design.md` 为准，完成快捷养成及永久收藏六阶段。

**Architecture:** 服务端持有版本化的统一配置和按账号隔离的收藏进度、收据。客户端只提交选择并显示服务端结果。比赛准备时冻结属性与独立技能配置，不回写卡片或旧战报。

**Tech Stack:** Godot 4.5.1、Go/GORM、Vue 3、SQLite。

---

### 公共协议（以 `server/internal/game/album_types.go` 的 JSON 标记为准）

- 玩家 `POST /v1/album` 请求 `{}` 返回 `AlbumView`；`POST /v1/album/collect` 请求 `AlbumInput`（1–100 张，每张 `{card_id,version_id,level,experience}`，顶层 `revision` 是配置版本，`sequence` 是个人进度版本），带 `Idempotency-Key`，返回 `AlbumReceipt`；重复同键同内容重放，不同内容 409。`POST /v1/album/equip` 请求 `{revision,sequence,equipped:[组合key],title:称号规则key或空串}` 返回 `AlbumView`，同时设置完整装备和称号。数组均输出 []，counts 键为版本 ID 字符串，events 键为活动 key。客户端在成功后回读 team 及 album，失败保留相同键重试，切账号不串单。
- 管理 `GET /admin/api/album` 返回 `AlbumConfig`，`PUT /admin/api/album` 发送完整配置，乐观版本控制，返回新版配置；`GET /admin/api/album/records?owner=账号ID` 返回 `{view:AlbumView,receipts:AlbumReceipt[]}`；`GET /admin/api/album/audits` 返回 `{items:[{revision,operator,created_at}]}`。时间统一 Unix 秒。组合 `enabled:false` 即草稿，未启用项不对玩家公开。稳定 key 使用英文数字、短横线和下划线。首批 12 组均草稿。
- `AlbumRule.kind`：first 每版本首次、star 每版本星级、milestone 按品质不同版本数、title 全部不同版本数达标解锁称号、event 期间新增张数（[start,end)）。quality 3/4 或 0 两者。`AlbumReward.kind`：vouchers/item/card/random_card/random_item；id 对应道具或指定版本；random_card 按 quality；random_item 从 item_ids 等概率抽；amount 数量，level 为强化等级。`AlbumBonus.stat` 为 attack/defense/organization/body/goalkeeping 或现有15项英文名，scope 为 all/position/version/country，target 为位置 FW/MF/DF/GK、版本编号字符串、国籍，percent 整数百分比。技能 kind 为 genius/king/duo，chance 为万分比，duration/cooldown 为比赛秒，limit 为单场次数，target 和 partner 都是版本 ID。普通组最高档 bonus，技能逐档累计。`AlbumProgress` 中 counts、events、equipped、titles、title、sequence、claimed 均由服务器维护，claimed 是内部防重标识。

### 阶段与验收

- [ ] 1. `client/bag.gd`、`lab.gd`、`main.gd`、`lineup.gd`：测试原背包无分解、研究所可分解、点击 `Return7` 仅一次 `return_player`，再迁移单卡及批量入口，保留恢复。运行 Godot `res://tests/stadium.gd`、`lab_fusion.gd` 及背包专项。
- [ ] 2. `server/internal/game/album_collect.go`、`album_types.go`、`server/internal/api/album.go`：先测非法材料、并发、回滚、重放；锁定账号、版本化配置与进度，原子扣卡并发奖励，接入 `client/album.gd`。`go test ./internal/... -run Album`。
- [ ] 3. `server/internal/game/album_config.go` 和 `admin/src/views/AlbumPage.vue`：验证 `len(c.Bonds)==12`，版本精确绑定、重新迁移不覆盖、配置冲突返回 409。实现后台编辑和审计、记录查询，核对前后端协议；`npm test -- --run`、`npm run build -- --outDir dist-check-album --logLevel warn`。
- [ ] 4. `server/internal/game/album_effects.go`、`stats.go`、`client/lineup.gd`：测试 MSN 5/3/4 张只取第二档，按细分合并并封顶，在快照和比赛应用同一结果；体育场按来源展示。
- [ ] 5. `server/internal/match/album.go`、`match.go`：独立附加技能、作用目标、触发/冷却/次数、双人联动及回放；`go test ./internal/match ./internal/game -run 'Album|Bond'`。
- [ ] 6. `album_collect.go`、`client/album.gd` 和后台配置：测试活动首尾及称号切换。最后运行 `go vet ./...`、`go test -count=1 -timeout 12m ./...`，Godot 隔离服务联调。仅在最新副本验证后备份，预置不发布，不修改玩家资产。
