# 网页全量球员资料实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development。步骤使用复选框追踪；本项目无Git，不初始化仓库、提交或创建worktree。

**目标：** 将网页全部926版真实资料和原头像接入现有游戏图鉴，保留网页八品质、版本技能说明与原样卡面，不覆盖当前游戏资产或后台数据。

**架构：** 离线工具交叉校验三份资料和340张PNG，生成只读JSON；`web_catalog.gd`提供严格来源命名空间的版本/资料/头像适配。现有图鉴切换网页全量集合，共用原样渲染器和真实悬浮生命周期；不向服务器注册926个可用游戏版本，不改发卡白名单。

**技术栈：** Python/Pillow、Godot 4.5.1/GDScript、Go临时SQLite隔离联调。

## 边界

- 规格：`docs/superpowers/specs/2026-12-18-full-web-player-reference-design.md`。用户已明确直接用网页资料，不再询问是否全量。
- 不读写`server/football-demo.db`，不访问账号、远程MySQL或网页，不终止玩家进程。不改已有归档、当前目录资料、赠卡、实战技能及服务端二进制。
- 无来源的等级显示未提供；技能参考和实战状态分开；默认头像按实际网页结果，八品质不压缩为六品质。

## 任务1：全量离线标准化与安全导入

文件：新增`tools/import_web_players.py`、`tools/test_import_web_players.py`；生成`client/assets/web_players.json`与`client/assets/portraits/`中的原字节PNG。旧`tools/import_portraits.py`不改。

数据协议固定为：

```python
{
    "schema_version": 1,
    "source": "web171",
    "records": [{
        "source_id": "源id", "name": "完整版本名", "rarity": "legend",
        "position": "MF", "rating": 97, "country": "乌拉圭", "club": "传奇巨星",
        "base_stats": [95, 81, 130, 106, 27],
        "birthday": "1961.11.12", "birthday_note": "", "bio": "源简介",
        "portrait_file": "已验证文件名.png", "portrait_default": False,
        "skill": "穿刺之箭", "skill_level": 9,
        "skill_description": "该版本原图鉴提示，或该卡resolved.summary",
        "atlas": {"tab": "传奇", "page": 21, "slot": 7, "info": "中场 97"},
        "raw": {}, "portrait_raw": {}
    }],
    "definitions": [], "youth_ranges": {}, "audit": {}
}
```

- [x] 先写临时目录测试：实际源构建926版、820/106、八品质分布、475默认、6条技能差异；异常ID/重名/跨源错配/图鉴坐标错误/缺字段必须失败。无技能340版门槛null，15个疑似日期和76个青训日期标记。
- [x] 运行`python -m unittest discover -s tools -p test_import_web_players.py`，确认因缺少有效全量功能失败，而非语法或导入路径错误。
- [x] 实现`build_catalog(catalog_path, tips_path, portrait_source)`、`import_catalog(..., output_json, output_portraits)`。校验全部源与输出目标后再排他创建；已存在相同内容不改，不同内容拒绝；拒绝符号链接路径越界和将输出放入源归档。摘要允许不同文件同内容。
- [x] 输出确定性JSON与全部340头像，`audit`记录三个输入JSON/manifest摘要、数量、技能解析差异和规范版本。保留完整raw，不按技能名统一覆盖6条差异。
- [x] 正式导入前使用`Test-Path -LiteralPath 'client/assets'`验证父目录；运行`python tools/import_web_players.py`两次，两次数量一致、第二次不改变字节。原三图重复目标应自然幂等。
- [x] 规格审查与独立质量审查通过后进入集成。

## 任务2：只读目录适配及原样渲染兼容

文件：新增`client/web_catalog.gd`、`client/tests/web_catalog.gd`；修改`portrait_catalog.gd`、`web_player_card.gd`、`player_hover.gd`。不改ui的原A版回退。

目录继承`RefCounted`，`SOURCE="web171"`；`RARITIES=["supreme","legend","moment","veteran","star","purple","blue","green"]`。公开静态接口：

| 接口 | 返回约定 |
|---|---|
| `versions() -> Array` | 全部926个小版本字典的深副本 |
| `is_web(version:Dictionary) -> bool` | 检查来源、字符串ID及source_id一致且命中缓存 |
| `profile_for(version:Dictionary) -> Dictionary` | 独立网页参考profile，无level/skill_rule |
| `display_for(version:Dictionary) -> Dictionary` | 只读头像路径、生日、简介、来源及日期标记 |
| `record_for(source_id:String) -> Dictionary` | 单条完整归档记录深副本，未知ID返回空字典 |

只懒加载一次JSON。版本字典字段为`source="web171"/id=源字符串/source_id/name/source_quality/position/code="web171"`。不接受数值105或伪造source_id命中。

profile包含`reference_only=true/rating/country/club/base_stats/skill/skill_level/reference_description/birthday_note`；无`level`值，不生成skill_rule。display包含`texture=res://assets/portraits/<file>/birthday/bio/source`。

- [x] 测试先断言926记录、八品质、普通梅西与世界冠军不同源ID/头像、字符串"105"不冒充当前105、默认脸按原结果、无技能与生日标记、外部修改不污染缓存，运行有效红灯。
- [x] 实现单次读取缓存和上述接口。只复制UI需要的小字典，不在每次悬浮深复制全量raw。
- [x] 原渲染器根据严格网页来源选八品质原PNG、来源头像与原文；当前数值ID路径完全保留。技能框网页分支只展示该卡原说明和“网页技能资料，未接入当前实战”，无技能明确显示。hover调用网页profile，底部显示“等级：网页未提供”及日期质量标记，避免int(id)导致串版。
- [x] Godot导入后执行`tests/web_catalog.gd`以及原`portraits.gd/hover.gd/preview.gd`；原固定像素坐标、字模、A版和105/301规则不得削减。
- [x] 规格审查、质量审查和修复复核。

## 任务3：游戏内全量图鉴与真实鼠标专项

文件：新增`client/web_album.gd`、`client/tests/web_album.gd`；修改`client/album.gd`添加明显的“网页球员 926”入口及返回状态。全量页面独立聚焦，不把原图鉴扩张成多来源条件巨文件；实施期间其他会话更新的收藏册视觉样式予以保留。

- [x] 先写真实输入专项：从原图鉴按钮打开全量，检查926/78页、八品质、四位置、名称组合过滤、106图鉴外标记、详情返回原页原过滤、默认头像，移入触发原hover，不直接调用_build冒充悬浮。
- [x] `web_album.gd`继承现有画板并复用原卡渲染，12张/页。列表顶部“网页球员 926”，详情“网页球员资料”，显示资料数量而非收集进度，不伪造持有、LV、装备/发卡/演练操作。进入时隐藏原图鉴同一节点，返回恢复该节点而非重建，不改变原收集统计。
- [x] 详情显示完整名和源ID、原八品质、来源评分、参考五维、生日原值及标记、完整简介与技能原说明；使用滚动区保证长文本可读。卡面按原坐标裁剪，完整文本在详情业务区展示，不重新设计卡面。
- [x] 横屏/720×1280、模态关闭、搜索清理、滚轮、返回、音乐同一播放器等测试通过；截图等待`RenderingServer.frame_post_draw`。
- [x] 独立规格、质量审查和修复复核。

## 任务4：真实服务隔离验收与交付

文件：新增`client/tests/web_album_live.gd`；修改`server/cmd/football/client_test.go`新增独立`web-album`子场景，不删原normal/lineup-a/preview/hover；更新`client/README.md`及本计划记录。

- [x] 真实临时A版账号/随机非8080端口登录，通过实际入口浏览全量926版、搜索切品质、原图鉴外与长技能、全量hover、返回原游戏图鉴及真实105/301资料。Go侧只允许必要登录/快照请求，比较完整资产与赠卡登记无变化。
- [x] 使用`GODOT_BIN`和`CLUB_SHOTS=$pwd\docs`运行`go -C server test -count=1 -run TestGodotFlow -v ./cmd/football`，保留原四场景覆盖。截图`club-web-album.png`、`club-web-player.png`、`club-web-hover.png`，必须在真实Go快照上下文绘制网页归档资料，不以网页截图代替。
- [x] Python全量与旧三图测试、Godot全量目录/页面和原头像/悬浮/预览/动作、Go全量/vet、串行音乐及门将图形回归。完整审查无必修项再完成。
- [x] 实际打开交付截图；记录926、820/106、八品质和默认脸事实，明确资料接入不等于926版可招募或技能全实现，不改服务端exe，不声称操作真实whysss。

## 验证命令环境

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
$g="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
& $g --headless --path client --import --quiet
& $g --headless --max-fps 60 --path client --script res://tests/web_catalog.gd
& $g --headless --max-fps 60 --path client --script res://tests/web_album.gd
```

无Git提交步骤。实现按任务逐项验收，不为达到数量跳过错误源记录。

## 最终验收记录（2026-12-18）

### 数据与导入

- 已生成`client/assets/web_players.json`，2,518,049字节，SHA-256为`9075b6ca401d2b288aa75b7c0e44f9084c8321e1c59d2ee7f2dccca199f30aff`。独立终审只读重建结果与随包文件逐字节一致。
- 926版包含原图鉴820和额外106，保留源ID与版本名不同的78项；八品质数量为至尊30、传奇307、时刻99、元老78、球星86、优秀86、不错110、绿色130。保留506条独立技能定义与32条青训模板。
- 340张原PNG已完整验证并导入，其中337张新增，原三图字节和mtime不变；340文件仅339种摘要，两个同内容文件名均保留。475版本实际默认脸、451版本非默认，未用声明图片覆盖网页实际默认结果。
- 586版有技能、340版无技能门槛为null；原图鉴提示优先、按卡解析兜底，6项按卡解析与独立定义差异保存而不覆盖。15个疑似占位日期与76个青训日期原值保留并标记；不编造基础等级。
- 正式导入两次幂等，后续修正工具仅影响诊断和失败清理，不改变payload。源归档及全部生产文件经实现者与独立审查交叉验证。

### 红绿测试与审查修正

- 新工具测试从有效占位断言红灯进入实现；新目录适配和图鉴专项均先证明旧功能缺失，非语法/加载错误。任务4先实际失败再接入完整流程。
- 导入规格审查发现逐记录错误未携带源ID，已补诊断断言红灯并修复；跨源差异明确missing_ids/extra_ids，逐记录错误附源ID与字段路径，复审PASS。
- 导入质量审查发现回滚close二次失败会中断清理，已用多次close/unlink故障注入先红后绿，逐资源独立清理且保留inode/符号链接防误删检查，统一报告ValueError，复审PASS。
- 真实联调审查要求在同进程网页浏览后重验当前#105/#301，已保留#101并追加列表hover、详情和详情头像hover；临时注入网页生日和技能文案均被断言抓获，移除注入后通过，复审PASS。
- 四个任务均经独立规格、质量双审；整体终审PASS，无必修项。`web_album.gd`一次读取目录私有缓存投影atlas标记为已知非阻断封装建议，未为可选建议扩大改动。

### 主代理最终验证

- `python -B -m unittest discover -s tools -p 'test_import*.py'`：47/47通过，43.976秒，其中旧三图14项保留。
- 图形完整`go -C server test -count=1 -run TestGodotFlow -v ./cmd/football`：normal、lineup-a、preview、hover、web-album五场景全部PASS，156.48秒。使用各自临时SQLite及随机非8080端口，截图输出项目docs。
- 新场景实际仅`POST /v1/login:2`、`GET /v1/team:10`；完整snapshot保持16cards/11players/24versions，完整grants保持105/301两条。无资产、演练或全量目录服务请求；926条来自随包本地网页归档，Go仅提供真实账号与当前目录上下文。
- 独立质量审查另跑新场景headless32.66秒PASS，使用隔离用户数据目录；原四场景覆盖和请求计数未削减。离线专项逐页检查全部926唯一版本、78页末页2张、恰好106图鉴外标记，真实联调抽查品质/位置/源ID组合与返回，不冒称live逐页遍历。
- `go -C server test -count=1 -cover ./...`和`go -C server vet ./...`通过。`gofmt -l`另报其他会话改动的`server/internal/api/admin.go`及`server/internal/game/models.go`，本轮不擅自格式化，不声称全仓gofmt无输出。
- Godot资源导入与`web_catalog/web_album/portraits/hover/preview/motion/flow/music`串行专项全部PASS，无ERROR；音乐限帧60，不并行争抢设备。双侧门将图形像素检查PASS。

### 交付与边界

- 主代理与终审均实际打开`docs/club-web-album.png`、`club-web-player.png`、`club-web-hover.png`，检查原脸、八品质、源ID、113评分、日期质量标记与原技能文本。均为临时Go登录上下文的Godot实绘，不是网页截图或离线fixture。
- 操作路径：启动游戏→登录→主城/阵容球员册→头部“网页球员 926”。列表每页12，详情两侧可滚动，返回保持同节点、搜索、品质、位置及页码，原游戏收集进度和音乐播放器不变。
- 说明已更新`client/README.md`。不改当前游戏目录/后台数据，不操作真实`server/football-demo.db`或真实whysss；没有新增926个可招募版本，也没有实现其全部技能或批量发卡。未访问源站重新取证、未连接远程MySQL、未导出Android APK；本轮无需重建`server/football.exe`。
