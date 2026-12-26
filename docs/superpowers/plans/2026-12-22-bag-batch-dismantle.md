# 背包球员卡批量分解实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在原黑银背包中按卡勾选并跨页批量分解，整包隐藏佩戴中和已上架卡，服务端跳过失效卡并一次结算。

**Architecture:** Go 新增独立批量结算服务与持久化幂等票据，在账号事务内复核每张卡、跳过失效项、删除合法卡并写一笔金币流水和消息。Godot 只在 `main.gd` 持有勾选集合，`bag.gd` 负责过滤、勾选、确认与结果展示，全部按实例 ID 对齐服务端快照。

**Tech Stack:** Go、GORM、Gin、Godot 4.5.1、临时 SQLite。不是 Git 仓库，不创建提交。

---

设计依据：[批量分解设计](../specs/2026-12-22-bag-batch-dismantle-design.md)。所有测试使用临时 SQLite、随机本机端口，排除 8080/18080；不得操作 `server/football-demo.db`、运行中的 `server/football.exe` 或远程数据库。工具链：

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
```

## 任务 1：服务端批量结算

**Files:** 新建 `server/internal/game/dismantle_batch.go`、`server/internal/game/dismantle_batch_test.go`、`server/internal/api/dismantle_batch.go`、`server/internal/api/dismantle_batch_test.go`；修改 `server/internal/game/models.go`、`server/internal/game/unified_catalog.go`、`server/internal/api/api.go`。

- [ ] 先写失败测试，构造多账号、11 张不同等级/锁定/佩戴/上架/强化变化的卡，覆盖跨账号、部分失效跳过、全失效、重复编号、0/1001 张、同键同内容重发、同键改内容冲突、事务失败回滚、钱包达到与超过上限、只写一笔 `dismantle` 流水及一条钱包消息。运行 `go -C server test -count=1 -run DismantleBatch ./internal/game ./internal/api` 确认失败。
- [ ] 定义稳定契约：

```go
type DismantleBatchItem struct { CardID uint64 `json:"card_id"`; ExpectedLevel int `json:"expected_level"` }
type DismantleBatchDone struct { CardID uint64 `json:"card_id"`; Level int `json:"level"`; CoinsGained int64 `json:"coins_gained"` }
type DismantleBatchSkip struct { CardID uint64 `json:"card_id"`; Reason string `json:"reason"`; Message string `json:"message"` }
type DismantleBatchResult struct { Kind string `json:"kind"`; Processed []DismantleBatchDone `json:"processed"`; Skipped []DismantleBatchSkip `json:"skipped"`; CoinsGained int64 `json:"coins_gained"`; Balance int64 `json:"balance"` }
type gameDismantleBatch struct { OwnerID uint64 `gorm:"primaryKey;autoIncrement:false"`; RequestHash string `gorm:"primaryKey;size:64"`; PayloadHash string `gorm:"size:64;not null"`; Result []byte `gorm:"type:longblob;not null"` }
```

- [ ] `POST /v1/cards/dismantle-batch` 使用登录身份和现有 `Idempotency-Key` 请求头，请求体只含 `items`。非空且最多 1000 项、编号合法且不重复、等级限 1～9、无非法字段，否则 400 且整批不执行。按编号升序、与顺序无关地计算 payload 摘要。成功 200；同账号同键不同内容 409；未登录 401。
- [ ] 复用 `Apply` 的 SQLite 预占写锁、`loadAccount(...FOR UPDATE)`、`digest`、`checkUnlisted`/活跃挂单、`cards.CanEquip`、`dismantlePerLevel`、`setLockedWalletBalance`、`recordWalletChange`。先锁账号并命中/校验幂等票据；否则一次事务内顺序复核：不存在 `missing`、锁定 `locked`、佩戴 `equipped`、在售或冻结 `listed`、强化等级变化 `level_changed`、其他不满足单卡分解 `unavailable`。失效项只跳过。
- [ ] 合法卡合计 `level × dismantlePerLevel`；若 `account.Coins > walletMaxBalance - total` 返回既有 `ErrWalletFull`，不删卡不记流水。否则删除每张合法卡，写一次金币增量、一条 `source=dismantle`、原因「批量分解 N 张球员卡」的流水及 `recordWalletChange` 生成的单条钱包消息，再把结果票据写入同一事务。全部跳过也保存票据并返回空金币、无流水；数组必须为 `[]` 而非 `null`。数据库失败整体回滚。
- [ ] 新表在 `migrate` 与 `UpgradeUnifiedCatalog` 中迁移；`api.go` 注册接口，使用认证中间件。整理格式后运行专项测试及 `go -C server test -count=1 ./internal/game ./internal/api`，预期通过。不要修改钱包管理端映射（继续用 `dismantle`）。

## 任务 2：背包隐藏不可用卡和批量选择

**Files:** 修改 `client/roster.gd`、`client/main.gd`、`client/bag.gd`、`client/card_window.gd`（只在必要时增加可选勾选绘制接口）；新增 `client/tests/bag_batch.gd`。原规则相关断言可改 `client/tests/flow.gd`、`wallet.gd`、`web_album.gd`、`preview.gd`、`hover.gd`、`buttons.gd` 等，但保持其原验证目的，不删除无关断言。

- [ ] `client/roster.gd::available` 增加 `not card.get("frozen", false)`，让强化候选和背包「可用」都不消费在售冻结卡。`bag.gd` 列表源头排除 `player_id != null` 和 `frozen == true`；移除「佩戴中」筛选，保留「全部」「可用」「已锁定」，已锁定仍显示但复选框禁用并标明不能分解。佩戴卡继续在阵容/研究所原入口卸下，撤单或卸下并同步后回背包。
- [ ] `main.gd` 持有 `var bag_selection: Dictionary = {}`（实例 ID → true），登录、离开背包/换页签时清空，`refresh` 重建背包时按最新 `R.available` 实例集合剔除不可用编号。客户端最多保存 1000 个 ID；预计金币只从当前最新 `team.cards` 中同 ID 的等级计算，客户端不保存或提交收益。
- [ ] `bag.gd` 卡片命中区域仍选卡查看详情，新增独立 `BagCheck<id>` 方形勾选框（选中金色边框+对勾，无勾选框视觉仍用原卡面）。翻页/搜索/筛选不清空已选；已选不在当前列表时仍计入底部总数并注明跨页或含其他筛选。提供 `BagSelectAll`（包含当前搜索结果全部页的可分解卡；全部选中时文案改为取消全选；只影响当前筛选，最多补到 1000 并有上限提示）、`BagClearSelection`、`BagBatchDismantle`、`BagBatchSelected`、`BagBatchCoins`。没有勾选、正在加载/提交时禁用；旧服务端批量请求 404 时提示更新并保留单卡分解。
- [ ] 先写 `client/tests/bag_batch.gd`，使用真实 `Bag` 与新假网络，先确认以下断言红灯：完整卡组含佩戴/在售冻结卡时列表不含它们；筛选索引、锁定禁用、跨页保留、跨筛选计数、全选当前筛选、取消全选、清空、超过 1000 上限、刷新后剔除失效 ID、预计金币按等级变化。完成后执行 `& $env:GODOT_BIN --headless --path client --script res://tests/bag_batch.gd` 应 PASS。

## 任务 3：确认提交、结果和异常恢复

**Files:** 修改 `client/main.gd`、`client/bag.gd`、`client/network.gd`（仅在需要时）；追加 `client/tests/bag_batch.gd` 断言。

- [ ] `bag.gd` 点击「批量分解」用原 `app.dialog` 展示张数、预计金币、不可撤销提示；取消不请求且勾选保留。确认时把当前已选且仍可用的 `{card_id, expected_level}` 和一次性请求键交给 `main.gd::submit_bag_batch(items,key)`。
- [ ] `main.gd` 用 `net.send("cards/dismantle-batch", {"items":[...]}, key)`，提交时 `wait_for_server(true)`、防忙锁重复提交；状态 0/5xx 提供「重试原批次」（同 items/key）和「重新同步」；明确 4xx 显示服务端原因并同步；401 走原会话失效且保留草稿。响应属于旧账号、离开页面或已过期时不得污染新界面。结果不确定时不清空勾选、不先本地删卡或加金币。
- [ ] 200 后清空勾选并 `await refresh(result)` 同步背包、金币、首页及钱包。`refresh` 的 `dismantle_batch` 分支展示实际分解张数、金币、跳过张数/原因；无跳过可 toast，有跳过用可读结果弹窗（大量项分组汇总并列出代表实例）。全部跳过也提示未分解及原因，不改金币。成功消息只显示一次，重同步不重复弹窗。
- [ ] 先写失败用例覆盖取消、双击并发、丢响应同键重试、502 后回读、成功前关闭/换账号迟到响应、部分跳过结果、全部跳过、钱包满、旧服 404；再实现并运行离线 `bag_batch.gd` 与 `messages.gd`、`friendly_rewards.gd`，预期全 PASS。原流程 `flow.gd` 中断言「背包点击佩戴中/卸下卡片」需改为验证隐藏，并在阵容/研究所原入口完成卸下后验证回包与单卡分解，不能删除资产保护断言。

## 任务 4：实机联调与回归

**Files:** 新建 `server/cmd/football/bag_batch_client_test.go`、`client/tests/bag_batch_live.gd`；按需更新现有实机测试中旧的佩戴中背包断言。

- [ ] Go 测试启动隔离临时库，注册两个账号，为测试账号创建跨两页的混合等级卡并设置锁定/佩戴/上架冻结，再运行真实 Godot 窗口。窗口测试操作勾选、翻页保留、全选、取消确认、确定批量分解、部分失效跳过、只剩锁定卡、金币和流水/消息、另一账号不受影响、重登持久化；保存 `docs/club-bag-batch.png`、`docs/club-bag-batch-confirm.png`、`docs/club-bag-batch-result.png`，检查原背包美术和可点击热区。
- [ ] 运行专项：`$env:CLUB_SHOTS=(Join-Path (Get-Location) 'docs'); go -C server test -count=1 -run '^TestGodotBagBatch$' -v ./cmd/football`。然后运行 `go -C server test -count=1 ./...`、`go -C server vet ./...`、离线 `buttons.gd`、`flow.gd`、`bag_batch.gd`、`hover.gd`、`preview.gd`、`wallet.gd`、`messages.gd`、`friendly_rewards.gd`。如工作区有其他未完成任务的无关编译错误，记录准确日志并只对本任务文件做隔离验证，不修改无关模块、不宣称全量通过；不部署正式服务。

## 自查

- 设计全文范围对应任务 1（服务端校验/上限/流水/消息/幂等）、任务 2（整包隐藏/筛选/1000/跨页/金币估计）、任务 3（确认/跳过/结果/异常）、任务 4（实机与回归）。每阶段保留其他已有改动，不依赖正式数据库。所有命名和契约统一为 `cards/dismantle-batch`、`dismantle_batch`、`BagSelectAll`、`BagClearSelection`、`BagBatchDismantle`、`BagBatchSelected`、`BagBatchCoins`、`BagCheck<id>`。
