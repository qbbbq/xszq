# 世界冠军梅西与 +9 验收卡实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 本机演示账号 whysss 每个已完成版本获得一张 +9 卡，能从背包和图鉴反复预览蓝白加冕与红黑之魂。

**架构：** 沿用 Go 确定性模拟器和 Godot 战报播放，增加独立版本 #105 及新的射偏结果，不改旧版本随机序列。登录事务发卡记录独立于可消耗卡片；客户端仅发起固定演练请求，不决定属性或奖励。

**技术栈：** Go、GORM、SQLite、Gin、Godot 4.5.1 / GDScript。非 Git 目录，不创建仓库、不提交；测试临时数据库和随机端口，不改玩家存档、不连接 MySQL。

## 文件职责与接口约定

- `server/internal/match/crown.go`、`crown_test.go`：蓝白加冕两段射门与随机边界测试；只对 `SkillRule.ID == "blue_white_crown"` 生效。
- `server/internal/match/match.go`：`SkillRule.OnTargetBonus int json:"on_target_bonus,omitempty"`、`GoalBonus int json:"goal_bonus,omitempty"`，在 `shoot()` 入口分流；`record()` 将 miss 作为控球中断。
- `server/internal/game/preview_grants.go`、`preview_grants_test.go`：演示清单 `[105,301]`、账号/版本唯一登记和 +9 卡事务；`account.go` 登录密码核验之后调用，`models.go` 迁移登记表和 SQLite 目录 #105。
- `server/internal/game/stats.go`：#105 版本资料与专属规则；`practice.go` 新增 `CrownDrill() match.Report`，服务端搜索并固定能展示技能与射偏的种子，不能在客户端伪造战报。
- `server/internal/api/api.go`：鉴权 `POST /v1/crown-drill`，只接受 `{}`，与旧演练接口一致。
- `client/skill_fx.gd`：专属规则校验、共享说明、原创蓝白光环与球迹；`match_motion.gd`：miss 球路与 goal_kick 重启。
- `client/practice.gd`：认可 miss、goal_kick，专属预览完整性校验、从第一次准备阶段开始及随时重播。
- `client/skill_preview.gd`：背包入口资料弹窗与训练请求；`main.gd` 提供 `start_card_preview(version_id:int,source:Control)`，仅认可 105/301，隐藏并恢复原弹窗/背包，不重建状态。
- `client/bag.gd`、`album.gd`：可预览版本的入口、长名字适配。普通卡不出现无效预览入口。
- `client/tests/motion.gd`、`preview.gd`：离线规则和动作测试；`flow.gd`、`server/cmd/football/client_test.go`：临时 whysss 账号联网发卡与背包演出联调。

### 任务 1：专属射门内核（先测试）

- [x] 新建 `crown_test.go`，用同包 game 与可重复 PCG 种子驱动 `shoot()`，先验证尚无能力导致失败。用穷举种子命中射偏、扑救、进球边界，不使用统计近似替代概率边界；验证 inactive、冷却、stun/down 不发动。
- [x] 在 `SkillRule` 增加上述两个可省略整数字段。专属函数基础射正率 80，加成时 95；射正后基于旧公式限制在 5～85，再加 13，上限 100。`Bonus=0`、`Cooldown=300`；+4% 全队进攻 900 秒通过 EffectSet，以出脚时登记，在本次结果概率计算后，不反向影响本次结果。

```go
if g.Players[g.owner].SkillRule.ID == "blue_white_crown" {
    return g.shootCrown()
}
```

- [x] 射偏仍先记录 shot（球路中点），4 秒后记录 miss（边线外球门宽度，坐标保持在 0～1000、0～600 内），再 2 秒记录 goal_kick（对方门将持球）。不记 save，不发动门将技能，miss 清理控球效果。进球与扑救沿用旧事件。
- [x] Run `go -C server test -count=1 ./internal/match`，确认新测试和 `TestLegacyReplayDigest` PASS。验证射门数 = 进球 + 对方扑救 + 射偏、左右镜像、状态刷新和到期。只动 match 包。

### 任务 2：目录、事务发卡、演练接口（先测试）

- [x] 在 `preview_grants_test.go` 加测试：临时 whysss、其他用户名、错误密码、反复和并发登录、清空获赠卡后重登、强制写卡失败后回滚重试、demo=false 不发卡。首次只新增 #105 与 #301 各一张 +9，未锁定未佩戴，金币装备不变。先运行测试见红。
- [x] 用 `gamePreviewGrant` 记录 `OwnerID,VersionID` 联合唯一。仅 SQLite 且 demo 且密码验证后的真实账号名精确匹配 whysss 调用。事务中 `clause.OnConflict{DoNothing:true}` 插入登记，RowsAffected=1 才写卡；登记和卡片必须一起提交。登录失败不创建会话。不要手工修改玩家 SQLite。

```go
card := gameCard{OwnerID: owner, VersionID: version, Level: 9}
```

- [x] SQLite 种子新增 `gameVersion{105,10,"world-champion",cards.Red,"梅西（世界冠军）","FW"}`。资料 `{113,30,"阿根廷","世界冠军",[5]int{165,67,123,132,37},"蓝白加冕",9}`；身份 10、旧四版不变。专属 ID/effect 均 blue_white_crown，Trigger shot、Dedicated true、Bonus 0、OnTargetBonus 15、GoalBonus 13、Cooldown 300、Effects 己方全队 Stat0 +4/900 秒。
- [x] `CrownDrill()` 使用通用红/蓝训练队，红队 7 号使用 #105 五维、技能已激活；其他人不冒充球星。固定种子保证可见技能与 miss，Rules 明确基础 80%、百分点和 300 秒为试用参数。添加 `/crown-drill` 的鉴权、{} 请求、未知/null/附加字段拒绝、资产完全不变测试。
- [x] 修改受目录数量影响的服务端断言：24 版，旧迁移断言用基准数量差而非掩盖新增内容。Run `go -C server test -count=1 ./internal/game ./internal/api`，新旧测试 PASS。只动 game、api 包。

### 任务 3：客户端预览和原创效果（先测试）

- [x] 在 `client/tests/preview.gd` 建立离线 fixture：合法规则、错误参数、缺失状态、miss/goal_kick 回放不抱球不倒飞；先运行出现失败。用 flow 的临时服务完成后续真实战报测试，不在本地 8080 测试。
- [x] 新增 `skill_preview.gd`，展示基础属性、+9 门槛和完整说明；可见「播放技能」「关闭预览」。用 main 新函数请求对应固定演练（105:crown-drill，301:red-black-drill），校验完整战报和实际目标技能，失败保持原页面提示。点击播放隐藏 source，退出恢复同一节点；登录失效退回登录。
- [x] Practice 添加 `preview_version`、`preview_start`、返回回调和按钮标题。预览初始时间定位首个专属事件的前一个事件与目标事件之间 `CHARGE_START` 之前；拦截定位实际事件之前。预览底栏提供暂停、倍速、随时「重播技能」和「返回背包/返回图鉴」，非预览保留旧交互。
- [x] SkillFx 对 blue_white_crown 校验两个概率字段、唯一团队效果和时长。蓝白暗场、双环、加冕尖角/星点、射门轨迹不冒充原版素材；全队增益仅按 report.statuses 显示。Motion 接入 miss 飞行与 goal_kick 重启，不能将 miss 画成门将抱球。球权、状态和解说随同一个时钟。
- [x] 背包仅 #105/301 显示技能预览，+9 无需玩家本体也可打开。图鉴 #105 详情增加同样入口；#301 原入口继续工作。列表长名使用缩小字体或换行、不溢出；不替换其他球星头像。
- [x] Run Godot headless import、`tests/preview.gd`、`tests/motion.gd`、`tests/flow.gd`，PASS 且无 ERROR；专属测试中声明全部常量、函数，不留伪实现。

### 任务 4：隔离联调、审查和交付

- [x] 在 `flow.gd` 和 `client_test.go` 增加目标账号场景：临时服务器首次注册 whysss 并登录，确认各一张 +9，背包两张均可开预览，截图记录蓄力、球路、全队进攻、马尔蒂尼；返回保留查询与所选卡。再次登录数量不变。不能注册或登录真实玩家数据库。
- [x] 更新图鉴排序为 `[104,105,101,102,...]`，普通当前收集 9/24、A 版 13/24，梅西 2/5；whysss 则在原数目上增加两版本。保留旧版数据精确断言。
- [x] 先作独立规格审查，修复再作代码质量审查。Run `go -C server test -count=1 -cover ./...`、`go -C server vet ./...`、Godot motion/music/preview/flow，图形 `TestGodotFlow` 保存 docs 截图并实际查看。每条命令验证退出码与 ERROR 输出。
- [x] 更新 client/README.md、server/README.md、本计划完成记录。确认 football 进程未占用后再构建 `go -C server build -o football.exe ./cmd/football`；不能结束玩家进程。8080 空闲才做启动器 --check；若占用则报告需要关闭旧服务重启，不谎称发卡已到账。

## 环境命令

PowerShell 5.1：`$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"`，Godot `$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe`。生成文件前验证目标父目录。测试运行 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 使用 GODOT_BIN；截图使用 CLUB_SHOTS=项目 docs。禁止使用手工 --live 直连 8080。

## 完成记录（2026-12-18）

- 各实现任务均先运行失败测试再实现；内核、服务端、客户端规格及质量审查已分别通过。审查补齐重复/重叠状态、多余状态、完整射门结果链、逐次技能名校验、八字名称测宽及全队蓝白光环。
- `go -C server test -count=1 -cover ./...` 通过：cmd 31.0%、api 90.7%、cards 100.0%、game 85.0%、match 99.6%。`gofmt -l server/internal server/cmd`、`go -C server vet ./...` 无诊断。
- 主代理重新运行图形 `TestGodotFlow`，normal、lineup-a、preview 三组均通过，总耗时 53.978 秒，输出无 ERROR。临时 whysss 为 A 版账号，数据库完整快照只增加两张 +9 卡、两条登记；旧佩戴、装备、钱包、球员与 101/102 卡不变。
- Godot import、离线 preview/motion/flow 通过；图形 keeper_render 左右门将方向及手套接触通过。音乐初次与另一图形联调并行时出现一次「0.25 秒内播放未推进」，改为独立运行通过，并再次串行连续三次通过；没有放宽断言或修改音乐实现。根因未作确定结论，音频计时专项保持串行执行。
- 额外极短 `--headless --quit-after 3` 曾出现一次退出时 MP3 资源仍在使用的提示；随后同命令附加 verbose 未复现。使用主动释放 UI 并等待混音线程的专项及真实联调均正常。此诊断不等同于正式游戏播放失败，保留观察，不为本任务修改音乐生命周期。
- 已重建 `server/football.exe`。确认无原服务、8080 空闲后，`启动游戏.cmd --check` 使用临时工作目录通过，退出后无 football 进程或 8080 监听残留。未读取或写入玩家 `server/football-demo.db`；实际卡片由玩家下次启动新版服务并成功登录后发放。
- 真实图形截图共八张：`docs/club-preview-bag.png`、`club-preview-messi.png`、`club-crown-charge.png`、`club-crown-flight.png`、`club-crown-status.png`、`club-crown-miss.png`、`club-preview-maldini.png`、`club-preview-red-black.png`，已查看资料、蓄力、全队增益、射偏及红黑效果。
- 头像仍为既有占位，演出为原创通用角色特效；本任务未下载网页头像或原版动画，不宣称原版素材复现。
