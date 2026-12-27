# 技能动画工作室 · 首个实景样例

入口：技能管理 → 选择已配置技能的球员版本 → 技能展示动画。技能配置与动画分开保存。先保存技能名称、触发动作，再创作动画。`skills.view` 可查阅，`skills.edit` 可生成、保存、审核发布和撤回。请勿在描述中填写敏感信息。

## 验收步骤

1. 无远程模型时选「本地样例」，输入「罗花圈，七人鞠躬后回场」。本地仅组合受支持的关键词，不冒充 AI，未接入图片生成。首版复用比赛球场、角色、足球、镜头与现有过场，新增特效为引擎绘制。
2. 按 0.5×、暂停、拖动或点分镜定位。保存 V1 后输入「加蓝色闪电，更强」，继续修改并保存 V2。选回 V1 即可恢复，另存为新版本不会覆盖旧版。每个技能保留最近 20 个快照；当前实战快照独立保存。编号是修订号，发布、撤回也会递增。
3. 确认引擎已就绪，检查分镜与结果，再审核发布。只有保存过且匹配当前已启用技能名称、版本和触发方式的版本能发布。发布不会启用技能或调整数值。版本冲突请重新打开并核对。撤回后下一次拉取恢复默认；已载入的回放不热切换。
4. 实战按战报事件决定何时播放，不改判定、时间或结果。分镜为示意动作而非历史场上坐标复刻。无匹配、资源失败、动态轨道繁忙时以原比赛为准。

## 罗花圈短开场与结果动作

1. 选择拦截技能，先核对「概率与伤害」。需要互斥时打开「三选一」，或点「罗花圈比例」填入倒地 50%、受伤 30%、伤退 20%。拦截模板选择对位球员一人，受伤降幅必须另设为 1–100%。模板只填表，保存技能后才生效，不能靠发布动画更改数值。
2. 每名目标判定一次，配置总和须等于 100%。防护削减的概率不转移给其他结果，抵抗成功可能无命中。受伤翻滚属受伤效果，不重复播倒地。未选此模式的技能保留旧判定：倒地独立，可和受伤叠加，演出优先受伤。
3. 技能展示动画 → 套用原版罗花圈：逼近 1350 ms → 七人鞠躬 1900 ms → 回场断球 480 ms。点「无命中」「倒地起身」「受伤翻滚」「伤退抬离」分别预览，默认合计 3.73、6.13、7.83、9.83 秒。单个结尾可以修改时长（1000–7000 ms）、颜色、强度和台词，独立于公共段的 10 秒上限。动作时长不改变比赛状态持续时间。
4. 旧分镜没有 `outcomes`，按原规则播放。新分镜的 `outcomes.down/injury/exit` 均为 `{ms,color,power,text}`；预览桥使用 `outcome` 选择结尾。实战按 `contact_results` 中的施法者、目标及时间精确匹配，不再次抽取。未命中、战报缺失、歧义或随机目标不是事件对手时，只播公共段。传球和盯防不向队友演示伤害。
5. 保存动画草稿后单独审核。服务端和新版 Web/客户端需配套发布；复用原有 JSON 存储，无需新增数据库表。向已配置模型续改时会携带现有三个结尾，结果不完整或越界则保留原稿。

## 精调单镜（无需重新调用模型）

- 打开已保存版本或生成一份分镜，点下方镜头卡，播放暂停于该镜开头。修改画面、强度、颜色、时长或台词后，离开输入框确认修改，画面定位到该镜中段；重播查看整段。
- 中间镜头可更换效果、前后移动或删除；至少保留 1 个中间镜。首镜接近与末镜回场不能改成别的画面。后加一镜默认插入特写；选中回场时插入在回场之前。余量不足 300 毫秒或已达 8 镜不可再加。总长最多 10 秒。
- 手改只产生未保存的草稿，不会更新历史或实战。撤销改稿只退最近一次操作，不发起 AI 调用。保存后如需实战应用，仍须单独审核发布。

## 服务端与发布

- 官方 DeepSeek：仅在服务端设置 `SKILL_AI_PROVIDER=deepseek`，由密钥管理注入 `SKILL_AI_KEY`；默认 `deepseek-flash`，可用 `SKILL_AI_MODEL` 指定。固定请求 `https://api.deepseek.com/chat/completions`，忽略 `SKILL_AI_URL`。切换供应商时同时更换配套密钥。使用 JSON 模式、非思考模式，最多输出 1600 token。参考 [官方接口](https://api-docs.deepseek.com/zh-cn/api/create-chat-completion/) 和 [JSON 模式](https://api-docs.deepseek.com/zh-cn/guides/json_mode/)。
- 其他兼容服务：`SKILL_AI_PROVIDER=compatible` 或留空，设置 `SKILL_AI_URL`（完整 Chat Completions 地址，HTTPS；只有本地回环允许 HTTP）、`SKILL_AI_MODEL`，按需注入 `SKILL_AI_KEY`。勿把密钥放入代码、前端、地址或聊天。界面所示服务商仅指已配置，不代表联网成功。
- 模型超时 22 秒（HTTP 写超时 30 秒），并发最多 2，无自动付费重试。只发送技能名、触发方式、原分镜和本次指令。鉴权、余额、限流、超时或非法 JSON 不替换当前版本。费用上限在供应商处设置。真实调用需另行授权与配置。本轮测试使用本地模拟端点，不代表真实模型质量。
- 使用射门技能，输入「旋风蓄力，火焰射门」，检查风带分层和火焰跟球。继续改稿后可点「撤销改稿」恢复上一次分镜，不再调用模型。仅保留一步，保存、切换历史或关闭窗口后清空。若要长久保留请先保存草稿。特效不能把其他触发类型改成射门。
- 管理端同源 `GET /admin/studio/index.html?skill_studio=1` 映射正式包 `admin` 同级的 `public/play`。开发时设置 `SKILL_WEB_DIR` 指向对应版本 Godot Web 导出目录。仅开放指定静态资源。控制桥 `window.__skillStudio` 传 JSON 字符串 `seq,plan,playing,speed,seek_ms`；引擎反馈 `__skillStudioReady`、`__skillStudioTime`。无需向 iframe 传管理员会话。
- 新表 `skill_animations`（主键 id、revision、history、published）需先迁移。版本标记 `starter-vouchers-packs-110-111-admin-rbac-animations-v3`。不要直接推送触发生产部署：先取得生产改库授权、完成备份恢复演练、核验专用迁移后才更新标记并发布；旧客户端需更新以支持动画。
- 管理 API：`GET/PUT /admin/api/skills/:id/animation`、`POST /admin/api/skills/:id/animation/generate`。公开 `GET /v1/skill-animations` 仅返回有效审核分镜，不返回操作人、草稿或创作指令。不要把未公开信息写入公开字幕。
- 协议 v1：`{version,skill_id,name,trigger,scenes}`；3–8 镜、总计最多 10 秒，首镜 approach、末镜 return，中间允许 focus、wreath、aura、lightning、wolf、wind、fire、impact、shockwave。每镜包含 `kind,ms(300–2500),power(1–5),color(#RRGGBB),text(最多24字)`，模型无法提交任意代码和资源路径。

## 测试

- admin：`node node_modules/vitest/vitest.mjs run SkillStudio SkillsPage`，`npm run build`。
- server：`go test ./internal/api -run '^Test(Studio|AdminRBAC|AdminStatic)' -count=1`（模拟本地模型及内存库）。
- client：Godot 4.5.1 `--headless --path client --script res://tests/skill_studio.gd`。浏览器联调用 `TestAdminBrowser` 隔离库和本机随机端口，勿连接正式库。