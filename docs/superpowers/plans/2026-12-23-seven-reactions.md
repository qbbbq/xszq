# 红衣 7 号三种反应六张原画制作计划

> 当前会话按 executing-plans 逐项完成，不分派。工作区没有 Git，不建工作树、不提交。

**目标**：按[已确认的六姿规格](../specs/2026-12-23-seven-reactions-design.md)交一张对照图和一个独立网页。本轮不补动画，原画确认后再规划三段连续动作。

**做法**：在 `.superpowers/brainstorm/stride-2d/` 画完整人物，以定稿色板、脸部线稿和衣料笔触为基准，单独勾画各姿势的轮廓和支撑。每张纸高 1250、地线 1160，保留实际宽度。整人位图烘焙后才能进网页，网页另画地影。

**工具**：Python、NumPy、SciPy、Pillow、离线 Chrome、Playwright。以下命令都在上述原画目录执行。

---

- [x] **1. 检查先行。** 新建 `check_reactions.py`，读取 HTML 内的 `art.poses` 和 PNG，检验六张原画尺寸、独立性、轮廓、地线、接触区域和小尺寸显示。首次执行 `python -B check_reactions.py`，退出码 1，按预期报告 `AssertionError: 缺少七号三种反应六姿对照`。

```python
assert HTML.is_file() and PNG.is_file(), '缺少七号三种反应六姿对照'
assert [p['id'] for p in art['poses']]==['brush','pitch','plant','land','brace','rise']
mask=pixels(p['image'])[:,:,3]>=128
rows,cols=np.nonzero(mask)
assert abs(rows.max()+1-1160)<5,p['id']
for x in p['supports']:
    assert mask[1153:1164,x-18:x+19].any(),(p['id'],x)
```

- [x] **2. 站立反应。** 新建 `reaction_art.py` 和 `reaction_standing.py`，前者共用七号的颜料、脸部曲线、衣褶、鞋带和整张 SVG 的纸面输出，后者画偏肩、前倾、补步。`export_reactions.py` 用 `export_seven_defense.render` 在双倍分辨率渲染后无损缩回。`python -B export_reactions.py --standing` 临时校样已核对：前倾的前脚留出离地间隙，补步时手指与后腿分开，左鞋前后钉均接地。已排除抬高手臂的深色描边被误计入头宽的情况。

```python
picture=render(page,drawing)
pose=dict(id=name,title=title,width=width,supports=supports,image=picture)
```

- [x] **3. 落地与起身。** `reaction_floor.py` 单独绘制侧落、手膝支撑与蹬起三张全身轮廓。`python -B export_reactions.py --proof` 只写临时图，检查通过。已放大查看六张：侧落时压低远臂，收颌，与前臂留出空隙；撑地时两手前探，鞋尖和掌根分开；蹬起时右臂随左膝摆出。横卧画幅宽 1320，实际轮廓宽 1205，未单独缩小人物。

```python
assert tops[3]>tops[4]>tops[5]>tops[0]
assert len(poses[3]['supports'])>=2 and len(poses[4]['supports'])>=3
```

- [x] **4. 对照页和导出。** 新建 `seven-reactions/viewer.html`，三组按 1、2、3 张排列。主图按同一尺度；小图高度统一为 `1250*40/1065`。点击选图或用方向键切换，退出返回原处。`export_reactions.py` 写入临时 HTML，通过 `check_reactions.py` 的离线浏览器检查后发布 `content/seven-reactions.html` 和 `content/seven-reactions.png`。放大检查时另修正前倾稿的两处膝袜交界、撑地稿的后脚鞋底，并增加局部像素检查和整张合版比对。

```python
html=template.replace('<!-- 数据 -->',json.dumps(dict(poses=poses),ensure_ascii=False))
page.wait_for_selector('body[data-ready]')
png=page.locator('#board').screenshot()
```

- [x] **5. 交付检查。** `python -B export_reactions.py`、`python -B check_reactions.py`、`python -B check_reactions.py --http` 通过。已目视桌面、手机、草地尺寸和各幅放大图。旧稿 `check_duels.py`、`check_seven_motion.py`、`check_seven_defense.py`、`check_seven_cycle.py`、`check_seven_keys.py` 全部通过。

## 2026-12-23 交付记录（用户已确认六张原画）

- [独立网页](../../../.superpowers/brainstorm/stride-2d/content/seven-reactions.html) 2,813,824 字节，六张透明整人图内嵌；[对照图](../../../.superpowers/brainstorm/stride-2d/content/seven-reactions.png) 3600 × 1132，1,061,714 字节。`http://127.0.0.1:53237/` 下两份文件均返回 200，响应体与磁盘逐字节一致。
- 离线与本机页面各检查 1440×900、1024×768、768×1024、390×844、320×568、844×390。三组分别 1、2、3 张；统一比例、同排地线、约 40 像素场上对照、逐张放大、前后切换、键盘、关闭及焦点返回均通过。除页面外无额外请求。
- 一次重复截图比对不一致，未发布该次临时输出。确认两种渲染方式的抗锯齿不同后，固定校样浏览器使用软件渲染，保留逐像素合版检查。两次独立导出 HTML 与 PNG 均逐字节相同。

| 原画 | 发顶／最低点 | 透明轮廓核对的承重点（纸面横坐标） |
| --- | --- | --- |
| 偏肩蹬地 | 60 / 1160 | 后脚前掌 262 |
| 前倾张臂 | 195 / 1160 | 后脚前掌 245，前脚尚未落地 |
| 补步稳身 | 194 / 1160 | 左脚跟 582、前掌 749 |
| 侧落缓冲 | 592 / 1161 | 腿外侧 382、侧髋 569、前臂 785、掌 1012 |
| 撑地收膝 | 403 / 1161 | 右膝 425、左脚 698、手掌 925 和 1094 |
| 蹬起迈步 | 220 / 1160 | 后脚前掌 242，双手均已离地 |

用户审阅后回复「是的/确认/同意/可以」，六张原画已记入[人物规范](../specs/2026-12-23-2d-player-look-design.md#已确认的受力反应原画)。下一步制作三段各自接跑的连续样片，另行评审。不接入比赛、不部署、不替换既有定稿。
