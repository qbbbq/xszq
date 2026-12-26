# 研究所与任务点券实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 落实已确认的五卡合成、金币升满级、任务点券及首页对齐。

**Architecture:** 重用 actions 幂等事务、任务配置与领取接口；研究所内部切换，原卡片背包独立保留。所有费用与奖励以服务端为准。

**Tech Stack:** Godot 4.5、Go 1.26、GORM、Vue。

---

- [ ] `server/internal/game/quest_config.go`、`quest_rewards.go` 与任务测试先核对 `daily==100 && weekly==210`，按设计表配置固定点券，验证历史配置、领取记录和后台编辑。
- [ ] `client/quests.gd` 和 `client/tests/quests.gd` 测试 `QuestClaimAll` 跨分类、领取成功无弹窗及防重复。`client/home.gd` 按资源栏 y=13、高46 对齐头像与名称，验证长名称和热区。
- [ ] `server/internal/game/actions.go` 添加 `kind=card_max` 的 `card_id,expected_level,expected_cost` 和 `kind=fuse` 的 `card_ids`，使用原日志去重，验证五张不同实例、不可占用、任意等级、产出清零，升满只扣一次。`go -C server test ./internal/game -run 'Quest|Fusion|CardMax'` 检查通过。
- [ ] `client/lab.gd`、`client/main.gd`、`client/tests/flow.gd` 增加页内操作和回包刷新，`app.submit({"kind":"fuse","card_ids":ids})`；`app.submit({"kind":"card_max","card_id":id,"expected_level":growth,"expected_cost":cost})`。验证 +9、余额不足、合成确认、页签与截图。
- [ ] 仅本机临时 SQLite 随机端口，离线运行 `& $env:GODOT_BIN --headless --path client --script res://tests/quests.gd` 等专项，窗口联调、静态检查与独立审查。不碰正式库和程序，不提交。
