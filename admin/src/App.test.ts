import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, onUnmounted } from 'vue'
import ElementPlus, { ElMessageBox, type MessageBoxData } from 'element-plus'
import App from './App.vue'
import { login, logout } from './api'
import { testPlayer } from './test-fixtures'

const hooks = vi.hoisted(() => ({ confirmLeave: vi.fn(), formationUnmounted: vi.fn(), walletConfirmLeave: vi.fn(), walletUnmounted: vi.fn() }))
vi.mock('./views/PlayersPage.vue', () => ({ default: defineComponent({ template: '<main><h1>球员信息</h1></main>' }) }))
vi.mock('./views/FormationsPage.vue', () => ({ default: defineComponent({
  setup(_, { expose }) { expose({ confirmLeave: hooks.confirmLeave }); onUnmounted(hooks.formationUnmounted) },
  template: '<main><h1>阵型模板</h1></main>',
}) }))
vi.mock('./views/WalletsPage.vue', () => ({ default: defineComponent({
  setup(_, { expose }) { expose({ confirmLeave: hooks.walletConfirmLeave }); onUnmounted(hooks.walletUnmounted) },
  template: '<main><h1>钱包管理</h1></main>',
}) }))
vi.mock('./components/AdminLogin.vue', () => ({ default: defineComponent({ template: '<main>管理员登录</main>' }) }))
const open = () => mount(App, { global: { plugins: [ElementPlus] }, attachTo: document.body })
it('授权账号默认进入可用菜单，收权后退出业务页面', async () => {
  const { refreshIdentity } = await import('./api')
  const user = { username: 'helper', root: false, permissions: ['wallet.view'] }
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ token: 'test-wallet', identity: user }))
  await login('helper','test-only')
  const wrapper = open()
  expect(wrapper.get('main h1').text()).toBe('钱包管理')
  expect(menu(wrapper, '系统管理')).toBeUndefined()
  expect(menu(wrapper, '球员信息')).toBeUndefined()
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ ...user, permissions: [] }))
  await refreshIdentity(); await flushPromises()
  expect(wrapper.text()).toContain('尚未分配菜单权限')
  expect(wrapper.find('main h1').exists()).toBe(false)
  wrapper.unmount()
})

it('超级管理员打开系统管理并查看角色', async () => {
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({root:'test',modules:{wallet:'钱包管理'},permissions:['wallet.view'],directory:{revision:0,accounts:[],roles:{'财务管理员':['wallet.view']}}}))
  const wrapper = open()
  await menu(wrapper,'系统管理').trigger('click');await flushPromises()
  expect(wrapper.text()).toContain('新增管理员')
  expect(wrapper.text()).toContain('财务管理员')
  wrapper.unmount()
})
const menu = (wrapper: ReturnType<typeof open>, text: string) => wrapper.findAll('nav button').find(button => button.text() === text)!
beforeEach(async () => {
  hooks.confirmLeave.mockReset().mockResolvedValue(true)
  hooks.formationUnmounted.mockReset()
  hooks.walletConfirmLeave.mockReset().mockResolvedValue(true)
  hooks.walletUnmounted.mockReset()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"token":"test-only","identity":{"username":"test","root":true,"permissions":[]}}')))
  await login('test', 'test-only')
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 204 })))
})

it('玩家资产下的新手物品保护未保存的修改', async () => {
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ revision: 1, items: [{id: 2, quantity: 1}], cards: [], gear: [] }))
    .mockResolvedValueOnce(Response.json({ items: [{id: 2, name: '训练券'}], cards: [], gear: [] }))
  const wrapper = open()
  await menu(wrapper, '新手物品').trigger('click')
  await flushPromises()
  expect(wrapper.get('.breadcrumb').text()).toContain('玩家资产')
  expect(fetch).toHaveBeenCalledWith('/admin/api/starter-kit', expect.objectContaining({ headers: { Authorization: 'Bearer test-only' } }))
  await wrapper.get('[name=quantity]').setValue('2')
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
  await menu(wrapper, '球员信息').trigger('click')
  await wrapper.get('.topbar button').trigger('click')
  expect(confirm).toHaveBeenCalledTimes(2)
  expect(wrapper.get('main h1').text()).toBe('新手物品')
})

it('任务管理菜单进入配置页', async () => {
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ revision: 1, tasks: [], draw: { pool: [], positions: [] } }))
  const wrapper = open()
  await menu(wrapper, '任务管理').trigger('click')
  await flushPromises()
  expect(wrapper.get('main h1').text()).toBe('任务管理')
  expect(wrapper.text()).toContain('新增任务')
})

it('收藏与羁绊菜单使用管理员权限，未保存时保护切换和退出', async () => {
  vi.mocked(fetch).mockResolvedValueOnce(Response.json({ revision: 1, fixed_cap: 50, percent_cap: 20, rules: [], bonds: [] }))
    .mockResolvedValueOnce(Response.json({ items: [] })).mockResolvedValueOnce(Response.json([]))
  const wrapper = open()
  await menu(wrapper, '收藏与羁绊').trigger('click')
  await flushPromises()
  expect(wrapper.get('main h1').text()).toBe('收藏与羁绊')
  expect(fetch).toHaveBeenCalledWith('/admin/api/album',expect.objectContaining({headers:{Authorization:'Bearer test-only'}}))
  await wrapper.findAll('main button').find(b => b.text() === '新增组合')!.trigger('click')
  const confirm = vi.spyOn(window,'confirm').mockReturnValue(false)
  await menu(wrapper, '球员信息').trigger('click')
  await wrapper.get('.topbar button').trigger('click')
  expect(confirm).toHaveBeenCalledTimes(2)
  expect(wrapper.get('main h1').text()).toBe('收藏与羁绊')
  confirm.mockReturnValue(true)
  await menu(wrapper,'球员信息').trigger('click')
  expect(wrapper.get('main h1').text()).toBe('球员信息')
})

describe('玩家发卡', () => {
  const path = '/admin/api/players/11/card-grants'
  const record = { id: 21, account_id: 11, version_id: 9001, name: '测试球员', level: 9, quantity: 1, reason: '补发', admin: '操作员甲', created_at: 1700000000000, card_ids: [5678] }
  async function editor(catalog = [testPlayer()]) {
    const post = vi.fn<(init: RequestInit) => Promise<Response>>()
    vi.mocked(fetch).mockImplementation(async (url, init) => {
      if (url === path && init?.method === 'POST') return post(init)
      if (String(url).startsWith(path + '?')) return Response.json({ total: 11, page: 1, page_size: 10, records: [record] })
      if (String(url).includes('/teams?')) return Response.json({ total: 2, items: [true,false].map(is_bot => ({ id: is_bot ? 7 : 11, is_bot, manager: '林经理', club: '青松队' })) })
      if (String(url).includes('/players?')) {
        const start = (Number(new URL(String(url),'http://localhost').searchParams.get('page')) - 1) * 50
        return Response.json({ total: catalog.length, items: catalog.slice(start,start+50) })
      }
      return Response.json({ items: [] })
    })
    const view = mount(App, { global: { plugins: [ElementPlus], stubs: { ElDialog: { template: '<div><slot/><slot name="footer"/></div>' } } } })
    await menu(view, '玩家管理').trigger('click'); await flushPromises()
    const buttons = (text: string) => view.findAll('button').filter(b => b.text() === text)
    const click = async (text: string) => { await buttons(text)[0]!.trigger('click'); await flushPromises() }
    expect(buttons('发送球员卡')).toHaveLength(1)
    await click('发送球员卡')
    const set = (name: string, value: string) => view.get(`[name=${name}]`).setValue(value)
    return { view, click, buttons, set, post }
  }
  it('按编号和版本代码筛选，预览并校验，取消不发送', async () => {
    const {view, click, buttons, set, post} = await editor()
    await set('cardKeyword','99999'); expect(buttons('选用')).toHaveLength(0)
    for (const q of ['9001','900','测试球员','ADMIN-TEST']) {
      await set('cardKeyword',q); expect(buttons('选用')).toHaveLength(1)
    }
    await set('quality','1'); expect(buttons('选用')).toHaveLength(0)
    await set('quality','5'); await set('position','LW'); await click('选用')
    expect(view.text()).toContain('射门说明'); expect(view.text()).toContain('进攻 120')
    for (const [field, value] of [['reason','  '],['reason','𠮷'.repeat(201)],['level','0'],['level','10'],['quantity','1.5'],['quantity','101']] as const) {
      await set('reason','补发'); await set('level','1'); await set(field,value)
      expect(buttons('核对发卡')[0]!.attributes('disabled')).toBeDefined()
    }
    await set('quantity','100'); await set('reason','𠮷'.repeat(200)); await click('核对发卡')
    expect(view.text()).toContain('100 张'); await click('返回修改'); expect(post).not.toHaveBeenCalled()
  })
  it('超时后锁定原单，阻止切页、退出和重复提交，原键重试后可查历史', async () => {
    const {view, click, buttons, set, post} = await editor()
    await click('选用'); await set('reason','  补发  '); await set('level','9'); await click('核对发卡')
    expect(view.text()).toContain('账号 #11'); expect(post).not.toHaveBeenCalled()
    let fail!: (e: Error) => void
    post.mockImplementationOnce(() => new Promise((_, reject) => { fail = reject }))
    const send = buttons('确认发送')[0]!
    await Promise.all([send.trigger('click'), send.trigger('click')]); expect(post).toHaveBeenCalledTimes(1)
    fail(new Error('timeout')); await flushPromises()
    await menu(view,'球员信息').trigger('click'); await view.get('.topbar button').trigger('click'); await flushPromises()
    expect(view.get('main h1').text()).toBe('玩家管理')
    post.mockResolvedValueOnce(Response.json(record)); await click('原单重试')
    const first = post.mock.calls[0]![0]
    expect(JSON.parse(String(first.body))).toEqual({version_id:9001,level:9,quantity:1,reason:'补发'})
    expect(new Headers(first.headers).get('Idempotency-Key')).toBeTruthy()
    expect(post.mock.calls[1]![0]).toMatchObject({body:first.body, headers:first.headers})
    expect(view.text()).toContain('5678'); await click('发卡记录')
    expect(fetch).toHaveBeenCalledWith(path+'?page=1&page_size=10',expect.objectContaining({method:'GET'}))
    expect(view.text()).toContain('操作员甲'); expect(view.text()).toContain(new Date(record.created_at).toLocaleString())
  })
  it('读取后续批次，翻页后筛选重置页码，不展示其他账号的发卡记录', async () => {
    const {view, click, set, buttons} = await editor(Array.from({length:51}, (_,i) => testPlayer(9100+i)))
    expect(buttons('选用')).toHaveLength(10)
    await view.get('.grant .btn-next').trigger('click'); await flushPromises()
    expect(view.text()).toContain('版本 #9110')
    await set('cardKeyword','9150'); expect(buttons('选用')).toHaveLength(1)
    await click('发卡记录')
    vi.mocked(fetch).mockResolvedValueOnce(Response.json({total:11,page:2,page_size:10,records:[{...record,account_id:7,admin:'其他账号记录'}]}))
    await view.get('.history .btn-next').trigger('click'); await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path+'?page=2&page_size=10',expect.anything())
    expect(view.text()).not.toContain('其他账号记录'); expect(view.text()).toContain('账号不匹配')
  })
  it('发卡返回 401 时清除会话和弹窗', async () => {
    const {view, click, set, post} = await editor()
    await click('选用'); await set('reason','补发'); await click('核对发卡')
    post.mockResolvedValueOnce(Response.json({error:'失效'},{status:401})); await click('确认发送')
    expect(view.text()).toBe('管理员登录')
  })
})

describe('公告发布', () => {
  async function editor() {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as MessageBoxData)
    const wrapper = open()
    await menu(wrapper, '公告发布').trigger('click')
    expect(wrapper.get('.breadcrumb strong').text()).toBe('公告发布')
    expect(wrapper.text()).toMatch(/仅.*发布时已有.*真人账号.*不补发/)
    const title = wrapper.get<HTMLInputElement>('main input')
    const body = wrapper.get<HTMLTextAreaElement>('main textarea')
    const submit = async () => { await wrapper.get('main form').trigger('submit'); await flushPromises() }
    const key = (i: number) => fetch.mock.calls[i][1].headers['Idempotency-Key']
    return { wrapper, title, body, submit, fetch, confirm, key }
  }

  it('按去空白后的码点校验，取消不发送，确认后提交并显示人数', async () => {
    const { wrapper, title, body, submit, fetch, confirm, key } = await editor()
    const max = '𠮷'.repeat(100)
    const text = '𠮷'.repeat(2000)
    for (const [a, b] of [['\u0085 ', text], [max, '\n '], [max + '字', text], [max, text + '字']]) {
      await title.setValue(a); await body.setValue(b); await submit()
      expect(wrapper.find('.el-alert--error').exists()).toBe(true)
    }
    expect(confirm).not.toHaveBeenCalled()
    await title.setValue(` ${max} `); await body.setValue(`\n${text} `)
    confirm.mockRejectedValueOnce('cancel')
    await submit()
    expect(fetch).not.toHaveBeenCalled()
    fetch.mockResolvedValueOnce(Response.json({ sent: 12, replayed: false }, { status: 201 }))
    await submit()
    expect(confirm).toHaveBeenCalledTimes(2)
    expect(fetch).toHaveBeenCalledWith('/admin/api/announcements', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ title: max, body: text }),
      headers: expect.objectContaining({ Authorization: 'Bearer test-only' }),
    }))
    expect(key(0)).toMatch(/^\S{1,128}$/)
    expect(wrapper.text()).toContain('12 人')
    expect(title.element.value).toBe('')
  })

  it('连点只确认和发送一次，失败保留内容，原样重试复用键并显示回放人数', async () => {
    const { wrapper, title, body, submit, fetch, confirm, key } = await editor()
    await title.setValue('维护'); await body.setValue('今晚\n维护')
    let fail!: () => void
    fetch.mockReturnValueOnce(new Promise((_, reject) => { fail = () => reject(new Error()) }))
    await Promise.all([submit(), submit()]); await submit()
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(fetch).toHaveBeenCalledTimes(1)
    fail(); await flushPromises()
    expect(wrapper.text()).toContain('无法连接服务')
    expect(wrapper.text()).toMatch(/当前页面会话.*不要刷新.*重新登录.*群发.*原幂等键重试/)
    expect(title.element.value).toBe('维护')
    expect(body.element.value).toBe('今晚\n维护')
    fetch.mockResolvedValueOnce(Response.json({ sent: 5, replayed: true }))
    await submit()
    expect(key(1)).toBe(key(0))
    expect(wrapper.text()).toMatch(/5 人.*未重复发送/)
  })

  it('异常成功响应不清空草稿和幂等键，零人回放有效', async () => {
    const { wrapper, title, body, submit, fetch, key } = await editor()
    await title.setValue('维护'); await body.setValue('今晚')
    const invalid = [{}, null, { sent: 1 }, { sent: 1, replayed: 'false' },
      ...[-1, 0.5, '1', null, Number.MAX_SAFE_INTEGER + 1].map(sent => ({ sent, replayed: false }))]
    for (const data of invalid) {
      fetch.mockResolvedValueOnce(Response.json(data))
      await submit()
      expect(title.element.value).toBe('维护')
      expect(body.element.value).toBe('今晚')
      expect(wrapper.get('.el-alert--error').text()).toContain('响应异常')
      expect(key(fetch.mock.calls.length - 1)).toBe(key(0))
    }
    fetch.mockResolvedValueOnce(Response.json({ sent: 0, replayed: true }))
    await submit()
    expect(key(invalid.length)).toBe(key(0))
    expect(wrapper.text()).toContain('0 人，未重复发送')
  })

  it.each(['卸载', '切走再返回'])('%s后迟到的确认不发布，也不全局关闭弹窗', async mode => {
    const { wrapper, title, body, submit, fetch, confirm } = await editor()
    const close = vi.spyOn(ElMessageBox, 'close')
    let accept!: () => void
    confirm.mockReturnValueOnce(new Promise(resolve => { accept = () => resolve('confirm' as MessageBoxData) }))
    await title.setValue('维护'); await body.setValue('今晚'); await submit()
    if (mode === '卸载') wrapper.unmount()
    else {
      await menu(wrapper, '球员信息').trigger('click')
      await menu(wrapper, '公告发布').trigger('click')
    }
    accept(); await flushPromises()
    expect(close).not.toHaveBeenCalled()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('草稿和重试键仅保留在当前页面会话', async () => {
    const write = vi.spyOn(Storage.prototype, 'setItem')
    const first = await editor()
    first.fetch.mockRejectedValueOnce(new Error())
    await first.title.setValue('维护'); await first.body.setValue('今晚'); await first.submit()
    first.wrapper.unmount()
    const next = await editor()
    expect(next.title.element.value).toBe('')
    expect(next.body.element.value).toBe('')
    next.fetch.mockRejectedValueOnce(new Error())
    await next.title.setValue('维护'); await next.body.setValue('今晚'); await next.submit()
    expect(next.key(0)).not.toBe(first.key(0))
    expect(write).not.toHaveBeenCalled()
  })

  it('编辑后使用新键，401 返回登录页', async () => {
    const { wrapper, title, body, submit, fetch, key } = await editor()
    fetch.mockRejectedValueOnce(new Error()).mockResolvedValueOnce(Response.json({ error: '过期' }, { status: 401 }))
    await title.setValue('维护'); await body.setValue('今晚'); await submit()
    await body.setValue('明晚'); await submit()
    expect(key(1)).not.toBe(key(0))
    expect(wrapper.text()).toContain('管理员登录')
  })
})

describe('交易所退出保护', () => {
  async function edit() {
    const http = vi.mocked(fetch)
    http.mockResolvedValueOnce(Response.json({ products: [], total: 0 }))
    http.mockResolvedValueOnce(Response.json([{ item: 101, name: '普通强化卡', usage: '强化任意品质球员卡', tradable: true }]))
    const wrapper = open()
    async function click(label: string) {
      await wrapper.findAll('button').find(b => b.text() === label)!.trigger('click')
      await flushPromises()
    }
    await click('交易所管理'); await click('新增商品')
    expect(http.mock.calls.at(-1)?.[0]).toBe('/admin/api/exchange/item-permissions')
    http.mockClear()
    const confirm = vi.spyOn(ElMessageBox, 'confirm')
    return { wrapper, http, click, confirm }
  }

  it('写入中阻止退出，未决时取消退出保留原键，重试返回 401 立即失效', async () => {
    const { wrapper, http, click, confirm } = await edit()
    let finish!: (response: Response) => void
    http.mockReturnValueOnce(new Promise<Response>(resolve => { finish = resolve }))
    await click('保存商品'); await click('退出登录')
    expect(http).toHaveBeenCalledTimes(1)
    expect(http.mock.calls[0][0]).toBe('/admin/api/exchange/product')
    expect(confirm).not.toHaveBeenCalled()
    finish(Response.json({ error: '服务异常' }, { status: 503 })); await flushPromises()
    confirm.mockRejectedValueOnce('cancel')
    await click('退出登录')
    expect(confirm).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('重试原请求')
    http.mockResolvedValueOnce(Response.json({ error: '会话失效' }, { status: 401 }))
    await click('重试原请求')
    const [first, retry] = http.mock.calls
    expect(retry).toEqual(first)
    expect(wrapper.text()).toContain('管理员登录')
    expect(confirm).toHaveBeenCalledOnce()
  })

  it('403 保持登录并提示拒绝，确认放弃编辑后才退出', async () => {
    const { wrapper, http, click, confirm } = await edit()
    http.mockResolvedValueOnce(Response.json({ error: '无权保存商品' }, { status: 403 }))
    await click('保存商品')
    expect(wrapper.text()).toContain('无权保存商品')
    expect(wrapper.text()).not.toContain('重试原请求')
    confirm.mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm' as MessageBoxData)
    await click('退出登录')
    expect(wrapper.text()).toContain('保存商品')
    await click('退出登录')
    expect(http.mock.calls.at(-1)![0]).toBe('/admin/api/logout')
    expect(wrapper.text()).toContain('管理员登录')
  })
})

describe('替补席规则', () => {
  const rules = { initial: 10, step: 1, price: 200, maximum: 50, revision: 1 }
  async function editor() {
    const http = vi.mocked(fetch)
    http.mockResolvedValueOnce(Response.json(rules))
    const wrapper = open()
    await menu(wrapper, '替补席规则').trigger('click'); await flushPromises()
    expect(wrapper.get('.breadcrumb strong').text()).toBe('替补席规则')
    expect(http).toHaveBeenCalledWith('/admin/api/bench', expect.objectContaining({ method: 'GET' }))
    const field = (name: string) => wrapper.get<HTMLInputElement>(`main input[name="${name}"]`)
    const submit = async () => { await wrapper.get('main form').trigger('submit'); await flushPromises() }
    return { wrapper, http, field, submit }
  }

  it('拒绝错误价格、越界数量和无法完整扩充一次的规则', async () => {
    const { wrapper, http, field, submit } = await editor()
    for (const value of ['', '0', '-1', '1.5', '100000001']) {
      await field('price').setValue(value); await submit()
      expect(wrapper.get('.el-alert--error').text()).toContain('点券')
    }
    await field('price').setValue('200')
    await field('maximum').setValue('1001'); await submit()
    await field('maximum').setValue('11'); await field('step').setValue('2'); await submit()
    expect(wrapper.text()).toContain('至少扩充一次')
    expect(http).toHaveBeenCalledTimes(1)
  })

  it('直接保存规则对象，连续保存使用服务端返回的版本', async () => {
    const { wrapper, http, field, submit } = await editor()
    const updated = { initial: 12, step: 3, price: 100000000, maximum: 15 }
    for (const [key, value] of Object.entries(updated)) await field(key).setValue(String(value))
    for (const revision of [1, 2]) {
      updated.price = 100000001 - revision
      await field('price').setValue(String(updated.price))
      http.mockResolvedValueOnce(Response.json({ ...updated, revision: revision + 1 }))
      await submit()
      const [url, init] = http.mock.calls.at(-1)!
      expect(url).toBe('/admin/api/bench')
      expect(init?.method).toBe('PUT')
      expect(JSON.parse(String(init?.body))).toEqual({ ...updated, revision })
      expect(wrapper.text()).toContain('已保存')
    }
  })

  it('409 后禁止重复提交旧版本，重载后显示最新价格', async () => {
    const { wrapper, http, field, submit } = await editor()
    await field('price').setValue('300')
    http.mockResolvedValueOnce(Response.json({ error: '冲突' }, { status: 409 }))
    await submit(); await submit()
    expect(http).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('过期')
    http.mockResolvedValueOnce(Response.json({ ...rules, price: 400, revision: 3 }))
    await wrapper.findAll('main button').find(b => b.text() === '重新加载')!.trigger('click'); await flushPromises()
    expect(field('price').element.value).toBe('400')
    expect(wrapper.text()).not.toContain('过期')
  })
})

describe('管理菜单', () => {
  it('玩家管理支持批量操作、单队重抽和预览阵容', async () => {
    const fetch = vi.fn(async (url: string) => {
      if (url.endsWith('/generate') || url.endsWith('/reroll')) {
        return Response.json({ items: [{ draft: { club: url.endsWith('/reroll') ? '新球队' : '测试队', manager: '教练', style: '中场控制', formation: { name: '2-3-1A' }, members: [], score: 560, target: 560 } }] })
      }
      return Response.json({ items: [], total: 0 })
    })
    vi.stubGlobal('fetch', fetch)
    const wrapper = open()
    await menu(wrapper, '玩家管理').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('批量删除')
    const click = async (label: string) => {
      await wrapper.findAll('button').find(b => b.text() === label)!.trigger('click'); await flushPromises()
    }
    await click('生成预览')
    expect(wrapper.text()).toContain('查看阵容')
    await click('单队重抽')
    expect(wrapper.text()).toContain('新球队')
    wrapper.unmount()
  })
  it('保留球员信息为首页，切换阵型菜单和动态标题面包屑', async () => {
    const wrapper = open(); await flushPromises()
    expect(wrapper.findAll('nav button').map(button => button.text())).toEqual(['球员信息', '阵型模板', '玩家管理', '赛事管理', '技能管理', '公告发布', '国家挑战赛', '球员数据中心', '球员品质检测', '钱包管理', '任务管理', '抽卡管理', '收藏与羁绊', '交易所管理', '道具管理', '新手物品', '替补席规则', '系统管理'])
    expect(menu(wrapper, '球员信息').attributes('aria-current')).toBe('page')
    expect(wrapper.get('h1').text()).toBe('球员信息')
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('阵型模板')
    expect(wrapper.get('.breadcrumb strong').text()).toBe('阵型模板')
    expect(menu(wrapper, '阵型模板').attributes('aria-current')).toBe('page')
    expect(menu(wrapper, '球员信息').attributes('aria-current')).toBeUndefined()
    expect(hooks.confirmLeave).not.toHaveBeenCalled()
  })

  it('玩家管理默认固定分数，一键生成后刷新列表', async () => {
    const fetch = vi.fn(async (url: string, init?: RequestInit) => {
      if (url.endsWith('/generate')) {
        expect(JSON.parse(String(init?.body))).toMatchObject({ low: 560, high: 560, quantity: 1, tolerance: 5, preview: false })
        return Response.json({ items: [{ error: '没有可用阵型' }] })
      }
      return Response.json({ items: [], total: 0 })
    })
    vi.stubGlobal('fetch', fetch)
    const wrapper = open()
    await menu(wrapper, '玩家管理').trigger('click'); await flushPromises()
    expect(wrapper.get('.breadcrumb strong').text()).toBe('玩家管理')
    expect(wrapper.text()).toContain('经理人昵称')
    expect(wrapper.text()).not.toContain('教练名称')
    await wrapper.get('[data-test="generate"]').trigger('click'); await flushPromises()
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/generate'))).toHaveLength(1)
    expect(wrapper.text()).toContain('没有可用阵型')
    wrapper.unmount()
  })

  it('取消离开保持阵型页面，同意后才切回球员页面', async () => {
    const wrapper = open(); await flushPromises()
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    hooks.confirmLeave.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    await menu(wrapper, '球员信息').trigger('click'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('阵型模板')
    expect(hooks.formationUnmounted).not.toHaveBeenCalled()
    await menu(wrapper, '球员信息').trigger('click'); await flushPromises()
    expect(hooks.confirmLeave).toHaveBeenCalledTimes(2)
    expect(wrapper.get('h1').text()).toBe('球员信息')
    expect(wrapper.get('.breadcrumb strong').text()).toBe('球员信息')
    expect(hooks.formationUnmounted).toHaveBeenCalledOnce()
  })

  it('快速重复切换只等待一次离开确认', async () => {
    let resolve!: (value: boolean) => void
    hooks.confirmLeave.mockReturnValueOnce(new Promise<boolean>(yes => { resolve = yes }))
    const wrapper = open(); await flushPromises()
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    await menu(wrapper, '球员信息').trigger('click')
    await menu(wrapper, '球员信息').trigger('click')
    await menu(wrapper, '阵型模板').trigger('click')
    expect(hooks.confirmLeave).toHaveBeenCalledOnce()
    expect(wrapper.get('h1').text()).toBe('阵型模板')
    resolve(true); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('球员信息')
  })

  it('钱包管理菜单可切换，未提交调账时需确认离开', async () => {
    const wrapper = open(); await flushPromises()
    await menu(wrapper, '钱包管理').trigger('click'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('钱包管理')
    expect(wrapper.get('.breadcrumb strong').text()).toBe('钱包管理')
    expect(wrapper.text()).toContain('玩家资产')
    expect(wrapper.get('footer').text()).toContain('发放')
    expect(wrapper.get('footer').text()).toContain('扣减')
    expect(wrapper.get('footer').text()).not.toContain('不直接修改玩家资产')
    hooks.walletConfirmLeave.mockResolvedValueOnce(false)
    await menu(wrapper, '球员信息').trigger('click'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('钱包管理')
    expect(hooks.walletConfirmLeave).toHaveBeenCalledTimes(1)
    await menu(wrapper, '球员信息').trigger('click'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('球员信息')
    expect(hooks.walletUnmounted).toHaveBeenCalledOnce()
  })

  it('认证失效直接卸载，不等待 dirty 离开确认', async () => {
    const wrapper = open(); await flushPromises()
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    hooks.confirmLeave.mockResolvedValue(false)
    await logout(); await flushPromises()
    expect(wrapper.text()).toContain('管理员登录')
    expect(hooks.confirmLeave).not.toHaveBeenCalled()
    expect(hooks.formationUnmounted).toHaveBeenCalledOnce()
  })

  it('确认期间会话失效，旧同意不能影响重新登录后的首页', async () => {
    let resolve!: (value: boolean) => void
    hooks.confirmLeave.mockReturnValueOnce(new Promise<boolean>(yes => { resolve = yes }))
    const wrapper = open(); await flushPromises()
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    await menu(wrapper, '球员信息').trigger('click')
    await logout(); await flushPromises()
    expect(wrapper.text()).toContain('管理员登录')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"token":"new-test-only","identity":{"username":"test","root":true,"permissions":[]}}')))
    await login('test', 'test-only'); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('球员信息')
    await menu(wrapper, '阵型模板').trigger('click'); await flushPromises()
    resolve(true); await flushPromises()
    expect(wrapper.get('h1').text()).toBe('阵型模板')
  })
})
