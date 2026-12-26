# 二维球员暂用造型接入计划

> 当前会话用 executing-plans 逐项执行；无 Git 仓库，不提交。用户同意先用球场对照稿，不代表最终定稿。

**目标**：把红衣、蓝白条纹、圆短发的完整跑步帧用于 Godot 本地回放，保证停球和射门不切回尖发。

**架构**：单独烘焙 `client/assets/court_players.png`，保留原图集。24 张跑姿的前 16 张沿用原槽，后 8 张放到末尾，避免更改已有触球列。每格 92×128、脚底原点 (46,117)，每人两行适配左右号码。时间相位和球权判定不变。

**技术栈**：Python、Pillow、Playwright、Godot 4.5.1。

- [x] `client/tests/court_players.gd`：原图集未通过尺寸检查；新图集 4048×3584，双向跑姿及门将列通过。
- [x] `python -B tools/court_players.py`：用 `range(62,86)` 和 `tools/player_art.py` 原触球姿势生成，28 行逐格检查通过，不读取用户截图。
- [x] `client/runner.gd` 更新图集与脚底原点；`client/match_motion.gd` 和 `client/tests/motion.gd` 共用 `Runner.RUN_COLUMNS`，保留第 16～35 列职责。
- [x] Godot 4.5.1 导入、无界面 `court_players`、`motion`、`discipline`、`preview` 和实际渲染 `court_players`、`keeper_render` 通过。门将覆盖 648/659，接球处白色像素 64/69。检查了 `CLUB_SHOTS` 下的 `court-players.png` 和 `keeper-catch.png`；未部署、未改存档。
