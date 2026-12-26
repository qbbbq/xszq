# 七人球队与三项赛事实施计划：依赖路线与第一批计算内核

> **执行要求：** 使用 `subagent-driven-development` 或 `executing-plans` 逐项执行，用复选框记录进度。

**目标：** 让后台预览和对局准备使用同一个计算函数，支持同一队七名球员各自的实际五维，双方规则同时生效。

**架构：** Go 的 game 层以稳定槽位编号关联属性，使用已有规则与预览结构记录计算明细。match 层只接收结算后的属性，不查询数据库；预览不调用模拟器。第一批仅交付可测试的内核，不向旧固定阵型入口强行传入新阵容。

**技术栈：** Go、GORM、SQLite，后续接入 Vue、Vitest、Godot。

---

设计依据：`docs/superpowers/specs/2026-12-21-teams-and-competitions-design.md`。此目录不是 Git 仓库，不初始化 Git，不提交。以下阶段分开做详细实施计划，避免不同子系统同时改写存档模型。阶段之间以测试通过为交接条件，不要求重新决定业务规则。

## 交付路线与验收边界

|批次|依赖与文件边界|交接条件|
|---|---|---|
|1A 规则计算（本文详细计划）|`server/internal/game/formation_preview.go`、新增 `formation_match.go` 和 `formation_match_test.go`|七人独立五维、乱序槽位、双向克制、百分比上限、预览一致及输入不变|
|1B 预设初始化|`server/internal/game/formation_layout.go`、`formation_store.go`、新增 `formation_defaults.go` 与 `formation_defaults_test.go`|八个稳定预设键映射，按规格第 1 节逐条核对，旧库歧义跳过并报告；事务失败回滚、双启动防重、人工规则不覆盖|
|1C 站位和对局快照|基于 1A，`server/internal/game/practice.go`、新增 `fixture_snapshot.go`，`server/internal/match/match.go`、`client/practice.gd`|双方独立阵型、镜像、无前锋阵容、技能及旧回放；隔离对局从实际属性到战报完整贯通，重试不重新取数|
|2A 账号和球队领域|`server/internal/game/models.go`、新增 `team_lineup.go`、`bot_team.go`，普通注册和登录入口|已有账号默认真人；电脑禁止登录；七人归属、球员身份去重、位置交集、评分总和和修订号统一校验|
|2B 一键生成和后台|基于 2A 和 1B，新增 `server/internal/game/bot_generator.go`、`server/internal/api/admin_teams.go`、`admin/src/views/TeamsPage.vue`，修改 `admin/src/App.vue`|固定或区间、六风格、精确优先、单队及批量直接保存、预览重抽和失效、逐项失败防重；真实玩家及参赛记录保护|
|3 真实玩家布阵|复用 2A，新增 `server/internal/api/lineup.go`、`client/lineup.gd`，联动现有首发写入口|七槽最大权匹配、手动替换、可用模板预览、并发保存、原阵容无损适配、失配提示及比赛锁定|
|4 友谊赛与挑战赛|依赖 1C、2B、3；新增 `server/internal/game/friendly.go`、`challenge.go`、`server/internal/api/competitions.go`、`client/competitions.gd`、`admin/src/views/CompetitionsPage.vue`|匹配 ±10/30/50 再最近、空库回退，挑战筛选排序与离线对手、赛前复核、双方记录及回放，不发奖励|
|5A 联赛配置和赛程|依赖 2B、3；新增 `server/internal/game/league.go`、`league_schedule.go` 及同名测试|一次初始化、首次手动开启、配置快照、报名不设总上限、100 人分 7 组补 12 队、小组均分 ±10%、每组 16 队双循环 240 场|
|5B 自动执行和结算|依赖 5A 和 4；新增 `server/internal/game/league_runner.go`、`server/internal/api/league.go`、`client/league.gd`、`admin/src/views/LeaguePage.vue`，接入 `server/cmd/football/main.go`|可控时钟测试报名至次赛季；暂停恢复、重启补赛、手动与定时并发只记一次、排名可追溯；客户端与后台完整联调|

每批独立验收，新增持久化结构先以临时 SQLite 和最新存档副本做升级与回归，不能用早期演练库覆盖正式库。联赛后台配置默认值和数值表以规格第 5 节为准。正式切换前停写、核对最新备份和资产，首次部署保持联赛未启动。

## 1A 执行环境与文件职责

以下 PowerShell 变量在 `server` 目录设置，每次新终端重新设置。测试使用现有测试夹具，不启动正式服务。

```powershell
$go = "$env:TEMP\opencode\football-go-toolchain\go\bin\go.exe"
& $go test -count=1 -run '^TestFormationPreviewCalculation$' ./internal/game
```

预期 `ok football/internal/game`。`formation_rules.go` 已有 `formationAttribute` 的 int64 计算，不另写公式。`formation_rules_test.go` 中 `formationInput()` 的 1 号为门将、2 号为后卫、7 号为前锋。`formation_match.go` 只接收已校验模板和按槽位编号 1 至 7 对齐的数组，不承担外部请求校验；开赛入口负责确认七人完整，零五维不是空槽。

### 任务 1：将单一示例值改为按槽位取值

- [ ] 在 `server/internal/game/formation_match_test.go` 新增下面的失败测试。刻意交换模板数组顺序，防止将切片下标误认作槽位编号。

```go
package game

import (
    "reflect"
    "testing"
)

func TestFormationSlotStats(t *testing.T) {
    own := Formation{ID: 8, FormationInput: formationInput()}
    own.Slots[0], own.Slots[6] = own.Slots[6], own.Slots[0]
    own.Bonuses = []FormationBonus{{"front", "attack", 20}}
    other := Formation{ID: 9, FormationInput: formationInput()}
    other.Counters = []FormationCounter{{8, "front", "attack", 10}}
    var stats [7][5]int
    stats[0] = [5]int{17, 0, 0, 0, 95}
    stats[6] = [5]int{100, 12, 30, 42, 1}
    before := stats
    got := calculateFormationSide(own, other, stats)
    if len(got.Slots) != 7 || len(got.MatchedRules) != 1 { t.Fatal(got) }
    if got.Slots[0].SlotID != 7 || got.Slots[0].FinalStats != [5]int{108,12,30,42,1} || got.Slots[6].FinalStats != before[0] || stats != before { t.Fatal(got) }
    for i := range stats { stats[i] = before[6] }
    if !reflect.DeepEqual(calculateFormationSide(own, other, stats), previewFormationSide(own, other, before[6])) { t.Fatal("预览和比赛不一致") }
}
```

- [ ] 运行 `& $go test -count=1 -run '^TestFormationSlotStats$' ./internal/game`，确认失败原因是缺少 `calculateFormationSide`。
- [ ] 在 `server/internal/game/formation_preview.go` 中保留 `previewFormationSide` 签名，将原函数体整体迁移到新文件 `server/internal/game/formation_match.go`，严格按下列差异替换。原匹配、标签、汇总、封顶、取整和结果顺序全部不变。

```diff
 func previewFormationSide(own, opponent Formation, base [5]int) FormationSidePreview {
+    var stats [7][5]int
+    for i := range stats { stats[i] = base }
+    return calculateFormationSide(own, opponent, stats)
+}
```

```diff
+package game
+
+// 模板已校验；stats 按槽位编号减一索引，不依赖模板返回顺序。
+func calculateFormationSide(own, opponent Formation, stats [7][5]int) FormationSidePreview {
     side := FormationSidePreview{Formation: own, Slots: []FormationSlotPreview{}, MatchedRules: []FormationCounter{}}
@@
     for _, slot := range own.Slots {
+        base := stats[slot.SlotID-1]
```

- [ ] 运行 `& $go test -count=1 -run '^TestFormation(SlotStats|PreviewCalculation)$' ./internal/game`，预期两项通过，旧预览无写入。

### 任务 2：同时计算两队，避免对手顺序或数据串用

- [ ] 向 `server/internal/game/formation_match_test.go` 追加：

```go
func TestFormationMatchSides(t *testing.T) {
    a := Formation{ID: 11, FormationInput: formationInput()}
    b := Formation{ID: 12, FormationInput: formationInput()}
    a.Bonuses = []FormationBonus{{"all", "attack", 5}}
    a.Counters = []FormationCounter{{12, "all", "defense", 70}, {12, "back", "defense", 60}}
    b.Counters = []FormationCounter{{11, "all", "attack", 10}, {13, "all", "attack", 90}}
    var left, right [7][5]int
    left[0] = [5]int{101, 10, 1, 2, 3}
    right[0] = [5]int{98, 100, 0, 0, 0}
    right[1] = right[0]
    got := calculateFormationMatch(a, b, left, right)
    if got.Left.Slots[0].FinalStats[0] != 95 || len(got.Left.MatchedRules) != 1 { t.Fatal(got.Left) }
    if got.Right.Slots[0].FinalStats[1] != 30 || got.Right.Slots[1].ReductionPercent[1] != 100 || got.Right.Slots[1].FinalStats[1] != 0 { t.Fatal(got.Right) }
    reverse := calculateFormationMatch(b, a, right, left)
    if !reflect.DeepEqual(got.Left, reverse.Right) || !reflect.DeepEqual(got.Right, reverse.Left) { t.Fatal("主客场顺序改变了规则") }
}
```

- [ ] 运行 `& $go test -count=1 -run '^TestFormationMatchSides$' ./internal/game`，应仅因 `calculateFormationMatch` 未定义失败。
- [ ] 在 `server/internal/game/formation_match.go` 追加双边入口，返回可序列化的已有明细结构：

```go
func calculateFormationMatch(a, b Formation, left, right [7][5]int) FormationPreview {
    return FormationPreview{
        Left: calculateFormationSide(a, b, left),
        Right: calculateFormationSide(b, a, right),
    }
}
```

- [ ] 运行 `& $go test -count=1 -run '^TestFormationMatchSides$' ./internal/game`，预期通过。
- [ ] 运行下列命令检查格式、阵型接口、模拟器及静态分析。格式命令预期无输出，否则只用补丁整理本批行；所有测试和静态检查应零退出。将失败记录与基线分开，不调整既有用例绕过失败。

```powershell
& "$env:TEMP\opencode\football-go-toolchain\go\bin\gofmt.exe" -l internal/game/formation_match.go internal/game/formation_match_test.go internal/game/formation_preview.go
& $go test -count=1 -run Formation ./internal/game ./internal/api
& $go test -count=1 ./internal/match
& $go vet ./internal/game ./internal/match
```

本批完成只证明计算内核正确。1C 必须把 `FormationSlotPreview.FinalStats` 按 `SlotID` 映射到 `match.Player.Stats`，用真实开赛路径验证，之后才可声明实战生效。
