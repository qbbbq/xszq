# 红衣 7 号 · 四种抢断单人关键姿势制作计划

> 在当前会话用 executing-plans 逐项执行。沿用已确认的[四种触球意图](../specs/2026-12-22-2d-tackles-design.md)和[人物与跑步基准](../specs/2026-12-23-2d-player-look-design.md)。工作区没有 Git，不提交、不分派。

**目标**：用已定稿的红衣 7 号示范四种动作的触球姿势，先让用户比较单人全身稿。此处不是双人片段，不变更后续双人演示的攻守角色，也不接入比赛。

**做法**：在 `.superpowers/brainstorm/stride-2d/` 内，以 `content/seven.svg` 和 `seven-keys/ink.css` 为脸部线条和配色来源。各幅从肩颈到鞋钉独立勾画，整人、足球、地影分开。用 Python、Playwright 和 Pillow 核对透明轮廓并导出。按同一比例与地线对照，支持隐藏足球、放大和查看场上尺寸。

---

- [x] 新建 `check_seven_defense.py`，运行 `python -B check_seven_defense.py`，先得到预期的「缺少七号抢断对照页」。检查四幅图、独立足球层、地线、鞋面接触、轮廓、离线交互和页面宽度。
- [x] `seven-defense/hook.svg`：支撑腿屈膝，肩胯侧转，另一只脚绕过球，用内侧往回收。`seven-defense/poke.svg`：重心前下，后脚踩实，前脚鞋尖伸向球侧。已渲染核对脚内侧与鞋尖的不同触球位置。
- [x] `seven-defense/shield.svg`：侧后方赶上后横跨占位，用身体隔开追赶者，向前带球；手只保持平衡。`seven-defense/slide.svg`：侧髋贴地，前腿低伸、后腿屈起，单手撑地；不旋转站姿。放大检查后重描了后腿裤口与弯膝交界。
- [x] `export_seven_defense.py` 和 `seven-defense/viewer.html`：`python -B export_seven_defense.py` 输出[离线对照页](../../../.superpowers/brainstorm/stride-2d/content/seven-defense.html)（内嵌四张整人图和足球）和[对照图](../../../.superpowers/brainstorm/stride-2d/content/seven-defense.png)。不覆盖已定稿文件或旧预览。
- [x] `python -B check_seven_defense.py` 复核图像和浏览器控制。检查近景、按跑姿约 40 像素等比缩小、触球脚和手掌落点；验证离线文件与本机访问。等待用户评价关键姿势后再补连续动作。

## 检查结果

- 四张整人透明轮廓的下边界分别为 1160、1159、1159、1160，地线 1160。勾球在球右侧贴脚，其他三张在球左缘相接。滑铲的手掌与侧髋均接地。
- Chrome 离线打开，在 1280 和 390 像素宽度检查全图、场上缩略图、放大、切换、隐藏足球及返回。对照页和 2560 × 852 图片经本机端口 53237 返回 200，内容和离线文件一致。
- `check_seven_cycle.py`、`check_seven_keys.py` 回归通过。这里只验证单人静态姿势，不涉及双人时序、球权或比赛资源。
