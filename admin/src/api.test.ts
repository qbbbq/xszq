import { afterEach, describe, expect, it, vi } from 'vitest'
import { adjustWallet, createPlayer, updatePlayer, deletePlayer, getWalletLedger, isAuthenticated, listPlayers, listWallets, login, logout, onAuthChange } from './api'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import PlayerEditor from './components/PlayerEditor.vue'
import { testPlayer, testPositions } from './test-fixtures'

afterEach(async () => { vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 204 }))); await logout() })

describe('管理接口客户端', () => {
  it('编辑弹窗加载并提交六项扩展资料，保留绑定技能且排除只读字段', async () => {
    const record = {
      ...testPlayer(105), player_id: 10, code: 'web-105', source_id: '梅西(世界冠军)', level: null,
      skill: '蓝白加冕', skill_level: 9, skill_status: 'implemented', preview_key: 'crown',
      skill_rule: { id: 'blue_white_crown' }, deletable: false, delete_reason: '发卡引用',
    }
    const changes = {
      birthday: '1987-06-24', birthday_note: '已核对', bio: '第一行\n第二行',
      portrait_file: 'messi-105.png', skill_description: '更新说明，不改变执行规则',
    }
    const fetchMock = vi.fn().mockResolvedValueOnce(Response.json(record))
      .mockResolvedValueOnce(Response.json({ ...record, ...changes, portrait_default: false }))
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = mount(PlayerEditor, { props: { modelValue: true, playerId: 105, positions: testPositions }, global: { plugins: [ElementPlus] }, attachTo: document.body })
    await flushPromises()
    const dialog = new DOMWrapper(document.body)
    for (const key of Object.keys(changes) as (keyof typeof changes)[]) {
      const field = dialog.find<HTMLInputElement | HTMLTextAreaElement>(`#player-${key.replaceAll('_', '-')}`)
      expect(field.exists(), key).toBe(true)
      expect(field.element.value).toBe(record[key])
      expect(field.element.disabled || field.element.readOnly).toBe(false)
      await field.setValue(changes[key])
    }
    const toggle = dialog.get<HTMLInputElement>('#player-portrait-default')
    expect(toggle.element.checked).toBe(true)
    await toggle.setValue(false)
    await dialog.get('[data-test="save-player"]').trigger('click'); await flushPromises()
    expect(wrapper.emitted('saved')).toHaveLength(1)
    const [url, init] = fetchMock.mock.calls[1]!
    expect([url, init.method]).toEqual(['/admin/api/players/105', 'PUT'])
    expect(JSON.parse(init.body)).toEqual({
      name: record.name, quality: record.quality, positions: record.positions, rating: record.rating, level: null,
      country: record.country, club: record.club, base_attributes: record.base_attributes, skill: '蓝白加冕', skill_level: 9,
      ...changes, portrait_default: false,
      portrait_change: { previous: record.portrait_file, previous_default: true, previous_pair_id: '', pair_id: '' },
    })
    wrapper.unmount()
  })
  it('区分身份冲突与绑定保护，不提示已取消的互斥品质', async () => {
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(Response.json({ error: '版本编号、版本代码或同球员互斥品质冲突' }, { status: 409 }))
      .mockResolvedValueOnce(Response.json({ error: '不能修改绑定技能或删除受保护的球员版本' }, { status: 409 })))
    await expect(createPlayer(testPlayer())).rejects.toThrow('版本编号或同一球员的版本代码已被占用')
    await expect(updatePlayer(105, testPlayer())).rejects.toThrow('不能修改绑定技能')
  })
  it('新增和更新只发送服务端允许的完整字段，保留空值和扩展资料', async () => {
    const player = { ...testPlayer(), source_id: '源名', level: null, skill: '', skill_level: null, skill_status: 'none' as const }
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) => Response.json(player))
    vi.stubGlobal('fetch', fetchMock)
    await createPlayer(player); await updatePlayer(player.id, player)
    const { base_stats, attribute_source, source_id, skill_status, preview_key, legacy_position, position_names, position_abbreviation, deletable, delete_reason, ...create } = player
    const { id, player_id, code, ...update } = create
    expect(fetchMock.mock.calls.map(([url, init]) => [url, init.method, JSON.parse(String(init.body))])).toEqual([
      ['/admin/api/players', 'POST', create], ['/admin/api/players/9001', 'PUT', update],
    ])
  })
  it('携带独立令牌，204 不解析 JSON', async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response('{"token":"test-token"}')).mockResolvedValueOnce(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetchMock)
    await login('operator', 'test-only')
    expect(isAuthenticated()).toBe(true)
    await deletePlayer(9001)
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/admin/api/players/9001')
    expect(new Headers(fetchMock.mock.calls[1]?.[1]?.headers).get('Authorization')).toBe('Bearer test-token')
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })
  it('401 清理会话并显示中文错误', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(new Response('{"token":"test-token"}')).mockResolvedValueOnce(new Response('{"error":"管理员登录已失效"}', { status: 401 })))
    await login('operator', 'test-only')
    const listener = vi.fn(); const off = onAuthChange(listener)
    await expect(listPlayers({ page: 1, page_size: 20 })).rejects.toThrow('管理员登录已失效')
    expect(isAuthenticated()).toBe(false)
    expect(listener).toHaveBeenCalledWith(false)
    off()
  })
  it('非 JSON 401 只清除发起请求时的会话', async () => {
    let expire!: (response: Response) => void
    const late = new Promise<Response>(resolve => { expire = resolve })
    const unauthorized = () => new Response('Unauthorized', { status: 401 })
    vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(Response.json({ token: 'old' }))
      .mockReturnValueOnce(late).mockResolvedValueOnce(Response.json({ token: 'new' }))
      .mockResolvedValueOnce(unauthorized()))
    await login('test', 'test-only')
    const pending = listPlayers({ page: 1, page_size: 20 })
    await login('test', 'test-only')
    expire(unauthorized())
    await expect(pending).rejects.toThrow()
    expect(isAuthenticated()).toBe(true)
    await expect(listPlayers({ page: 1, page_size: 20 })).rejects.toThrow()
    expect(isAuthenticated()).toBe(false)
  })
  it('网络失败提供可读提示', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    await expect(listPlayers({ page: 1, page_size: 20 })).rejects.toThrow('无法连接服务')
  })
  it('钱包接口携带查询参数、严格调账请求体和幂等键头，不落存储', async () => {
    const entry = { id: 1, currency: 'vouchers', direction: 'expense', delta: -5, balance_after: 10, source: 'admin_deduct', reason: '测试', created_at: 1, operator: 'operator' }
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response('{"token":"wallet-token"}'))
      .mockResolvedValueOnce(Response.json({ items: [], total: 0, page: 2, page_size: 10 }))
      .mockResolvedValueOnce(Response.json({ account: { id: 7, username: 'u', manager: 'm', club: 'c' }, balances: { coins: 3, vouchers: 10 }, currency: 'vouchers', type: 'expense', items: [], total: 0, page: 3, page_size: 20 }))
      .mockResolvedValueOnce(Response.json({ entry, balances: { coins: 3, vouchers: 10 }, replayed: false }))
    vi.stubGlobal('fetch', fetchMock)
    await login('operator', 'test-only')
    await listWallets({ keyword: '教练', page: 2, page_size: 10 })
    await getWalletLedger(7, { currency: 'vouchers', type: 'expense', page: 3, page_size: 20 })
    await adjustWallet(7, { currency: 'vouchers', direction: 'deduct', amount: 5, reason: '测试' }, 'key-123')
    const calls = fetchMock.mock.calls
    const listUrl = new URL(calls[1]![0], 'http://local')
    expect(listUrl.pathname).toBe('/admin/api/wallets')
    expect([listUrl.searchParams.get('keyword'), listUrl.searchParams.get('page'), listUrl.searchParams.get('page_size')]).toEqual(['教练', '2', '10'])
    const ledgerUrl = new URL(calls[2]![0], 'http://local')
    expect(ledgerUrl.pathname).toBe('/admin/api/wallets/7/ledger')
    expect([ledgerUrl.searchParams.get('currency'), ledgerUrl.searchParams.get('type'), ledgerUrl.searchParams.get('page'), ledgerUrl.searchParams.get('page_size')]).toEqual(['vouchers', 'expense', '3', '20'])
    const [url, init] = calls[3] as [string, RequestInit]
    expect([url, init.method, init.cache, init.credentials]).toEqual(['/admin/api/wallets/7/adjust', 'POST', 'no-store', 'omit'])
    const headers = new Headers(init.headers)
    expect(headers.get('Idempotency-Key')).toBe('key-123')
    expect(headers.get('Authorization')).toBe('Bearer wallet-token')
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init.body))).toEqual({ currency: 'vouchers', direction: 'deduct', amount: 5, reason: '测试' })
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })
  it('钱包接口显示服务端中文错误，401 清理会话', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValueOnce(new Response('{"token":"wallet-token"}'))
      .mockResolvedValueOnce(new Response('{"error":"余额不足，无法扣减"}', { status: 409 }))
      .mockResolvedValueOnce(new Response('{"error":"管理员登录已失效"}', { status: 401 })))
    await login('operator', 'test-only')
    await expect(adjustWallet(7, { currency: 'coins', direction: 'deduct', amount: 5, reason: '测试' }, 'key-123')).rejects.toThrow('余额不足，无法扣减')
    expect(isAuthenticated()).toBe(true)
    await expect(listWallets({ page: 1, page_size: 20 })).rejects.toThrow('管理员登录已失效')
    expect(isAuthenticated()).toBe(false)
  })
})
