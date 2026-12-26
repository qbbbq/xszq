# 防守第二批实施计划：选择与移动

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：**在不切换正式赛事的前提下，让不同属性的外场球员选不同的防守职责，跑到真实位置才有机会接触球。

**架构：**每场模拟可选一个 `*defenseUnit`，正式调用保持 `nil`。同一步先读全员位置与速度、算目标，再提交本步速度和位置。球权及技能仍由 `duel`、`send` 等原裁决处理。

**技术栈：**Go 1.26.6，`server/internal/match` 包内测试，无服务、数据库或外部资源。

---

依据[已批准设计第 2 节](../specs/2026-12-25-match-defense-motion-design.md)和[总计划](2026-12-25-match-defense-motion.md)。工作区无 Git，不提交；运行命令前设 `$env:Path="$(Get-Location)\tools\go\bin;$env:Path"`。先保留 `TestAttributeReplay` 的种子 12：310737 字节、1096 事件、0:0、射门 11:4、扑救 1:7。

## 2026-12-25 执行结果

仅 `match` 包内的 `defenseMatch` 测试辅助显式传入 `&defenseUnit{}`；对外 `SimulateWithSetPieces` 仍传 `nil`。未放开 `defense_model=1`，未接客户端、未产生 `Motion`、未部署。原 `duel()`、`send()` 的实际对抗顺序、保护及范围没有调整。

- 先确认缺少 `defenseUnit` 的编译失败，再用空选择器验证分工、速度、换防、门前保护、飞行与隔离断言确实失败。首轮速度对照发现接应者自己跑近球路；改为静止接应对照。错判后不指定原截线者继续追，球已经转向原压迫者所在的实际通道。真实传球对照保留最后一名后卫使接应者不越位，未关闭越位判定。
- 组织及运动战单属性对照通过。静止接应时，同样选择截线，800 毫秒后速度 10、300 两组离线路分别约 1.68、0.52 米。另一组在 401 毫秒真实离脚，传球保护和 100% 直接断球技能相同：速度 10 未及，1301 毫秒接球且防守技能未冷却；速度 300 于 761 毫秒实际进入 1.15 米内断球。此处用固定技能隔离到位条件，不代表普通断球必成。
- 独立规格审查的七个反例先复现后修正：跨岗抢人、空缺重评、主任务避让、制动连续性、折返迎球、身后保护及镜像门槛。另补边线让位、恢复行动的分步边界和无紧急风险不抽走截线者。保留有效现任，优先使用空闲人选；门前新空当或主防失效且无人可接时才允许紧急跨岗。
- 中间版本默认同强两场 2214 个事件、30 种子同强 5/8/17，未过原门槛。独立质量审查另找出反复回追、目标冲突后漏选备选者和保护距离的镜像边界。三个局面均先红后绿；保持球门侧站位、选择阶段预留目标、统一选择容差后复审通过。没有放松事件、比分、胜负或体积限制。

最终 23～52 配对种子，旧、新各 90 场；胜平负按第一方统计；射门及事件为双方合计场均。旧 12.28 秒、新 19.28 秒，均通过。最大字节仅指本批无动作轨道的战报。

|模型|属性配置|胜/平/负|进球总数（双方）|场均射门|场均事件|最大字节|
|---|---|---|---|---:|---:|---:|
|旧|150/150|12/10/8|48:37|19.83|1052.00|316966|
|新|150/150|11/7/12|45:52|16.53|1057.77|317804|
|旧|300/100|30/0/0|471:0|25.90|779.17|241779|
|新|300/100|30/0/0|504:0|28.53|779.07|238955|
|旧|100/300|0/0/30|0:469|27.90|792.00|243741|
|新|100/300|0/0/30|0:513|28.93|779.60|240522|

最终 `internal/match` 全包通过（6.068 秒）；`internal/game` 的冻结模型、阵型快照、旧版缺主罚者、属性赛事冻结四项通过（2.798 秒）。`go -C server vet ./internal/match ./internal/game` 与 8 个改动 Go 文件的 `gofmt -l` 均无输出。专项重跑包含旧版重播、战报契约、羁绊、普通及直接对抗、补射、散球、组织期及状态分步，种子 12 仍为开发前基线。第三批需在增加真实动作记录后重新测保留率、耗时和完整体积；本批不代表画面已验收。

### 1. 固定观察局面与失败测试

- [x] 新增 `server/internal/match/defense_roles_test.go`，基于 `drill()` 设置红 6 持球 (35,20)、4 接应 (45,10)、蓝 8 上抢 (42,20)、9 截线 (43,17)、10 补位 (51,22)。用 `s.defense = &defenseUnit{}` 选择实验模型，剩余球员拉开或排除。`s.move(200,s.ball,-1)` 后分别断言角色、实际移动方向与速度预算。只改一项属性，固定其余条件；更换两队和镜像 x 后检验结果。
- [x] 覆盖保持期、优势阈值、失去行动能力、被过、无合法人选、球权切换、传球离脚后的方向纠正、球已越过目标、速度差、队友让位、死球、补射、旧算法与随机数隔离。`go -C server test -count=1 ./internal/match -run '^TestDefense'` 先确认失败，再写正式代码。

### 2. 只读选择器和移动

- [x] 新增 `server/internal/match/defense_roles.go`。使用 `defenseUnit` 保存本方任务、分配时刻及真实传球，持球时只从当步可见队员选威胁。`press` 追持球人靠门一侧；`lane` 向有限线路斜插，传球前只预测，离脚后允许按实际路线修正；`cover` 收向本方门前，优先保护危险区。没有合理人选留空。`recover_run` 回到球与球门之间。按队内固定顺序决胜，空位与失效立即重评，稳定威胁下保持 600 毫秒，换人至少快 0.2 秒。用 `s.can` 和 `s.effective`，不得调用技能和随机数。
- [x] 新增 `server/internal/match/defense_move.go`。距离单位米，`vmax=4+.02*speed`，按当前速度和目标方向估计转向、加速、路程。为每个普通防守者生成防区与对位不同的锚点；次要任务目标冲突时让位。限制速度变化和终点冲过，边线处保持场内。
- [x] `server/internal/match/simulation.go` 在 `step` 逐人写入前完成分工，优先服从离场、控制和惯性。`ball.go` 的普通 `send` 仅在离脚后传入球路与时间、结束时清除；`take`、`restarts.go` 的 `stop` 及哨音清空。射门、门将、补射回传、死球和散球沿用原分支，不重置 `buildUntil`。本批不写 `Motion`，不改 `fixture_snapshot.go` 或对外入口。
- [x] `go -C server test -count=1 -v ./internal/match -run '^(TestDefense|TestAttributeReplay|TestCounterWindowAndFlight|TestAttributePassSkillAndContact|TestAttributeStatusPressure|TestSpillRecoveryAndLockedSkills)'`，逐项 PASS，核对基线与单属性差异。

### 3. 整场、回归与审查

- [x] `server/internal/match/balance_test.go` 将原配对种子测试主体提为共用函数，不改阈值或统计；仅 `TestDefenseBalance` 走实验入口。`go -C server test -count=1 -v -timeout 10m ./internal/match -run '^(TestAttributeBalance|TestDefenseBalance)$' -args -balance-seeds=30`。对三种实力配置各测 30 场，比较胜平负、每场射门、节奏与体积。若失衡，仅调整新模型的职责/移动，不能改技能或放松门槛。
- [x] `go -C server test -count=1 -timeout 5m ./internal/match`、`go -C server test -count=1 ./internal/game -run '^(TestFrozenDefenseModel|TestAttributeContestFreeze|TestFrozenLegacyAndMissingKicker)$'`、`go -C server vet ./internal/match`。独立复核角色冲突、速度连续性以及旧入口，复测修正结果；下一批才把当步真实选择写入可选动作轨道。
