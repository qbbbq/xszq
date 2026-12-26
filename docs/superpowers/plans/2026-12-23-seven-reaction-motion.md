# 红衣 7 号受力反应连续样片制作计划

> **执行方式：** 用户已审阅[书面规格](../specs/2026-12-23-seven-reaction-motion-design.md)并选择「按规格继续」。在当前会话用 `executing-plans` 逐项执行，不分派。工作区无 Git，不初始化、不建工作树、不提交。

**目标：** 交付轻碰不停步、失衡后站稳、倒地后起身三段独立动画，提供离线网页与 7.16 秒循环动图。

**结构：** 将六幅原画的笔触按语义归类，补画单人过渡姿势，在统一地线和鞋钉世界坐标下补间。关键帧直接用定稿透明图对齐纸面，跑步用定稿 32 个相位。离线烘焙整人图，同一份逐帧数据供网页、动图和验收使用。

**工具：** Python、Pillow、NumPy、SciPy、Playwright、Chrome、Canvas。以下路径和命令相对于 `E:\item\热血球球2\.superpowers\brainstorm\stride-2d`，PowerShell 中使用 `$env:PYTHONIOENCODING='utf-8'`。校样仅写 `$env:TEMP\opencode`。不修改既有美术、比赛资源、战报、数据库或部署。

---

## 文件与接口

- `check_reaction_motion.py`：独立读取内嵌图、时间表和动图，检查实际像素与交互，支持 `--http`。复用 `check_reactions.proof_browser` 和 `check_seven_motion.load`。
- `reaction_motion_art.py`：原画路径、面部表情、笔触配准、整幅重绘和共用跑步。`reaction_steps.py`：A、B 脚步及手臂。`reaction_fall.py`：C 失去支撑、侧落、翻身、撑起与接跑。每段产生 `(tag, drawing, frame)`，`drawing` 为整张 SVG 或原画位图，`frame` 含 `x`（纸面原点对应的世界横位移）、`locks`（承重部位到世界横坐标）。
- `export_reaction_motion.py`：`make(page)` 输出 `{ms, images, clips}`，每段 `{id, title, cues, frames, left, right}`，帧增加 `img`，`cues` 是 `[段内零基索引, 原画标题]` 数组。`--proof` 只生成临时数据。正式导出前在临时目录验收。
- `seven-reactions/motion.html`：单人播放器模板、按段控制、原画定位、三种取景；输出 `content/seven-reaction-motion.html`、`content/seven-reaction-motion.webp`。

## 1. 先写验收检查

- [x] 新建 `check_reaction_motion.py`。使用独立预期值验证分段、起跑及恢复相位；六姿按给定横偏移放回 1700 × 1250 纸面，不取制作端的对照图。检查实际透明遮罩、地线、连通区域和相邻轮廓。

```python
COUNTS = (80, 104, 174)
CUES = ((41,), (41, 48), (55, 92, 119))
OFFSETS = (-27, 3, -50, -140, -137, -120)
assert HTML.is_file() and WEBP.is_file(), '缺少七号连续受力反应离线页或循环动图'
art = load(HTML)
assert art['ms'] == 20 and tuple(len(c['frames']) for c in art['clips']) == COUNTS
for pose, dx, frame in zip(load(CONTENT/'seven-reactions.html')['poses'], OFFSETS,
                          (c['frames'][i] for c, ids in zip(art['clips'], CUES) for i in ids), strict=True):
    paper = Image.new('RGBA', (1700, 1250))
    paper.paste(Image.fromarray(pixels(pose['image'])), (250+dx, 0))
    expected = paper.resize((850, 625), Image.Resampling.LANCZOS)
    assert np.array_equal(expected, pixels(art['images'][frame['img']])), pose['id']
```

- [x] 执行 `python -B check_reaction_motion.py`，首次按预期失败并报告 `AssertionError: 缺少七号连续受力反应离线页或循环动图`。

## 2. 对齐原画、补步及侧落

- [x] 新建 `reaction_motion_art.py`。按 `reaction_standing.STANDING`、`reaction_floor.FLOOR` 顺序收集笔触。分开远近腿、远臂、球衣和号码、近臂和护腕、领口、眉眼与发束；适配侧卧衣边和蹬起远袖被遮挡的差异。复用 `seven_motion_art` 的 `run_svg`、`inbetweens` 和 `remap`，每层补间后重建裁剪；表情用 `reaction_art.features`。跑步相位、世界坐标和脚步共用以下约定：

```python
def stride_frame(x, t):
    t %= 32
    locks = {}
    if t % 16 <= 9:
        locks['右' if t < 16 else '左'] = x + (603 if t < 16 else 648) - 40*(t % 16)
    return f'run-{t}', run_svg(t), dict(x=x, locks=locks)
```

- [x] 在 `reaction_steps.py` 写 A、B。受力相对帧 `t=0` 是第 33 帧。A 右前掌到 `t=9` 不滑，`t=16` 左脚恢复；B 在 `t=12` 左脚先落地，`t=16` 左膝承重，`t=26` 右脚短步，`t=40` 左脚恢复。比对以下落点，检查没有用正常跑步代替补步：

```python
a, b, c = [clip['frames'] for clip in art['clips']]
assert '右' in a[41]['locks'] and '左' in a[48]['locks']
assert '左' not in b[41]['locks'] and '左' in b[44]['locks']
assert 0 < b[58]['locks']['右']-b[48]['locks']['左'] < 600
assert '左' in b[72]['locks']
```

- [x] 在 `reaction_fall.py` 画 C。右腿外侧、髋、前臂和掌同时缓冲，10 个间隔内短暂卸力，腿屈收；转到右膝、左脚、双掌后提髋，再离手迈步。用以下检查确认落地不是定格、起身有脚接力：

```python
assert {'侧髋','右前臂','右掌'} <= c[55]['locks'].keys()
assert len({f['img'] for f in c[55:66]}) == 11
assert {'右膝','左','右掌','左掌'} <= c[92]['locks'].keys()
assert set(c[119]['locks']) == {'右'} and '左' in c[126]['locks'] and '右' in c[142]['locks']
```

- [x] 用 `export_reaction_motion.py` 复用 `export_seven_motion.raster`、`encode`。按标签缓存跑步相位；实际图像包围框决定摄影范围。执行 `python -B export_reaction_motion.py --proof`，检查 358 帧。查看临时近景连帧和 40 像素图板，定位最剧烈的轮廓变化、肩颈、手腕、膝袜、离地、撑掌、衣褶及表情。发现问题先补失败检查再重画。

```python
page.set_content('<canvas width="1700" height="1250"></canvas>')
for tag, drawing, frame in action():
    if tag not in library:
        image = raster(page, drawing)
        library[tag] = len(art['images'])
        art['images'].append(encode(image))
    frame['img'] = library[tag]
    clip['frames'].append(frame)
```

## 3. 离线播放器与动图

- [x] 在 `check_reaction_motion.py` 加入浏览器检查，先检验模板缺失时导出在临时目录阶段停止。首次如期报告「缺少受力反应播放器模板，未发布」。每个原画定位后用实际画布比较前进、后退，核对按段进度条、半速、暂停、重播、选段、连播、取景、键盘和窄屏。

```python
page.wait_for_selector('body[data-ready]')
for n, cues in enumerate(CUES):
    page.locator('[data-clip]').nth(n).click()
    for j, i in enumerate(cues):
        page.locator('[data-cue]').nth(j).click()
        assert page.evaluate('!playing && frame === '+str(i))
        still = page.evaluate('stage.toDataURL()')
        page.keyboard.press('ArrowRight')
        page.keyboard.press('ArrowLeft')
        assert page.evaluate('stage.toDataURL()') == still
```

- [x] 新建 `seven-reactions/motion.html`，内嵌 `art`，按 `performance` 时间差累积，按片长跨段，定位后暂停；默认固定场地，同步 40 像素对照，近景不改帧。浏览器只加载整人位图、绘制独立地影和草皮。无法解码时显示错误，不开始播放。

```js
function advanceBy(count) {
  frame += count;
  while (frame >= clips[index].frames.length) {
    frame -= clips[index].frames.length;
    if (all) index = (index + 1) % clips.length;
  }
}
```

- [x] 在 `export_reaction_motion.py` 的 `film(page)` 按各段实际长度逐帧调用同一 `scene`，加独立标题区。临时网页与动图全部通过后才发布。`python -B export_reaction_motion.py` 和 `python -B check_reaction_motion.py` 已验证导出与离线网页。

```python
with Image.open(BytesIO(data)) as film:
    assert film.n_frames == 358 and film.info['loop'] == 0
    for i in range(film.n_frames):
        film.seek(i); film.load()
        assert (film.info['timestamp'], film.info['duration']) == (20*i, 20)
```

## 4. 交付前复核

- [x] 复核重复导出、浏览器原速与半速、关键姿势定位、末帧回绕、桌面与手机。使用 `curl.exe --noproxy '*' -sSI --max-time 4 http://127.0.0.1:53237/seven-reaction-motion.html`。服务已停且端口空闲时，仅在 `content` 用 `python.exe -B -m http.server 53237 --bind 127.0.0.1` 启动。执行 `python -B check_reaction_motion.py --http`，两个文件均返回 200、字节与磁盘一致，网页不发额外请求。
- [x] 执行 `$env:PYTHONIOENCODING='utf-8'; python -B check_reactions.py; if($?){python -B check_duels.py}; if($?){python -B check_seven_motion.py}; if($?){python -B check_seven_defense.py}; if($?){python -B check_seven_cycle.py}; if($?){python -B check_seven_keys.py}; exit $LASTEXITCODE`，六项均通过。
- [x] 写入本计划实际输出、验收结果与待审范围。打开独立 HTML，提供本机网址及可复制的完整离线路径。用户审阅样片前不登记视觉定稿，不接入比赛。

## 2026-12-23 交付记录（用户已确认三段连续动画）

- [离线播放器](../../../.superpowers/brainstorm/stride-2d/content/seven-reaction-motion.html)（[本机预览](http://127.0.0.1:53237/seven-reaction-motion.html)）：31,005,231 字节，内嵌 195 张 850 × 625 的透明整人图。Windows 路径：`E:\item\热血球球2\.superpowers\brainstorm\stride-2d\content\seven-reaction-motion.html`。已用 `Start-Process` 调用系统默认程序打开。
- [循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-reaction-motion.webp)（[本机查看](http://127.0.0.1:53237/seven-reaction-motion.webp)）：4,666,620 字节，1120 × 352，358 帧，每帧 20 毫秒，7.16 秒无限循环。Windows 路径：`E:\item\热血球球2\.superpowers\brainstorm\stride-2d\content\seven-reaction-motion.webp`。

| 片段 | 总帧数 / 承重帧数 | 最大相邻轮廓变化 | 原画定位（段内帧号） | 原速全景 / 半速近景实测（帧/秒） |
| --- | ---: | ---: | --- | ---: |
| A 轻碰不停步 | 80 / 50 | 0.3302 | 42 | 49.81 / 24.91 |
| B 失衡后站稳 | 104 / 70 | 0.4049 | 42、49 | 49.78 / 24.98 |
| C 倒地后起身 | 174 / 125 | 0.3250 | 56、93、120 | 49.87 / 24.99 |

1. 两次正式导出的网页、动图分别逐字节相同。六个定位帧与六幅定稿按统一纸面配准缩放后逐通道相同。跑入和接跑相位、实际轮廓与地线、前掌、补步、手膝脚接力均通过检查。
2. 离线及本机 HTTP 浏览器复核通过。七种窗口、固定机位、近景、约 40 像素场上对照、拖动和逐帧回绕、键盘、重播、定位受力第 33 帧、六原画按钮、窄屏刷新重开均已检查。临时破坏一张内嵌图后出现明确提示，播放未启动。两个本机地址返回 200，内容与离线文件逐字节相同，无额外资源请求。
3. 两种速度下三段均观测到全部帧号，单段各回绕一次，原速连播顺序 A → B → C → A。抽看两种速度的脚步、侧落卸力、翻身撑掌、提髋离手、迈步接跑和同步场上大小；动图另查各段首尾与六个定位帧。
4. 附加核对中，直接按红色阈值比较压缩前后图像在 A 第 12 帧误报。用同一帧分别做无损和有损压缩，确认有损编码改变边缘颜色。改用按规格单独列出的片名和帧序重绘网页场景、以相同参数编码的对照：文件逐字节相同，358 帧解码后全画面逐通道相同，无相邻重复帧。未修改成品或降低原画验收标准。
5. 已回归受力六姿、双人抢断、单人抢断动画与原画、跑步循环与原画。未改正式比赛资源、触发判定、战报、存档或部署，样片时长不代表比赛状态持续时间。

用户审阅连续样片后回复「是的/确认/同意/可以」。A 的步频、B 的补步及 C 的侧落和起身均已定稿，记入[人物规范](../specs/2026-12-23-2d-player-look-design.md#已确认的连续受力反应)。本次确认不包括正式比赛接入，也不代替后续困惑、静止等动作的评审。
