# 魅惑 · 弧光入队徽连续样片制作计划

> **执行方式：** 用户已选当前会话逐项执行，使用 `executing-plans`，不分派。每项完成后勾选；工作区没有 Git，不建工作树、不提交。

**目标：** 按[已批准的规格](../specs/2026-12-24-seven-charm-motion-design.md)制作 144 帧独立播放器与无损动图，表现 7 号发动、4 号失去部分进攻属性、红队获得。

**结构：** 从已确认双人稿抽取两组各 32 张透明跑姿，从四格分镜取标记。固定时序只读帧号，不依赖上次绘制、播放方向或随机数。播放器、草地与导出共用同一场景；验收器独立从交付文件核对原图、脚点、实际画布和动图。

**工具：** Python、Pillow、NumPy、Playwright、Canvas 2D、无损 WebP。在 `E:\item\热血球球2\.superpowers\brainstorm\stride-2d` 执行命令，设置 `$env:PYTHONIOENCODING='utf-8'`。校样、故障副本和截图仅用 `%TEMP%\opencode`。

---

## 1. 从交付物建立独立验收

新建 `check_charm_motion.py`。复用 `check_duels.HTML`、`check_seven_motion.load`、`check_reactions.CONTENT/OUT/pixels/proof_browser` 和 `check_status_poses.WINDOWS`，不调用制作者的选帧函数。

- [x] 写离线与 `--http` 入口。运行 `python -B check_charm_motion.py`，首次应因「缺少魅惑播放器或动图」失败，不是缺依赖。`check_art(art)` 按原片已知图号逐张比较整图、裁切偏移与地线，四幅核对分镜；位置采用画纸原点，世界鞋钉横坐标以原稿单位计。

```python
assert art['ms']==20 and art['count']==144 and art['cues']==[33,48,58,88]
assert len(art['images'])==64
red=[54,142,143,144,145,*range(0,54,2)]
blue=[61,63,*range(1,61,2)]
assert [(red[i%32],blue[(i+9)%32]) for i in (32,47,57,87)]==[(54,15),(20,45),(40,1),(36,61)]
```

- [x] 在 `check_page(page,url)` 里核对浏览器实际逐帧位置，固定全景原点、近景与窄屏草地保留两人。分别读取开关特效前后画布像素，覆盖 32/33、47/48、57/58、87/88、100/101、112/113 帧；以无特效的身体、地影为基准，检查顶端净空和圈的位置，不以特效变量代替画面。`check_failures(browser,path)` 使用临时副本分别破坏时长、帧数、定位、图片和图号或偏移，断言 `body[data-error]` 与未播放。

```python
for n in (33,48,58,88):
    page.click(f'[data-cue="{n}"]')
    assert page.evaluate('[frame,playing]')==[n,False]
    assert int(page.locator('#position').inner_text())==n
```

## 2. 复用已确认的素材

新建 `export_charm_motion.py`。只读 `content/seven-duels.html` 和 `content/seven-charm-story.html`；不改旧制作脚本。

- [x] `make()` 输出 `{count,ms,cues,images,icons}`。`images` 按红后蓝，每项 `{src,x,y,w,h}`，偏移与尺寸沿用半幅坐标。红相位 0 使用分镜的第 54 号图，不混入颜色略异的第 146 号图。蓝相位 0、1 取原片第 31、32 帧。减号、金圈、盾徽、加号及闪光独立从分镜内联 SVG 提取，保留依赖图层，不将两人烘进徽记。

```python
fs=duel['clips'][0]['frames']
for side,indices in [('red',[27,*range(77,108)]),('blue',[30,31,*range(30)])]:
    for j in indices:
        idx=fs[j][side]['img']
        x,y=duel['tiles'][idx]
        src=duel['images'][idx]
        h,w=pixels(src).shape[:2]
        art['images'].append(dict(src=src,x=x,y=y,w=w,h=h))
```

- [x] `python -B export_charm_motion.py --proof` 先调用 `check_art`，通过后只写临时预览。没有模板时拒绝生成，模板齐全后离线校样和正式导出共用验收。

## 3. 同一场景下的三种机位与四个瞬间

新建 `seven-charm/scene.js`，内联至 `seven-charm/motion.html`。`scene(g,n,w,h,mode,on)` 采用一基帧号。机位为 `full/detail/field`。画面由 `layout`、草地与地影、发动圈、整人、弧光与标记按次序合成。

- [x] 两个原点始终相距 1320，横向每帧推进 40；支撑使用最后鞋钉而不是裁剪框中心。场上大小固定 `s=40/1100`。切换特效、暂停和拖动不改变机位或落脚；逐帧核对脚底与透明边缘。

```js
const i=n-1, x=40*i;
const red={x:x+1320,img:i%32}, blue={x,img:32+(i+9)%32};
const phase=red.img%32, j=phase%16;
const support=j<10?red.x+(phase<16?603:648)-40*j:null;
```

- [x] 画面布局从当前机位反推减号和队徽位置；沿二次曲线从减号右侧飞向右上方队徽左缘。前后两个箭头沿同一切线方向，头部不得在 87 帧触徽。光迹回收只移动尾部。核对 33 亮圈、48 减号、58 圈消失、88 加号、113 无特效。逐帧比较同一尺寸和机位下的画布。

```js
const clamp=x=>Math.max(0,Math.min(1,x));
const fade=clamp((113-n)/13), circle=n>=33?clamp((58-n)/19):0;
const loss=n>=48?fade:0, crest=clamp((n-48)/10)*fade, gain=n>=88?fade:0;
const end=clamp((n-48)/40), start=clamp((n-88)/12);
```

## 4. 离线页与无损动图

- [x] `seven-charm/motion.html` 嵌入 `<script id="art" type="application/json">` 唯一数据块与场景。校验后解码，全部成功才解除 `main[inert]`。默认原速循环。实现 `#stage/#field/#play/#prev/#next/#restart/#slow/#toggle/#zoom/#timeline/#position/#phase` 及四个 `[data-cue]`。定位和逐帧暂停，左右键回绕；倍率与开关不跳帧。用实际时间差累计，失焦恢复时不补播隐藏时段。

```js
const steps=Math.floor(elapsed/20);
elapsed-=steps*20;
frame=1+(frame-1+steps)%144;
```

- [x] `python -B export_charm_motion.py --proof` 检查八种窗口下的实际画面、故障与控件。看原速、半速、四个定位点、极窄窗口和草地。仅在临时页通过后，`python -B export_charm_motion.py` 从同一页面绘制 1120 × 360 全景动图（顶部 48 像素独立标题区）。`check_animation` 解码每帧，比较场景、帧号、时长与循环信息。只有全部通过才写 `content/seven-charm-motion.html` 和 `content/seven-charm-motion.webp`。

```python
frames[0].save(buf,format='WEBP',save_all=True,append_images=frames[1:],duration=20,
               loop=0,method=4,lossless=True,kmax=0,minimize_size=False)
```

## 5. 独立验收和交付

- [x] 再次运行 `python -B export_charm_motion.py`，以 `Get-FileHash` 比较两次两份成品。运行 `python -B check_charm_motion.py`、`python -B check_charm_motion.py --http`，期望逐帧对照通过、两个 `http://127.0.0.1:53237/` 地址均 200 且字节一致。验证触屏、原速、半速和回绕。
- [x] 跑下列九项，任一失败停止，检查具体错误。只读旧成品，不重导。

```powershell
foreach($name in 'status_motion','status_poses','reaction_motion','reactions','duels','seven_motion','seven_defense','seven_cycle','seven_keys'){ python -B "check_$name.py"; if($LASTEXITCODE){exit $LASTEXITCODE} }
```

- [x] 在本计划中登记帧数、重导和回归结果，用 `Start-Process` 打开离线页并交付两个本机链接、完整 Windows 路径。等待用户审阅样片；不预先登记成品定稿，不接入比赛或部署。

## 2026-12-24 交付记录（魅惑连续样片定稿）

按已批准的 A 方案和四格分镜，7 号只发动，4 号失去部分进攻属性，弧光抵达红队盾徽时红队获得。两人始终跑动。复用两组各 32 张整人跑姿和 6 枚独立图标，合成 144 帧，并非新绘 144 张人物原画。

| 文件 | 字节数 | SHA256 |
| --- | ---: | --- |
| [离线播放器](../../../.superpowers/brainstorm/stride-2d/content/seven-charm-motion.html) | 9,679,918 | `EEC78790F240614C0B483B0579A0239438585870F999F54546ADC6C664D60C3D` |
| [无损循环动图](../../../.superpowers/brainstorm/stride-2d/content/seven-charm-motion.webp) | 4,247,798 | `67F18E319110FE9624B6AB66D25B0C1D25573A0E649B9C87E226AFE4E2D2CF7D` |

- 独立验收先复现缺成品、缺模板时明确失败。校样改为按各图真实裁切尺寸校验，金圈逐像素避开鞋缘和地影；单独去掉加号图层对照，避免误认队徽金边。八种损坏副本均显示对应提示并停止播放。
- 新增实际全景与动图场地对照后，第 3 帧在 `(86,204)～(140,205)` 范围出现差异。对照原点、平移和整图贴入，确认原因是绘制前为标题平移了 48 像素。改为在原点绘制 1120 × 312 全景，再贴到标题下方。保留该回归检查，未设色差容限。
- 修正后临时校样通过，两次正式导出的两份文件分别同哈希。WebP 为 1120 × 360，每帧 20 毫秒，共 2.88 秒，无限循环。离线和 HTTP 两次独立检查均确认：144 帧解码结果与导出画布一致，去掉标题栏后与播放器实际全景逐像素一致。
- 八种窗口的全景、近景及场上约 40 像素对照共 24 组。按透明度通道值至少 128 检测，弧光与盾徽第 87 帧重合均为 0 像素，第 88 帧重合为 7～129 像素。第 88 帧才亮加号，第 113 帧起无特效。
- 本机浏览器实测原速全景 49.73 帧/秒、半速近景 24.93 帧/秒，两次均观察到 144 个帧号和一次回绕。390 × 844、三倍像素密度的离线触屏模拟通过暂停、定位、逐帧、进度、开关、近景、半速、重播及刷新检查。浏览器可直接播放动图。
- 以上九项旧稿检查均通过，未重导旧稿。已用 `Start-Process` 打开离线播放器；本机[播放器](http://127.0.0.1:53237/seven-charm-motion.html)与[动图](http://127.0.0.1:53237/seven-charm-motion.webp)均返回 HTTP 200，正文与磁盘文件一致。

交付播放器与动图并询问「这版魅惑动画可以定稿吗？如果确认，我们就继续下一项『虫洞传送』」后，用户回复「继续」。按该约定将此版动作和特效表现记入[七号造型基准](../specs/2026-12-23-2d-player-look-design.md#已确认的魅惑连续动画)。实战选人、属性分配、抵抗、触发规则、其他复合效果、图集替换、接入及部署均需另行确认。
