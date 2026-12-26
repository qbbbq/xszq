# 网页原头像与悬浮资料实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 修复梅西仍显示占位头像的问题，并使当前球员卡在鼠标悬浮时显示按版本生成的经典资料卡。

**架构：** 头像与只读生日、简介独立于服务端资产，精确版本头像优先于球星身份回退；卡面统一通过 ui.face_texture 选图。单个独立悬浮控制器管理延时、位置、遮挡和生命周期，内容读取现有版本资料与真实技能规则，不混入其他网页版本的数值。

**技术栈：** Godot 4.5.1 / GDScript，Python / Pillow 负责已采集 PNG 的摘要校验与复制，Go 临时 SQLite 服务用于隔离联调。

**安全边界：** 项目非 Git，不初始化仓库、提交或创建 worktree。不再访问网页或账号，不修改采集原件，不读写 server/football-demo.db，不连接远程 MySQL。新增生日/简介只读客户端资料，不改资产、发卡或服务器二进制。

**视觉修订：** 用户在任务1完成后明确要求所有球员信息框按网页原样，不接受自设计照片分栏/348宽暗色框。任务2一并替换任务1的tile排版，使用已采集原底图与坐标；为核对用户新指示，主代理已只读访问网页并采集60张原样式资源及3张原生渲染对照，不采集存档。

### 覆盖性任务 2A：网页原样渲染器（替代下文任务2自由排版部分）

- [x] 新增 `client/web_player_card.gd`：只负责按原生坐标绘制185×224大卡、75×67迷你卡，读取现有face_texture与版本资料，不请求网络、不使用网页账号。使用原网页PNG模板、d0～d9/s0～s9数字字模、国旗与箭头；字体使用SimSun/NSimSun，关闭抗锯齿并按像素描边。大卡及mini关键坐标见规格追加硬约束。
- [x] 测试先断言原始底图路径和尺寸、数字字模而非字体数字、头像和文字关键位置，旧自设计渲染必然失败。修正任务1仅约束旧布局的测试，不删头像映射、原图摘要和+9可见性测试。
- [x] PlayerHover保留生命周期逻辑，_build改为原185×224大卡加独立黑色技能文字框。可以将真实长门槛/简介换行，保持原行距和比例；不再用现代Panel分栏或大黑底资料弹窗冒充网页信息卡。
- [x] 背包/研究所tile使用原75×67迷你卡适配既有76格子，现有状态行包含+9。图鉴和技能预览资料里人物信息需要用同一原大卡，操作按钮/五维保留原业务区域，不重做整页导航。阵容A版原素材不被替换，动态梅西使用同源mini。
- [x] 所有入口hover/点击/裁剪/边缘/音乐验收维持原任务2、3要求，增加网页原卡与Godot同倍率截图对照，实际读取图片，不以几何断言代替视觉验收。

## 文件与接口

- 新增 `tools/import_portraits.py`、`tools/test_import_portraits.py`：从 `游戏相关信息/网页球员头像-v1.7.1` 校验已审计清单，仅安全复制本轮三张运行时图片；存在不同目标文件时拒绝覆盖。
- 新增 `client/assets/portraits/114.png`、`h171_089.png`、`h171_100.png`：普通梅西身份、世界冠军精确版、马尔蒂尼精确版，保留原字节。
- 新增 `client/portrait_catalog.gd`：`texture_for(version:Dictionary) -> Texture2D`（无匹配返回 null），`display_for(version:Dictionary) -> Dictionary` 返回 birthday/bio/source；不依赖 ui.gd，避免继承循环。
- 修改 `client/ui.gd:face_texture()`：本轮精确图/身份图优先，未匹配继续现有绿卡与 A 版图集/STAR；图片标签可约定名称 PlayerPortrait。
- 修改 `client/card_window.gd:tile()`：背包/研究所大小卡面画人物，不仅位置和 +N。保持卡框、锁定及强化标识。
- 新增 `client/player_hover.gd`：单控制器，由 main 创建。`bind_target(anchor:Control,version:Dictionary,instance:Dictionary={})` 注册，`dismiss()` 清理；公开只读 current_version/面板命名便于测试。注册不得改变原点击处理。
- 修改 `client/main.gd`：创建独立 hover，不重建音乐；页面切换、同步和登录显式 dismiss。共享 `attach_player_hover(anchor,version,instance={})` 转交控制器。
- 修改 `client/lineup.gd`、`bag.gd`、`lab.gd`、`album.gd`、`skill_preview.gd` 与 `card_window.gd`：接入对应头像/卡格锚点，不改业务动作。
- 新增 `client/tests/portraits.gd`、`client/tests/hover.gd`、`client/tests/hover_live.gd`：资源/离线鼠标/真实服务联调；修改 `server/cmd/football/client_test.go` 添加隔离悬浮场景，原三场景不删。

## 任务 1：原头像与只读展示目录

- [x] 先添加 Python 测试：清单缺项、摘要不符、目标相同幂等、目标不同拒绝，均用临时目录；添加 Godot 断言当前 #105 不是 STAR，背包存在对应 TextureRect。先运行证实当前失败，不将缺少测试文件/拼写错误当作有效红灯。
- [x] 实现安全导入与校验，执行 `python -m unittest discover -s tools -p test_import_portraits.py`，再 `python tools/import_portraits.py`。原目录340个PNG不变，仅三张用于运行时；不加载无关926版。
- [x] 实现头像优先级及展示资料，关键表：

```gdscript
const EXACT = {105: preload("res://assets/portraits/h171_089.png"), 301: preload("res://assets/portraits/h171_100.png")}
const MESSI_BASE = preload("res://assets/portraits/114.png")
# #101～104 是项目自定义版，只作身份头像回退，不映射到网页时刻/MSN。
```

- [x] #105 精确简介「冠军时刻，蓝白旗帜在球场升起。」；梅西身份生日1987.06.24。#301 生日1968.06.26与采集资料简介。绿卡、A 版球员不猜生日/简介。头像输出仍通过 face_texture 覆盖现有阵容/图鉴/预览引用，tile新增人物但位置/强化移至侧边或底栏不遮脸。
- [x] Godot import 后执行 `--headless --path client --script res://tests/portraits.gd`，验证105/301精确图、101～104身份回退、绿卡/A版不变，原图SHA-256一致，卡面图和+9标签同时存在。规格审查通过后独立质量审查，修复并复核。

## 任务 2：统一悬浮控制器和所有入口

- [x] 新建 `tests/hover.gd`，先用真实鼠标输入证明无资料卡；随后逐条覆盖延时、移出、快速换人、弹层遮挡、页面清理和图鉴返回。不得只调用 show_card 绕过真实悬浮逻辑。
- [x] 新建控制器，浮层与子控件统一 MOUSE_FILTER_IGNORE，0.25秒后显示；每帧检查有效锚点、可见性、裁剪区域、实际鼠标命中对象与遮罩覆盖，避免滚出可见区/后台界面/弹窗下卡片误显示。按下点击或滚轮立即 dismiss，原Button仍正常选人/选卡。锚点metadata加当前目标WeakRef，不维护强引用注册表，不保留无界引用。
- [x] 内容从 team.version_profiles[str(version.id)] 及现有 SkillFx.rule_for、crown_description、red_black_description 读取，展示数据缺失时「暂无资料」，不能用网页92覆盖项目113：

```gdscript
var data = app.team.get("version_profiles", {}).get(str(int(version.id)), {})
# 生日和简介只读 PortraitCatalog；评分、技能门槛及规则始终使用项目快照。
```

- [x] 按任务2A原模板和固定坐标显示头像、大能力值、姓名、国旗、生日、位置、所属、技能、同版+N门槛和简介；独立黑框换行展示技能。强化实例额外显示「实例强化 +9」，不当作基础LV。#105完整15/13/4%、900秒、试用CD；301保留直接断球规则；201保留重甲骑兵；普通版显示项目通用判定+20/CD300。缺少真实规则不能显示错误技能。
- [x] 原大卡保持185×224，仅底部技能区动态增高、正文换行；整体相对头像向左/右翻转，限制在当前viewport，必要时等比缩放，不遮挡右上音乐开关。使用全局坐标转换，不能把1150×910画板局部坐标当1280×720；横屏与720×1280均测试。
- [x] main 创建持久hover并提供attach_player_hover；所有头像/卡格调用：首发/替补和右侧头像、背包列表和选中大卡、研究所主卡副卡成功预览及材料列表、图鉴列表详情、技能预览头像。优先绑现有Button，图片区域可用无动作热区但不抢原点击；原tooltip_text移除避免双层。clear/切页/搜索/滚动/播放预览/返回立即清理，重建后可再次悬停。
- [x] 执行离线 portraits/hover/preview/motion/flow，并用实际标签测量保证长技能不截断。规格审查后独立质量审查；反馈先复现再改，不跳过复核。

## 任务 3：隔离实机与交付

- [x] 添加 `hover_live.gd` 继承现有flow工具，只经TestGodotFlow临时服务/随机端口执行。临时whysss已有A版账号和赠卡，通过真实鼠标分别在背包105、旧梅西101、301、研究所101主副卡、图鉴105和301、阵容首发替补/右侧、技能预览资料头像悬停。
- [x] 验证头像resource_path与版本、能力和技能不串版，切换与遮罩不残留，悬浮不吞选人/选卡，暂停音乐开关仍可点击。断言 team/服务器快照不变、不会重复发卡或修改任何实例。
- [x] 截图：`docs/club-portrait-bag.png`、`club-hover-messi.png`、`club-hover-maldini.png`、`club-hover-lineup.png`、`club-hover-lab.png`、`club-hover-album.png`，图形模式等待process_frame与frame_post_draw后保存。主代理实际打开验证真人脸、能力113、+9门槛、简介和底部技能均在画面内。
- [x] 执行 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football`，图形与headless的真实战报路径均不得ERROR；Go全量测试与vet、Godot原音频专项串行、门将渲染回归。审核组件不残留释放引用警告。
- [x] 更新 client/README.md 和本计划验收记录，说明图库归档与实际接入范围；不用更新服务端exe（协议与业务无改动）。本轮不额外运行启动器--check，不触碰8080或现有玩家服务。

## 测试环境

PowerShell：`$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"`；Godot `$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe`。资源导入 `--headless --path client --import --quiet`。GODOT_BIN传给隔离Go测试，CLUB_SHOTS=项目docs生成实机图，省略则headless；直接--live运行必须拒绝8080与缺失端口。

## 最终验收记录（2026-12-18）

- **范围和视觉：** 任务1、2A、2、3均完成，用户追加的网页原样要求覆盖旧自由排版。340张头像已审计归档；运行时仅接入普通梅西、世界冠军梅西、马尔蒂尼三张原图，现有24版目录未扩张。另导入60张原卡面/字模/国旗等资源，不冒称926版已全部接入。
- **原样修正：** 已按规格审查移除长姓名的x76/缩字特例，固定x95和14px像素宋体、按网页裁剪；mini使用中文位置而非CF。大数字和小数字分别按原字模宽度−3/+1步进；原185×224卡与独立黑色技能框跨入口复用。评分限有限数值整数1～999，非法类型/NaN/Inf/小数等显示「暂无」，保留正常JSON数值113.0。
- **悬浮交互：** 使用真实输入验证0.25秒、点击后静止抑制、鼠标移出、滚轮、裁剪、弹层遮罩、页面销毁与重建；注册数据挂锚点，当前目标WeakRef，无强引用列表。先判断suppressed再命中测试，避免点击后静止时无用遍历。横屏及720×1280避边、不挡音乐，原选人选卡和预览返回行为保留。
- **隔离联调：** `TestGodotFlow` 的normal、lineup-a、preview、hover各用自己的临时SQLite/随机非8080端口。主代理最终图形完整四场景PASS，耗时110.23秒；独立终审另跑headless完整四场景PASS（78.85秒）。真实105/301演练和返回、完整资产快照、两条赠卡登记与请求白名单均通过。原preview仍验证只新增105/301各一张+9及offset=18返回；hover不提交强化、换阵、穿脱或分解。
- **其他回归：** 主代理Go全量`go -C server test -count=1 -cover ./...`与`go -C server vet ./...`通过，gofmt无输出；Python临时目录测试14/14通过，安全导入重核三图摘要。Godot资源导入、portraits/hover/preview/motion/flow及双侧门将图形像素检查均通过。
- **音频测试诊断和修正：** 最终串行限帧仍复现首曲`Playback did not advance`；独立探针证实启动帧使0.25秒SceneTree timer仅83.521ms墙钟到期，早于Dummy约92.88ms混音，100.136ms即自行推进。只将`tests/music.gd:advancing()`改为单调墙钟1秒硬截止、每帧等待同一stream真实推进，保留原前置和最终断言，不重播、不改生产音乐。修后主代理串行headless完整专项4次、图形2次全PASS；独立审查另跑一次headless完整五曲PASS，并确认停止/冻结仍会被检查拒绝或超时。未声称实跑负向冻结探针。
- **独立审查：** 头像/导入、原样渲染器、悬浮生命周期与真实联调均经规格和质量审查，反馈复现修复后复核PASS；整体验收及后续音乐测试最小修正终审均PASS，无必修项。
- **图片检查：** 主代理实际打开世界冠军、马尔蒂尼、图鉴、阵容、研究所、技能预览及窄高边缘实机图，与已采集网页原生卡对照。交付图为Go真实快照驱动的Godot绘制，不使用fixture或网页截图冒充；边缘测试会临时移动真实锚点，结束后恢复，不表示完整竖屏页面已重新设计。
- **交付文件：** `docs/club-portrait-bag.png`、`club-hover-messi.png`、`club-hover-maldini.png`、`club-hover-lineup.png`、`club-hover-lab.png`、`club-hover-album.png`，补充`club-hover-preview.png`、`club-hover-album-maldini.png`、`club-hover-portrait-edge.png`。操作和复测说明见`client/README.md`。
- **未触边界：** 未读取/修改真实`server/football-demo.db`，未登录真实whysss，不宣称已人工到账；未改赠卡规则、服务端业务协议或`football.exe`，未连接远程MySQL。原技能演出仍是项目原创；网页外观复用不等于网页实战算法或整套UI复刻。
