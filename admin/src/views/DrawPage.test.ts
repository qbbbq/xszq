import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { checkDraw, editDraw, toBP, type DrawConfig } from '../draw'
import { walletSourceLabel } from '../wallets'
import DrawPage from './DrawPage.vue'

const orange: DrawConfig = { pool: 'orange', name: '橙包', enabled: true, revision: 3, catalog_snapshot: 'catalog-1', single_price: 100, ten_price: 1000,
  version_ids: [103,2601001,8], bands: [{ min: 80, max: 99, bp: 9800 }],
  specials: [{ version_id: 103, bp: 100 }, { version_id: 2601001, bp: 100 }] }
const veteran: DrawConfig = { ...orange, pool: 'veteran', name: '元老包', version_ids: [9], specials: [], bands: [{ min: 80, max: 99, bp: 10000 }] }
const options = (ids: number[], quality: number) => ids.map(version_id => ({ version_id, quality, rating: 92, name: `球员${version_id}`, position: 'FW', portrait_file: 'a.png' }))
const data = { configs: [orange,veteran], can_write: true, diagnostics: { orange: '目录分档已变化' },
  options: { orange: options([...orange.version_ids,7],3), veteran: options([9],4) } }

async function open(write = true, response = Response.json({ ...data, can_write: write })) {
  const fetch = vi.fn().mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', fetch)
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  const view = mount(DrawPage, { global: { plugins: [ElementPlus] } })
  await flushPromises()
  expect(fetch.mock.calls[0][0]).toBe('/admin/api/draw')
  const button = (text: string) => view.findAll('button').find(b => b.text() === text)!
  async function click(text: string) { await button(text).trigger('click'); await flushPromises() }
  return { view, fetch, click, button }
}

it('百分比按十进制文本转换，钱包标识正确', () => {
  expect(['0','0.01','3','99.99','100','0.001','100.01','-1','1e1',''].map(toBP)).toEqual([0,1,300,9999,10000,null,null,null,null,null])
  expect(walletSourceLabel('shop_draw')).toBe('商城抽卡')
})

it('独立版本不计入普通档，拒绝无效白名单、缺少橙卡独立项、重复、越界、重叠和空档', () => {
  const d = editDraw(orange)
  const check = (patch: Partial<typeof d>) => checkDraw({ ...d, ...patch }, data.options.orange)
  expect(check({})).toMatchObject({ counts: [1], total: 10000, error: '', config: orange })
  for (const patch of [{ name: ' ' }, { name: '字'.repeat(65) }, { ten_price: 0 }, { single_price: 1.1 }, { ten_price: 1e10 },
    { version_ids: [103,2601001] }, { version_ids: [...d.version_ids,8] }, { version_ids: [...d.version_ids,11] },
    { version_ids: [103,8] }, { specials: [{ version_id: 103, percent: '2' }] },
    { specials: [...d.specials,{ version_id: 103, percent: '0' }] },
    { bands: [...d.bands,{ min: 99, max: 99, percent: '0' }] },
    ...[[79,99],[80,100],[80,91],[90,89],[80.1,99]].map(([min,max]) => ({ bands: [{ min,max,percent:'98' }] }))]) {
    expect(check(patch).error).toBeTruthy()
  }
})

it('切池保留草稿，非法不提交，合法仅发布当前池并刷新，防连点', async () => {
  const { view, fetch, click, button } = await open()
  expect(view.text()).toContain('目录分档已变化')
  await view.get('[name=name]').setValue('新名称')
  await view.get('[name=band]').setValue('98.001')
  await click('发布配置')
  await view.get('[name=band]').setValue('97')
  await click('发布配置')
  expect(fetch).toHaveBeenCalledTimes(1)
  await view.get('[name=band]').setValue('97.99')
  await view.get('[name=special]').setValue('1.01')
  await view.get('[value="7"][type=checkbox]').setValue(true)
  await click('元老池')
  await view.get('[name=name]').setValue('另一草稿')
  await click('橙卡池')
  const updated = { ...orange, name: '新名称', version_ids: [...orange.version_ids,7], bands: [{ min:80,max:99,bp:9799 }], specials: [{version_id:103,bp:101},orange.specials[1]] }
  const saved = { ...updated, revision: 4 }
  let resolve!: (value: Response) => void
  fetch.mockReturnValueOnce(new Promise<Response>(r => { resolve = r })).mockResolvedValueOnce(Response.json({ ...data, configs: [saved,veteran] }))
  await click('发布配置')
  expect(button('发布配置').attributes('disabled')).toBeDefined()
  expect(fetch.mock.calls[1][0]).toBe('/admin/api/draw')
  expect(fetch.mock.calls[1][1].method).toBe('PUT')
  expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual(updated)
  resolve(Response.json(saved)); await flushPromises()
  expect(fetch.mock.calls[2][1].method).toBe('GET')
  expect(view.text()).toContain('版本 4')
  await click('元老池')
  expect(view.get<HTMLInputElement>('[name=name]').element.value).toBe('另一草稿')
})

it('409 保留原草稿并提示重新加载', async () => {
  const { view, fetch, click } = await open()
  await view.get('[name=name]').setValue('冲突草稿')
  fetch.mockResolvedValueOnce(Response.json({ error: '版本冲突' }, { status: 409 }))
  await click('发布配置')
  expect(view.get<HTMLInputElement>('[name=name]').element.value).toBe('冲突草稿')
  expect(view.get('[role=alert]').text()).toContain('重新加载')
  expect(fetch).toHaveBeenCalledTimes(2)
})

it('拒绝访问时不展示配置及报表入口', async () => {
  const { view, fetch } = await open(false, Response.json({error:'没有抽卡管理权限'}, {status:403}))
  expect(view.text()).toContain('没有抽卡管理权限')
  expect(view.text()).not.toMatch(/抽卡记录|发布配置|白名单/)
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('目录失效仅允许原样停用', async () => {
  const { view, fetch, click } = await open(true, Response.json({...data,options:{...data.options,orange:options([103,2601001],3)}}))
  expect(view.text()).toContain('8 已失效')
  await view.get('input[type=checkbox]').setValue(false)
  await view.get('[name=name]').setValue('改名')
  await click('发布配置')
  expect(fetch).toHaveBeenCalledTimes(1)
  await view.get('[name=name]').setValue(orange.name)
  fetch.mockResolvedValueOnce(Response.json({error:'没有抽卡管理权限'}, {status:403}))
  await click('发布配置')
  expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({...orange,enabled:false})
  expect(view.text()).not.toContain('发布配置')
})

it('统计拒绝倒置时间，审计按池及版本翻页', async () => {
  const { view, fetch, click } = await open()
  fetch.mockImplementation(() => Promise.resolve(Response.json({items:[],total:21,cost:0,awards:0})))
  await click('产出统计')
  await view.get('[name=from]').setValue('2026-12-02T00:00')
  await view.get('[name=to]').setValue('2026-12-01T00:00')
  await click('查询')
  expect(fetch).toHaveBeenCalledTimes(2)
  await click('发布审计')
  await view.get('[name=pool]').setValue('veteran')
  await view.get('[name=revision]').setValue('4')
  await click('查询'); await click('下一页')
  expect(fetch.mock.calls.at(-1)![0]).toBe('/admin/api/draw/audit?pool=veteran&revision=4&page=2&page_size=20')
})

it('只读无写入口，记录按轮展示实际所得、查询与分页', async () => {
  const { view, fetch, click } = await open(false)
  expect(view.text()).not.toMatch(/发布配置|新增区间|新增独立/)
  expect(view.get('fieldset').element.disabled).toBe(true)
  const round = { owner_id: 1, username: 'test', club: '球队', at: 123, pool:'orange', revision:3, wallet_entry_id:23, status:'shown', cost:100 }
  const cards = Array.from({length:10}, (_,i) => ({card_id:i+1,version_id:8,name:'实际所得'}))
  const result = { total:21,cost:1100,items:[{...round,round_id:1,mode:'single',cards:cards.slice(0,1)},{...round,round_id:2,mode:'ten',cards,cost:1000}] }
  fetch.mockImplementation(() => Promise.resolve(Response.json(result)))
  await click('抽卡记录')
  expect(view.findAll('tbody tr').map(row => row.text().match(/实际所得/g)?.length)).toEqual([1,10])
  await view.get('[name=username]').setValue('A B')
  await view.get('[name=from]').setValue('2026-12-01T00:00')
  await click('查询'); await click('下一页')
  const url = new URL(fetch.mock.calls.at(-1)![0], 'https://test.invalid')
  expect(url.pathname).toBe('/admin/api/draw/records')
  expect(Object.fromEntries(url.searchParams)).toEqual({ username:'A B',from:String(Date.parse('2026-12-01T00:00+08:00')),page:'2',page_size:'20' })
  expect(fetch.mock.calls.every(([,init]) => init.method === 'GET')).toBe(true)
})

it('统计按配置版本拆分，审计显示前后价格和成员差异', async () => {
  const { view, fetch, click } = await open()
  fetch.mockResolvedValueOnce(Response.json({ total:2,cost:1100,awards:11,items:[3,4].map(revision => ({pool:'orange',revision,version_id:8,count:revision===3?1:10})) }))
  await click('产出统计')
  expect(fetch.mock.calls[1][0]).toContain('/admin/api/draw/stats?')
  expect(view.findAll('tbody tr')).toHaveLength(2)
  expect(view.text()).toContain('实发 11')
  fetch.mockResolvedValueOnce(Response.json({ total:1,items:[{ id:1,operator:'admin',at:100,pool:'orange',revision:4,before:orange,after:{...orange,revision:4,single_price:200},before_members:[[8]],after_members:[[7]] }] }))
  await click('发布审计')
  expect(fetch.mock.calls[2][0]).toContain('/admin/api/draw/audit?')
  expect(view.find('[name=username]').exists()).toBe(false)
  expect(view.text()).toContain('100 → 200')
  expect(view.text()).toContain('8 → 7')
})

it('服务端全局可写也不能覆盖角色只读权限', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '只读', root: false, permissions: ['draw.view'] }
  const { view, button } = await open(true)
  expect(view.text()).toContain('当前为只读权限')
  expect(button('发布配置')).toBeUndefined()
  expect(button('抽卡记录')).toBeDefined()
})
