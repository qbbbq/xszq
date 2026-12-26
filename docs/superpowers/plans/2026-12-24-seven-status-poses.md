# 红衣 7 号困惑、静止七张原画制作计划

> **执行方式：** 用户已选择「按规格继续」，在当前会话用 `executing-plans` 逐项执行，不分派。工作区没有 Git，不初始化、不建工作树、不提交。

**目标：** 按[已审阅规格](../specs/2026-12-24-seven-status-poses-design.md)制作七张完整二维姿势，交付可开关问号的离线对照页和高清 PNG。

**结构：** 复用七号的定稿笔触，在同一地线画出跑中张望、原地换脚的四个朝向、站稳和蹬地。离线将整人烘焙为透明无损位图。网页只合成整人、投影和独立问号，高清图从默认开启问号的原画区截取。

**工具：** Python、NumPy、SciPy、Pillow、Playwright、Chrome、SVG、Canvas。命令在 `E:\item\热血球球2\.superpowers\brainstorm\stride-2d` 执行，先设 `$env:PYTHONIOENCODING='utf-8'`；校样和截图仅写 `$env:TEMP\opencode`。

---

## 文件与边界

- 新建 `check_status_poses.py`，读取成品的内嵌图，检验实际支撑、七张轮廓、浏览器控件、缩放、对照图和本机网址。复用 `check_reactions.proof_browser`、`pixels`、`OUT` 和 `check_seven_motion.load`。
- 新建 `status_art.py`：复用 `reaction_art.Paper`、`ink`、`FACE`，画表情、转头、跑中张望和问号。`status_turn.py`：四个转身角度、正背面的手脚与队服。`status_stance.py`：站稳和解除起跑。共用 800 × 1250 原画纸、地线 1160。每幅 `Paper` 提供 `name, width, supports, svg()`，另附问号水平中心 `cx`。
- 新建 `export_status_poses.py`：复用 `export_seven_defense.render`，用同一软件渲染路径检查临时页后才写文件。`seven-status/viewer.html` 为模板，`content/seven-status-poses.html`、`content/seven-status-poses.png` 是仅有的成品。不得改老稿、比赛、数据库、启动或部署文件。

## 1. 先做独立验收

- [x] 新建 `check_status_poses.py`。从透明图检查主体连通、地线、实际承重部位、抬脚空隙和前后支点。①～⑤每幅只有一只脚支撑，⑥⑦检查左鞋和右前掌同位、右脚跟抬起；背面单查头发及背号。用以下身份、分组和像素基准，不依赖画稿函数推算预期：

```python
IDS = ('glance','front','left','back','right','hold','launch')
GROUPS = (0,1,1,1,1,2,2)
assert HTML.is_file() and PNG.is_file(), '缺少七张状态原画的离线页或高清图'
art = load(HTML)
assert tuple(p['id'] for p in art['poses']) == IDS
assert tuple(p['group'] for p in art['poses']) == GROUPS
for p in art['poses']:
    mask = pixels(p['image'])[:,:,3] >= 128
    assert mask.shape == (1250,800)
    floor = np.flatnonzero(mask[1154:1164].any(axis=0))
    assert all(min(abs(floor-x)) <= 9 for x in p['supports']), p['id']
```

- [x] 执行 `python -B check_status_poses.py`，首次如期报 `AssertionError: 缺少七张状态原画的离线页或高清图`。

## 2. 按支点勾画原画

- [x] `status_art.py` 复用 `seven_cycle_art.drawings()` 的相位 9 与定稿面部笔触，重新画眉眼、嘴角、视线和发际。`glance()` 保留原步幅。独立勾画可缩小辨认的三个问号，不把符号烘进人物。

```python
from itertools import islice
from seven_cycle_art import drawings
run = next(islice(drawings(),9,None))
body = run.split('</defs>',1)[1].split('<!-- 头部 -->',1)[0]  # 保留跑稿的拇指和肩线样式
```

- [x] `status_turn.py` 分别画 `front()`、`left()`、`back()`、`right()`。四个角度的承重侧依次是本人右、左、右、左；后脑、后领、背号、鞋后跟另画。护腕跟右臂而非固定在画面一侧。沿用以下笔触接口，每条轮廓由本姿势的实际坐标指定：

```python
from reaction_art import Paper
def paper(name, cx, *contacts):
    p = Paper(name,800,list(contacts))
    p.cx = cx
    return p
```

- [x] `status_stance.py` 用 `hold()`、`launch()` 画左脚在前的两个姿势。共用两鞋的落点，调整膝踝和衣褶，解除后右脚跟抬起、前掌不动。`export_status_poses.py` 按以下顺序生成 `art={poses,marks}`；`marks` 是一张透明三问号图。执行 `python -B export_status_poses.py --proof`，在临时目录查看七张放大图，检查肩颈、衣褶、手腕、腿脚、脸和背号。问题先定位、补检查，再修源稿。

```python
poses = []
for i,draw in enumerate((glance,front,left,back,right,hold,launch)):
    p = draw()
    image = render(page,p.svg())
    actor = Image.fromarray(pixels(image))
    actor.save(OUT/f'status-{p.name}.png')
    poses.append(dict(id=p.name,title=TITLES[i],group=GROUPS[i],image=image,
                      supports=p.supports,cx=p.cx,top=actor.getbbox()[1]))
```

## 3. 离线页和高清图

- [x] 在 `check_status_poses.py` 补 `verify(browser,html,png,http=False)`。在 1920 × 1080、双倍像素下对比实际合版。检查 `#toggle` 对原画、场上大小和放大图的实际像素影响；状态 C 不变，前五张的变化仅在发顶之上。加入七张逐图放大、方向键回绕、返回、窄屏、重开、无外部请求和加载失败检查。首次正式导出在临时目录报「缺少七张状态原画的网页模板，停止发布」，交付目录仍没有同名文件。

```python
page.goto(html.as_uri())
page.wait_for_selector('body[data-ready]')
with Image.open(BytesIO(page.locator('#board').screenshot())) as actual, Image.open(png) as saved:
    assert np.array_equal(actual,saved)
before = page.locator('.pose canvas').evaluate_all('cs=>cs.map(c=>c.toDataURL())')
page.click('#toggle')
after = page.locator('.pose canvas').evaluate_all('cs=>cs.map(c=>c.toDataURL())')
assert [a!=b for a,b in zip(before,after)] == [True]*5+[False]*2
```

- [x] 新建 `seven-status/viewer.html`，按 `1＋4＋2` 排列，问号默认开启、在发顶上方单独留白；主图、场上对照和放大图共用绘制函数。图像全部解码后才显示。`export_status_poses.py` 先把网页、合版放在临时目录，完成 `verify` 后再发布。

```python
with TemporaryDirectory(dir=OUT,prefix='seven-status-') as tmp:
    html,png = Path(tmp)/HTML.name,Path(tmp)/PNG.name
    assert template.count('<!-- 数据 -->')==1
    html.write_text(template.replace('<!-- 数据 -->',json.dumps(art,ensure_ascii=False)), 'utf8')
    page.set_viewport_size({'width':1920,'height':1080})
    page.goto(html.as_uri()); page.wait_for_selector('body[data-ready]')
    page.locator('#board').screenshot(path=png)
    verify(browser,html,png)
    for proof,target in [(png,PNG),(html,HTML)]:
        target.write_bytes(proof.read_bytes())
```

- [x] 执行 `python -B export_status_poses.py` 和 `python -B check_status_poses.py`，报告了两份成品大小、七张支点和浏览器通过。已目视检查有无问号的桌面、窄屏与约 40 像素草地剪影。窄屏首版的吸底工具栏会遮住原画；补充遮挡验收并复现后，改为页首和草地上方两个同步开关，重新导出、实测通过。

## 4. 核对与交付

- [x] 再次导出，比较网页与 PNG；检查 `http://127.0.0.1:53237/seven-status-poses.html` 和同名 PNG。服务关闭且端口空闲，从 `content` 启动 `python.exe -B -m http.server 53237 --bind 127.0.0.1`。`python -B check_status_poses.py --http` 的两个请求返回 200，字节与磁盘一致，浏览器交互通过。
- [x] 依次运行 `python -B check_reaction_motion.py`、`python -B check_reactions.py`、`python -B check_duels.py`、`python -B check_seven_motion.py`、`python -B check_seven_defense.py`、`python -B check_seven_cycle.py`、`python -B check_seven_keys.py`，七项均通过。
- [x] 记录实际结果，使用 `Start-Process` 打开离线页，交付本机链接和完整路径。用户审阅并确认后登记七张原画，连续动作与比赛接入另审。

## 2026-12-24 交付记录（用户已确认七张原画）

用户在收到七张原画对照页和高清图后回复「是的/确认/同意/可以」。A 跑中张望、B 原地换脚转身四个朝向、C 屈膝站稳和解除起跑均已定稿，已记入[七号造型基准](../specs/2026-12-23-2d-player-look-design.md#已确认的困惑与静止原画)。下一步为三段独立连续动作的设计，不代表动画或正式比赛接入已获验收。

| 成品 | 字节数 | SHA-256 |
| --- | ---: | --- |
| [离线对照页](../../../.superpowers/brainstorm/stride-2d/content/seven-status-poses.html) | 2,968,384 | `18bb1d5fdc8aa4944931d51716cba3e6b6a681bf72cde92961460dbd99a67e0c` |
| [高清 PNG，3600 × 1552](../../../.superpowers/brainstorm/stride-2d/content/seven-status-poses.png) | 1,613,785 | `1ef456873dd5e20f51a90d686f747f2ee085ddefb4d6e54dbbdd78f373b298f6` |

原画为 800 × 1250 的透明整人。三问号用独立 540 × 268 透明图，主图、放大与草地均额外留出 310 格。关掉问号时，只有①～⑤发顶以上的像素改变。草地按 1100 格对应 40 像素显示，问号不计入身高。

| 原画 | 发顶 / 地线 | 支撑与接地鞋钉横坐标范围（含间隙） |
| --- | --- | --- |
| ① 跑中张望 | 66 / 1160 | 右前掌 233～250 |
| ② 转向正面 | 38 / 1160 | 右脚 246～310 |
| ③ 朝左换脚 | 56 / 1160 | 左脚 226～404 |
| ④ 转到背面 | 49 / 1160 | 右脚 439～531 |
| ⑤ 转回右侧 | 54 / 1160 | 左脚 384～559 |
| ⑥ 屈膝站稳 | 69 / 1160 | 右脚 184～365；左脚 468～647 |
| ⑦ 解除起跑 | 115 / 1160 | 右前掌 351～367；左脚 468～647 |

- ⑥⑦共用右前掌支点 `(363,1158)`，鞋跟抬起后描边角度改变，接地最前缘相差 2 格，右后跟接地区像素从 161 降到 0；左鞋区域轮廓逐像素相同。头部上方 320 行轮廓的平均横坐标从 427.4 移到 568.9。
- 放大复查了发梢、眼角、短颈、护腕、膝袜、正读背号和鞋底。修正正面颈部、张望及向左时的发梢、侧向膝袜和前脚地影。地影锚点按实际鞋钉而非鞋底空隙定位。
- 两次最终导出逐字节相同。离线和 HTTP 两种方式都验证了 1920 × 1080、1440 × 900、1280 × 720、1024 × 768、768 × 1024、390 × 844、320 × 568、844 × 390；默认合版与 PNG 逐像素一致。逐张放大、草地点击、键盘回绕、退出焦点、刷新重开、无外部请求均通过。缺图、破损人物图和缺失问号均显示错误而不露出残稿。补查单倍像素草地图及 390 × 844 三倍像素触屏模拟。
- [本机对照](http://127.0.0.1:53237/seven-status-poses.html)与[本机高清图](http://127.0.0.1:53237/seven-status-poses.png)均为 HTTP 200，正文与磁盘相同。已通过 `Start-Process` 调用默认应用打开离线页；无需保持服务运行即可从本地文件重开。
- 七项旧稿回归覆盖 358 帧受力动画及六幅受力原画、双人抢断、480 帧单人抢断及四幅单人原画、32 帧跑步循环及四幅跑姿。未替换任何已确认稿、正式图集、比赛或存档。
