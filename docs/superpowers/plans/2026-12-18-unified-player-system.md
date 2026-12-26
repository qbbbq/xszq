# 单一球员体系实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development。每项先有效红灯，再最小实现，规格审查后独立质量审查；本项目非Git，不初始化、提交或建立worktree。

**目标：** 网页926版成为游戏唯一正式目录，图鉴、卡片、阵容和后台同源，按已批准24项映射保留旧资产并迁移。

**架构：** 固定源绑定清单及服务端内嵌规范数据为初始化依据，数据库为运行时唯一权威。显式版本化迁移替换旧目录和六品质约束，保持实例引用和日志；客户端不再构建第二资料目录。

**技术栈：** Go/GORM/SQLite、Godot4.5.1、Vue3/TypeScript、Python离线数据规范化。

## 执行边界

- 已批准规格：`docs/superpowers/specs/2026-12-18-unified-player-system-design.md`，含完整24映射。
- 实现与测试不得操作真实`server/football-demo.db`、玩家设置或远程MySQL。真实升级由主代理最后单独执行：不终止玩家服务，先停写核实、只读预检、一致备份和副本dry-run；遇未知修改即停。
- 保留其他会话已完成后台阵型、字体、收藏册等改动，不回退文件。无需实现所有506个技能；无技能和未实现技能不得自动触发通用+20。
- `quality`原1～6数值不重排，Blue=7、Supreme=8，UI排序明确`[8,5,6,4,3,2,7,1]`。`level`与`skill_level`对外可null；无技能字符串允许空。

## 验收进度（以此处为准）

- [x] 任务1：926版绑定及嵌入资产，Python 16项和 Go 源数据专项通过，规格及质量复审通过。
- [x] 任务2：临时旧库升级、八品质及资产保护通过双审。取消工作、取消提交及回滚失败三条路径独立复测通过，连接池可再次升级。
- [x] 任务3：真实技能绑定、训练规则、数据库演练和管理接口通过双审。Go 五包全量测试及 vet 通过；独立复测 game、match、api 专项和 vet。未运行 Godot 联调，未接触真实存档。

- [x] 任务4：离线命令及恢复流程通过临时库测试及双审，操作说明见 `docs/catalog-recovery.md`。
- [x] 任务5：后台六项扩展资料可编辑。13 个文件 93 项测试、类型检查、暂存构建通过，双审通过。
- [x] 任务6：单一收藏册与全入口统一，Godot 导入和十项离线测试通过；八品质名称修正后八项相关测试复跑通过，双审通过。
- [x] 任务7隔离联调：五场景图形 TestGodotFlow 完整复跑通过（156.65 秒），临时库 24→926、15/926、78 页、后台 #103 评分 92→93 同步；音乐及门将实绘串行通过。此前一次图形进程异常退出 0xc0000409，未查明原因，单场景和全套复跑均未再现。已实看 docs/club-unified-album.png、club-portrait-bag.png、club-lineup-a.png。Go 六包全量 cover、vet，Python 导入47项及绑定16项通过。以上不代表真实库已升级。

- [x] 新版服务和后台已暂存，启动器 `--check-stage` 隔离验证通过，部署前终审通过。
- [x] 2026-12-21 用户两次选择 A：仅保留旧 #301 的单项 CWP；原阵型按固定布局转换并加入八套预设。此前预检冲突和首次演练重启变化均已解决。Go 六包全量及 vet、双审、候选启动通过。
- [x] 真实升级已提交，`server/unified-layout-20261221-upgrade.json` 显示 applied=true，`server/verified-layout-20261221.json` 显示 already_unified=true、926 版、零冲突。备份 `server/unified-layout-20261221-before.db`、同名 `.exe` 和 `.json`。16 张业务表与重启演练副本逐行相同，账号、球员、卡片、装备、会话、赠卡及日志与旧库相同，原阵型保留，合计 9 套。正式程序与候选摘要匹配，后台正式构建和启动器 `--check` 临时库验证通过。恢复见 `docs/catalog-recovery.md`。

## 任务1：固定926绑定和服务端目录资产

文件：新增`tools/build_unified_catalog.py`及测试、`server/internal/game/data/unified_players.json`、`server/internal/game/unified_source.go`及测试。原归档及`client/assets/web_players.json`不改。

固定旧ID映射：

```python
LEGACY = {1:'埃尔顿',2:'布鲁诺',3:'奥尔森',4:'吴天宇',5:'M·费尔南德斯',6:'赵磊',7:'徐建峰',
101:'梅西(第48周最佳)',102:'梅西(生涯)',103:'梅西',104:'梅西(时刻)',105:'梅西(世界冠军)',
201:'希勒',202:'维埃拉',203:'罗伊·基恩',204:'杰拉德',205:'巴雷西',206:'耶罗',
207:'格雷戈里·库佩',208:'鲁伊·科斯塔',209:'普拉蒂尼',210:'赞布罗塔',211:'罗西',301:'马尔蒂尼'}
```

- [ ] 测试唯一source_id/ID、安全整数、24目标存在互异且位置相同、926与八品质计数、raw原字段不误改，源重排不得重编号。
- [ ] 为其余902版按源ID固定排序从1000001起一次生成并保存完整绑定；后续运行验证绑定，不重新顺序分配。代码如`web-1000001`，不将中文源ID塞入限长ASCII code。
- [ ] 身份分组单独固定：梅西十版身份10，核实过的同人版本明确绑定，其余未确认的身份保持稳定独立，不据去括号/共享脸自动合并。保留identity依据供审查。
- [ ] 输出仅包含运行时字段的926条规范数据、源摘要、映射摘要和schema版本；Go使用`go:embed`加载校验，不能依赖运行目录定位client文件。
- [ ] Python专项与Go源数据专项有效红绿、规格和质量审查通过。

## 任务2：统一目录、八品质、可空资料和安全迁移内核

文件：`server/internal/cards/version.go`及测试；`game/models.go/catalog_models.go/catalog_migration.go/catalog_read.go/catalog_write.go/stats.go/account.go`，新增`unified_migration.go`、`unified_migration_test.go`；必要拆分小文件保持单责。

- [ ] 用临时旧schema/24原始目录+玩家/卡/装备/赠卡/日志构造迁移测试，先验证旧目录不是926、无空资料支持而失败。测试新库、旧库、管理员扩展、修改冲突、ID冲突、孤儿引用、装备和首发不合法、二次执行、事务故障回滚。
- [ ] 新增固定源绑定与迁移完成记录，采用单SQLite事务显式升级CHECK约束/旧exclusive索引，不再重建旧约束或补旧种子。MySQL拒绝未经支持的一键旧库升级，明确其需要显式维护窗口方案，不能声称DDL可事务回滚。
- [ ] `Migrate`对全新库初始化926，对已完成统一的库仅必要schema升级，对非空旧库默认返回明确“需显式迁移”错误，不在常规启动先AutoMigrate改旧库；`UpgradeUnifiedCatalog`须预检通过才事务修改。
- [ ] 预检完整比对旧24目录/资料基线，未知管理员修改和目标ID/代码冲突明确拒绝；管理员无冲突自建资料保留。复用旧ID并核对源对应，不多对一合并、不重新生成玩家/卡实例。
- [ ] 账号资源、实例ID、卡等级锁定佩戴、装备引用、赠卡登记和历史日志原字节不变；源资料整体替换旧值。无level/无skill合法，所有有效profile进入快照，不受rule是否存在影响。
- [ ] 后台八品质CRUD，源绑定只读；删除用墓碑保留身份占用，活动查询与招募均过滤；有实例/赠卡/初始化引用不得删。重启不覆盖管理员编辑、不复活删除。
- [ ] 为保护旧测试中的固定场景，保留旧基线仅限迁移识别及显式测试fixture，不让其成为生产第二目录。更新已失效断言为新统一规则，不删除核心业务用例。
- [ ] 运行cards/game迁移及CRUD专项，审查后进入技能与API联动。

## 任务3：技能能力、注册/比赛/演练与后台API一致

文件：`game/stats.go/practice.go/account.go/preview_grants.go`及测试、`internal/match/match.go`及针对测试、`api/admin.go/admin_decode.go/api.go`及测试。

- [ ] 真实规则只绑定已核实105蓝白加冕/301红黑之魂。201新技能纽卡之子仅描述不继承重甲骑兵。其余无规则均不激活；有描述未实现不妨碍属性加成/上阵/比赛。
- [ ] 增加`skill_status=none/described/implemented`和`preview_key`，`skill_rule`为空不被比赛层默认转成位置技能；固定演练对手显式使用训练规则，旧随机摘要若需要兼容只限训练显式绑定。
- [ ] 105/301固定演练资料读取统一目录，不再用旧硬编码profile；模拟器概率/CD/真实状态及射偏链原测试保留。源无等级时客户端报告不应要求LV30。
- [ ] 注册使用已批准目标旧ID白名单，A版+8卡保持+8，全部新版本可被合法+1卡招募/精确版强化/佩戴，不自动发放目录卡；105/301登记仍防重。
- [ ] 管理接口只对规定level/skill_level允许null，保留重复/未知字段/null数组等严格拒绝；源身份及执行规则能力只读，不能编辑技能名后冒用旧规则。
- [ ] Go全量测试与vet通过；对升级、原资产事务、演练内核、管理鉴权进行规格/质量双审。

## 任务4：离线备份与显式升级命令

文件：新增`server/internal/...`单责迁移I/O模块及`server/cmd/football`命令测试，调整main参数、启动器提示和说明。

- [ ] 参数提供本机SQLite只读预检和显式升级，输入必须存在且非远程；dry-run副本、输出报告和备份路径明确；不调用普通Migrate意外改旧库。
- [ ] 一致备份包含WAL已提交内容，备份目标排他创建并验证完整性；失败不覆盖源、不留下可误认成功报告，保留匹配旧程序和摘要。
- [ ] 在备份副本执行完整迁移和二次启动验证，正式升级重新核对输入状态并取得写锁；无法停写/被占用/未知后台冲突拒绝。恢复命令/手册可按备份还原，不在已开放新写入后自动回滚丢数据。
- [ ] 仅用临时目录测试输入缺失、活动写锁、WAL、备份失败、漂移、dry-run失败、事务回滚和恢复；不接触真实存档。审查通过后交主代理末尾执行。

## 任务5：后台界面八品质与空资料

文件：`admin/src/types.ts/validation.ts/api.ts/components/PlayerEditor.vue/views/PlayersPage.vue`及相关测试，不动阵型管理。

- [ ] 类型和表单支持八品质、显式排序，等级可空，无技能可空及联动门槛null；数字1～9与null区别明确，不用默认+7填空。
- [ ] 列表统一显示926+扩展目录，原源ID仅只读身份字段而非来源分组；未知等级显示未提供，技能显示未实现或已实现状态，不把全部设置reference_only。
- [ ] 修改已绑定可执行技能身份时正确拒绝并提示；编辑/删除持久不复活，前端不误提交只读source/状态字段。
- [ ] 运行npm测试/类型检查/构建，保留已有大字号、阵型模板与权限测试；规格/质量双审。

## 任务6：Godot单图鉴与所有球员入口同源

文件：`client/album.gd/roster.gd/portrait_catalog.gd/web_player_card.gd/player_hover.gd/lineup.gd/card_window.gd/bag.gd/lab.gd/skill_preview.gd/main.gd`按需；删除或停用`web_album.gd/web_catalog.gd`的独立目录路径并更新专项，不留来源切换入口。

- [ ] 先测试只有一套图鉴、来源切换不存在、team926目录直接参与收集/8品质筛选/78页；所有卡、阵容、hover同版评分技能生日一致，后台更新后同步反映，不被本地JSON覆写。
- [ ] 保留当前收藏册风格和原卡固定像素模板；统一profile决定头像和正文，本地只按白名单资源键加载图。默认脸正常显示，未知等级和无技能不会视为缺资料。
- [ ] 所有原R.QUALITY/COLORS数组索引与排序适配Blue/Supreme，背包筛选、强化、佩戴仍按精确数值version_id；无source字符串型运行时版本。
- [ ] 原105/301预览入口依preview能力保留，201不冒用重甲；`skill_status`明确但不分网页/系统球员。详情完整文字、鼠标悬浮避边、原节点返回、音乐持续均通过。
- [ ] 更新原离线测试中“两个目录”“9/24”“普通回退头像”“LV30”等过时假设，保留动作、玩法资产和交互覆盖；Godot import与专项全部通过，双审。

## 任务7：统一端到端验收、构建与真实升级

文件：`client/tests/flow.gd/preview_live.gd/hover_live.gd`和新增统一迁移联调、`server/cmd/football/client_test.go`及README/验收记录。旧web-album专项改为统一目录验收，不保留双体系期望。

- [ ] 五场景或更少重组场景必须保留原注册/资产/强化/装备/阵容/比赛/105301预览/所有hover覆盖，再加入旧库升级后真实926目录、八品质、持有计数、后台修改→客户端同步。
- [ ] Go全量/vet，Python导入+绑定测试，后台测试/build，Godot目录/悬浮/预览/动作/串行音乐和门将图形回归。独立终审无必修项。
- [ ] 实际打开单图鉴/持有卡/阵容统一资料实绘截图；确认没有来源切换、不再显示仅参考不计收集，正常收集分母926或合法扩展数。
- [ ] 重建服务端exe和后台dist，先在临时库验证启动器；只读检查服务进程与8080，存在玩家服务则请用户关闭，绝不擅自杀进程。
- [ ] 无服务后对真实库按授权清单预检→一致备份及旧exe备份→副本dry-run→正式迁移，遇未批准后台改动停止。验证仅目录资料/必要schema变化，资产/日志和原数量保持；完成后交付备份路径与可恢复说明，不打印密码/会话信息。

## 环境与验证命令

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
$g="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
go -C server test -count=1 ./internal/cards ./internal/game ./internal/api
go -C server vet ./...
python -B -m unittest discover -s tools -p 'test_*catalog*.py'
& $g --headless --path client --import --quiet
```

图形全流程用`GODOT_BIN=$g`和已有`docs`目录的`CLUB_SHOTS`，测试框架随机非8080端口和独立临时SQLite。真实升级绝不通过运行测试框架完成。
