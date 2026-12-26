# Windows 本机 SQLite 目录升级与恢复

仅限本机可信磁盘，使用独占的工作目录和已存在的文件夹。以下为示例路径，在 `server` 下操作。不要使用共享盘、同步目录、链接或真实在线库试跑。不要在迁移过程中替换文件或目录。备份、演练库和报告按敏感存档保护，留足内存及磁盘空间（快照会读入内存）。

1. 与管理员确认维护窗口，正常退出游戏、后台、服务及所有访问库的工具，阻止自动重启。命令不结束进程；`-offline` 是人工确认，写锁不能证明空闲服务已关闭。不能确认则停止。不要删除 WAL、SHM 或 journal。
2. 使用新版本命令只读预检。只接受已有 SQLite 文件，不带 `-demo` 或 `-migrate`，不启动服务。SQLite 读取 WAL 时可能需要目录内共享内存文件。每次选全新的输出名。

```powershell
go run ./cmd/football -catalog preflight -db C:\work\legacy.db -report C:\work\review.json
```

3. 确认退出码为零、`ready=true`、`already_unified=false`，逐项审阅 `replacements`、统计、源和绑定摘要。冲突报告不是升级凭证；未知后台改动、孤儿引用或不符预期均停止调查。取得授权后填写 `input_sha256`。从可信发布记录核对与该库匹配的旧程序及其 SHA-256，不要使用新程序或临时构建代替。工具校验字节摘要，不执行旧程序，也不能自行判定版本兼容性。

```powershell
go run ./cmd/football -catalog upgrade -offline -db C:\work\legacy.db -input-sha256 '<已审阅的input_sha256>' -old-exe C:\work\old.exe -old-sha256 '<可信旧程序SHA256>' -backup C:\work\before.db -dry-run C:\work\trial.db -report C:\work\upgrade.json
```

4. `-dry-run` 是本次显式升级必经的演练库路径，**不是仅演练开关**。命令排他创建一致快照 `before.db`、旧程序 `before.db.exe`、恢复摘要 `before.db.json`。从备份恢复到演练路径，检查完整性、升级并重开验证，随后在源库写锁内复核快照与业务状态，事务提交。备份清单、演练库及残留文件均不代表正式成功。仅退出码零且正式报告 `applied=true` 表示完成。保持停写，另用新报告名重新预检确认 `already_unified=true`、`ready=true` 和统计一致，验收后才按原方式启动。

## 手工恢复

失败保持停写。锁或漂移应查明原因后重新预检、审批，使用新输出名。事务中断或报告落盘失败时不能仅凭报告缺失判断未提交，先重新只读预检。不要直接用演练库替换存档。

1. **仅在尚未开放新写入时**，经批准恢复。保留当前库与所有同名 `-wal`、`-shm`、`-journal` 和当前程序，停服后整体隔离，切勿混用新旧附属文件。保留原备份不动。
2. 对 `before.db` 和 `before.db.exe` 分别执行 `Get-FileHash -Algorithm SHA256 -LiteralPath <路径>`，与独立保管的 `before.db.json` 中 `database_sha256`、`exe_sha256` 及已核实的旧版摘要核对。任何缺失或不符立即停止。
3. 复制这对文件至全新空目录，恢复旧程序原名和它期望的数据库名（演示模式为工作目录下的 `football-demo.db`）。复查副本哈希。用新工具对该恢复副本执行上述只读预检，确认旧状态、统计和替换项与原预检一致。按旧发布方式使用匹配的旧程序和工作目录，隔离验证账号、卡片及日志，再恢复访问。不要用新源码启动器启动旧库。
4. **一旦开放新写入，不自动回滚，也不得直接覆盖现库。** 重新停写，单独保存当前一致快照与日志，人工核对增量并安排前向修复或经批准的数据合并。此流程不适用于 MySQL。
