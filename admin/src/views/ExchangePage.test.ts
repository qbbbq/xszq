import { identity } from '../access'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessage, ElMessageBox, ElPagination, type MessageBoxData } from 'element-plus'
import ExchangePage from './ExchangePage.vue'
import { testPlayer } from '../test-fixtures'

const product = { id: 12, kind: 'item', item: 101, stock: 7, unit_price: 100, enabled: true, quote_version: 3, stock_version: 8 }
const permissions = ['普通强化卡','至尊强化卡','经验卡（中）','满级卡','强化石','卡牌保护膜','不错卡包','传奇卡包','至尊碎片']
  .map((name,i) => ({ item: 101+i, name, usage: `服务端用途${i}`, tradable: i !== 8 }))
const permissionUrl = '/admin/api/exchange/item-permissions'
const rules = { min_price: 1, max_price: 100, max_listings: 10, hours: 72, fee_bps: 500 }
const tiers = [8,5,6,4,3,2,0].map(quality => ({ quality, count: 2, stock: 1, unit_price: 100,
  ...(quality ? { weights: [1,0,0,0,0,0,0,0,0], multipliers: Array(9).fill(100) } : {}) }))
const reply = (data: unknown, status = 200) => new Response(JSON.stringify(data), { status })
const http = vi.fn((url: string, init: RequestInit): Response | Promise<Response> => {
  if (init.method === 'POST') return reply({ id: 42 })
  const routes: Record<string, unknown> = {
    '/admin/api/exchange/shop': { total: 1, products: [{ ...product, name: '普通强化卡', stats: [] }] },
    '/admin/api/exchange/daily': { tiers }, '/admin/api/exchange/rules': rules,
    '/admin/api/exchange/listings': { total: 21, listings: [{ id: 6, seller_id: 8, status: 'active', name: '球鞋' }] },
    '/admin/api/exchange/history': { total: 2, trades: [{ id: 31, kind: 'item', item: 9, name: '旧名称', net: 2280, fee: 120 },
      { id: 32, kind: 'item', item: 109, name: '至尊碎片', direction: 'system', total: 3000 }] },
    [permissionUrl]: permissions,
    '/admin/api/exchange/items/8': { items: permissions.map(p => ({ ...p, available: 7, frozen: 2, locked: true })) },
    '/admin/api/players': { total: 1, items: [{ id: 301, name: '前锋', quality: 8, code: 'A' }] },
  }
  return reply(routes[url.split('?')[0]] ?? {}, routes[url.split('?')[0]] ? 200 : 404)
})
beforeEach(() => {
  http.mockClear()
  vi.stubGlobal('fetch', http)
  vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as MessageBoxData)
})
afterEach(() => { ElMessage.closeAll(); vi.unstubAllGlobals() })
const posts = () => http.mock.calls.filter(([,init]) => init.method === 'POST').map(([url,init]) => ({
  url, body: JSON.parse(String(init.body)), key: new Headers(init.headers).get('Idempotency-Key'),
}))
async function open(items = false) {
  const wrapper = mount(ExchangePage, { props: { items }, global: { plugins: [ElementPlus] }, attachTo: document.body })
  await flushPromises()
  return wrapper
}
const body = () => new DOMWrapper(document.body)
it('只展示商品自己的属性，旧快照回退五维，道具忽略属性', async () => {
  const attributes = testPlayer().base_attributes
  http.mockReturnValueOnce(reply({ total: 3, products: [
    { ...product, kind: 'card', attributes, stats: testPlayer().base_stats },
    { ...product, id: 13, kind: 'gear', stats: [77,0,0,0,0], attributes: Object.fromEntries(Object.keys(attributes).map(k => [k,0])) },
    { ...product, id: 14, attributes },
  ] }))
  await open()
  expect(body().text()).toContain('进攻 77')
  expect(body().text().match(/速度 160/g)).toHaveLength(1)
  expect(body().text()).not.toContain('速度 0')
})
async function click(label: string) {
  const button = body().findAll('button').find(b => b.text() === label)
  expect(button, label).toBeDefined()
  await button!.trigger('click'); await flushPromises()
}
const set = (name: string, value: string) => body().get(`[name="${name}"]`).setValue(value)
function checkOptions() {
  expect(body().findAll('[name=item] option').map(o => [o.attributes('value'), o.text()]))
    .toEqual(permissions.map(p => [String(p.item), p.name]))
}

it('旧道具报价仅供查看，不能重新上架', async () => {
  http.mockReturnValueOnce(reply({ total: 1, products: [{ ...product, item: 9, name: '万能强化卡', enabled: false }] }))
  const page = await open()
  expect(page.text()).toContain('万能强化卡')
  expect(page.text()).not.toContain('编辑')
})

it('编辑绝对库存与上下架只提交打开时双版本，冲突重查不重发', async () => {
  await open()
  expect(http.mock.calls[0][0]).toContain('status=permanent')
  await click('编辑'); await set('stock','4'); await body().get('[name=enabled]').trigger('click')
  http.mockReturnValueOnce(reply({ error: '库存已变化' }, 409))
  await click('保存商品')
  expect(posts()).toEqual([{ url: '/admin/api/exchange/product', body: { ...product, stock: 4, enabled: false }, key: expect.any(String) }])
  expect(http.mock.calls.at(-1)![0]).toContain('/shop?')
  expect(body().text()).toContain('核对')
  expect(body().find('[name=stock]').exists()).toBe(false)
})

it('已下架球员可调整等级后新建，不能复用旧商品 ID 或版本号', async () => {
  http.mockReturnValueOnce(reply({ total: 1, products: [{ ...product, kind: 'card', version_id: 301, name: '前锋', level: 2, enabled: false }] }))
  await open(); await click('调整等级'); await set('level', '5'); await click('保存商品')
  expect(posts()[0].body).toEqual({ kind: 'card', version_id: 301, level: 5, enabled: false, stock: 7, unit_price: 100, quote_version: 0, stock_version: 0 })
})

it('重新搜索开始即清空球员版本，失败后不可提交旧选择', async () => {
  await open(); await click('新增商品'); await set('kind','card')
  await click('搜索版本'); await set('version_id','301'); await set('keyword','其他')
  let finish!: (response: Response) => void
  http.mockReturnValueOnce(new Promise<Response>(resolve => { finish = resolve }))
  await click('搜索版本')
  expect(body().find('[name=version_id] option[value="301"]').exists()).toBe(false)
  finish(reply({ error: '版本查询失败' }, 500)); await flushPromises()
  expect(body().text()).toContain('版本查询失败')
  await click('保存商品')
  expect(posts()).toHaveLength(0)
  expect(body().text()).toContain('请选择球员版本')
})

it.each(['card','gear','item'])('新建 %s 仅传对应字段，双版本为零', async kind => {
  await open(); await click('新增商品'); await set('kind', kind)
  if (kind === 'card') {
    await set('keyword','前锋'); await click('搜索版本')
    expect(http.mock.calls.at(-1)![0]).toContain('keyword=' + encodeURIComponent('前锋'))
    await set('version_id','301'); await set('level','9')
  } else if (kind === 'gear') await set('gear_kind','medal')
  else { checkOptions(); await set('item','109') }
  await set('stock','10'); await set('unit_price','200'); await click('保存商品')
  expect(posts()[0].body).toEqual({ kind, stock: 10, unit_price: 200, enabled: true, quote_version: 0, stock_version: 0,
    ...(kind === 'card' ? { version_id: 301, level: 9 } : kind === 'gear' ? { gear_kind: 'medal' } : { item: 109 }) })
})

it('精选拒绝全零权重，保存七档且装备无数组，确认换批', async () => {
  await open(); await click('每日精选'); await set('weight-8-1','0'); await click('保存配置')
  expect(posts()).toHaveLength(0)
  await set('weight-8-9','3'); await set('multiplier-8-9','900'); await click('保存配置')
  const expected = structuredClone(tiers)
  expected[0].weights![0] = 0; expected[0].weights![8] = 3; expected[0].multipliers![8] = 900
  expect(posts()[0].body).toEqual({ tiers: expected })
  await click('手动刷新')
  expect(ElMessageBox.confirm).toHaveBeenCalled()
  expect(posts()[1]).toMatchObject({ url: '/admin/api/exchange/refresh', body: {} })
})

it('保存规则校验价格区间，按基点提交', async () => {
  await open(); await click('交易规则'); await set('min_price','101'); await click('保存规则')
  expect(posts()).toHaveLength(0)
  await set('min_price','2'); await set('fee_bps','0'); await click('保存规则')
  expect(posts()[0].body).toEqual({ ...rules, min_price: 2, fee_bps: 0 })
})

it('按卖家分页，强制下架需确认，流水展示成交快照', async () => {
  const page = await open(); await click('玩家挂单'); await set('seller_id','8'); await click('查询')
  page.getComponent(ElPagination).vm.$emit('current-change',2); await flushPromises()
  const url = http.mock.calls.at(-1)![0]
  expect(url).toContain('seller_id=8'); expect(url).toContain('page=2'); expect(url).not.toContain('quality=0')
  vi.mocked(ElMessageBox.confirm).mockRejectedValueOnce('cancel')
  await click('强制下架'); expect(posts()).toHaveLength(0)
  await click('强制下架'); expect(posts()[0]).toMatchObject({ url: '/admin/api/exchange/cancel', body: { listing_id: 6 } })
  await click('交易流水'); expect(page.text()).toContain('旧名称'); expect(page.text()).toContain('2280')
  expect(page.text()).toContain('道具 #9'); expect(page.text()).toContain('道具 #109')
  expect(page.text()).toContain('至尊碎片'); expect(page.text()).toContain('3000')
})

it('全服权限展示用途，关闭提示撤单，取消不写，超时原键重放后重查', async () => {
  const page = await open(true)
  expect(http.mock.calls[0]?.[0]).toBe(permissionUrl)
  for (const p of permissions) expect(page.text()).toContain(p.usage)
  vi.mocked(ElMessageBox.confirm).mockRejectedValueOnce('cancel')
  await click('关闭交易')
  expect(vi.mocked(ElMessageBox.confirm).mock.calls.at(-1)?.[0]).toMatch(/普通强化卡.*撤销.*挂单.*未成交余量/)
  expect(posts()).toHaveLength(0)
  http.mockReturnValueOnce(reply({ error: '超时' }, 408))
  await click('关闭交易')
  const updated = { ...permissions[0], tradable: false }
  http.mockReturnValueOnce(reply(updated)).mockReturnValueOnce(reply([updated, ...permissions.slice(1)]))
  await click('重试原请求')
  expect(posts()[0]).toEqual({ url: permissionUrl, body: { item: 101, tradable: false }, key: expect.stringMatching(/.+/) })
  expect(posts()[1]).toEqual(posts()[0])
  expect(http.mock.calls.at(-1)?.[1].method).toBe('GET')
  expect(page.findAll('button').filter(b => b.text() === '开启交易')).toHaveLength(2)
})

it('开启交易成功但同步失败只重查，不重复写入', async () => {
  await open(true)
  http.mockReturnValueOnce(reply({ ...permissions[8], tradable: true })).mockReturnValueOnce(reply({ error: '同步失败' }, 500))
  await click('开启交易')
  expect(body().text()).not.toContain('重试原请求')
  await click('重新加载')
  expect(posts()).toHaveLength(1)
  expect(posts()[0].body).toEqual({ item: 109, tradable: true })
  expect(http.mock.calls.at(-1)?.[0]).toBe(permissionUrl)
})

it('查询道具、九种可选，发放超时原键重试，成功后重新查询', async () => {
  await open(true); await set('owner_id','8'); await click('查询')
  checkOptions(); expect(body().text()).toContain('已锁定')
  await set('item','109'); await set('quantity','3')
  http.mockImplementationOnce(() => { throw new Error('timeout') })
  await click('确认发放'); expect(body().text()).toContain('无法连接')
  await click('重试原请求')
  expect(posts()[0]).toEqual({ url: '/admin/api/exchange/grant', body: { owner_id: 8, item: 109, quantity: 3 }, key: expect.stringMatching(/.+/) })
  expect(posts()[1]).toEqual(posts()[0]); expect(http.mock.calls.at(-1)![0]).toBe('/admin/api/exchange/items/8')
})

it('道具发放不附带交易权限编辑，查询仍可用', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '发放', root: false, permissions: ['items.view', 'items.grant'] }
  const page = await open(true)
  expect(page.text()).not.toContain('关闭交易')
  expect(page.text()).toContain('装备属性')
  await set('owner_id', '8'); await click('查询')
  expect(page.text()).toContain('确认发放')
  identity.value = { username: '发放', root: false, permissions: ['items.view', 'items.edit'] }
  await flushPromises()
  expect(page.text()).not.toContain('确认发放')
  expect(posts()).toHaveLength(0)
})

it('有强制下架权不等于可编辑商品', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '审核', root: false, permissions: ['exchange.view', 'exchange.cancel'] }
  const page = await open()
  expect(page.text()).not.toContain('新增商品')
  await click('玩家挂单')
  expect(page.text()).toContain('强制下架')
  expect(posts()).toHaveLength(0)
})
