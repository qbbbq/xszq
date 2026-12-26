# 红衣 7 号 · 跑步四张关键姿势制作计划

> 按已确认的四张姿势，用 executing-plans 在当前会话逐项执行；不分派、不提交。参照[已确认的造型](../specs/2026-12-23-2d-player-look-design.md)。

**目标**：让用户在同一比例、同一地面比较从落地到腾空的四张静态全身稿。原立绘、客户端和存档不变。

**做法**：工作目录 `.superpowers/brainstorm/stride-2d/`。以 `content/seven.svg` 的原画坐标系和同一张脸为准，逐张勾画颈根至鞋钉的连续动作，包括袖口、短裤、领口受力和遮挡。导出使用 Python、Playwright 和 Pillow，只复制定稿的配色和脸部线稿，整张渲染，不推算关节、不旋转零件、不插帧。

- [x] `check_seven_keys.py`：导出前报缺少 `seven-run-01.png`。检查图幅、差异、留白、前三幅脚底和第四幅腾空。
- [x] `seven-keys/01.svg` 至 `04.svg`：右脚落地、屈膝承重、前掌蹬地、双脚腾空；保留右腕护腕、胸前 7、红白衣袜与浅色鞋。共用 `seven-keys/ink.css` 与定稿原画的颜色和脸部线稿。
- [x] `python -B export_seven_keys.py`：生成 `content/seven-run-01.png` 至 `seven-run-04.png`，每张 2000 × 2500。`content/seven-run.html` 并排对照，点击可查看原图。
- [x] `python -B check_seven_keys.py` 已通过。检查完整画幅及约 40 像素高的缩略图，核对 1280 和 390 像素宽度下的对照页，离线点击四张高清图及本机网页加载均正常。保留定稿，待用户评审；无连续动画或游戏改动。
