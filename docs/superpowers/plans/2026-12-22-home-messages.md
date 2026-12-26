# 主城消息实施计划

**目标**：实现已批准的单账号收件箱和顶栏调整。采用子代理分阶段实施，非 Git 项目。

**架构**：Go/GORM 同事务通知，Vue 发布公告，Godot 消费消息和未读统计。

## 验收记录

- [x] 服务端六包测试及 vet 通过，含事务回滚、自动联赛、隔离及重复提交。
- [x] 后台 137 项测试通过，类型检查和正式构建成功。
- [x] 客户端消息与顶栏六组专项、真实鼠标回归通过。`TestGodotFlow` 和 `TestGodotMessages` 合并复跑通过（195.092 秒）。图形临时库截图 `docs/club-messages-home.png` 与 `docs/club-messages-inbox.png` 已核对。未向实际玩家发布测试公告。

- [ ] 服务：在 `server/internal/game` 与 `server/internal/api` 增加消息持久化、鉴权分页与已读操作、管理员公告；衔接 `wallet.go` 和正式比赛保存。先测试隔离、重复提交、回滚、机器人过滤、旧库重启无补发。运行 `go -C server test -count=1 ./...` 及 `go -C server vet ./...`。
- [ ] 后台：`admin/src` 增加公告入口、表单和发送确认，测试重复点击及失败重试，运行 `npm --prefix admin --offline test` 和构建。
- [ ] 游戏：`client/home.gd` 用金属底遮盖旧图，移动信封和热区；`client/network.gd` 及新增收件箱接入服务端，验证空态、已读、翻页、长文、旧请求和窄屏。运行 Godot 专项和真实临时服联调，检查截图。
