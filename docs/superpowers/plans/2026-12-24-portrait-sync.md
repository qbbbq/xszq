# 球员头像同步实施计划

**目标：** 让新增和已入库球员共用可审核的真实头像。

**架构：** 管理端查询开放照片，裁切后经管理员接口存储。Go 以内容命名图片；Godot 使用快照已有 portrait_file 字段缓存。

**技术栈：** Vue、Go、Godot。

- [ ] `server/internal/game/portraits.go`、`server/internal/api/portraits.go` 存储上传 `POST /admin/api/portraits`，请求 `{png,source,author,license}`，png 为纯 base64，响应 `{file}`。`PUT /admin/api/players/:id/portrait` 接受 `{file,previous}` 比对旧文件。`GET /v1/portraits/:file` 提供 `sync_<64位小写十六进制>.png`，另有公开 `/v1/portrait-credits/:file`。导入支持可选 `portrait_file`。验证 `go test ./internal/... -run Portrait`。
- [ ] `client/portrait_catalog.gd` 和相关渲染入口支持上述文件，按需下载并缓存，失败用默认图。运行 Godot `res://tests/portraits.gd` 及新增同步测试。
- [ ] `admin/src/portraitSources.ts` 从开放来源按身份匹配、核对许可，优先日本 28 人。`admin/src/components/PortraitPicker.vue` 预览裁切并上传，`PlayersPage.vue` 与 `PlayerImportsPage.vue` 关联已审核文件。`NationFace.vue` 兼容动态文件。运行 `npm test`、独立构建与隔离联调。
