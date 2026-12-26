# 红衣 7 号 · 四种抢断连续样片制作计划

> 使用 executing-plans 在当前会话逐项执行。用户已确认[跑步循环和四张触球稿](../specs/2026-12-23-2d-player-look-design.md)。延续[抢断动作设计](../specs/2026-12-22-2d-tackles-design.md)的动作、控球与拨离区别。先完成红衣 7 号单人动作评审，不替换双人演示、不接入正式比赛。无 Git、不提交、不分派。

**目标**：每一式都有跑近、调整支撑、触球、收势及恢复跑动。滑铲另画降髋、贴地滑行、撑地收膝和起身。脚与球的接触以确认过的原画为准，能停在任意帧单独查看。

**做法**：工作目录 `.superpowers/brainstorm/stride-2d/`。保留原始 SVG，按相邻姿势的对应轮廓离线补间，在纸面上重绘衣褶、手脚和遮挡；每帧输出一张透明整人图。Python、NumPy、SciPy、Playwright、Pillow。网页只选择整人图、绘制场地和独立的球，不计算肢体、不用镜像、倒放、溶解或特效遮掩换姿。

- [x] `check_seven_motion.py`：`python -B check_seven_motion.py` 在缺少成品时先失败。检查四段整人轮廓、接地、触球时刻、球路、离线播放与控制。首轮退出码 1，提示「缺少七号连续抢断离线页或循环动图」。
- [x] `seven_motion_art.py`、`seven_motion_keys.py`：以已确认的 `seven-defense/*.svg` 和 `seven_cycle_art.py` 为依据，补入勾回、捅出、跨步卡位的进出姿势与承重位移。触球在第 49 帧（从 0 计为 48）；每段 120 帧，沿用跑步每帧 20 毫秒。以临时整帧校样核对：三段均首次在第 49 帧与球缘相接，支撑检查分别覆盖 80、84、81 帧。
- [x] `seven_slide_keys.py`：滑铲单独处理手掌、屈腿、前脚和侧髋的落点，先滑行再撑地、收腿、起跑。对照放大序列调整手臂、裤口遮挡和起身后鞋；触球在第 49 帧，滑行减速、掌髋接地、起跑与 62 帧支撑检查通过。
- [x] `export_seven_motion.py`、`seven-defense/motion.html`：导出 `content/seven-motion.html` 及 `content/seven-motion.webp`。固定场地、原速/半速、选段、暂停、重播、逐帧、触球定位、局部放大和场上大小。网页共用 180 张不同的透明整人图，动图按顺序播放 480 帧。
- [x] `python -B check_seven_motion.py` 复查成品，检查代表性时刻、首尾跑步姿势、球路、离线及本机链接，复测 `check_seven_defense.py` 和 `check_seven_cycle.py`。待用户确认动作，不把样片当比赛判定。

## 2026-12-23 校样记录

- [离线观察页](../../../.superpowers/brainstorm/stride-2d/content/seven-motion.html) 32,807,971 字节；[顺序循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-motion.webp) 5,683,218 字节。两者独立使用，无外部依赖。人物为整身关键轮廓配合曲线补间，不是 480 张独立手绘。球纹按球心位移滚动，球与地影不在人物内。
- 先后修正勾球跑近时过早擦球、鞋尖绕球高度、翻腕和袜口、滑铲收膝时的裤脚遮挡。四段的第 49 帧与各自定稿采用同一取景后的像素逐通道相同。滑铲与捅球后球脱离，卡位与勾球后再有带球触点。
- `python -B export_seven_motion.py`、`python -B check_seven_motion.py`、`python -B check_seven_defense.py`、`python -B check_seven_cycle.py`、`python -B check_seven_keys.py` 退出码均为 0。检查离线选择、定位、正反逐帧返回同一画面、半速、重播和循环；查看各段的连续姿态表、放大和场上大小对照。
- 本机 HTTP 两项均返回 200，响应体与磁盘一致。Chrome 在 320、390、768、1024、1280、1920 宽度逐帧核对全景、放大、场上大小三种取景，未裁脚或球。各段实际原速约 49.87 帧/秒、半速约 24.94 帧/秒，均覆盖 120 帧并回绕。仅交付单人视觉样片，未接入正式比赛。
