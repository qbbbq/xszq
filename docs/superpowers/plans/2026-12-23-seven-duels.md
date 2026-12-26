# 红衣 7 号与蓝白 4 号双人抢断制作计划

> 已选在当前会话使用 executing-plans，逐项制作，不分派。工作区没有 Git，不建分支、不提交。

**目标**：[已确认的单人动作](../specs/2026-12-23-2d-player-look-design.md)用于[四种双人抢断](../specs/2026-12-22-2d-tackles-design.md)。双人版另存，不替换原稿，不接入比赛。

**做法**：`.superpowers/brainstorm/stride-2d/` 内用 Python、NumPy、SciPy 将关键轮廓补成完整 SVG，离线 Chrome 和 Pillow 烘焙两名球员各自的透明整帧。每段 120 帧 × 20 毫秒。地面坐标统一，前后排的纵深只在腾空或换支撑时调整，球独立滚动，防守脚第一次接触发生在索引 48。

- [x] 新建 `check_duels.py`。首轮 `python -B check_duels.py` 报「缺少双人抢断页面或动图」退出码 1。实际透明像素检验 `red` 和 `blue` 的支撑、球边缘、可见性和四段动作区别。记录几何接触，不以球权标签代替画面。

```python
assert HTML.is_file() and WEBP.is_file(), '缺少双人抢断页面或动图'
assert len(frames)==120 and blue_hits[0]==48
assert any(i<40 for i in red_hits)
assert any(i>65 for i in blue_hits)==(name in ('hook','shield'))
```

- [x] `duel_art.py` 复用 `seven_motion_art.py` 和现有四段动作，按衣领、号码、衣摆描蓝白条纹与 4 号，单独勾发束和表情。第 49 帧取 `original(name)[0]` 绘制，不改动已确认的图片。已放大查看四稿；四张脚部轮廓与定稿的二值像素差分别为 0.012%、0.021%、0.014%、0.026%。
- [x] `duel_red.py`、`duels.py` 补画红衣小步收脚、转身和腾空避铲，编排勾回与绕开、迎面捅开转追、斜后超越与缩步、铲球上方跨步与落地。`python -B export_duels.py --proof` 在临时目录完整重绘 498 张整人图、核对四段 480 帧。放大校样后修正七号转正时的耳根、额发、衣缝及屈膝，提前收臂绕开四号的头，调整避铲时的最后支撑点。四号均在第 49 帧首次触球；最大遮挡依次为 18.5%、7.7%、44.1%、0.0%，滑铲的双人轮廓全程不相交。

```python
for i, frame in enumerate(frames):
    assert frame['owner']==('red' if i<48 else 'blue' if name in ('hook','shield') else 'free')
```

- [x] `seven-defense/duels.html` 与 `export_duels.py` 在定稿播放器的操控基础上增加双人同场、两人纵深、独立球影、四段连播、单段循环与触球前后定位。近景、固定全景和场上大小同时容纳双方和球。回看首版后把勾球时七号的支撑点和带球起点后移 180 个原画单位，第 43～61 帧两臂分开，最大遮挡从 18.5% 降至 6.0%。重新导出 [离线页](../../../.superpowers/brainstorm/stride-2d/content/seven-duels.html)（80,286,202 字节）和 [循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-duels.webp)（10,092,920 字节，1120 × 392），动图每段 2.4 秒，共 9.6 秒。
- [x] `python -B check_duels.py`、`python -B check_seven_motion.py`、`python -B check_seven_defense.py`、`python -B check_seven_cycle.py`、`python -B check_seven_keys.py` 均通过。已目视检查四段放大、全景、场上大小及动图的接近、触球、恢复。`curl.exe --noproxy '*' -sSI --max-time 4 http://127.0.0.1:53237/seven-duels.html` 和同名 WebP 均返回 200，`python -B check_duels.py --http` 核对两份响应与磁盘文件逐字节相同。离线和本机网页均已验证选段、连播、半速、暂停、重播、前后逐帧及触球前后定位。

## 2026-12-23 双人样片交付核对

| 动作 | 七号触球帧（从 1 起算） | 四号首次触球 | 七号 / 四号支撑帧数 | 最大轮廓遮挡 | 断球后 |
| --- | --- | --- | --- | --- | --- |
| 侧身勾球 | 8、9、24 | 49 | 80 / 80 | 6.0% | 四号勾回护球，七号绕开 |
| 正面捅球 | 15、16、31、32、33 | 49 | 73 / 84 | 7.7% | 两人追球，七号转身 |
| 侧后方卡位 | 3、4、27 | 49 | 74 / 81 | 44.1% | 四号带走，七号缩步 |
| 滑铲 | 7、8、31、32、33 | 49 | 60 / 62 | 0.0% | 球被拨离，七号跨过铲球腿后落地 |

本机浏览器测试：单个网页请求，内嵌 498 张整人图、96 张球纹图，首次载入至可操作用时 4.65 秒。320、390、768、1024、1280、1920 六种窗口宽度分别核对三种取景的 1,440 个位置，整人图和球最小边距约 6 像素。每段原速 49.87～49.88 帧/秒，半速 24.94 帧/秒，实测均显示全部 120 帧且完成回绕；另核对四段原速连播回到第一段。

独立离线入口：`E:\item\热血球球2\.superpowers\brainstorm\stride-2d\content\seven-duels.html`。用户已确认四段双人抢断预览，定稿记录见[人物规范](../specs/2026-12-23-2d-player-look-design.md#已确认的双人抢断)。未改正式比赛、战报、存档或部署文件。
