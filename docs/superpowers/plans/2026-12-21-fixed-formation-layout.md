# 七人固定阵型实施计划

按已选当前会话方式执行，遵循同日已确认规格。采用 Go、GORM、Vue、TypeScript 与 Vitest。管理端和服务端按下述协议独立开发，随后在临时 SQLite 联合验收。非 Git 工作区不提交。

## 公共协议

站位读写 `type Slot = {slot_id:number;zone:Zone;place:string;allowed_positions:string[]}`，不传 label、x、y。预览的站位明细仍含服务端派生的 label。原分区标识不变。`GET /admin/api/formations/places` 鉴权返回 `{items:[{code:string,label:string,row:number,column:number}]}`，列 0～4 从左到右，行 0～2 从前到后，每个分区复用该网格，球场只渲染有人的行。位置枚举为前缀 `high/mid/low` 和后缀 `wide_left/left/center/right/wide_right`，拼接如 `mid_left`；门将固定 `mid_center`。同区内不能重号。固定位置与允许类型独立。普通 1/2/3 人居中、左右、左中右；4 人用 0/1/3/4 列，5 人用全部，6 人分两排各三人。连续列有最小卡宽。

## 步骤

- [ ] `server/internal/game/formation*.go` 与 `server/internal/api/admin_formations*.go`：先写空库导入、改名、反向序号、固定位置与事务回滚失败测试，运行 `go test -count=1 -run Formation ./internal/game ./internal/api`。用原序号键保留前中后历史，展示后中前；写门锁内一次迁移旧槽与名称并通过现有保存流程添加八套。验证重复迁移、引用与严格接口。
- [ ] `admin/src/formations/*`、`admin/src/views/FormationsPage*`：先以 `npm test -- src/formations src/views/FormationsPage.test.ts` 验证原实现不能满足新规则。按公共协议替换坐标输入与拖拽，分区内换位、跨区自动选空位，渲染纵向卡片，保留原操作和错误保护。验证 `npm test`、`npx vue-tsc --noEmit`。
- [ ] 生产构建先输出至隔离目录。执行 `go test -count=1 ./...`、`go vet ./...`，用临时 SQLite 测试鉴权、编辑、预览、重开与 900px 纵向布局。独立审查后更新说明。真实存档仅在无服务占用、备份与校验成功后使用新版迁移；不结束用户进程、不覆盖旧游戏二进制。
