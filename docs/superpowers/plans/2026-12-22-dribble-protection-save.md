# 突破与扑救实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 落实同名规格的控制、防护、直接扑救与展示。

**架构：** 技能配置与比赛规则共用三个可选字段，服务端计算状态，回放只读战报。旧数据缺省不改变随机序列。

**技术栈：** Go、Vue、Godot。

---

### 1. 比赛规则
- [ ] `server/internal/match/dribble_test.go` 用 `if got := max(0,4000-30*100); got != 1000 { t.Fatal(got) }` 对应的实际伤害减免函数验证边界；构造必断球、必控制、必扑救用例。先运行 `go test ./internal/match` 确认缺少字段。
- [ ] `match.go` 的 SkillRule 与 `game/skill_defaults.go` 的 SkillConfig 共享以下可选字段：
```go
Control *DribbleControl `json:"control,omitempty" optional:"true"`
Protection *DribbleProtection `json:"protection,omitempty" optional:"true"`
DirectSave int `json:"direct_save,omitempty" optional:"true"`
```
- [ ] `dribble.go` 实现时机、目标、防护期限，`effects.go` 新增 `confuse_lock`，`live.go` 对每个目标应用 `max(0,rate-reduction*100)`；`match.go`、`crown.go` 用 `!direct && 普通进球判定` 保留失败回退。运行 `go test ./internal/match` 预期通过。

### 2. 配置和表单
- [ ] `server/internal/game/skills_test.go` 和 `admin/src/views/SkillsPage.test.ts` 保存重载以下样例，验证非突破动作拒绝，切换扑救仅保留 `direct_save:35`。
```json
{"control":{"timing":"before","kind":"confuse","target":"area","chance":80,"radius":180,"count":3,"seconds":5,"stat":5,"loss":20},"protection":{"injury":30,"down":20,"exit":10,"seconds":0}}
```
- [ ] `server/internal/game/skills.go` 校验动作、百分比 0..100、范围 1..1200、人数 1..7、时长 1..5400，防护 0 表示本次，opponent 目标 radius=0,count=1。`skill_defaults.go` 映射并描述。运行 `go test -run Skill ./internal/game`。
- [ ] `admin/src/skills.ts`、`views/SkillsPage.vue`、`components/SkillShowcase.vue` 编辑上述可选对象，关闭时 delete，显示百分点与时机。运行 `npm test` 及 `npm run build -- --outDir dist-check-skills` 预期成功。

### 3. 回放与集成
- [ ] `client/match_status.gd` 及回放运动处理 `confuse_lock`，测试无属性损失和旧困惑不变。运行 Godot `--headless --path client --script res://tests/preview.gd` 预期通过。
- [ ] `server` 运行 `go vet ./...` 和 `go test ./internal/match ./internal/api -run 'Dribble|Save|AdminSkills'`，确认旧请求与新规则兼容。
