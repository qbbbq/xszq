# 体育场阵型与拖拽实施计划

> 使用 subagent-driven-development 按客户端和服务端边界执行，工作目录无 Git。

**目标：** 原体育场直接切换阵型、换位、排序并自动保存，比赛使用正确属性。

**架构：** Godot 复用原卡面与热区；Go 统一位置系数与阵容校验。沿用 `/v1/lineup`，新增可选 `bench` 数组（完整替补实例 ID 顺序），编辑器与 `team.lineup` 返回 `bench`。旧客户端省略该字段仍可提交。

**技术栈：** Godot 4.5.1、Go、GORM、临时 SQLite。

- [x] 服务端统一位置适应性、评分和赛事属性，持久化替补顺序；兼容旧客户端省略替补字段及显式双位置。Go 六包测试、vet 通过。
- [x] 客户端按槽位绘制原卡面，箭头、弹窗、拖拽、自动保存、撤销、冲突重读及旧服务保护。离线 tactics、flow、buttons、hover、wallet 通过。
- [x] 临时库完整图形 `TestGodotFlow` 同轮七场景通过（197 秒），截图已核对，客户端说明已更新。normal、lineup-a、preview、hover 退出仍有 ObjectDB 未释放警告。未更新正式服务或迁移用户存档。
