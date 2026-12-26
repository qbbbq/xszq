# 横屏俱乐部客户端实施计划

> **执行技能：** 使用 `executing-plans` 执行同一场景的连续步骤，测试先行，不提交 Git。

**目标：** 在电脑横屏窗口内，玩家可以注册、查看七人阵容、打开卡片、完成强化和佩戴，重新登录后保持结果。

**架构：** `client/project.godot` 和 `client/main.tscn` 作为入口。`client/main.gd` 管理页面与登录态，`client/network.gd` 封装本机演示 API，`client/roster.gd` 只处理选择、筛选与文案；不在客户端决定概率和资产变化。服务端增加同位置换人接口、概率预览及分解等级校验，不提供尚未实现的比赛按钮。

**技术栈：** Godot 4.5.1、GDScript，沿用 Go 演示服务，1280×720 逻辑画布等比缩放。

---

- [x] `client/tests/flow.gd`：验证同版副卡筛选，排除自身、被锁定、已佩戴、不同版及非 +1。
- [x] `client/roster.gd` 按 `version_id` 和实例 ID 判定，`network.gd` 使用 `HTTPRequest`，只在内存保留令牌，失败重试同一操作复用请求编号。`GET /team` 失败只重试刷新。
- [x] 在 `client/main.gd` 完成登录、俱乐部、阵容、背包和强化，卡面六色配文字、绿卡无五官；点击分解先确认，强化动画以实际结果为准。`client/assets` 提供原创场景和人物静态图。
- [x] 在独立演示库启动 `server/football.exe -demo`，通过真实请求跑通注册、用卡、换人、强化至 +2、佩戴、重登、卸下及分解。停止测试进程。`client/README.md` 记录启动与实测范围。
