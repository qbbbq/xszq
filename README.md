# 绿茵传奇 · 俱乐部

七人制足球经理游戏。玩家经营俱乐部、编排阵容、培养球员并参与友谊赛、联赛和国家挑战赛。服务端模拟比赛并生成战报，客户端按事件时间线回放。

| 目录 | 内容 |
| --- | --- |
| [client](client/README.md) | Godot 4.5.1 客户端，入口为 `main.tscn`，包含主城、球队、背包、图鉴、交易所和比赛回放 |
| [server](server/README.md) | Go 1.26、Gin、GORM。`internal/game` 管理业务与资产，`internal/match` 负责比赛模拟，`internal/api` 提供玩家与管理接口 |
| [admin](admin/README.md) | Vue 3、TypeScript、Element Plus、Vite 管理后台 |
| [tools](tools/) | Windows 启动器、资源构建、资料校验和部署工具 |
| [docs](docs/) | 设计记录、接口约定和数据说明；历史计划不一定代表当前实现 |

## 线上更新与安卓下载

见[生产发布说明](deploy/README.md)。`main` 推送触发 Linux 服务端、管理后台、网页版与下载页构建。必须先完成服务器接入、备份和数据库版本确认，再开启发布。安卓签名在本机完成，和线上代码分开发布。

## 现在怎么启动（Windows）

- **只看新版**：在项目根目录双击 `临时试玩.cmd`，保留命令行窗口，游戏中注册一个测试账号，或点「体验 A 版阵容」。该模式使用随机本机端口和临时 SQLite，仅显示「临时试玩（退出清档）」，不打开后台，不读取原存档。正常退出后清除临时数据。若第二次进入需要保留上次进度，请改用常规启动器。
- **继续原有本机进度**：先停服并备份已有本机存档，再双击 `启动游戏.cmd`。使用「本机体验服」和原本机账号，首次按提示配置本机管理员。该模式会启动当前服务并自动升级现有演示库。浏览器中的 5173 是管理后台，游戏在独立窗口中。不要在正式服试用测试账号。
- **安卓 USB 联调**：使用 `Football USB Trial` 预设的独立测试包（非正式包，导出后需单独测试签名），包名 `cn.whysss.football.usbtrial`，仅连接手机回环地址 18080，不要输入真实密码。安装后，使用数据线连接一部安卓手机，打开 USB 调试并在手机确认授权。在电脑双击 `手机USB试玩.cmd`，看到就绪提示后在手机打开「热血球球·USB试玩」，注册测试账号。保持连接和窗口开启；回车停止时移除本次转发并清除本次临时进度。断线后重新连接同一部手机，在窗口中输入 R 再回车即可恢复转发，保留本次临时进度；脚本不抢占其他转发，也不会安装应用。运行 `powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\tools\launch-usb-trial.ps1 -Check` 可只自检后端，不操作手机。ADB 路径为 `%TEMP%\opencode\football-godot\sdk\platform-tools\adb.exe`。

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

## 选服、发布和数据升级

- 开发版提供本机体验服及已有正式服。Android 和 Web 预设仅提供线上地址，不会把手机的 127.0.0.1 当成游戏服。添加区服时，在 Godot 项目设置中将 `football/servers` 设为字典，键为名称，值为完整的 HTTPS 接口根地址（以 `/v1/` 结尾）。只配置运营方控制的地址；每个区服需要实际部署服务及独立数据。切换区服后需要重新输入密码。
- 先备份并停服。生产 MySQL 使用项目已有的 `-migrate` 模式升级，完成后再启动新版服务和后台，最后发布客户端。演示模式启动时自行升级。升级补齐道具 110、111 的交易权限，并为新手点券新增默认值 0，不给存量账号补发。后台「新手物品」可配置 0～9,999,999 点券；仅对保存后新注册的账号生效，钱包来源为「新手礼包」。
- Web 使用 Godot 4.5.1 的 `Football Web` 单线程导出预设，需要对应 Web 模板。建议与正式接口同域托管，将 `/v1/` 转发到游戏服务，正确设置 `.wasm` 的 MIME 类型；跨域服需在反向代理为实际游戏站点配置 CORS（含 OPTIONS、Authorization、Content-Type、Idempotency-Key），不要对外放开管理接口。浏览器实测需覆盖移动触控和弱网重试。
- 新客户端在 `team`、`actions` 上请求 `snapshot=1`，使用内容指纹复用同一登录会话的球员目录。服务端仍负责余额、卡片和库存；重放同一操作返回最新快照。旧接口未附带快照时，客户端回退到单独读取球队。可用 `go test ./internal/api -run TestStarterPacksAndCompactActions -v` 对比未压缩响应体大小。

## 界面性能和 Web 字体

- 大库存回归：`godot --headless --path client --script res://tests/large_cards.gd`。检查 `LARGE_DONE failures=0`、退出状态及错误日志。1,000 张卡覆盖背包翻页、研究所首尾及半行滚动、末卡点击、主副卡、无结果和精确搜索、合成标记。滚动区按 6 列 × 3 行设计：整行对齐时最多 18 张，显示上下两个半行时最多 24 张。耗时为离线脚本时间，不等同于真机帧率。
- Web 预设排除旧图、测试目录、离线目录样本和本地音乐；原有桌面音乐不变。先导出至干净目录，再运行 `node tools/compress-web.mjs release-football-cn/web` 生成 `index.wasm`、`index.pck` 和 `index.js` 的 Brotli 副本。保留原文件；服务器只对声明支持 `br` 的请求返回对应压缩副本，保留原始 MIME，设置 `Content-Encoding: br` 和 `Vary: Accept-Encoding`。每次更新一起替换原件和压缩件；禁止在未压缩的响应上设置该编码。若服务器不支持预压缩文件协商，只发布原件。

- 在仓库根目录以 Godot 4.5.1 运行 `godot --headless --path client --script res://tests/navigation_perf.gd`。用例只使用离线球队，先预热两轮，再记录十轮，输出九类操作的同步脚本耗时（微秒）和 `UI_DONE failures=0`。需同时检查退出码和错误日志。计时不包含网络、等待渲染、GPU、浏览器首包下载或真机触摸到画面的总延迟。
- 研究所复用未改动的卡格；切换主卡和副卡时核对标记、点击对象和滚动裁剪。阵容仅点选球员时保留拖动目标，调整阵型时才重排。打开背包或研究所时，底层主城不可点击，回到主城时恢复交互。请求超过 350 毫秒后显示轻提示，超过约 2 秒提示网络慢；提示本身不重发请求。
- Web 单线程发布模板文件名为 `web_nothreads_release.zip`。发布时排除 `tests/`，不要把离线测试脚本放进公开包。浏览器验证应分别测试登录、注册往返和服务器选择，并检查中文是否可读、控制台有无报错。
- Web 字库 [Club Sans SC](client/assets/club_font/club_sc.ttf) 基于 [Google Fonts 的 Noto Sans SC](https://github.com/google/fonts/tree/main/ofl/notosanssc) 生成，字重 500，包含常用简体字、界面字符及符号的子集，并非完整 Unicode 字库。随包保留 [SIL OFL 1.1](client/assets/club_font/OFL.txt)。新增生僻字时需检查网页端字形覆盖；原生客户端仍使用系统字体。

## 公开源码范围

- 不含玩家数据库、备份、凭据、本地工具链、依赖目录、打包产物和部署数据。
- 本地音乐、外部网页卡面及球员头像集未随仓库发布。没有音乐时客户端静音；卡面、头像展示和相关测试需要另行准备有使用权的资源，路径见 `client/assets/web_cards/` 和 `client/assets/portraits/`。公开源码不是完整的游戏发行包。
- 历史文档引用的本地截图、视频、原图及部分美术脚本的参考输入未包含在仓库中。
