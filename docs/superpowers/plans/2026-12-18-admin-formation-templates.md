# 后台字体调整与阵型模板管理实现计划

> 面向执行代理：使用 executing-plans 在当前会话逐项执行，先写失败测试再实现。用户已确认书面设计并要求继续；沿用其此前选择的当前会话执行方式，无需再次询问执行方式。

**目标：** 放大后台字体，并交付可拖拽编辑、真实持久化、自动命名和克制对照预览的公共阵型模板管理。

**架构：** 在现有管理员会话和 Vue 布局中增加菜单；独立 formation 业务模块负责七人规则、序号分配、关系保护和示例属性计算。模板与账号资产分离，本轮不调用或修改比赛模拟；预览仅使用服务端保存的模板。

**技术栈：** Vue 3、TypeScript、Element Plus、Vitest、Go、Gin、GORM、临时 SQLite；保留现有 MySQL 迁移流程，不连接远程数据库。

---

## 执行约束

### 执行结果（2026-12-18）

以下分步保留为原始 TDD 执行方案，完成情况以此记录和 `../admin-formation-management-verification.md` 为准：

| 任务 | 结果 |
| --- | --- |
| 一：纯规则与数值 | 已完成，含七人、命名、位置交集及最终单次取整测试 |
| 二：存储与引用 | 已完成，含临时库重开、并发、失败回滚及引用竞争测试；MySQL 方言 DryRun 检查保留字引用 |
| 三：严格接口与预览 | 已完成，使用现有管理员鉴权，不改实战 |
| 四：字体与球场 | 已完成，实际拖拽、40px 控件和主要 16px/辅助至少 14px 验收 |
| 五：编辑及预览 | 已完成，含真实关闭取消、失败保留、过期响应和重复保存测试 |
| 六：列表和菜单 | 已完成，含资源重试、同步刷新、引用保护与未保存离开保护 |
| 七：隔离与审查 | 已完成，前端 78 项、Go 五包全测、vet、audit 与构建通过；两轮只读审查通过 |
| 八：文档及本机更新 | 已完成，原 8080 服务检查时已停止，备份并验证 SHA256 后沿用用户凭据启动新版；真实库未创建验收模板 |

注意：下面执行约束仍适用；未验证真实 MySQL、Godot 阵型选择或实际比赛接入。

- 依据：`docs/superpowers/specs/2026-12-18-admin-formation-templates-design.md`。
- 非 Git 仓库，无 CodeGraph：不用 worktree、不初始化、不提交。先检查当前文件，保留用户其他修改。
- 所有测试使用内存或临时数据库；不对正在运行的 `server/football-demo.db` 做开发测试。
- Go 命令使用 `$env:TEMP\opencode\football-go-toolchain\go\bin\go.exe`，前端在 `admin/` 执行 npm。
- 主功能及回归全部通过后才升级用户正在运行的本机服务：确认进程归属、停服、备份并校验、构建新版、沿用本机凭据启动。不能将测试账号或默认口令写入源码。

## 文件结构和固定协议

服务端新增：
- `server/internal/game/formation_types.go`：请求、输出及五类持久化记录。
- `formation_rules.go`、`formation_rules_test.go`：校验、前中后人数、字母后缀、位置交集和属性计算。
- `formation_store.go`、`formation_store_test.go`：迁移、锁、命名、写入、复制、删除、读事务。
- `formation_preview.go`：双模板只读预览。
- `server/internal/api/admin_formations.go`、`admin_formations_test.go`：管理路由和中文错误。
- `server/internal/api/strict_json.go`：仅新接口使用的递归严格 JSON 解码。
- 修改 `models.go` 接入迁移、`admin.go` 接入已经鉴权的路由，不改变玩家协议。

前端新增：
- `admin/src/formations/types.ts`、`api.ts`、`rules.ts`、`rules.test.ts`：协议、接口及表单纯逻辑。
- `FormationPitch.vue`、`FormationPitch.test.ts`：响应式球场、选择和 pointer 坐标换算。
- `FormationEditor.vue`、`FormationEditor.test.ts`：详情、七站位表单、规则、保存及丢弃保护。
- `FormationPreview.vue`：双模板选择和服务端计算结果。
- `admin/src/views/FormationsPage.vue`、`FormationsPage.test.ts`：筛选、分页及所有操作。
- 修改 `App.vue` 为两个菜单，修改 `api.ts` 导出原 authenticated request，重写格式化的 `style.css` 并新增 `formations.css`。
- 补充 `admin/README.md` 和验证记录。

```typescript
type Zone = 'goalkeeper' | 'front' | 'midfield' | 'back'
type Scope = 'all' | Zone
type Stat = 'attack' | 'defense' | 'organization' | 'physical' | 'keeping'
interface Slot { slot_id: number; zone: Zone; label: string; x: number; y: number; allowed_positions: string[] }
interface Bonus { scope: Scope; stat: Stat; percent: number }
interface Counter extends Bonus { target_formation_id: number }
interface FormationInput { enabled: boolean; description: string; slots: Slot[]; bonuses: Bonus[]; counters: Counter[] }
interface Formation extends FormationInput { id: number; name: string; front_count: number; midfield_count: number; back_count: number; referenced_by: {id:number;name:string}[] }
// 列表 {items:Formation[],total:number,page:number,page_size:number}
// options {items:{id:number,name:string,enabled:boolean}[]}
// preview请求 {left_id:number,right_id:number,base_stats:number[5]}
// preview响应 {left:{formation:Formation,slots:SlotPreview[],matched_rules:Counter[]},right:同结构}
// SlotPreview {slot_id,label,zone,base_stats,bonus_percent,reduction_percent,final_stats}，五维均为五项数组。
```

接口路径与设计一致，列表查询为 `keyword`、`enabled=true/false`、`page`、`page_size`。只接受十/二十/五十条，数字不溢出；严格拒绝重复、未知、非法查询。保存顶层五字段全部必需；空规则用 `[]` 而非 null。复制接口接受 `{}`。本期模板无手填名称或代码。

## 任务一：七人模板、命名和数值纯逻辑

**文件：** `formation_types.go`、`formation_rules.go`、`formation_rules_test.go`。

- [ ] 先写 `TestFormationRules`：七槽、单 GK、至少一后场、未知 zone、重复编号、非法坐标、距离小于四十、GK 类型限制、无允许类型、重复规则拒绝。合法 0-5-1 和跨区允许 CF 均接受。
- [ ] 执行 `go test -run TestFormationRules -count=1 ./internal/game`，确认缺少业务能力而失败。
- [ ] 实现权威校验：description≤500、label 1～32 字符；编号 1～7；坐标 0～1000/0～600；bonus最多25、counter最多100、百分比整数1～100；不偷偷修正无效请求。
- [ ] 加入并执行明确命名测试：

```go
func TestFormationSuffix(t *testing.T) {
 for n,want:=range map[uint64]string{1:"A",2:"B",26:"Z",27:"AA",52:"AZ",53:"BA"} {
  if got:=formationSuffix(n);got!=want {t.Fatalf("%d: %s",n,got)}
 }
}
```

- [ ] 数值用例先红后绿，计算仅一次取整：

```go
func TestFormationAttribute(t *testing.T) {
 if got:=formationAttribute(100,20,10);got!=108 {t.Fatal(got)}
 if got:=formationAttribute(101,5,10);got!=95 {t.Fatal(got)}
 if got:=formationAttribute(100,20,130);got!=0 {t.Fatal(got)}
}
```

- [ ] 复跑上述所有测试通过。位置资格用两数组交集，不把某站位的球员类型用于人数统计。

## 任务二：事务持久化、序号及引用保护

**文件：** `formation_store.go`、`formation_store_test.go`、`models.go`。

- [ ] 写失败测试：初始无模板，新增 A、复制 B、删除后新增 C；更改布局内类型不改名，改人数重分配；重迁移不覆盖；Z 后 AA；并发不重号；目标存在且不能自指；被引用删除409。
- [ ] 执行 `go test -run TestFormationStore -count=1 ./internal/game` 确认失败。
- [ ] 使用模板、站位、增益、克制、序号五类表。站位 allowed_positions 用 JSON 文本，引用关系用独立列。序号表保存组合计数；另设固定键的序号行作所有模板写事务的数据库互斥门（SQLite 无值 UPDATE、MySQL FOR UPDATE）。不以单服务内存锁代替同步；全局门保证分配、目标验证与删除保护原子一致。
- [ ] 写入流程固定：获得门锁 → 读取现状 → 完整校验 → 验证克制目标 → 必要时分配名称 → 原子保存主记录及子记录 → 返回完整详情。更新名单不依赖展示名称，目标ID稳定。
- [ ] 列表在读事务内返回同一条件的total及记录，关键词字面LIKE复用转义；详情带 `referenced_by`；options仅身份名称状态。删除先检查克制来源，清理自己的子记录，不清理序号；复制默认停用。
- [ ] 模拟子表写失败的触发器，断言主表和序号事务回滚；并发测试必须检查双方错误而非吞掉。使用文件临时库并关闭重开验证。
- [ ] 运行 `go test -count=1 ./internal/game`。

## 任务三：服务端双模板预览与严格管理接口

**文件：** `formation_preview.go`、`admin_formations.go`、`strict_json.go` 和对应测试；`admin.go`。

- [ ] 写失败接口测试：鉴权、CRUD、复制、筛选、options、引用保护、名称变化、真实预览108；递归未知字段、重复键、大小写别名、null、尾随JSON、32KiB上限，原球员8KiB不变。
- [ ] 运行 `go test -run TestAdminFormation -count=1 ./internal/api` 确认失败。
- [ ] 递归解码采用已知目标类型的反射字段表：逐字段精确名称、拒绝重复和缺字段；递归数组及结构；禁止null、限制深度、严格EOF和UTF8，再json.Unmarshal。仅阵型接口32KiB，不能改弱原球员路径。
- [ ] 路由在原鉴权 g 上注册。错误类型包裹 `ErrInvalid`/`ErrNotFound`/`ErrConflict`，提供经过业务层控制的中文理由；不把任意DB异常内容暴露出去。
- [ ] 预览在同一事务读左右模板，按各槽zone累加本方bonus及对方针对本模板ID的counter；克制封顶100，双边独立计算。返回计算明细，不写表、不调用match。
- [ ] 命名、引用、无效目标和玩家资产零变更测试通过；运行 `go test -count=1 ./internal/api ./internal/game`。

## 任务四：前端规则、球场和大字号

**文件：** `formations/types.ts`、`api.ts`、`rules.ts`、`rules.test.ts`、`FormationPitch.vue`、`FormationPitch.test.ts`；`style.css`、`formations.css`。

- [ ] 写纯逻辑测试：默认1-4-1、位置交集、人数按zone、与后端同范围验证、clone深拷贝、只发送写字段。新增球场测试验证按bounding rect比例转换：显示500×300区域，中心pointer位置转为500×300逻辑坐标；边界clamp不越界。
- [ ] `npm test -- src/formations` 确认失败，再实现。复用原Bearer request，formation客户端不另存令牌。
- [ ] 默认七槽坐标：GK(60,300)、后场(230,300)、中场(450,100/230/370/500)、前场(780,300)。编号1～7，允许类型由字典配置。
- [ ] 球场SVG viewBox `0 0 1000 600`，pointer capture和取消/结束处理，点击选择，emit坐标更新；数值输入提供等价操作，不依据鼠标位置偷偷改zone。
- [ ] 重排现有CSS，不用zoom：基础16px、辅助14px、标题26px、控件40px；补齐Element Plus变量及组件选择器，保持球员界面功能；新布局900px时改为上下排列。
- [ ] 纯逻辑与球场测试绿灯。实际字号最后用浏览器computed style验证，不用截图代替断言。

## 任务五：编辑器与双阵型预览UI

**文件：** `FormationEditor.vue`、`FormationEditor.test.ts`、`FormationPreview.vue`。

- [ ] 写组件失败测试：详情失败不可保存、未保存确认、保持名称或组合变化提示、第五个允许类型可选、GK约束、保存失败留输入、过时详情不覆盖、重复提交禁止。
- [ ] 实现大弹窗（桌面球场＋表单，窄屏上下），七个槽选择、label/zone/坐标/allowed输入。bonus及counter可新增删除；scope/stat下拉；目标选择显示状态、排除自身；以稳定ID绑定。
- [ ] top-level完整输入提交，不传自动名称、引用列表等派生值；保存成功才关闭。dirty快照判断，关闭和切换菜单都必须经丢弃确认；会话失效由全局清理，不阻拦退出。
- [ ] 预览独立弹窗，选择两个已保存ID及一组示例五维，提交后服务端返回站位明细表，清楚标示示例和未接实战；选择改变即清旧结果、隔离旧请求；禁止将编辑中未保存状态冒充已保存结果。
- [ ] `npm test -- src/formations` 通过。

## 任务六：列表、菜单和客户端交互

**文件：** `FormationsPage.vue`、`FormationsPage.test.ts`、`App.vue`。

- [ ] 写失败测试：新增菜单、切换标题、列表筛选/分页、复制后新名称、启用和停用、引用删除说明、取消不发请求、末页回退和异步过期保护。
- [ ] 接入列表/选项刷新、编辑弹窗、复制/删除确认、启用更新完整详情，清楚说明启用不是实战生效。只采用最新响应，onUnmount失效；所有错误可见。
- [ ] App增加activeMenu、动态面包屑和页面，不强行切换造成未保存数据丢失；通过页面暴露的离开确认函数实现切换前检查。
- [ ] `npm test` 和 `npm run build` 通过；保留既有球员测试。

## 任务七：隔离联调与独立审查

- [ ] `TestAdminBrowser` 启动临时库随机端口，使用全新状态路径和stop标记，不复用过期夹具；通过Win32_Process启动避免执行环境清理子进程。
- [ ] 浏览器新增1-4-1-A，复制B，给一方配置全队进攻20%，另一方针对其进攻克制10%，预览确认108；验证目标删除被阻止、解除后可删除、改人数自动改名、拖动真实坐标及数值等价、窄屏和球员页面字体。
- [ ] 断言主文字computed16px、辅助≥14px，检查无意外console/network错误，保存截图到docs，最后停止临时服务。
- [ ] 独立reviewer只读审查，不委派实现；修复经核验的真实问题，每项新增失败用例再改代码。
- [ ] 执行 `npm test`、`npm run build`、`npm audit`、`go test -count=1 ./...`、`go vet ./...`，任何未执行验证不可声称通过。

## 任务八：文档、上线本机与交付

- [ ] 在admin README说明模板规则、序号/引用、计算顺序、示例不读账号、尚未接入游戏。
- [ ] 更新设计/计划执行记录与验证记录，不谎称验证MySQL或Godot。
- [ ] 识别本机8080进程并确认是先前启动的本项目；构建新版到临时目录，停止该进程、备份现库并核对SHA256。继承先前用户指定的本机凭据，启动新服务，验证登录、页面、球员列表和阵型列表；真实库不新增验收测试模板。
- [ ] 报告访问地址、实际结果、备份路径和范围限制。非Git工作区不创建提交或PR。

## 自查覆盖

字体→任务四/七；七槽与资格→一/四/五；名称并发与不复用→二；真实存储与引用→二/三；增益克制→一/三/五；严格认证→三；交互和菜单→五/六；隔离测试和运行中服务保护→七/八。所有字段名与固定协议一致。
