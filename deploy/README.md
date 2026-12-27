# 生产发布：Ubuntu 24.04 + 宝塔 Nginx

适用于已有游戏，不初始化 MySQL，不改宝塔面板，不把项目根目录暴露在网站上。**部署前须在线确认实际目录、CPU、服务名、端口与反向代理，不能只按仓库示例猜测。** 示例假定 `football.whysss.cn`、Linux amd64、`football.service`、`127.0.0.1:28186`。宝塔管理端口不是 SSH 端口。若实机不符，先调整接收端和站点配置并演练。

## 仅预告阶段（已接入）

游戏域名扩展目录使用单独的 `football-download-preview.conf`（[预告规则](preview.nginx.conf)）。只提供 [预告 HTML](../download/preview.html) 作为 `/download/index.html`、样式与足球插图三项。此时未开通包下载或网页游戏，静态基线不含服务端。尚未安装兼容服务基线前保持自动发布关闭。不要把含 APK 的下载站压缩包当预告页上传。工作流默认使用预告页，只有仓库变量 `FOOTBALL_DOWNLOAD_MODE=open` 才打包正式下载页；需要同时按授权调整 Nginx 规则。自动部署服务与公开 APK 是两件事。

### 现有开发服的限量升级

仅适用于道具版本 2、权限完整（101–109 或 101–111）、已有新手配置的开发服。经确认停服并禁止写入后，运行新版本的 `football -upgrade-starter -offline`，不执行全库 `-migrate`。新增点券字段默认 0、补齐两个道具权限，不改已有交易开关。MySQL 的加列和插入权限不是同一个事务；加列成功但后续失败时先检查再重试。没有备份时不保证还原，不能假定旧程序能读取扩展后的权限表。以下生产环境常规备份建议不代表开发服已执行。

以后获准开放完整版时，应备份并**替换**预告规则，不能把两套含同名 location 的配置同时启用。启用前在正式域名检查服务器兼容性，分别确认是否允许开放 APK、网页版和自动发布。测试 Nginx 配置后平滑重载，失败则恢复原规则。正式构建使用独立的 [下载 HTML](../download/index.html)。

## 发布范围

- [GitHub Actions](../.github/workflows/football.yml) 收到 `main` 推送，或在该分支手动运行时测试 Go、Vue、发布逻辑，导出 Godot Web，生成仅含 `football`、`schema`、`admin/`、`public/download/` 和 `public/play/` 的压缩包。只有本地 commit 不会触发。首次上线前先保持 `FOOTBALL_ENABLED` 未设置，在 GitHub 验证完整构建。Go 和 Vue 使用锁文件，Godot 4.5.1 使用 [官方构建](https://github.com/godotengine/godot-builds/releases/tag/4.5.1-stable) 并校验两个 SHA-256。
- 不上传本地专属头像库、音乐、数据库、配置、签名私钥或 USB 测试客户端。公开构建不带本地球星照片；没有服务器同步头像时显示占位图或默认形象。`FOOTBALL_PUBLIC_ASSETS=1` 只用于公开源码 Go 测试；普通本地测试仍逐张核验完整图库。
- 普通更新采用短暂重启，不是零停机。只回切程序与网页，不回滚数据库，不自动运行 `-migrate`。每次有数据库改动必须同步更新 [schema](schema) 并安排维护，不能只改线上标记绕过迁移。
- 安卓发布独立于推送，不向 GitHub 提供安卓签名私钥。iOS 暂无安装包。下载页展示的是服务器实际已发布版本，不是假设当前源码已签名。

## 首次接入（运维一次性完成）

1. 核对 `uname -m`、`systemctl is-active football.service`、`readlink -f /opt/football/current`，检查 `/opt/football/config/ready` 是否存在；本机 `curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:28186/v1/wallet` 应返回 401。仅确认配置中的路径和端口，不打印密码。保存旧程序、后台、网站配置、软链目标；确认备份可恢复并记录停机窗口。不要重新运行初始化数据库脚本。
2. 首次从旧版升级包含新手点券和 110、111 道具。先在副本演练，停写停服、完成 MySQL 一致性备份后，使用受控的生产配置与服务账号执行经核对的新程序 `-migrate`。检查道具权限、钱包、新手配置和旧账号。原版可能不支持扩展后的道具权限表，**须准备一个与新库兼容且验证健康的基线版本**，而不是把迁移前旧二进制当作兼容回滚版本。如果不兼容，保持维护状态，由运维按预案恢复匹配程序和数据。确认迁移完成后由运维将 `deploy/schema` 安装为 root 所有、只读的 `/etc/football-deploy-schema`。
3. `/opt/football/current` 在旧环境是**真实目录**，不要覆盖、移动或改成软链。仅在批准的维护窗口切换服务：将 [systemd 覆盖配置](20-managed-release.conf) 安装到 `/etc/systemd/system/football.service.d/20-managed-release.conf`，并将 [后台目录覆盖文件](football-managed-web.conf) 安装到 `/etc/football-managed-web.conf`，均由 root 管理。保留原有环境文件，后加载的文件仅替换 `ADMIN_WEB_DIR`。验证 `systemctl daemon-reload` 后工作目录、可执行文件和后台目录都指向 `/srv/football-web/live/current`。保持 `/opt/football` 的 0750 和 `config` 的 0700，不给 `www` 或独立发布账号 `football-deploy` 访问权限。`/srv/football-web`、`packages` 由运维管理，`live` 和 `live/releases` 由发布账号管理，`live/current` 指向已验证的兼容版本。只将 Nginx 允许的静态路径对外开放。
4. [receiver.py](receiver.py) 由 root 安装到 `/usr/local/libexec/football-receiver`，LF、0755，父目录只允许 root 写。将 [受限重启脚本](football-restart.sh) 独立安装到 `/usr/local/libexec/football-restart`，同样 root 所有、0755、不可由服务或发布用户修改。用 `visudo` 为它配置唯一权限 `football-deploy ALL=(root) NOPASSWD: /usr/local/libexec/football-restart ""`，只允许无参数运行。脚本确认稳定链接、服务账号和工作目录后才重启。专用 SSH 公钥使用 `restrict,command="/usr/local/libexec/football-receiver"` 前缀，禁用其他登录方式和转发，不要用宝塔账号或 root 密钥。通过可信管理界面核验 SSH 主机公钥，不接受首次连接自动信任。
5. 使用目标域名现有扩展目录单独增加规则，保留原游戏代理、统计和站点文件。检查站点 HTTP/HTTPS 共用规则并确保安装包通过 HTTPS 下载。引入 [football.nginx.conf](football.nginx.conf)。先检查同名路径、原规则、`disable_symlinks`、站点目录访问和文件类型。保留原 `/v1/`、管理端访问限制和证书。使用当前宝塔的 Nginx 检测配置通过后平滑重载；不要公开管理端或内部端口。可按需将域名根路径重定向到 `/download/`，这不是默认行为。
6. 在 GitHub 为 `main` 开启分支保护，限制谁能修改工作流及推送；`production` 环境限定 `main`。在该环境设置变量 `FOOTBALL_HOST`、`FOOTBALL_PORT`（真实 SSH 主机和端口），Secrets `FOOTBALL_KNOWN_HOSTS`（核验过的完整 known_hosts 行，非 22 端口需 `[host]:port`）及 `FOOTBALL_DEPLOY_KEY`（仅此用途的私钥）。最后在**仓库变量**设置 `FOOTBALL_ENABLED=true`。不要在仓库或聊天中保存密钥。首次手动运行 `main`，观察两个 job，验收成功后后续推送自动发布。
7. 接收器限制上传大小、校验 SHA-256、路径、必备文件、数据库标记、发布序号、运行账号和旧版健康。切换后检查本机接口，启动失败时尝试切回基线并重新启动；断电或强制终止仍可能需要人工干预。旧版本保存在 `live/releases`，定期核对磁盘、保留当前与上一个版本并人工归档旧包；不足空间会拒绝更新。暂停发布设置 `FOOTBALL_ENABLED=false`，另行检查正在运行的任务。

## 安卓与下载站

- 本机保留原证书和 DPAPI 保护的口令。每次在 [导出预设](../client/export_presets.cfg) 的 `Football Android` 中同时递增 `version/code` 和 `version/name`，同步更新导出文件名。使用干净已审核的源码，在项目根运行 `powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\tools\export-android.ps1`；打包会读取未被忽略的客户端文件，先检查工作区。不使用 `-CreateKey`，不可用新密钥覆盖旧包。
- 运行 `python tools/test-download.py`（Python 3.11+、Playwright、Chrome）。在 `release-football-cn/packages` 找到版本化 APK 与 `android.json`。验证应用 ID `cn.whysss.football`、正式证书和 SHA-256。将版本化 APK 先上传至 `/srv/football-web/packages/`，验证服务端文件摘要与清单、实际下载大小均一致，再将清单在同目录原子替换为 `android.json`。只公开这两类文件；保留上一版 APK 和清单备份。不要上传密钥、临时导出目录或 USB 包。正式版当前保留原应用名「热血球球换旧版」。
- 独立静态包中 `download/` 对应 `/srv/football-web/live/current/public/download/`（在首次基线准备时安装），`packages/` 对应 `/srv/football-web/packages/`，不能把两者一起解压到现有站点根目录。以后发布代码只更新 `download/`，不会删除已发布 APK。若只上线下载站，可将 `download/` 放在单独的静态根目录并只修改对应的 Nginx `root`，无需重启游戏；首次自动发布前再切换到统一目录。
- 验收：HTTPS 打开 `/download/`，安卓真机实际下载、核对大小及签名，iOS 无下载链接；`/play/` 进入登录，`index.wasm` 响应 `application/wasm`，`/v1/wallet` 未登录为 401。只有 APK 的 HEAD 与清单大小一致才会显示可下载。检查旧版更新、新账号注册与登录时只使用专用测试账号。
