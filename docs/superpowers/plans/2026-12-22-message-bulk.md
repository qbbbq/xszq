# 收件箱跨页批量操作实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**目标：** 在原收件箱一次读完或确认后删除所有页，保留新到消息和其他账号的数据。

**架构：** 分页响应给出当前账号同一快照的全局最大消息编号。按钮捕获编号，服务端按登录身份与上界做一次条件写入，客户端回读，不遍历各页。

**技术栈：** Go、GORM、Gin、Godot 4.5.1、临时 SQLite。

---

依据 `docs/superpowers/specs/2026-12-22-home-messages-design.md`，按已选 A 方案并行执行前两项，第三项在两端就绪后执行。非 Git 目录，不创建提交。

## 1. 服务端

- [ ] 先扩展 `server/internal/game/messages_test.go`、`server/internal/api/messages_test.go`。对两账号从第二页取上界，插入迟到消息，再分别调用两次，验证未读时间、账户隔离、非法输入、重登、资产与公告登记。`go -C server test -count=1 -run Message ./internal/game ./internal/api` 先失败再通过。

```go
c.call("messages/read-all", `{"through_id":0}`, "", 400, nil)
c.call("messages/delete-all", `{"through_id":1,"owner_id":2}`, "", 400, nil)
```

- [ ] `server/internal/game/messages.go` 的 `MessagePage` 添加 `ThroughID uint64`（JSON `through_id`），分页事务按账号取 `COALESCE(MAX(id),0)`。写操作先验证账号和 `safeCatalogID`，在事务内使用：

```go
q := tx.Model(&gameMessage{}).Where("owner_id = ? AND id <= ?", owner, through)
if remove { return q.Delete(&gameMessage{}).Error }
return q.Where("read_at IS NULL").UpdateColumn("read_at", time.Now().UnixMilli()).Error
```

- [ ] `server/internal/api/api.go` 在现有单条阅读旁注册经过认证的 `POST /v1/messages/read-all` 和 `POST /v1/messages/delete-all`，严格解码唯一参数 `through_id`，成功 204。重复操作零行也成功。

## 2. 客户端

- [ ] `client/tests/messages.gd` 模拟翻页、空态、断网、取消、重复提交、关闭窗口和迟到响应。先运行 `& $env:GODOT_BIN --headless --path client --script res://tests/messages.gd` 确认新断言失败。
- [ ] `client/inbox.gd` 右栏底部与分页同行放「全部已读」「全部删除」，缩短滚动正文区域。旧服无上界时禁用；读取后按消息编号恢复详情，不触发新一轮单条阅读。删除确认冻结上界，取消不提交。

```gdscript
var path:="messages/delete-all" if remove else "messages/read-all"
app.net.message_request(path,{"through_id":through},callback)
```

- [ ] `client/home.gd` 用已有 `message_epoch` 管理回调，`client/network.gd` 复用单条已读的 204 处理。成功和结果不确定时查询列表或窗口已关闭时仅刷新红点。重跑离线脚本，预期 PASS。

## 3. 实机验证

- [ ] `client/tests/messages_live.gd` 保留原单条断言，再添加跨页、取消、确认间插入公告与清空断言；`server/cmd/football/messages_client_test.go` 核验两人最终消息和资产。窗口截图包括按钮和确认框。

```gdscript
await touch("全部已读",ui.layer)
await touch("全部删除",ui.layer)
```

- [ ] `$env:CLUB_SHOTS=(Join-Path (Get-Location) 'docs'); go -C server test -count=1 -run '^TestGodotMessages$' -v ./cmd/football` 应通过。仅用临时库和随机本机端口，排除 8080、18080。执行 `go -C server vet ./...`。不部署或操作正式存档。
