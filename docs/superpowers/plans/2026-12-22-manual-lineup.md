# 体育场手动保存实施计划

> 使用 subagent-driven-development 执行，目录无 Git。

**目标：** 将拖拽等本地操作与远端保存分离。

**架构：** `client/tactics.gd` 管理 confirmed/current/undo，`client/main.gd` 管理同步与后续动作，`client/lineup.gd` 复用原按钮与提示栏。Go 接口不变。

**技术栈：** Godot 4.5.1、Go 临时联调。

- [x] 在 `client/tests/stadium.gd` 以写入和读取计数检查连续编辑无请求、失败重试、三个离开分支和版本冲突。
- [x] `swap`、`choose`、`revert` 更新本地状态，显式保存才提交。已更新 `client/tests/{tactics,flow}.gd` 的保存时机和重登断言。
- [x] 核查手动保存、离开确认截图并更新说明。最终六组离线脚本和无窗口 TestGodotFlow 七场景通过（145.793 秒）。窗口化布阵通过，悬停检查间歇失败，图鉴复测通过。
