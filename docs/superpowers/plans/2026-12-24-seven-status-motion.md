# 红衣 7 号三段状态连续动作制作计划

> **执行方式：** 用户已审阅并选择「按规格继续」，使用 `executing-plans` 在当前会话逐项执行，不分派。本目录没有 Git，不初始化、不建工作树、不提交。用复核过的临时校样作为每步的检查点。

**目标：** 按[书面规格](../specs/2026-12-24-seven-status-motion-design.md)制作三段独立的二维连续动作，交付可离线播放、定位和关闭问号的网页及 11.26 秒循环动图。

**结构：** 原画按身体部位、面部笔触和实际落脚点配准。每个时间点离线重描并烘焙透明整人；浏览器合成整人、地影和三个问号。网页与动图使用同一摄影表，检查脚点和定稿时从输出图读回实际像素。

**工具：** Python、NumPy、SciPy、Pillow、Playwright、Chrome、SVG、Canvas。以下相对路径和命令在 `E:\item\热血球球2\.superpowers\brainstorm\stride-2d` 使用；`$env:PYTHONIOENCODING='utf-8'`。校样和检查截图只写 `$env:TEMP\opencode`。

---

## 1. 独立验收

- [x] 新建 `check_status_motion.py`，复用 `check_reaction_motion.drawing/change`、`check_seven_motion.load`、`check_status_poses.HTML/TITLES`。逐段断言 `art={ms,images,marks,clips}`，每帧 `{img,x,locks,l,r,marks}`；`locks` 是左右脚至草地横坐标的字典，`marks` 为三问号中心和宽度的数组或空数组。段内索引从零起，报错转回从 1 起的帧号。检查所用的基准：

```python
COUNTS = (112,271,180)
CUES = ((41,), (96,133,171,208), (58,118))
ACTIVE = ((32,80),(58,209),(58,108))  # 左闭右开，后一个值也是解除定位
assert sum(COUNTS)*20==11260
assert all(len(c['frames'])==n for c,n in zip(art['clips'],COUNTS,strict=True))
```

- [x] `python -B check_status_motion.py` 在没有成品时报「缺少七号状态动画离线页或动图」。用透明原画贴在 1700 × 1250 纸面 `(250,0)`，等比缩到 850 × 625，逐通道比对七张定稿，另查 B 第 59 帧。跑入和接回逐相位对照已确认的跑姿；按实际鞋钉检验地线、支撑、相邻变化、抬脚和冻结。C 的第 59～108 帧是唯一连续重复画面。

## 2. 跑动、收步和解除

- [x] 新建 `status_motion_art.py`，从 `status_art.py`、`status_turn.py`、`status_stance.py` 取绝对路径。借用 `seven_motion_art.inbetweens` 按曲线配准、`reaction_motion_art.running/stride_frame` 取跑步相位。直接调用定稿图时不再重编码 SVG。导出接口为 `(tag,drawing,frame)`；位图的还原方法：

```python
paper = Image.new('RGBA',(1700,1250))
paper.paste(Image.fromarray(pixels(pose['image'])),(250,0))
picture = paper.resize((850,625),Image.Resampling.LANCZOS)
```

- [x] 新建 `status_steps.py`。A 用跑姿实腿和肩线配合转头，输出第 33～80 帧，①在第 42 帧。B、C 各画第 33～58 帧减速，右前掌接住后换左脚，右脚收近。B 第 210 帧从轻抬的右脚向前，C 第 109～119 帧从⑥到⑦保持左脚与右前掌，接下来的第一步均为右脚。运行中的落点用纸面坐标扣除位移，跑入与接回使用：

```python
for t in range(-32,0):
    yield stride_frame(40*t,t)
for j in range(32):
    yield stride_frame(exit_x+40*j,j+16)
```

## 3. 十二步原地转向

- [x] 新建 `status_pivot.py` 与 `status_portrait.py`，画头部、衣摆、手臂和鞋面随角度的过渡，单独处理背面遮挡。按下表把交替踏步的抬脚高点与四个方向配准；在高点之间先落脚，再卸去另一脚的支撑。第 59 和 209 帧采用同一⑤，脚和头部不累计位移。`frame['x']` 在此段保持不变，侧向移重心画在纸面内。

```python
centers = (59,72,84,97,109,122,134,147,159,172,184,197,209)
assert centers[::3]==(59,97,134,172,209)
assert ['左右'[k%2] for k in range(0,13,3)]==list('左右左右左')
```

- [x] 新建 `export_status_motion.py`，`make(page)` 用 `export_seven_motion.raster/encode` 烘焙、按标签去重，地线 1160。按透明图发顶、头发中心和时刻安排三个独立的正读符号，以 150 帧间隔一圈。生成 JSON 临时校样，检查真实脚底、接触次序、问号与发顶间距。执行 `python -B export_status_motion.py --proof`，再逐段看整人连帧和局部细节，失败先复现再修源稿。

```python
clip['frames'].append(frame)
frame['img'] = library[tag]
frame['l'],frame['r'] = frame['x']+2*l-250,frame['x']+2*r-250
assert len(frame['marks']) in (0,3)
```

## 4. 离线播放器和循环动图

- [x] 在 `check_status_motion.py` 先写页面和动图检查。逐个点击入口、解除和原画按钮，检查实际画布、单段和连播回绕、拖动和键盘、速度、刷新、窄屏、故障以及无额外请求。`python -B export_status_motion.py` 在缺少模板时必须停止。定位和动图的核心断言：

```python
page.click('#enter'); assert page.evaluate('!playing && frame')==ACTIVE[n][0]
page.click('#release'); assert page.evaluate('!playing && frame')==ACTIVE[n][1]
assert film.n_frames==563 and film.info['loop']==0
for i in range(563):
    film.seek(i); film.load()
    assert (film.info['timestamp'],film.info['duration'])==(20*i,20)
```

- [x] 新建 `seven-status/motion.html`，内嵌唯一 `<!-- 数据 -->`，按 `seven-reactions/motion.html` 的定时方式实现 `scene/paint/choose/seek/advance`，增加状态开始、解除、同步问号开关。全景固定、近景跟人、草地身高约 40 像素，额外留问号空间。全部解码且时序合法才开始播放。时间推进按实际经过的毫秒：

```js
if(last!==null)remainder+=(now-last)*rate;
last=now;
const count=Math.floor(remainder/ms);
if(count){remainder-=count*ms;advanceBy(count);paint()}
```

- [x] `export_status_motion.py` 在 `TemporaryDirectory(dir=OUT)` 写网页并验收，用 `scene` 生成独立标题栏带帧号的 WebP。`python -B export_status_motion.py` 通过后才写 `content/seven-status-motion.html` 与 `content/seven-status-motion.webp`，再执行 `python -B check_status_motion.py`。查看近景、全景、手机和草地图，确认静止时标题帧号仍前进。

```python
pictures[0].save(buf,format='WEBP',save_all=True,append_images=pictures[1:],
                 duration=20,loop=0,method=4,lossless=True,kmax=0,minimize_size=False)
```

## 5. 复核和交付

- [x] 再次 `python -B export_status_motion.py` 比对两个成品字节，复查原速与半速、故障和 HTTP。`python -B check_status_motion.py --http` 须确认 53237 上两个地址均为 200 且与磁盘一致；若服务关闭且端口空闲，只从 `content` 监听 `127.0.0.1`。
- [x] 依次运行 `python -B check_status_poses.py`、`python -B check_reaction_motion.py`、`python -B check_reactions.py`、`python -B check_duels.py`、`python -B check_seven_motion.py`、`python -B check_seven_defense.py`、`python -B check_seven_cycle.py`、`python -B check_seven_keys.py`，八项均须通过。
- [x] 记录结果，使用 `Start-Process` 打开离线页，交付本机链接与可复制的完整 Windows 路径，登记用户对实际动画的确认。保留旧稿，不改正式图集、客户端、服务器、战报、存档和部署。

## 2026-12-24 交付记录（用户已确认三段连续动画）

- 仅新增[离线播放器](../../../.superpowers/brainstorm/stride-2d/content/seven-status-motion.html)与[无损循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-status-motion.webp)两份样片。按笔触配准、补间、烘焙，共 351 张独立整人图和 3 枚可开关的问号。不是 563 张手绘原画。七张原画、此前跑步、抢断及受力成品均未覆盖。
- 首次检查按预期因缺成品失败，缺模板时导出器也拒绝发布。校样发现 B 第 213、214 帧右臂和袖口分离、解除时右臂提前前摆，改用同一肩臂姿势过渡；分离鞋面与鞋底笔触，处理斜向转头时的眼角、远耳、后发和嘴角。
- `python -B export_status_motion.py --proof`、正式导出、重导、`python -B check_status_motion.py` 和 `python -B check_status_motion.py --http` 均通过。七张定位图与统一纸面下的原画逐通道相同，B 首尾相同，三段正常跑入、接回与既有跑稿一致。A/B/C 分别 112/271/180 帧，有支撑 70/236/145 帧，最大相邻轮廓变化 0.3157/0.3452/0.3452。B 每四分之一圈三次换重心，C 解除后的左鞋和右前掌保持原落点再迈步。
- 有损 WebP 在总第 446 帧起每 5 帧重算场地，静止时仍有像素变化。补回归检查，改无损差分编码。最终 WebP 为 1120 × 408、563 帧、每帧 20 毫秒、11.26 秒、无限循环。按独立段名与帧序从网页重画并重编码，字节完全相同；563 帧解码与网页原始场景逐通道相同，C 第 59～108 帧场内逐像素不变，只有场外计数推进。
- 实测原速全景 49.86/49.91/49.82 帧每秒，半速近景 24.93/24.99/24.97 帧每秒，两档均观察到各段所有帧号并单段回绕一次，原速完整连播 A → B → C → A。检查全景、近景、40 像素、问号开关、进度与按键、七姿和开始解除定位、八种窗口及三倍像素触屏；离线重开无额外请求，遇破损人物、破损问号、缺帧、错误时长或无效图号时提示原因并停止播放。
- 两次最终导出逐字节相同。HTML 52,345,082 字节，SHA256 `e49c2f4cb02510ad94fb322e332a1b146437cdc03c51c4e4628cd28ab8737662`；WebP 14,608,488 字节，SHA256 `6d82fda1464de25ef30d302569ad9190118a0217b936925201ffff78363ab057`。两个本机地址均 HTTP 200 且正文与磁盘相同。八项既有样片回归均返回 0。已调用系统默认程序打开离线页。

用户在收到播放器和循环动图后回复「是的/确认/同意/可以」。A 普通困惑、B 原地困惑、C 静止与解除三段连续动画均已定稿，记入[七号造型基准](../specs/2026-12-23-2d-player-look-design.md#已确认的困惑与静止连续动画)。本次确认仅针对这三段动作表现，不包括正式比赛触发、图集替换、接入或部署。
