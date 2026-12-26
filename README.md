# 绿茵传奇 · 俱乐部

七人制足球经理游戏。玩家经营俱乐部、编排阵容、培养球员并参与友谊赛、联赛和国家挑战赛。服务端模拟比赛并生成战报，客户端按事件时间线回放。

| 目录 | 内容 |
| --- | --- |
| [client](client/README.md) | Godot 4.5.1 客户端，入口为 `main.tscn`，包含主城、球队、背包、图鉴、交易所和比赛回放 |
| [server](server/README.md) | Go 1.26、Gin、GORM。`internal/game` 管理业务与资产，`internal/match` 负责比赛模拟，`internal/api` 提供玩家与管理接口 |
| [admin](admin/README.md) | Vue 3、TypeScript、Element Plus、Vite 管理后台 |
| [tools](tools/) | Windows 启动器、资源构建、资料校验和部署工具 |
| [docs](docs/) | 设计记录、接口约定和数据说明；历史计划不一定代表当前实现 |

## Windows 开发自检

安装 Go 1.26、Node.js 22.12+ 或 24，以及 Godot 4.5.1 标准版。将 `go` 和 `node` 加入 PATH，按[客户端说明](client/README.md)放置 Godot。以下命令在仓库根目录用 PowerShell 运行：

```powershell
npm --prefix admin ci
npm --prefix admin test
go -C server test -mod=readonly ./...
.\启动游戏.cmd --check
```

`--check` 使用临时 SQLite、随机端口及临时管理员凭据，检查后端、Vite 代理和无界面客户端启动。它不验证全部游戏页面，也不升级现有存档。

## 首次本机体验

仅在**全新工作副本、没有既有存档**时，在 `server` 目录运行 `go run ./cmd/football -demo` 初始化本地演示库。确认服务启动后按 Ctrl+C 停止，再从根目录运行 `启动游戏.cmd`，按提示配置本机管理员。正式启动器要求本机存档已存在。默认游戏接口为 `127.0.0.1:18080`，开发后台为 `http://127.0.0.1:5173/admin/`。

已有存档请先停服并备份，参考[恢复说明](docs/catalog-recovery.md)。不要通过删除数据库来解决版本不兼容。

## 公开源码范围

- 不含玩家数据库、备份、凭据、本地工具链、依赖目录、打包产物和部署数据。
- 本地音乐、外部网页卡面及球员头像集未随仓库发布。没有音乐时客户端静音；卡面、头像展示和相关测试需要另行准备有使用权的资源，路径见 `client/assets/web_cards/` 和 `client/assets/portraits/`。公开源码不是完整的游戏发行包。
- 历史文档引用的本地截图、视频、原图及部分美术脚本的参考输入未包含在仓库中。
