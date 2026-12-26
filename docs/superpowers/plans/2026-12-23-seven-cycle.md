# 红衣 7 号单人连续跑步制作计划

> 在当前会话用 executing-plans 逐项执行。用户已确认 [7 号造型](../specs/2026-12-23-2d-player-look-design.md) 及[四张跑姿](../../../.superpowers/brainstorm/stride-2d/content/seven-run.html)，继续补齐左右交替和过渡。工作区没有 Git，不提交。

**目标**：只交付向右跑的连续样片，能看出左右脚轮流接地、承重、蹬地、腾空。未确认前不替换比赛资源。

**做法**：工作目录 `.superpowers/brainstorm/stride-2d/`。按 01～04 的四个姿态重描相互对应的轮廓，补画相反步态、摆腿收放、肩胯转折，在离线导出时插值曲线控制点。共用定稿脸部线条、色板和衣料细节；整张人物位图一次成像。播放器不计算肢体姿势，不用镜像整人、关节旋转、交叉溶解或运动模糊代替换步。Python、Pillow、Playwright、Canvas。

- [x] `check_seven_cycle.py`：先执行 `python -B check_seven_cycle.py`，缺少成品时应失败。检验每帧非空、无裁边、步态左右不同、承重时前掌相对地面不滑，半速、暂停、逐帧、回绕和离线重开可用。已确认缺少成品时报告「没有独立播放页或循环动图」。
- [x] `seven-cycle/` 放连续动作的原画和轮廓数据。右脚在相位 0、4、9、12 对应四张姿势，左脚错开 16 帧；以 `step = 16`、`count = 2 * step` 做首尾连续的周期。固定右腕护腕，号码正读，保留前后层的遮挡关系。重点检查交换支撑时的脚尖、后膝和肩颈。`seven_cycle_art.py` 离线补间；检查了 32 帧近景和缩小图，调整了远手与近侧裤腿的遮挡、收脚时的鞋袜交界，并增加回归检查。
- [x] `export_seven_cycle.py`：执行 `python -B export_seven_cycle.py`，输出 [独立预览页](../../../.superpowers/brainstorm/stride-2d/content/seven-cycle.html) 和 [循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-cycle.webp)。网页内嵌 32 张 864 × 900 透明整帧，可切换固定场地与近景；动图为 600 × 625，每帧 20 毫秒，一轮 0.64 秒。
- [x] `python -B check_seven_cycle.py` 复核全部帧、左右承重、回绕、播放控制、浏览器离线加载及窄屏。抽看场上约 40 像素、近景、接地帧和末帧衔接；验证可直接打开的本地文件和本机网址。

## 检查记录

- 两次支撑各 10 帧，前掌最前鞋钉的世界横坐标极差分别为 2.7、2.0 个原画单位（画幅宽 1200）；第 32 帧回到第 1 帧时，轮廓变化在其余相邻帧范围内。
- Chrome 离线打开、刷新及播放控制通过；本机端口 53237 的 HTML 和 WebP 均返回 200，内容与磁盘文件一致。分别核对了原速和半速实际播放、动图、近景及固定场地。`python -B check_seven_keys.py` 复查四张原画通过。
- 用户已确认这一版单人向右跑步循环，作为后续动作参照。不含比赛接入、存档修改或部署。
