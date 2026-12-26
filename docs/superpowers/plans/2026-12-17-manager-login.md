# 经理登录与注册实施计划

> 使用 subagent-driven-development 分工，按测试驱动流程验收。当前目录非 Git 仓库，不提交。

**目标：** 登录、普通注册及 A 版体验注册采用与主城一致的比例和金属窗口。文案说明普通注册为 7 名首发，A 版为 7 名首发及 4 名替补。保留原有账号接口和进入页面规则。

**结构：** `client/login.gd` 继承 `art_board.gd`，只显示无账号信息的静态场馆，负责输入、切换、表单提示。`client/main.gd` 清理登录状态、处理网络与同步；`client/ui.gd` 移除旧的全页背景及登录专用蓝色控件。标题与按钮取自自备素材，不能显示并不存在的区服在线状态。

**技术：** Godot 4.5.1、Pillow、Go TestGodotFlow 临时本机服务。

---

- [x] 在 `client/tests/flow.gd` 增加表单与点击测试。旧页两组均在缺少账号提示处失败，提交只读检查也在修复前复现。
- [x] `python tools/login_art.py` 生成无账号数据的场馆背景。`& $env:GODOT_BIN --headless --path client --import --quiet` 导入，金属框复用背包标题栏与研究所按钮。
- [x] `client/login.gd` 接管表单，复用 `app.sign_in(input)`。普通注册不带 `lineup_a`，只有 A 版注册发送 `true`。切换只保留账号名，忙时禁用编辑，注册字段校验、重复注册及失败后原表单重试已验证。
- [x] `CLUB_SHOTS` 指向项目 `docs`，离线 `res://tests/flow.gd`、`go -C server test -count=1 -run TestGodotFlow -v ./cmd/football` 普通与 A 版、Go 全量测试、vet、build 均通过。已查看 `club-login.png`、`club-register.png`、`club-register-a.png`，静态复核通过，更新 `client/README.md`。
