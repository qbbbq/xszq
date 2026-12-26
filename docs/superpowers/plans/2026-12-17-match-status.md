# 比赛状态与技能演练实施计划

> 采用子代理分工、测试驱动与两轮审查；非 Git 工作区不提交。

**目标：** 在统一模拟中支持计时、丢球失效、范围增减益、眩晕、困惑和倒地，提供独立演练。

**架构：** `server/internal/match` 生成可回放的 `statuses`，`server/internal/game` 提供固定演练，`server/internal/api` 接受登录后的空对象。`client` 只按比赛钟显示服务端记录。技术栈：Go、Godot 4.5.1。

- [x] `server/internal/match/effects_test.go` 先测独立持续时间、目标与控制，再完成 `effects.go` 和 `match.go` 接入。`go -C server test -count=1 ./internal/match` 通过，含四组旧战报摘要。
- [x] `server/internal/api/practice_test.go` 验证 `POST /v1/skill-drill` 鉴权、空对象、固定结果与数据隔离；在 `game/practice.go` 和 `api/api.go` 接入演练并复测。
- [x] `client/tests/motion.gd` 和 `client/tests/flow.gd` 覆盖区间校验、叠加数值、倒地与起身、回放、演练入口和退出。离线脚本、门将渲染及 `go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 两类账号均通过。
- [x] 复核测试与实机图，`go -C server test -count=1 -cover ./...`、`go -C server vet ./...`、构建与启动检查通过，更新客户端、服务端说明。
