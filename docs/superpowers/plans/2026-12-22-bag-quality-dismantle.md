# 背包品质分解实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 恢复单选背包，在分解正下方按全包品质分解。

**Architecture:** 背包生成只读候选快照，品质按钮绑定快照，确认只传编号和原等级。沿用主界面的请求、回执及服务端事务，不改变装备和道具。

**Tech Stack:** Godot 4.5.1、GDScript、Go、临时 SQLite。

---

### 1. 离线契约与实机种子
- [ ] `client/tests/bag_batch.gd` 先断言 `check(button("BagSelectAll")==null,"不应有全选")`；在空搜索、跨页、锁定筛选验证 `BagBatchQuality1/7/2` 及 `BagBatchSummary1/7/2`，覆盖零张、1001 张、确认快照、取消和原异常路径。
- [ ] `client/tests/bag_batch_live.gd` 和 `server/cmd/football/bag_batch_client_test.go` 按实际品质设置跨页种子，`await click_named("BagBatchQuality1",ui.layer)` 后制造五种失效，验证流水、消息、重登及另两品质。旧界面应缺少品质按钮。

### 2. 替换勾选
- [ ] `client/card_window.gd` 恢复 `func draw_cards(cards:Array,marks:Dictionary,on_pick:Callable,reset_scroll:=true):`，删除勾选分支。`client/main.gd`、`client/exchange.gd` 删除 `bag_selection`、裁剪函数和调用，保留会话序号与回执。
- [ ] `client/bag.gd` 删除选择集合逻辑及底栏；球员卡仅保留前三筛选，`draw_cards(visible_cards,marks,pick,not keep_scroll)` 后独立创建右列入口。锁定、上架、技能预览与分解不得重叠。
- [ ] 草稿保护后遍历全包，`var quality:=int(app.version(card).get("quality",0))`，仅 `[1,7,2]`，按实例编号升序取 1000，展示锁定、剩余及本次金币。确认用 `items.append({"card_id":entry.card_id,"expected_level":entry.level})`，沿用原请求键生成和结算。

### 3. 验收
- [ ] `& $env:GODOT_BIN --headless --path client --script res://tests/bag_batch.gd`，检查 PASS；同法验证 buttons、flow、hover、preview、wallet、messages、friendly_rewards、web_album。
- [ ] `go -C server test -count=3 -failfast -run '^TestGodotBagBatch$' -v ./cmd/football`，核对实机截图和三次通过；仅随机本地端口，排除 8080、18080。
- [ ] 清除截图环境变量，`go -C server test -count=1 ./...` 和 `go -C server vet ./...` 检查退出码，独立审查。不接触正式库和可执行程序，不提交。
