# 国家挑战赛国籍实施计划

目标：Vue 与 Go 使用同一国家名称匹配规则。先测再改，不增加数据库字段。

- [ ] `server/internal/game/nation_config_test.go` 逐项断言 `svc.SaveNation(action,s)` 对单个外籍、空国籍返回 `ErrInvalid`，核对 `TestJapanInstall` 的七名球员。`nation_config.go` 保存和发布校验七个不同身份且 `p.country` 与活动国家一致。
- [ ] `admin/src/components/NationPool.test.ts` 和 `admin/src/views/NationsPage.test.ts` 验证切国、全部、搜索、还原及禁止提交。`nations.ts` 共享 `sameCountry`，`NationPool.vue` 先过滤再分页，`NationPitch.vue` 限制拖入、换阵和还原，`NationsPage.vue` 确认修改国家后只清除不匹配位置。
- [ ] `go test -count=1 ./internal/game ./internal/api -run 'Japan|Nation'`、`npm test`、`npm run build -- --outDir dist-check-country --logLevel warn` 均应通过。使用隔离数据，不写正式库。
