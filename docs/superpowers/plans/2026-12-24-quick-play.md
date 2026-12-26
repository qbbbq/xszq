# 养成操作简化实施计划

**目标：** 取消重复确认，统一正式比赛跳过开关，改进经理人展示。

**架构：** Godot 复用原提交及结算路径；Go 保存稳定的电脑队身份并在分页前排序。

**技术栈：** Godot 4.5、Go、GORM。

- [ ] `client/friendly_reward.gd`、`fusion.gd` 直接请求，验证连点与失败重试，更新 `friendly_rewards.gd` 和相关联调测试。
- [ ] `server/internal/game/bot_generator.go`、`team_list.go` 生成固定身份，`client/home.gd`、`competitions.gd` 统一展示。运行 `go test ./internal/... -run 'Bot|Team|Opponent'`。
- [ ] `client/main.gd` 增加设置和本地存档，检查 `practice.gd`、`nations.gd`、`competitions.gd` 的正式比赛与回放入口，用 Godot 无头运行 `tests/flow.gd`、`tests/nations.gd` 及专项测试。
