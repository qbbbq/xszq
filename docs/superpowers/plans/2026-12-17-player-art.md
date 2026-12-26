# 比赛角色接入实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 把已确认的收臂版本接入两种比赛，单一球路和回放结果不变。

**Architecture:** Python 调用本地浏览器离线取样同一份 SVG。Godot 只读 PNG；Motion 从时间采样，Runner 负责取帧和定位，Pitch 保留唯一足球与覆盖层。

**Tech Stack:** Python、Playwright、Pillow、Godot 4.5.1。

### 1. 动作契约及图集
- [x] `client/tests/motion.gd` 先断言 `pose.get("sprite",-1)==25` 在 `SHOT_RELEASE` 成立、停球为 32、跑动在 0–15；运行 `& $env:GODOT_BIN --headless --path client --script res://tests/motion.gd` 确认旧版失败。
- [x] `tools/player_art.py` 输出 `client/assets/players.png`，格子 112×128，原点 (56,117)，矢量比例 0.82。行 `i*2+int(facing<0)`；反向只预反转号码，运行时再水平翻转。列 0–15 跑，16–31 射，32 停球，33 待机，34 扑，35 抱。执行 `python -B tools/player_art.py` 检查尺寸、透明边距与帧差异，Godot 导入。

### 2. 比赛接线及验收
- [x] `client/match_motion.gd` 用 `swing=t-release` 对齐触球列，按原比赛秒取步态，门将抱球和倒地优先。`client/runner.gd` 用 `canvas.draw_texture_rect_region` 绘制，按原支点旋转，保留 `gloves()`。`client/pitch.gd` 仅调整呈现，不改战报坐标。
- [x] 跑 `res://tests/motion.gd` 与图形 `res://tests/keeper_render.gd`，确认双向、出球、恢复及重播；检查 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 两个账号 PASS 和 `docs/club-practice*.png`；更新 `client/README.md`。无 Git，不执行提交。

验证记录：新增帧断言在旧版失败，左右支撑脚滑动在 0.85 和 0.885 复现，修正后动作测试通过。左右门将身体 677/718、手套 64/69 像素。两类临时账号图形联调通过，耗时 53.71 秒。停球、跑动、射门截图分别为 `docs/club-practice-trap-a.png`、`docs/club-practice-run-a.png`、`docs/club-practice-shot-a.png`。
