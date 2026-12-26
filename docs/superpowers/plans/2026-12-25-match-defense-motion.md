# 《绿茵传奇》第一阶段实施计划：防守分工与技能演出

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：**从真实运动战的防守决策到原样重播，允许追加动作和技能外观而不改变判定。依据[已确认的设计](../specs/2026-12-25-match-defense-motion-design.md)。

**架构：**模拟版本属于私有开赛快照；`events` 等主记录表示比赛事实；`motion` 只补足动作时序。客户端按战报时间采样，目录选择动作，效果独立叠加。先完成双端兼容，再接新模型，最后才允许新比赛选它。

**技术栈：**Go 1.26.6、Godot 4.5.1、JSON、隔离 SQLite、Windows PowerShell 5.1。

---

## 分批交付图

这是阶段总控表。每个独立交付单元各写可执行子计划，完成测试和两轮审查再标记。第 1 批见[战报契约实施计划](2026-12-25-match-defense-contract.md)。后续批次在上一批接口验收后按实际签名展开，禁止一次替换整套正式比赛或把网页脚本搬入模拟器。

|顺序|新文件与既有接点|可独立验证的结果与放行条件|
|---|---|---|
|1 战报契约|`server/internal/match/motion.go`、`match.go`；`server/internal/game/fixture_snapshot.go`；`client/defense_track.gd`|缺省字段与旧版一致；未支持的模拟版本拒绝；一份共用 JSON 在 Go 和 Godot 验证。无真实比赛切换。|
|2 选择与移动|`server/internal/match/defense_roles.go`、`defense_move.go`、`defense_roles_test.go`；`simulation.go` 的 `step`、`ball.go` 的 `send/take`、`restarts.go` 的 `stop`|仅显式测试开关启用。步进前快照，先防危险空当，最多各一人压迫、截线、补位；角色独占，必要时回追；600 毫秒保持、200 毫秒优势，失效中断；每次更新目标不重抽技能。按 60×40 米和有效速度、转向、加减速验证距离上限。固定局面分别只变侵略性、抢断、意识或速度；交叉换边、错判、减员、消极无任务、停球、急转、补射独测。|
|3 真实动作记录|`server/internal/match/defense_trace.go`、`defense_trace_test.go`；`defense.go`、`ball.go`、`simulation.go`、`clock.go`、`balance_test.go`|只从真实移动和尝试采样，不经 `record`。按时间合并同人同职责、删除可还原的路径点，先减次要路径再减整段。开关记录后除 `Motion` 外逐字节相同。保留 1.45 米、1800 毫秒、2.4 米、1.15 米、60 毫秒、每人每脚至多一次及 `safe/skip/holder/lane/offball`、越位、组织、助攻、控制、补射原判定。不得把封堵 `block` 当作夺球或把静止当作尝试。|
|4 采样与原创画面|`client/defense_track.gd`、`match_actions.gd`、`match_camera.gd`、`match_art.gd`、`tests/defense_motion.gd`；`practice.gd`、`match_motion.gd`、`pitch.gd`、`runner.gd`|`Practice.render` 校验后建索引，按 `update_frame` 的同一时钟采样。保留旧秒/毫秒时序和主事件坐标；段内分轴限幅插值、按行程步频、全身变向收步。用原创球场和人物，基础带球出球及门将姿态可看整场；脚、手、球、地影和镜头同源。1× 关闭标识仍看清谁去抢、谁补位。|
|5 技能与扩展|`client/match_actions.gd`、`match_fx_layers.gd`、`tests/defense_skill.gd`；`skill_fx.gd`、`pitch.gd`、`match_status.gd`|本地目录按动作条件与合法技能标识匹配，校验重名、触点、时序、循环回退；无专属资源退回同类通用动作。每人一套主姿势，另分接触点、球迹、施术者和受益者层。以红黑之魂验证直接成功、普通成功、扑空、保护、锁定、突破前技能与羁绊同刻、抢断后判罚。接触前后各 1 毫秒、倒带和失效边界逐项测。另加一种断球变体和一套替换特效，不改判定、主循环或战报。|
|6 联调与启用边界|`server/internal/game/fixture_snapshot.go`、`album_effects.go`、`practice.go`、`tactics_test.go`、`league_run_test.go`、`nation_match.go`；`client/tests/attributes_live.gd`、`friendly_live.gd`、`preview_live.gd`；`server/cmd/football/client_test.go`|先在隔离练习使用新模型并实机验收，再接新冻结的友谊赛、玩家挑战、联赛和国家挑战。将第 1 批“拒绝 1”改为“仅毫秒规则显式 1 走新引擎”，未知仍拒绝；缺省/0 保留原引擎，旧赛程不补字段。历史记录、固定演练、图鉴预览读取原结果。保留私有参数清理、幂等、跳过、奖励、体能及草稿保护。不得部署。|

## 共用检查点

- [x] 第 1 批：执行[战报契约计划及验收](2026-12-25-match-defense-contract.md)，保留开发前种子 12 与旧战报基线。验收仅限兼容边界，未启用新算法。
- [x] 第 2 批：[防守选择与移动计划及验收](2026-12-25-match-defense-roles.md)。新旧模型共用 `balance_test.go` 的统计和阈值，各完成同强及双向强弱 30 个配对种子。独立审查修正后通过，仅包内隔离模拟可用，战报尚无动作轨道。
- [x] 第 3 批：[真实动作记录及验收](2026-12-25-match-defense-trace.md)。四类固定片段压迫、斜插、未及、补位完整保留。新模型 90 场与关闭记录逐一对比，主战报字节一致，关键段 22431/22431，最大 591420 字节，Godot 真实战报解析通过。以下新旧配对命令两项均已执行且 PASS：

```powershell
$env:Path="$(Get-Location)\tools\go\bin;$env:Path"
go -C server test -count=1 -v -timeout 10m ./internal/match -run '^(TestAttributeBalance|TestDefenseBalance)$' -args -balance-seeds=30
```

- [x] 第 4 批：[采样、原创画面及隔离窗口](2026-12-25-match-defense-playback.md)。`PASS: 防守动作`、`PASS: 海风球场窗口`。双击 `海风球场.cmd` 或看[窗口录像](../../seabreeze-defense.mp4)。本地窗口及两轮审查完成，用户视觉确认另列，正式赛事未切换。
- [ ] 第 5 批：`client/tests/defense_motion.gd`、`defense_skill.gd` 分别输出 `PASS: 防守动作`、`PASS: 防守技能`，未命中标记、脚本报错、资源泄漏增加均不放行。实际窗口测试（非无头）1152×648 视角，0.5/1/2/4 倍，暂停与重播，记录帧耗时；后续实机验收以用户观看为准，网页帧率不能替代。

```powershell
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS=$null; $env:CLUB_WIDE_SHOTS=$null
foreach($scene in 'defense_motion','defense_skill'){ & $env:GODOT_BIN --audio-driver Dummy --path client --resolution 1152x648 --script "res://tests/$scene.gd"; if($LASTEXITCODE){exit $LASTEXITCODE} }
```

- [ ] 第 6 批：临时 SQLite 和随机回环端口，不用 8080/18080，不连接远程服务。要求真实 `TestGodotAttributes`、`TestGodotFlow/preview`、`TestGodotFlow/friendly` 运行且不是 SKIP；最后跑全部包和静态检查。工作区无 Git，不初始化、不提交；只改任务内文件，变更前复核并行修改。

```powershell
$env:Path="$(Get-Location)\tools\go\bin;$env:Path"; $env:GIN_MODE='release'
$env:GODOT_BIN="$env:TEMP\opencode\football-godot\Godot_v4.5.1-stable_win64_console.exe"
$env:CLUB_SHOTS=$null; $env:CLUB_WIDE_SHOTS=$null
go -C server test -count=1 -timeout 12m ./internal/match ./internal/game ./internal/api; if($LASTEXITCODE){exit $LASTEXITCODE}
go -C server test -v -count=1 -timeout 12m ./cmd/football -run '^(TestGodotAttributes|TestGodotFlow)$/^(attributes|preview|friendly)$'; if($LASTEXITCODE){exit $LASTEXITCODE}
go -C server test -count=1 -timeout 18m ./...; if($LASTEXITCODE){exit $LASTEXITCODE}; go -C server vet ./...
```
> 顺序调整：第五批专属技能（含红黑之魂）延期，先按 [正式接入计划](2026-12-25-match-defense-rollout.md) 执行第六批的四类正式新赛切换。
