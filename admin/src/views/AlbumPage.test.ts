import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import AlbumPage from './AlbumPage.vue'
import { type AlbumConfig, type AlbumSource } from '../album'
import { newReward } from '../albumConfig'
import { walletSourceLabel } from '../wallets'
import { testPlayer } from '../test-fixtures'

const sources: AlbumSource[] = [103,202,303].map((version_id,i) => ({
  version_id, name: i === 0 ? '梅西' : '同名', quality: 3, pool: '橙卡商城', bp: i === 2 ? 0 : 250, group_size: 4,
  portrait_file: `sync_${'a'.repeat(64)}.png`,
}))
function fixture(): AlbumConfig {
  return { revision: 7, fixed_cap: 50, percent_cap: 20, rules: [
    { key:'title1', name:'收藏家', kind:'title', quality:0, count:2, enabled:true, start:0,end:0,rewards:[] },
  ], bonds: [{key:'msn', name:'MSN', members:[103,202], enabled:false, tiers:[
    {count:1, bonuses:[{stat:'attack',scope:'all',target:'',fixed:2,percent:0}], skills:[], rewards:[newReward()]},
    {count:3, bonuses:[], skills:[], rewards:[]},
  ]}] }
}
async function open() {
  const fetch = vi.fn(async (url:string, options: RequestInit) => {
    if (url === '/admin/api/album/sources') return Response.json({ items:sources })
    if (url === '/admin/api/exchange/item-permissions') return Response.json([{item:101,name:'普通强化卡'}])
    if (url === '/admin/api/album') return Response.json(options.method === 'PUT' ? { ...JSON.parse(String(options.body)), revision:8 } : fixture())
    throw new Error(`未配置模拟响应：${url}`)
  })
  vi.stubGlobal('fetch',fetch)
  vi.spyOn(window,'confirm').mockReturnValue(true)
  const view = mount(AlbumPage,{global:{plugins:[ElementPlus]}})
  await flushPromises()
  const button = (label:string) => view.findAll('button').find(b => b.text() === label)!
  async function click(label:string) { await button(label).trigger('click'); await flushPromises() }
  const set = (name:string, value:string | number | boolean) => view.get(`[name=${name}]`).setValue(value)
  const puts = () => fetch.mock.calls.filter(([,opt]) => opt.method === 'PUT').map(([,opt]) => JSON.parse(String(opt.body)))
  return { fetch, view, click, set, button, puts }
}

it('商城缩略图、精确版本与来源；未入池可保存草稿，不能发布', async () => {
  const { view, click, set, button, puts } = await open()
  expect(view.get('img').attributes('src')).toBe(`/admin/media/portraits/${sources[0].portrait_file}`)
  expect(view.text()).toContain('橙卡商城 · 单人 0.625%')
  await click('编辑')
  expect(view.get('[name=key]').attributes('disabled')).toBeDefined()
  await view.get('input[type=search]').setValue('303')
  await click('添加成员')
  await set('enabled',true)
  expect(view.text()).toContain('303 未入池')
  expect(button('保存全部配置').attributes('disabled')).toBeDefined()
  await set('enabled',false)
  await click('保存全部配置')
  expect(puts()[0].bonds[0].members).toEqual([103,202,303])
  expect(puts()[0].bonds[0].enabled).toBe(false)
  expect(view.text()).toContain('配置版本 8')
  expect(view.text()).not.toContain('未保存')
})

it('跨页编辑分档、目标、联动、奖励、上限后携旧 revision 全量发布', async () => {
  const { view, click, set, puts } = await open()
  await click('编辑')
  await set('enabled',true)
  await set('scope','version'); await set('target','103'); await set('stat','speed')
  await click('添加技能')
  await set('skillKind','duo'); await set('chance',1234)
  await set('rewardKind','random_item')
  expect(view.text()).toContain('普通强化卡')
  await view.get('input[value="101"]').setValue(true)
  await click('添加档位')
  await click('预览效果')
  expect(view.text()).toContain('双骄时代')
  expect(view.text()).toContain('12.34%')
  await set('fixedCap',0)
  await set('percentCap',25)
  await set('count-202',1)
  expect(view.text()).toContain('同名 #202 差 2 张')
  await click('保存全部配置')
  const expected = fixture(), b = expected.bonds[0]
  expected.fixed_cap = 0; expected.percent_cap = 25; b.enabled = true
  b.tiers[0].bonuses = [{ scope:'version', target:'103', stat:'speed', fixed:2, percent:0 }]
  b.tiers[0].skills = [{ kind:'duo', name:'双骄时代', target:103, partner:202, chance:1234, percent:15, duration:30, cooldown:300, limit:3 }]
  b.tiers[0].rewards = [{...newReward('random_item'),item_ids:[101]}]
  b.tiers.push({count:4,bonuses:[],rewards:[],skills:[]})
  expect(puts()).toEqual([expected])
  expect(view.text()).toContain('双骄时代')
  expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('满档全队加成'))
})

it('预览导入球员库缩略图、位置大类、国籍和基础属性，不改动配置', async () => {
  const { fetch, view, click, button } = await open()
  await click('上限与效果预览')
  fetch.mockResolvedValueOnce(Response.json({items:[{...testPlayer(),positions:['CB'],legacy_position:'DF'}],total:1,page:1,page_size:20}))
  await click('导入球员基础属性')
  expect(fetch.mock.calls.at(-1)?.[0]).toContain('/admin/api/players?')
  expect(view.find('.results img').exists()).toBe(true)
  await click('选用')
  expect(view.get<HTMLSelectElement>('[name=previewPosition]').element.value).toBe('DF')
  expect(view.get<HTMLInputElement>('[aria-label="速度基值"]').element.value).toBe('160')
  expect(button('保存全部配置').attributes('disabled')).toBeDefined()
})

it('新组合按名称搜索同名球员，精确选择版本且草稿不自动发布', async () => {
  const { view, click, set, puts } = await open()
  await click('新增组合')
  await set('key','new_bond'); await set('name','组合二')
  const search = view.get('input[type=search]')
  await search.setValue('梅西'); await click('添加成员')
  await search.setValue('同名')
  expect(view.findAll('button').filter(b => b.text() === '添加成员')).toHaveLength(2)
  await click('添加成员')
  await click('保存全部配置')
  expect(puts()[0].bonds[1]).toEqual({key:'new_bond',name:'组合二',members:[103,202],enabled:false,tiers:[{count:1,bonuses:[],skills:[],rewards:[]}]})
})

it('称号可不发奖，新增活动以北京时间输入、Unix 秒保存，切换奖励清除旧字段', async () => {
  const { click, set, puts, view } = await open()
  await click('称号与活动'); await click('新增规则')
  await set('key','season_1'); await set('name','集卡季'); await set('kind','event')
  await set('start','2027-01-01T08:00:01'); await set('end','2027-01-01T08:00:02')
  await set('quality','3'); await set('count',8); await set('enabled',true)
  expect(view.text()).toContain('启用前请添加奖励')
  await click('添加奖励'); await set('rewardKind','item'); await set('rewardKind','random_card'); await set('amount',9)
  await click('保存全部配置')
  expect(puts()[0].rules).toEqual([...fixture().rules, {key:'season_1',name:'集卡季',enabled:true,kind:'event',quality:3,count:8,
    start:1798761601,end:1798761602,rewards:[{...newReward('random_card'),amount:9}]}])
})

it('版本冲突保留修改，不自动覆盖；放弃前确认', async () => {
  const { fetch, view, click, set, puts } = await open()
  await click('编辑'); await set('name','新名称')
  fetch.mockResolvedValueOnce(Response.json({error:'conflict'},{status:409}))
  await click('保存全部配置')
  expect(view.text()).toContain('草稿已保留')
  expect(view.text()).toContain('新名称')
  vi.mocked(window.confirm).mockReturnValue(false)
  expect(view.vm.confirmLeave()).toBe(false)
  await click('重新加载'); await click('删除')
  expect(view.text()).toContain('新名称')
  expect(puts()).toHaveLength(1)
  vi.mocked(window.confirm).mockReturnValue(true)
  await click('重新加载')
  expect(view.text()).not.toContain('草稿已保留')
  expect(view.text()).not.toContain('新名称')
})

it('来源请求失败与未入池区分，重试不丢草稿', async () => {
  const { fetch, view, click, button } = await open()
  await click('发布')
  fetch.mockResolvedValueOnce(Response.json({error:'请求失败'},{status:500}))
  await click('刷新来源')
  expect(view.text()).toContain('商城来源加载失败')
  expect(view.text()).not.toContain('未入池')
  expect(button('保存全部配置').attributes('disabled')).toBeDefined()
  await click('重试来源')
  expect(view.text()).toContain('未保存')
  expect(button('保存全部配置').attributes('disabled')).toBeUndefined()
})

it('按 owner 查询记录，切号丢弃迟到结果，展示进度、收据和审计的北京时间', async () => {
  const { fetch, view, click, set } = await open()
  await click('玩家记录')
  const submit = () => view.get('form').trigger('submit')
  await set('owner','-1'); await submit()
  expect(fetch).toHaveBeenCalledTimes(2)
  let finish!: (r:Response) => void
  fetch.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  await set('owner','1'); await submit()
  const progress = { sequence:9, counts:{103:4}, events:{spring:7}, equipped:['msn'], title:'title1', titles:['title1'], claimed:{private:true} }
  fetch.mockResolvedValueOnce(Response.json({view:{config:fixture(),progress},receipts:[{sequence:8,created_at:1798761601,
    cards:[{card_id:1000,version_id:103,level:3,experience:80}],rewards:[newReward()],unlocked:['首藏']}] }))
  await set('owner','2'); await submit(); await flushPromises()
  expect(fetch.mock.calls.at(-1)?.[0]).toBe('/admin/api/album/records?owner=2')
  finish(Response.json({view:{config:fixture(),progress:{...progress,sequence:10}},receipts:[]})); await flushPromises()
  for (const text of ['进度版本 9','MSN','收藏家','spring','梅西 #103','实例 #1000','经验 80','首藏','点券 × 1','2027-01-01 08:00:01']) expect(view.text()).toContain(text)
  expect(view.text()).not.toContain('private')
  await set('owner','3'); expect(view.text()).not.toContain('实例 #1000')
  fetch.mockResolvedValueOnce(Response.json({items:[{revision:99,operator:'运营甲',created_at:1798761601}]}))
  await click('操作审计')
  expect(fetch.mock.calls.at(-1)?.[0]).toBe('/admin/api/album/audits')
  expect(view.text()).toContain('运营甲')
  expect(view.text()).toContain('2027-01-01 08:00:01')
  expect(walletSourceLabel('album')).toBe('球员收藏奖励')
})

it('只读可查组合详情和预览，不可搜索目标或发布', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '只读', root: false, permissions: ['album.view'] }
  const { view, click, button, puts } = await open()
  expect(button('新增组合')).toBeUndefined()
  await click('查看')
  expect(view.get('[name=key]').element.matches(':disabled')).toBe(true)
  expect(button('搜索球员')).toBeUndefined()
  expect(button('保存全部配置')).toBeUndefined()
  await click('预览效果')
  expect(view.get('[name=fixedCap]').attributes('disabled')).toBeDefined()
  expect(puts()).toHaveLength(0)
})

it('只有收藏编辑权时允许手填奖励版本，不额外查询球员库', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '收藏编辑', root: false, permissions: ['album.view', 'album.edit'] }
  const { view, click, fetch } = await open()
  await click('编辑')
  await view.get('[name=rewardKind]').setValue('card')
  expect(view.text()).toContain('奖励版本 ID')
  expect(view.text()).not.toContain('选卡')
  identity.value = { username: '收藏编辑', root: false, permissions: ['album.view', 'album.edit', 'players.view'] }
  await flushPromises()
  expect(view.text()).toContain('选卡')
  expect(fetch.mock.calls.some(([url]) => url.includes('/players?'))).toBe(false)
})
