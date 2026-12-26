# 球员信息管理后台实现计划

> 面向执行代理：使用 subagent-driven-development（推荐）或 executing-plans 逐项执行。每个任务先写测试、确认失败，再实现并验证；步骤使用复选框跟踪。

**目标：** 在 `admin/` 实现左侧菜单、右侧业务页面的球员版本资料管理后台，支持真实数据库增删改查、十二种详细位置中最多三选，以及自动生成位置英文缩写。

**架构：** Vue 3、TypeScript、Element Plus 负责后台界面，现有 Go 服务新增独立管理认证和 `/admin/api`。版本身份沿用现有表，基础资料新增表，真实游戏快照改为读取该表；固定训练演练继续使用固定配置。详细位置不替换旧比赛位置，现有 `/v1` 响应字段保持兼容。

**技术栈：** Vue 3、Element Plus、Vite、Vitest、Vue Test Utils、Go 1.26、Gin、GORM、SQLite；保留 MySQL 方言兼容，但本次只用临时 SQLite 验证。

---

## 执行约束和已确认基线

- 设计依据：`docs/superpowers/specs/2026-12-18-admin-player-management-design.md`，已获用户确认。
- 工作目录不是 Git 仓库：不初始化 Git，不创建 worktree，不提交。以每项测试结果和文件清单作为检查点。
- 不打开、不迁移、不复制后写回 `server/football-demo.db`，不连接 MySQL。浏览器联调用独立临时库和随机本机端口，不能复用 8080 的游戏服务。
- 当前 Node 为 `v24.15.0`、npm 为 `11.12.1`。Go 不在默认 PATH，已验证工具链为 `$env:TEMP\opencode\football-go-toolchain\go\bin\go.exe`，版本 `go1.26.6`。
- 本轮规划前已在 `server/` 执行 `go test -count=1 ./...`，五个 Go 包均通过；这不是 Godot 图形联调通过的证明。
- 修改文件一律使用 apply_patch；执行命令前确认工作目录。依赖安装前确认 `admin/` 存在。

以下命令默认在根目录运行，除非写明其他工作目录：

```powershell
$env:Path="$env:TEMP\opencode\football-go-toolchain\go\bin;$env:Path"
go -C server test -count=1 ./...
```

## 文件责任划分

| 文件 | 职责 |
| --- | --- |
| `server/internal/game/positions.go`、`positions_test.go` | 位置字典、合法性、旧分类映射、派生展示 |
| `server/internal/game/catalog_models.go` | 持久化资料模型、管理输入与输出类型 |
| `server/internal/game/catalog_migration.go`、`catalog_migration_test.go` | 资料补齐、默认值迁移、幂等与保留编辑测试 |
| `server/internal/game/catalog_read.go` | 列表、详情、分页、字面关键词与位置筛选 |
| `server/internal/game/catalog_write.go`、`catalog_test.go` | 参数校验、新增编辑删除、引用保护与事务测试 |
| `server/internal/game/models.go` | 将新表接入迁移，允许修改种子的非身份资料 |
| `server/internal/game/stats.go`、`account.go` | 用数据库资料构造真实快照，保持原有计算公式 |
| `server/internal/game/actions.go` | 招募创建实例前与目录删除使用相同版本行锁 |
| `server/internal/game/account_test.go`、`equipment_test.go`、`practice_test.go` | 更新显式资料注入，保留原行为断言 |
| `server/internal/api/admin_auth.go`、`admin_auth_test.go` | 独立管理会话、令牌摘要、过期与撤销 |
| `server/internal/api/admin.go`、`admin_test.go` | 管理路由、认证中间件、查询和请求解码 |
| `server/internal/api/admin_static.go`、`admin_static_test.go` | `/admin/` 页面与构建资产、安全路径处理 |
| `server/internal/api/api.go` | 保持旧调用兼容的可选管理配置入口 |
| `server/cmd/football/main.go`、`main_test.go` | 环境变量装配、启动目录和持久化回归 |
| `server/cmd/football/admin_browser_test.go` | 只在显式启用时启动临时库浏览器联调夹具 |
| `admin/package.json`、`package-lock.json`、`.gitignore`、`index.html` | 独立前端工程及依赖锁 |
| `admin/vite.config.ts`、`tsconfig.json`、`src/env.d.ts` | Vue、TypeScript、测试、代理与 `/admin/` 基路径 |
| `admin/src/main.ts`、`App.vue`、`style.css` | 应用入口、认证状态与左菜单右内容布局 |
| `admin/src/types.ts`、`api.ts`、`api.test.ts` | 与 Go 一致的协议、内存令牌、错误处理 |
| `admin/src/validation.ts`、`validation.test.ts` | 表单校验、缩写和写入请求构造 |
| `admin/src/components/AdminLogin.vue` | 独立管理员登录 |
| `admin/src/components/PlayerEditor.vue`、`PlayerEditor.test.ts` | 新增编辑弹窗、三位置限制及错误保留 |
| `admin/src/views/PlayersPage.vue`、`PlayersPage.test.ts` | 查询表格、分页、详情加载和删除确认 |
| `admin/README.md`、`server/README.md` | 启动、认证、备份和验证说明 |

## 固定协议

管理响应使用下列结构；详细位置只出现在管理接口，不给现有 `version_profiles` 增加字段：

```typescript
export interface PositionOption {
  group: string
  name: string
  code: string
}

export interface PlayerFields {
  name: string
  quality: number
  positions: string[]
  rating: number
  level: number
  country: string
  club: string
  base_stats: number[]
  skill: string
  skill_level: number
}

export interface PlayerCreate extends PlayerFields {
  id: number
  player_id: number
  code: string
}

export interface PlayerRecord extends PlayerCreate {
  legacy_position: string
  position_names: string[]
  position_abbreviation: string
  deletable: boolean
  delete_reason: string
}

export interface PlayerPage {
  items: PlayerRecord[]
  total: number
  page: number
  page_size: number
}
```

`PUT` 只接收 `PlayerFields`，不提交身份字段和派生字段。管理登录输入为 `{username,password}`，响应为 `{token}`；位置接口响应为 `{items:PositionOption[]}`；错误格式为 `{error:string}`。新增返回 201 和完整记录，详情和更新返回 200，成功删除及退出返回 204。

查询参数固定为 `keyword`、`quality`、`position`、`page`、`page_size`；缺省第一页、二十条，每页只接受 10、20、50，页码必须为正整数。未知、重复或格式错误的查询参数返回 400。所有管理响应设置 `Cache-Control: no-store`。

### 任务一：位置字典及验证

**文件：** 新增 `server/internal/game/positions.go` 和 `positions_test.go`。

- [ ] **先写失败测试。** 覆盖十二种代码、三个合法、零个/四个/重复/未知非法，并保留选择顺序。

```go
func TestAdminPositions(t *testing.T) {
    if got := PositionOptions(); len(got) != 12 {
        t.Fatalf("位置数：%d", len(got))
    }
    for _, p := range [][]string{{"CF"}, {"CF", "LW", "RW"}, {"CWP", "GK"}} {
        if !validPositions(p) { t.Fatalf("合法位置被拒绝：%v", p) }
    }
    for _, p := range [][]string{nil, {}, {"CF", "CF"}, {"FW"}, {"cf"}, {"CF", "LW", "RW", "CAM"}} {
        if validPositions(p) { t.Fatalf("非法位置被接受：%v", p) }
    }
    if got := legacyPosition("CWP"); got != "DF" { t.Fatal(got) }
    if got := positionAbbreviation([]string{"RW", "CF"}); got != "RW / CF" { t.Fatal(got) }
}
```

- [ ] **运行确认失败。** `go -C server test -run TestAdminPositions -count=1 ./internal/game`，预期缺少新符号，不能因环境错误代替红灯。
- [ ] **实现字典及完整小函数。** `PositionOptions` 返回副本，不能让调用方修改包级切片；名称和分组仅在此维护。

```go
type PositionOption struct {
    Group string `json:"group"`
    Name string `json:"name"`
    Code string `json:"code"`
}

var positionOptions = []PositionOption{
    {"前场", "前锋", "CF"}, {"前场", "左边锋", "LW"}, {"前场", "右边锋", "RW"},
    {"中场", "中前卫", "CM"}, {"中场", "边前卫", "WM"}, {"中场", "前腰", "CAM"}, {"中场", "后腰", "CDM"},
    {"后场", "中后卫", "CB"}, {"后场", "左后卫", "LB"}, {"后场", "右后卫", "RB"},
    {"门将", "门将", "GK"}, {"特例", "自由人", "CWP"},
}

func PositionOptions() []PositionOption { return append([]PositionOption(nil), positionOptions...) }

func validPositions(values []string) bool {
    if len(values) < 1 || len(values) > 3 { return false }
    seen := map[string]bool{}
    for _, value := range values {
        if seen[value] || legacyPosition(value) == "" { return false }
        seen[value] = true
    }
    return true
}

func legacyPosition(code string) string {
    switch code {
    case "CF", "LW", "RW": return "FW"
    case "CM", "WM", "CAM", "CDM": return "MF"
    case "CB", "LB", "RB", "CWP": return "DF"
    case "GK": return "GK"
    default: return ""
    }
}

func positionAbbreviation(values []string) string { return strings.Join(values, " / ") }
```

- [ ] **验证绿灯。** 重跑位置测试，并增加旧分类默认映射与名称派生断言。默认映射严格为 `FW:[CF]`、`MF:[CM]`、`DF:[CB]`、`GK:[GK]`。

### 任务二：资料表、无损迁移与真实快照接入

**文件：** 新增 `catalog_models.go`、`catalog_migration.go`、`catalog_migration_test.go`；修改 `models.go`、`stats.go`、`account.go` 和三个现有测试文件。

- [ ] **先写迁移和数据库来源测试。** 用现有 `database(t)` 创建隔离库，验证已知版本各有一条资料；修改姓名、品质、五维和技能门槛，重复迁移仍保持修改；玩家和卡片数据库行不变。

```go
func TestCatalogMigrationKeepsEdits(t *testing.T) {
    db := database(t)
    check(t, db.Model(&gameVersion{}).Where("id = ?", 101).Update("name", "已编辑梅西").Error)
    check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", 101).
        Updates(map[string]any{"rating": 120, "base_stats": "[199,65,132,101,35]"}).Error)
    check(t, Migrate(db))
    var row gameVersionProfile
    check(t, db.First(&row, "version_id = ?", 101).Error)
    if row.Rating != 120 || row.BaseStats[0] != 199 { t.Fatalf("编辑被覆盖：%+v", row) }
    var version gameVersion
    check(t, db.First(&version, 101).Error)
    if version.Name != "已编辑梅西" { t.Fatal("姓名被覆盖") }
}
```

- [ ] **确认红灯。** `go -C server test -run TestCatalogMigration -count=1 ./internal/game`。
- [ ] **实现显式持久化模型。** 不把切片添加到 `gameVersion` 或 `playerProfile`，两者被现有测试和未命名字段字面量依赖；也不要把未导出的匿名 `playerProfile` 当成可自动迁移的 GORM 嵌入字段。

```go
type gameVersionProfile struct {
    VersionID uint64 `gorm:"primaryKey;autoIncrement:false"`
    Positions []string `gorm:"serializer:json;type:text;not null"`
    Rating int `gorm:"not null"`
    Level int `gorm:"not null"`
    Country string `gorm:"size:64;not null"`
    Club string `gorm:"size:64;not null"`
    BaseStats [5]int `gorm:"serializer:json;type:text;not null"`
    Skill string `gorm:"size:64;not null"`
    SkillLevel int `gorm:"not null"`
}

func (p gameVersionProfile) profile() playerProfile {
    return playerProfile{p.Rating, p.Level, p.Country, p.Club, p.BaseStats, p.Skill, p.SkillLevel}
}
```

- [ ] **接入迁移。** 新表加入 `AutoMigrate`。既有种子存在时只核对 `PlayerID`、`Code`、旧 `Position`，不再把姓名和品质变化当冲突。保留真正身份不一致时的冲突保护。对当前数据库中已存在且在 `playerProfiles` 有配置的版本，创建缺失的资料行，使用 `clause.OnConflict{DoNothing:true}`，不能更新已有资料。
- [ ] **调整真实快照。** 在 `Snapshot` 同一事务内读取资料表，构造 `map[uint64]playerProfile`；将方法签名改为 `populateStats(profiles map[uint64]playerProfile)`，方法内两处 `playerProfiles[...]` 改用传入映射。真实快照不能回退全局映射；资料缺失时不凭空激活技能，卡片激活要求 `p.SkillLevel > 0 && c.Level >= p.SkillLevel`。
- [ ] **显式迁移测试夹具。** `equipment_test.go`、`practice_test.go` 中手工构造的快照调用 `x.populateStats(playerProfiles)`；`account_test.go` 的缺配置测试传空映射。修改 `TestLineupACatalog` 中「改姓名后迁移必须冲突」断言为「迁移成功且保留姓名」，另补身份代码改变仍冲突的测试。
- [ ] **验证兼容。** `go -C server test -count=1 ./internal/game ./internal/api`。必须保留 `TestTeamVersionProfiles` 对恰好八个资料字段的断言，不以放宽字段检查掩盖协议变化。

### 任务三：目录查询、写入与引用保护

**文件：** 扩充 `catalog_models.go`，新增 `catalog_read.go`、`catalog_write.go`、`catalog_test.go`；修改 `actions.go`。

- [ ] **先写失败用例。** 测试版本创建、读取、修改、删除，第二/第三位置筛选，字面 `%`、`_`、`!` 搜索，分页总数，创建第二个互斥品质冲突，以及无效字段不产生半条数据。使用版本 9001、球员 900、自定义代码 `admin-test`，避免占用内置编号。

```go
func TestCatalogCRUD(t *testing.T) {
    s := New(database(t), true)
    input := CreatePlayerInput{
        ID: 9001, PlayerID: 900, Code: "admin-test",
        PlayerFields: PlayerFields{
            Name: "测试球员", Quality: 5, Positions: []string{"CF", "LW", "RW"},
            Rating: 100, Level: 30, Country: "中国", Club: "测试队",
            BaseStats: []int{120, 80, 100, 110, 30}, Skill: "测试射门", SkillLevel: 7,
        },
    }
    created, err := s.CreateCatalogPlayer(input)
    check(t, err)
    if created.PositionAbbreviation != "CF / LW / RW" || created.LegacyPosition != "FW" { t.Fatal(created) }
    page, err := s.ListCatalogPlayers(CatalogQuery{Position: "RW", Page: 1, PageSize: 20})
    check(t, err)
    if page.Total != 1 || page.Items[0].ID != 9001 { t.Fatal(page) }
    input.PlayerFields.Positions = []string{"CWP"}
    updated, err := s.UpdateCatalogPlayer(9001, input.PlayerFields)
    check(t, err)
    if updated.LegacyPosition != "FW" || updated.PositionAbbreviation != "CWP" { t.Fatal(updated) }
    check(t, s.DeleteCatalogPlayer(9001))
    _, err = s.CatalogPlayer(9001)
    wantError(t, err, ErrNotFound)
}
```

- [ ] **确认红灯。** `go -C server test -run TestCatalog -count=1 ./internal/game`。
- [ ] **定义输入输出及错误。** Go 字段与固定协议逐项对应，`PlayerFields.BaseStats` 必须是切片，以便校验恰好五项，写库时才转 `[5]int`；不能让 JSON 解码自动补零或截断。新增 `ErrNotFound`、`ErrProtected`，并让 `publicError` 允许这两种公开哨兵，其余数据库异常仍隐藏。
- [ ] **实现校验。** Trim 姓名、国籍、俱乐部、技能名称后按 Unicode 字符数校验 1～64；版本代码使用 `^[a-z0-9_-]{1,32}$`；两个编号均限制 `1..9007199254740991`；品质 `1..6`；评分和等级 `1..999`；五维 `0..9999`；技能强化门槛 `1..9`；调用任务一的位置校验。未知派生字段在 HTTP 层拒绝，不悄悄忽略。
- [ ] **实现跨方言字面搜索。** 使用绑定参数和显式转义符，不能把搜索内容拼进 SQL。

```go
func literalLike(value string) string {
    r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
    return "%" + r.Replace(value) + "%"
}
```

关键词条件为 `(v.name LIKE ? ESCAPE '!' OR v.code LIKE ? ESCAPE '!')`。详细位置保存在 JSON 文本列，用完整带引号代码进行绑定匹配，如 `p.positions LIKE ?`、参数 `%"RW"%`，不能匹配旧 `position`。筛选和计数使用同一条件；固定 `v.id ASC`，参数化页码和偏移，防止页码乘法溢出。版本资料缺失时不虚构五维，管理详情以明确错误提示，允许通过完整有效的更新补齐。

- [ ] **实现原子写入。** 新增在事务内写版本和资料；更新锁定版本后仅改姓名、品质和资料，保留身份与旧比赛分类，写完重新读取响应；资料缺失时只在提交完整有效表单后补齐。品质互斥及版本唯一冲突统一转换为 `ErrConflict`，采用现有 SQLite/MySQL 错误识别方式。
- [ ] **实现删除锁及保护。** 内置编号集合固定为 1～7、101～105、201～211、301；在没有任何账号时也不可删除。自定义版本在同一事务内获得版本锁、检查球员、卡片及 SQLite 预览登记引用，再依次删除资料和版本。SQLite 先对目标版本执行无值变化 UPDATE 获得写锁，MySQL 用 `FOR UPDATE`；找不到目标返回 `ErrNotFound`。
- [ ] **同步招募路径。** 在 `actions.go` 的 `use` 分支中，插入球员实例前使用同一个版本锁辅助函数确认版本存在。锁顺序说明写在辅助函数旁，既有注册及定向赠卡只引用受保护内置版本。新增并发招募/删除测试，不允许出现悬空玩家记录；不得使用仅限单个 Service 实例的内存互斥锁充当数据库事务保护。
- [ ] **验证绿灯及回归。** `go -C server test -count=1 ./internal/game`。增加触发器模拟资料写入失败，确认版本和资料整体回滚；拒绝操作前后比较玩家、卡片、钱包、装备行。

### 任务四：管理员会话及 HTTP 管理接口

**文件：** 新增 `admin_auth.go`、`admin_auth_test.go`、`admin.go`、`admin_test.go`；小幅修改 `api.go`。

- [ ] **先写鉴权失败测试。** 配置为空返回 503；错误密码 401；玩家令牌不能读目录；管理令牌不能读 `/v1/team`；过期、退出、重新创建会话管理器后旧令牌失效。测试用可注入时钟推进时间，不实际等待八小时。
- [ ] **确认红灯。** `go -C server test -run TestAdmin -count=1 ./internal/api`。
- [ ] **实现独立内存会话。** 配置类型固定为 `AdminOptions{Username,Password,WebDir string}`。会话结构带 mutex、摘要到到期时间映射、`now func() time.Time`；初始化时仅保留配置账号和密码各自的 SHA-256 摘要，登录时对两个输入分别哈希并使用 `subtle.ConstantTimeCompare` 比较。生成 32 字节随机数并 hex 编码，存 SHA-256 摘要，八小时到期，退出删除。登录清理过期会话，检查 `rand.Read` 错误，不限制或撤销其他有效会话；不把口令或原始令牌写日志。
- [ ] **保持旧入口兼容。** `New` 改为 `func New(s *game.Service, options ...AdminOptions) http.Handler`，零选项时管理功能关闭。玩家 `/v1` 中间件和会话数据库完全不动；管理中间件只接受自己的令牌存储。
- [ ] **接入约定的八个路由。** 登录外所有管理路由先鉴权，再执行严格请求解码或严格查询参数解析。使用现有 8192 字节 JSON 解码器，拒绝未知字段、尾随 JSON 和 null 请求体。更新输入不含 ID/Code，path ID 按安全整数规则解析。
- [ ] **实现中文错误映射。** 管理错误不复用含「账号或操作编号冲突」的玩家文案。400 提示必填、位置或数值不符，401 提示管理员登录失效，404 版本不存在，409 唯一/品质冲突或受保护删除，413 请求过大，503 未配置或内部暂不可用；内部 SQL 字符串不出现在响应中。
- [ ] **增加端到端 HTTP 用例。** 使用 `httptest` 和临时 SQLite 登录、新增三位置记录、按第三位置查找、更新、删除；测试四个位置、重复位置、四项或六项五维、请求身份篡改、未知字段、重复查询参数、越界页码和超大请求体。调用原有玩家接口确认兼容。
- [ ] **验证绿灯。** `go -C server test -count=1 ./internal/api ./internal/game`。

### 任务五：前端工程、协议客户端和表单校验

**文件：** 新增 `admin/` 工程配置、`src/types.ts`、`api.ts`、`api.test.ts`、`validation.ts`、`validation.test.ts`。

- [ ] **创建最小测试工程。** 使用 Vue 3、Element Plus 2、Vite 7、Vue 插件 6、TypeScript 5、vue-tsc 3、Vitest 4、Vue Test Utils 2、jsdom 27，安装解析结果写入 `package-lock.json`。`package.json` 脚本固定如下，`.gitignore` 排除 `node_modules/`、`dist/`、coverage 和本地环境文件。

```json
{
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite --host 127.0.0.1",
    "build": "vue-tsc --noEmit && vite build",
    "test": "vitest run"
  },
  "dependencies": {"vue": "^3.5.0", "element-plus": "^2.11.0"},
  "devDependencies": {
    "vite": "^7.0.0", "@vitejs/plugin-vue": "^6.0.0", "typescript": "^5.9.0",
    "vue-tsc": "^3.0.0", "vitest": "^4.0.0", "@vue/test-utils": "^2.4.0", "jsdom": "^27.0.0"
  }
}
```

`tsconfig.json` 开启 strict、ES2022、ESNext、Bundler 模块解析，包含 `src/**/*.ts`、`src/**/*.vue` 和 `vite.config.ts`。Vite 的 `base` 为 `/admin/`，开发服务只监听 `127.0.0.1`，代理仅 `/admin/api` 到 `http://127.0.0.1:8080`，测试环境 jsdom。

- [ ] **先写纯逻辑失败测试。** 位置显示从接口字典生成，不在校验代码重复写十二种名称；验证三位置合法、四位置非法、去重不被静默接受、技能门槛 10 非法、非安全整数编号非法、编辑请求不包含身份或派生字段。

```typescript
import { describe, expect, it } from 'vitest'
import { positionAbbreviation, toUpdatePayload } from './validation'

describe('球员写入请求', () => {
  it('按所选顺序自动生成缩写', () => {
    expect(positionAbbreviation(['RW', 'CF'])).toBe('RW / CF')
  })
  it('更新时不发送身份或展示字段', () => {
    const form = {
      id: 9001, player_id: 900, code: 'admin-test', name: '测试', quality: 5,
      positions: ['CF'], rating: 100, level: 30, country: '中国', club: '测试队',
      base_stats: [120, 80, 100, 110, 30], skill: '射门', skill_level: 7,
      position_abbreviation: 'CF',
    }
    expect(Object.keys(toUpdatePayload(form)).sort()).toEqual([
      'name', 'quality', 'positions', 'rating', 'level', 'country', 'club',
      'base_stats', 'skill', 'skill_level',
    ].sort())
  })
})
```

- [ ] **确认红灯。** 先在 `admin/` 执行 `npm install`，再 `npm test`；预期业务符号未实现导致失败，不能把依赖安装故障当红灯。
- [ ] **实现序列化和共享校验。** `positionAbbreviation(values)` 用 `values.join(' / ')`；`toUpdatePayload` 显式挑选协议中的十个字段并复制两个数组，不通过删除对象属性或直接展开表单传输。创建请求在更新字段基础上添加经过校验的 id/player_id/code。限制与任务三一致，字符串长度用 `Array.from(value).length`，不把 UTF-16 字符串长度当 Unicode 字符数。
- [ ] **实现客户端。** `api.ts` 内部模块变量保存令牌，统一 `/admin/api` 前缀、JSON 编码、Bearer 请求头和 `{error}` 异常；204 不调用 `.json()`。401 清除令牌并通知 App 切换登录状态。登录先清理旧状态，密码和令牌不进入任何浏览器持久化存储。客户端测试 mock fetch，断言头、路径、204、失败文案和 401 通知。
- [ ] **验证绿灯。** 在 `admin/` 执行 `npm test`，纯逻辑和客户端测试均通过，再进入 UI。

### 任务六：登录、布局与球员编辑弹窗

**文件：** 新增 `main.ts`、`App.vue`、`style.css`、`AdminLogin.vue`、`PlayerEditor.vue`、`PlayerEditor.test.ts`。

- [ ] **先写组件失败测试。** 使用 Vue Test Utils 和真实 Element Plus 插件，测试未登录显示登录页；编辑弹窗身份只读；第四位置无法添加；取消后重开无旧数据；保存失败保留输入并允许重试。组件和字段增加稳定的 `data-test` 属性供单元测试和浏览器使用。
- [ ] **确认红灯。** 在 `admin/` 执行 `npm test -- src/components/PlayerEditor.test.ts`。
- [ ] **实现应用骨架。** `App.vue` 根据内存登录状态切换登录页和管理布局，左栏仅「球员信息」菜单，右侧挂载 `PlayersPage`。右上角显示退出按钮；退出接口失败也清理前端令牌及编辑状态。表单密码提交后不保留到业务状态。
- [ ] **实现完整表单。** 弹窗受 `modelValue` 控制，输入含基本信息、位置、五维和技能四个分组；使用深复制的本地表单，不直接改列表对象。默认数值为评分 1、等级 1、五维五个 0、技能门槛 7，其余为空；默认值不是服务端保存成功的替代。打开编辑时先加载详情，加载失败禁用保存，不能用空表单覆盖原资料。
- [ ] **实现位置区域。** 字典由父页面加载并传入，用分组多选和选择上限；缩写用 computed，不能绑定可写输入值。保留选择顺序，不额外排序。核心模板为：

```vue
<el-select v-model="form.positions" multiple :multiple-limit="3" data-test="positions">
  <el-option-group v-for="group in positionGroups" :key="group.name" :label="group.name">
    <el-option v-for="item in group.items" :key="item.code" :label="`${item.name} ${item.code}`" :value="item.code" />
  </el-option-group>
</el-select>
<el-input :model-value="positionAbbreviation(form.positions)" readonly data-test="position-abbreviation" />
<p class="field-hint">最多选择三个位置；详细位置不改变已有比赛分组。</p>
```

- [ ] **实现保存。** 先调用共享校验，失败不请求；保存期间禁用按钮及重复提交。成功 emit `saved` 和关闭事件；服务端错误用弹窗内错误提示，保持整个表单，不能在 finally 中无条件关闭弹窗。取消、保存和编辑加载用打开序号隔离，防止旧详情响应覆盖新打开的表单。
- [ ] **验证绿灯。** 在 `admin/` 执行 `npm test -- src/components/PlayerEditor.test.ts` 和 `npm run build`；补齐尚未创建的视图入口时进入下一任务，不以忽略 TypeScript 错误通过构建。

### 任务七：查询列表、分页与删除交互

**文件：** 新增 `PlayersPage.vue`、`PlayersPage.test.ts`；联通 App 和编辑组件。

- [ ] **先写失败测试。** mock 管理客户端，断言初始第一页、组合筛选请求、位置包含第三位置、条件变化回第一页、错误不显示伪数据、取消删除不调用接口、末条删除回退页码和旧响应不能覆盖新请求。
- [ ] **确认红灯。** 在 `admin/` 执行 `npm test -- src/views/PlayersPage.test.ts`。
- [ ] **实现列表状态。** 区分查询表单和已应用条件，查询按钮/回车应用条件，重置清空条件并回第一页；分页保持已应用条件。显示设计文档全部列表列、总条数、加载/失败/空态；失败时不继续展示可能已过时的数据为当前结果。
- [ ] **实现异步一致性。** 用递增请求号，仅最后一个请求更新列表和 loading；组件卸载后不更新状态。不要因为迟到的旧 401 之外的一般失败覆盖新成功结果。

```typescript
let requestId = 0
async function reload() {
  const current = ++requestId
  loading.value = true
  error.value = ''
  try {
    const result = await listPlayers(appliedQuery.value)
    if (current !== requestId) return
    rows.value = result.items
    total.value = result.total
  } catch (failure) {
    if (current !== requestId) return
    rows.value = []
    total.value = 0
    error.value = failure instanceof Error ? failure.message : '加载球员失败'
  } finally {
    if (current === requestId) loading.value = false
  }
}
```

- [ ] **实现编辑与删除入口。** 新增清空选择；编辑按 ID 加载详情；保存成功刷新当前条件。保护版本仍展示删除不可用原因；可删除版本先用中文二次确认，内容包含 ID 和姓名，取消不提示失败。删除成功后根据剩余总数计算有效页，再刷新；服务端 409 时保留列表并提示实际原因。
- [ ] **验证绿灯。** 在 `admin/` 执行 `npm test` 和 `npm run build`，确认真实组件没有未解决的导入和类型错误。

### 任务八：静态托管、环境配置与隔离浏览器夹具

**文件：** 新增 `admin_static.go`、`admin_static_test.go`、`admin_browser_test.go`；修改 `main.go`、`main_test.go`。

- [ ] **先写路由与静态测试。** 用 `t.TempDir()` 创建最小 index 和 asset：`/admin` 重定向到 `/admin/`，首页和资产可读，不存在的资产 404，目录不能列文件，`..`、编码穿越不能读取目录外文件，未知 `/admin/api` 仍为 JSON 404 而不是 HTML。
- [ ] **确认红灯。** `go -C server test -run 'TestAdmin(Static|Config)' -count=1 ./internal/api ./cmd/football`。
- [ ] **实现受限静态路径。** 只处理 `/admin`、`/admin/`、`/admin/assets/` 文件，不启用目录索引。不要注册 `/admin/*filepath` 再注册 `/admin/api`：Gin 的通配路由会冲突。可使用明确首页路由与 `/admin/assets/*path` 路由，并限制真实文件路径在构建目录内；API 未匹配路由仍保持 API 的 JSON 404 行为。未构建时首页返回中文构建提示和 503。
- [ ] **装配环境变量。** `main.go` 构造 `api.AdminOptions` 并传入 `api.New`；`ADMIN_WEB_DIR` 默认 `../admin/dist`。账号或密码任一未配置时仅关闭管理功能，不改变玩家服务启动行为。保持监听地址 `127.0.0.1:8080`，不新增公网参数和通配 CORS。
- [ ] **添加临时库浏览器夹具。** `TestAdminBrowser` 默认跳过，仅在 `ADMIN_BROWSER_STATE` 指向已存在临时目录内的状态文件、`ADMIN_BROWSER_PASSWORD` 非空时启动。使用 `t.TempDir()` 数据库和 `httptest.NewServer` 随机端口，配置管理员名 `browser-test` 和传入的随机测试密码，静态目录指向已构建的 `admin/dist`。状态文件仅包含 URL，不包含密码；收到同目录 stop 标记后退出，最多等待十分钟，`t.Cleanup` 关闭服务与数据库。只为隔离联调创建测试数据，不使用生产端口或玩家存档。
- [ ] **验证绿灯。** 重跑静态与配置测试，再执行 `go -C server test -count=1 ./...`。

### 任务九：真实联调、回归与交付说明

**文件：** 扩充新测试，新增 `admin/README.md`，更新 `server/README.md`；记录实现结果。

- [ ] **验证数据确实进入游戏。** 在隔离 HTTP 测试创建普通测试账号，记录账号/卡片/装备/钱包原始数据库行，编辑其内置首发版本的五维和技能门槛；再次 `/v1/team` 应使用新值，`/v1/practice` 球员属性与快照一致。资产数据库行保持不变。重复迁移、关闭并重新打开临时 SQLite 后再验证一次；固定演练响应不因编辑而改变。
- [ ] **执行浏览器联调。** 先构建前端，用任务八夹具生成随机端口服务和仅本次进程使用的随机测试密码；浏览器登录后完成三位置新增、自动缩写、四位置限制、编辑保存、按第三位置筛选、分页、取消删除、实际删除、自带版本删除提示、退出和未登录拒绝。缩小窗口检查左菜单、右内容及表格横向滚动。检查控制台和网络错误。结束写 stop 标记并确认夹具进程退出，不遗留服务。
- [ ] **编写运行说明。** 从 `admin/` 执行 `npm ci`、`npm run dev` 或 `npm run build`；说明 Vite 代理和生产 `/admin/` 区别。管理员凭据通过当前 PowerShell 进程的 `ADMIN_USERNAME`、`ADMIN_PASSWORD` 设置，示例用 `Read-Host` 获取用户输入，不给固定默认口令；不把密码写入命令参数。说明刷新需重新登录、八小时会话、仅本机、真实存档升级前停服备份，以及 MySQL 尚未实测。
- [ ] **最终逐项验证。** 下列命令分别在对应工作目录执行，完整保留结果，任何失败先定位原因再修复，不通过删除断言或跳过测试处理。

```powershell
# 工作目录：admin
npm ci
npm test
npm run build

# 工作目录：server，Go 工具链路径已加入 PATH
go test -count=1 ./...
go vet ./...
```

- [ ] **请求独立审查。** 使用 reviewer 只读核对设计覆盖、真实存储、位置校验、认证隔离、静态穿越保护、迁移保留修改及删除并发测试。修复真实问题后重跑受影响测试及最终验证。
- [ ] **交付。** 明确说明已实现功能、实际验证命令、后台访问方式及需要用户自行设置的管理员凭据；说明未触碰现有玩家存档、未实测 MySQL 和 Godot 图形流程。未运行的验证不写成已通过，不承诺已更新现有 `football.exe`，除非实际另行构建并验证。

## 计划自查覆盖

| 设计要求 | 对应任务 |
| --- | --- |
| 左菜单右页面、仅球员信息菜单 | 六、七 |
| 真实新增编辑删除、搜索筛选分页 | 三、四、七 |
| 十二位置、最多三个、缩写自动生成 | 一、五、六 |
| 身份只读与品质互斥 | 三、四、五、六 |
| 基础资料落库、重启保留、游戏读取新值 | 二、九 |
| 旧比赛分类、原接口字段和固定演练兼容 | 二、三、九 |
| 系统版本与引用删除保护、并发安全 | 三、四、七 |
| 独立管理认证、内存令牌、无默认口令 | 四、五、六、八 |
| 请求与静态文件安全 | 四、八 |
| 临时库验证、不接触玩家存档 | 全部测试、八、九 |
| 构建、服务端回归、运行说明 | 八、九 |

本计划的执行检查点为：位置规则通过 → 数据库资料接入且原测试通过 → 目录及鉴权 API 通过 → 前端通过 → 隔离浏览器和最终回归通过。前后端共享上文固定协议，执行中不得自行更名造成字段漂移。

## 执行结果（2026-12-18）

用户选择当前会话逐项执行，未将实现工作委派给子代理；另有独立只读审查。当前目录非 Git 仓库，未创建 worktree、初始化仓库或提交。

- [x] 任务一：位置字典及验证。
- [x] 任务二：资料表、无损迁移与真实快照接入。
- [x] 任务三：目录查询、写入与引用保护。
- [x] 任务四：管理员会话及 HTTP 管理接口。
- [x] 任务五：前端工程、协议客户端和表单校验。
- [x] 任务六：登录、布局与球员编辑弹窗。
- [x] 任务七：查询列表、分页与删除交互。
- [x] 任务八：静态托管、环境配置与隔离浏览器夹具。
- [x] 任务九：真实联调、回归与交付说明。

新增 `admin_decode.go` 单独承担严格管理请求解码，新增纯组件兼容测试记录真实 Teleport 挂载要求。首次依赖安装因 npm 元数据网络延迟超时，延长安装窗口后成功；未跳过依赖或业务测试。Vue Test Utils 间接依赖使用两项定向版本覆盖消除安全公告。

独立审查后的两项修复均先补充失败回归：合法全零五维不再视为缺失资料；未落库的系统保留编号不能作为自定义版本创建。加强并发测试结果断言，并补充重开库后资产原始行及战报属性验证。复审通过，详见 `docs/superpowers/admin-player-management-verification.md`。

没有打开玩家现有 SQLite，没有连接 MySQL，没有运行 Godot 图形联调，没有覆盖原 `server/football.exe`。日常运行使用新版 Go 源码或由使用者自行构建可执行文件，管理员凭据由使用者通过当前进程环境变量设置，不提供默认口令。
