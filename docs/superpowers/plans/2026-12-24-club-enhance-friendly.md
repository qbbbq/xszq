# 俱乐部强化和比赛体验实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修正强化交互，成功播放金光，问号独占任务入口，友谊赛直达、结算显示真实比分，默认半速。

**Architecture:** 各页面独立修改，沿用原提交和结算。比赛时间轴与技能预览分离，比分按场次关联。

**Tech Stack:** Godot 4.5.1、Go 1.26、临时 SQLite。

---

### 强化
- [ ] `client/tests/enhance_feedback.gd` 从两入口点击三种材料，断言 `not button.disabled`、更换取消和缺货时的提示、请求数。先记录失败。
- [ ] `client/lab.gd` 统一材料展示和可用判断，选材完成执行 `set_mode(false)`，保留失效后重选与培养确认。`client/main.gd` 只在 `result.success` 同步分支调用 `EnhanceEffect.play(self,result)`，`client/enhance_effect.gd` 以 `result.card_id` 取实际卡面，1.4 秒内放大、星芒、旧新等级、淡出。验证失败和满级。

### 任务
- [ ] `client/tests/quests.gd` 验证问号点入和旧位置无响应。`client/home.gd` 用 `hit(Rect2(14,130,98,95),"任务中心",app.open_quests,rails[0])` 替换帮助，移动可领取红点，删除其他任务回调。

### 比赛和抽卡
- [ ] `client/tests/flow.gd`、`attribute_replay.gd` 核对相同时间进度减半和倍速循环。`client/practice.gd` 用 `speed=0.5 if speed==4 else speed*2` 处理正式比赛，预览仍从 1 开始。
- [ ] `client/tests/friendly_live.gd`、`friendly_rewards.gd` 先验证匹配后无需确认及重连显示战报比分。`client/competitions.gd` 对友谊赛匹配成功执行 `play(id,"friendly",false)`，保留挑战赛。`client/friendly_reward.gd` 在遮罩上绘制大比分牌；`server/internal/game/friendly_reward.go` 复用对应场次的终场信息，测试场次隔离及翻牌保持。

### 验收
- [ ] `& $env:GODOT_BIN --headless --path client --script res://tests/quests.gd`，同法执行强化、比赛、奖励回归，核对 PASS。窗口化运行专项，检查截图；`go -C server test -count=1 ./...` 与 `go -C server vet ./...` 验证退出码。不操作正式数据库、正式服务或 Git。
