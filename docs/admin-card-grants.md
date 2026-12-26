# 管理员发放球员卡

`/admin/api/players/:id/card-grants` 中的 `:id` 是真人账号 ID，不是球员或版本 ID。两个方法都需要管理员 Bearer 会话，玩家会话无效。

## POST

请求头使用 `Content-Type: application/json`，并提供一个 `Idempotency-Key`（去首尾空白后 1 至 128 字节）。请求体只接受以下四个必填字段，区分大小写，不接受重复键、额外字段或尾随 JSON。

```json
{"version_id":103,"level":9,"quantity":2,"reason":"活动补发"}
```

`version_id` 必须是有效、未下架、有档案且来源绑定未失效的可发版本。`level` 为强化等级整数 1 至 9，`quantity` 为整数 1 至 100。`reason` 去除首尾空白后须为 1 至 200 个 Unicode 字符。

成功返回 200，示例：

```json
{"id":7,"account_id":42,"version_id":103,"name":"示例球员","level":9,"quantity":2,"reason":"活动补发","admin":"operator","created_at":1798156800000,"card_ids":[901,902]}
```

`created_at` 为 Unix 毫秒。`admin` 来自管理员会话，不保存登录凭据。卡片直接入背包，可交易、未锁定、未装备、经验为零。不扣币、不自动分解、不触发任务。每批只发一条无附件的未读系统通知，通知不展示内部原因。卡片、通知、`game_card_grants` 审计快照和幂等回执在同一事务中提交或回滚。

超时重试须沿用原键和原参数。同一管理员、账号及规范化参数重放返回原快照，即使版本后来下架也不再发卡。键与其他管理员交易操作共享命名空间，换账号、换操作或改参数复用已成功的键会冲突。新批次使用新键。

## GET

`GET /admin/api/players/42/card-grants?page=1&page_size=10` 按发放记录 ID 倒序返回该账号的历史快照。只接受 `page`（默认 1，最小 1）和 `page_size`（默认 10，范围 1 至 50），各最多一次。`records` 每项与 POST 成功响应相同；无记录示例：

```json
{"total":0,"page":1,"page_size":10,"records":[]}
```

错误响应为 `{"error":"说明"}`。400 参数错误，401 非管理员或会话失效，404 账号不存在、机器人或版本不可发，409 幂等冲突，413 请求体超过 8192 字节，503 管理服务不可用。
