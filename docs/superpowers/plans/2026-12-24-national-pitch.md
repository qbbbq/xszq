# 国家挑战赛体育场布阵实施计划

目标：按同日 national-pitch-design.md 替换行式选人。Vue 3、TypeScript、Vitest；整期草稿是唯一持久化入口，不改变后台 API。

- [ ] `admin/src/nationPitch.ts` 与 `nationPitch.test.ts`：先测 `expect(remap([1,2],oldSlots,newSlots,players)).toEqual([2,1])`（多面手让出唯一适配位）。按七个位置进行最大匹配，同人数优先保留原位置。用 `placePlayer(ids,slots,players,from,to)` 返回新编号数组或 null，from 为场上索引或 PlayerRecord，双向校验、排除重复身份。
- [ ] `admin/src/components/NationPool.vue`：参数 `slots:Slot[],selected:number,used:number[],disabled:boolean`，used 为身份编号。独立加载可用正式版本，本地匹配位置、姓名、技能与分页；发出 `choose`、`drag`（球员）及 `end` 事件，测试过期响应与筛选。
- [ ] `admin/src/components/NationPitch.vue` 和 `admin/src/views/NationsPage.vue`：复用 `engineSlots` 和 `formationPlaces()`，替换七行表格，球衣或静态头像、金框、Esc、换阵、下场、还原。只改 `season.formation` 和 `season.players`，保留奖励选择及原校验。`NationsPage.test.ts` 检查手动保存请求、只读查看及还原。
- [ ] 在 admin 执行 `npm test`、`npm run build -- --outDir dist-check-pitch`；浏览器隔离验证拖换、窄屏及保存回读，禁止写正式存档和覆盖 dist。
