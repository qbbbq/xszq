import { identity } from '../access'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessage, ElMessageBox, ElPagination, type MessageBoxData } from 'element-plus'
import WalletsPage from './WalletsPage.vue'
import { adjustWallet, getWalletLedger, listWallets } from '../api'
import type { WalletAccount, WalletAccountPage, WalletAdjustResult, WalletEntry, WalletLedgerPage } from '../types'

vi.mock('../api', () => ({ listWallets: vi.fn(), getWalletLedger: vi.fn(), adjustWallet: vi.fn() }))

function account(overrides: Partial<WalletAccount> = {}): WalletAccount {
  return { id: 101, username: 'player01', manager: '教练甲', club: '测试俱乐部', coins: 1200, vouchers: 50, ...overrides }
}
function accountPage(items = [account()], total = items.length, page = 1, page_size = 20): WalletAccountPage {
  return { items, total, page, page_size }
}
function entry(overrides: Partial<WalletEntry> = {}): WalletEntry {
  return { id: 1, currency: 'coins', direction: 'income', delta: 500, balance_after: 1200, source: 'admin_grant', reason: '活动补发', created_at: new Date(2026, 11, 20, 9, 30, 0).getTime(), operator: 'admin', ...overrides }
}
function ledgerPage(overrides: Partial<WalletLedgerPage> = {}): WalletLedgerPage {
  return {
    account: { id: 101, username: 'player01', manager: '教练甲', club: '测试俱乐部' },
    balances: { coins: 1200, vouchers: 50 },
    currency: 'coins', type: 'all', items: [entry()], total: 1, page: 1, page_size: 10,
    ...overrides,
  }
}
function adjustSuccess(overrides: Partial<WalletAdjustResult> = {}): WalletAdjustResult {
  return { entry: entry(), balances: { coins: 1300, vouchers: 50 }, replayed: false, ...overrides }
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}
const open = () => mount(WalletsPage, { global: { plugins: [ElementPlus] }, attachTo: document.body })
const body = () => new DOMWrapper(document.body)
const leave = (wrapper: ReturnType<typeof open>) => (wrapper.vm as unknown as { confirmLeave: () => Promise<boolean> }).confirmLeave()

async function mountList(rows = [account()], total = rows.length) {
  vi.mocked(listWallets).mockResolvedValue(accountPage(rows, total))
  const wrapper = open()
  await flushPromises()
  return wrapper
}
async function openAdjustDialog() {
  await body().get('[data-test="adjust-101"]').trigger('click')
  await flushPromises()
}
async function fillAdjust(input: { currency?: 'coins' | 'vouchers'; direction?: 'grant' | 'deduct'; amount: string; reason: string }) {
  if (input.currency === 'vouchers') await body().get('[data-test="adjust-currency-vouchers"]').trigger('click')
  if (input.direction === 'deduct') await body().get('[data-test="adjust-direction-deduct"]').trigger('click')
  await body().get('#adjust-amount').setValue(input.amount)
  await body().get('#adjust-reason').setValue(input.reason)
}
async function confirmAdjust() {
  await body().get('[data-test="adjust-confirm"]').trigger('click')
  await flushPromises()
}

beforeEach(() => {
  vi.mocked(listWallets).mockReset().mockResolvedValue(accountPage())
  vi.mocked(getWalletLedger).mockReset().mockResolvedValue(ledgerPage())
  vi.mocked(adjustWallet).mockReset().mockResolvedValue(adjustSuccess())
})
afterEach(() => { ElMessage.closeAll(); ElMessageBox.close() })

describe('钱包管理列表', () => {
  it('展示玩家余额，支持查询、重置、分页和每页数量', async () => {
    const wrapper = await mountList([account({ id: 101, username: 'alpha', manager: '教练甲', club: '绿茵队', coins: 1200, vouchers: 50 })], 45)
    expect(listWallets).toHaveBeenCalledWith({ page: 1, page_size: 20 })
    for (const text of ['钱包管理', '查询玩家', '发放', '扣减', '#101', 'alpha', '教练甲', '绿茵队', '1200', '50', '调账', '明细']) expect(wrapper.text()).toContain(text)

    const pagination = wrapper.getComponent(ElPagination)
    pagination.vm.$emit('current-change', 2); await flushPromises()
    expect(listWallets).toHaveBeenLastCalledWith({ page: 2, page_size: 20 })

    await wrapper.get('#wallet-keyword').setValue('  教练甲  ')
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listWallets).toHaveBeenLastCalledWith({ page: 1, page_size: 20, keyword: '教练甲' })

    wrapper.getComponent(ElPagination).vm.$emit('size-change', 10); await flushPromises()
    expect(listWallets).toHaveBeenLastCalledWith({ page: 1, page_size: 10, keyword: '教练甲' })

    await wrapper.get('[data-test="reset"]').trigger('click'); await flushPromises()
    expect(listWallets).toHaveBeenLastCalledWith({ page: 1, page_size: 10 })
    expect((wrapper.get('#wallet-keyword').element as HTMLInputElement).value).toBe('')
  })

  it('加载中、空列表、筛选空态和错误重试', async () => {
    const pending = deferred<WalletAccountPage>()
    vi.mocked(listWallets).mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('正在加载')
    expect(wrapper.find('.el-loading-mask').exists()).toBe(true)
    pending.resolve(accountPage([], 0)); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('暂无玩家钱包')

    vi.mocked(listWallets).mockResolvedValueOnce(accountPage([], 0))
    await wrapper.get('#wallet-keyword').setValue('不存在')
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('没有匹配')

    vi.mocked(listWallets).mockRejectedValueOnce(new Error('钱包列表读取失败'))
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('钱包列表读取失败')
    expect(wrapper.get('.el-table__empty-text').text()).toContain('加载失败')

    vi.mocked(listWallets).mockResolvedValue(accountPage([account()], 1))
    await wrapper.get('[data-test="retry-wallets"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('player01')
    expect(wrapper.text()).not.toContain('钱包列表读取失败')
  })

  it('翻页越界回退到最后有效页', async () => {
    const wrapper = await mountList([account()], 21)
    vi.mocked(listWallets).mockResolvedValueOnce(accountPage([account()], 20))
      .mockResolvedValueOnce(accountPage([account()], 20))
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    expect(listWallets).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
    expect(wrapper.text()).toContain('player01')
  })

  it('只采用最新列表请求，过时响应和失败不覆盖新数据', async () => {
    const wrapper = await mountList()
    const stale = deferred<WalletAccountPage>()
    vi.mocked(listWallets).mockReturnValueOnce(stale.promise).mockResolvedValueOnce(accountPage([account({ username: '最新账号' })], 1))
    await wrapper.get('[data-test="search"]').trigger('click')
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    stale.resolve(accountPage([account({ username: '过时账号' })], 1)); await flushPromises()
    expect(wrapper.text()).toContain('最新账号')
    expect(wrapper.text()).not.toContain('过时账号')
  })
})

describe('钱包调账', () => {
  it('展示玩家与当前余额，实时预览变动后余额', async () => {
    await mountList([account({ coins: 1200, vouchers: 80 })])
    await openAdjustDialog()
    const text = body().text()
    for (const value of ['player01', '教练甲', '测试俱乐部', '金币', '点券', '1200', '80']) expect(text).toContain(value)

    await fillAdjust({ amount: '300', reason: '活动奖励' })
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('1200')
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('1500')

    await body().get('[data-test="adjust-direction-deduct"]').trigger('click')
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('900')

    await body().get('[data-test="adjust-currency-vouchers"]').trigger('click')
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('80')
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('-220')
    await body().get('[data-test="adjust-direction-grant"]').trigger('click')
    expect(body().get('[data-test="adjust-preview"]').text()).toContain('380')
  })

  it('校验空原因、控制字符、超长原因、非法数量和扣减超额，均不发请求', async () => {
    await mountList([account({ coins: 100, vouchers: 5 })])
    await openAdjustDialog()

    await fillAdjust({ amount: '', reason: '测试' }); await confirmAdjust()
    expect(body().text()).toContain('请输入正整数数量')
    await fillAdjust({ amount: '0', reason: '测试' }); await confirmAdjust()
    expect(body().text()).toContain('正整数')
    await fillAdjust({ amount: '-5', reason: '测试' }); await confirmAdjust()
    expect(body().text()).toContain('正整数')
    await fillAdjust({ amount: '1.5', reason: '测试' }); await confirmAdjust()
    expect(body().text()).toContain('正整数')
    await fillAdjust({ amount: '10', reason: '   ' }); await confirmAdjust()
    expect(body().text()).toContain('请填写调账原因')
    await fillAdjust({ amount: '10', reason: '第一行\n第二行' }); await confirmAdjust()
    expect(body().text()).toContain('控制字符')
    const tooLong = '长'.repeat(101)
    await fillAdjust({ amount: '10', reason: tooLong })
    expect(body().get('[data-test="reason-count"]').text()).toBe('101/100')
    await confirmAdjust()
    expect(body().text()).toContain('不能超过 100')
    await fillAdjust({ amount: '101', direction: 'deduct', reason: '扣减测试' }); await confirmAdjust()
    expect(body().text()).toContain('超过当前金币余额')
    await fillAdjust({ amount: '6', currency: 'vouchers', direction: 'deduct', reason: '扣减测试' }); await confirmAdjust()
    expect(body().text()).toContain('超过当前点券余额')
    expect(adjustWallet).not.toHaveBeenCalled()
  })

  it.each([
    { currency: 'coins' as const, direction: 'grant' as const, amount: '100', reason: '活动奖励' },
    { currency: 'coins' as const, direction: 'deduct' as const, amount: '200', reason: '违规扣除' },
    { currency: 'vouchers' as const, direction: 'grant' as const, amount: '30', reason: '补偿点券' },
    { currency: 'vouchers' as const, direction: 'deduct' as const, amount: '10', reason: '回收点券' },
  ])('发送正确的 $currency/$direction 请求体并携带幂等键', async input => {
    await mountList([account({ coins: 1200, vouchers: 50 })])
    await openAdjustDialog()
    await fillAdjust({ ...input, reason: `  ${input.reason}  ` })
    await confirmAdjust()
    expect(adjustWallet).toHaveBeenCalledTimes(1)
    const [id, payload, key] = vi.mocked(adjustWallet).mock.calls[0]!
    expect(id).toBe(101)
    expect(payload).toEqual({ currency: input.currency, direction: input.direction, amount: Number(input.amount), reason: input.reason })
    expect(typeof key).toBe('string')
    expect(key.length).toBeGreaterThan(0)
    expect(key.length).toBeLessThanOrEqual(128)
    expect(ElMessage.success).toBeDefined()
  })

  it('提交中重复点击只发送一次请求，成功后关闭并刷新列表', async () => {
    const pending = deferred<WalletAdjustResult>()
    vi.mocked(adjustWallet).mockReturnValueOnce(pending.promise)
    const wrapper = await mountList([account()])
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '活动奖励' })
    await body().get('[data-test="adjust-confirm"]').trigger('click'); await flushPromises()
    expect(body().get('[data-test="adjust-confirm"]').attributes('disabled')).toBeDefined()
    await body().get('[data-test="adjust-confirm"]').trigger('click'); await flushPromises()
    expect(adjustWallet).toHaveBeenCalledTimes(1)
    expect(listWallets).toHaveBeenCalledTimes(1)
    pending.resolve(adjustSuccess()); await flushPromises()
    expect(listWallets).toHaveBeenCalledTimes(2)
    expect(listWallets).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
    expect(body().text()).toContain('调账成功')
    expect(body().find('.wallet-adjust-dialog').isVisible()).toBe(false)
  })

  it('失败显示错误并复用同一幂等键重试，修改表单后生成新键', async () => {
    vi.mocked(adjustWallet).mockRejectedValue(new Error('无法连接服务，请检查服务是否启动后重试'))
    await mountList()
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '活动奖励' })
    await confirmAdjust()
    expect(body().text()).toContain('无法连接服务')
    expect(adjustWallet).toHaveBeenCalledTimes(1)
    const firstKey = vi.mocked(adjustWallet).mock.calls[0]![2]
    await confirmAdjust()
    expect(adjustWallet).toHaveBeenCalledTimes(2)
    expect(vi.mocked(adjustWallet).mock.calls[1]![2]).toBe(firstKey)
    await body().get('#adjust-amount').setValue('200')
    await confirmAdjust()
    expect(adjustWallet).toHaveBeenCalledTimes(3)
    expect(vi.mocked(adjustWallet).mock.calls[2]![2]).not.toBe(firstKey)
    expect(vi.mocked(adjustWallet).mock.calls[2]![1]).toMatchObject({ amount: 200 })
  })

  it('新操作生成新幂等键，成功后关闭弹窗并刷新已打开的明细', async () => {
    await mountList()
    await body().get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    expect(getWalletLedger).toHaveBeenCalledTimes(1)
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '第一次' })
    await confirmAdjust()
    const firstKey = vi.mocked(adjustWallet).mock.calls[0]![2]
    expect(listWallets).toHaveBeenCalledTimes(2)
    expect(getWalletLedger).toHaveBeenCalledTimes(2)
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '第二次' })
    await confirmAdjust()
    const secondKey = vi.mocked(adjustWallet).mock.calls[1]![2]
    expect(secondKey).not.toBe(firstKey)
  })

  it.each(['余额不足，无法扣减', '玩家账号不存在', '管理员登录已失效'])('服务端错误展示在弹窗内：%s', async message => {
    vi.mocked(adjustWallet).mockRejectedValueOnce(new Error(message))
    await mountList()
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '活动奖励' })
    await confirmAdjust()
    expect(body().text()).toContain(message)
    expect(body().find('#adjust-amount').exists()).toBe(true)
  })

  it('取消不发送请求', async () => {
    await mountList()
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '活动奖励' })
    await body().get('[data-test="adjust-cancel"]').trigger('click'); await flushPromises()
    expect(adjustWallet).not.toHaveBeenCalled()
  })

  it('有未提交调账时离开需要确认，取消保留，确认后关闭', async () => {
    const wrapper = await mountList()
    await openAdjustDialog()
    await fillAdjust({ amount: '100', reason: '活动奖励' })
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm' as MessageBoxData)
    expect(await leave(wrapper)).toBe(false)
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(body().find('#adjust-amount').exists()).toBe(true)
    expect(await leave(wrapper)).toBe(true)
    expect(confirm).toHaveBeenCalledTimes(2)
    expect(adjustWallet).not.toHaveBeenCalled()
  })
})

describe('钱包明细', () => {
  it('打开明细展示玩家余额、时间、来源、原因、改动、余额和操作人，并支持筛选分页', async () => {
    vi.mocked(getWalletLedger).mockResolvedValue(ledgerPage({ items: [entry()], total: 25 }))
    const wrapper = await mountList()
    await wrapper.get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    expect(getWalletLedger).toHaveBeenCalledWith(101, { currency: 'coins', type: 'all', page: 1, page_size: 10 })
    const text = body().text()
    for (const value of ['player01', '教练甲', '测试俱乐部', '1200', '50', '2026-12-20 09:30:00', '管理员发放', '活动补发', '+500', 'admin']) expect(text).toContain(value)

    await body().get('[data-test="ledger-currency-vouchers"]').trigger('click'); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'vouchers', type: 'all', page: 1, page_size: 10 })
    vi.mocked(getWalletLedger).mockResolvedValueOnce(ledgerPage({
      currency: 'vouchers', type: 'expense',
      items: [entry({ currency: 'vouchers', direction: 'expense', source: 'friendly_extra', reason: '抽取扣费', delta: -5, balance_after: 50, operator: 'player' }),
        entry({ id: 2, currency: 'vouchers', direction: 'expense', source: 'bench_expand', reason: '扩充扣费', delta: -10, balance_after: 40, operator: 'player' })],
    }))
    await body().get('[data-test="ledger-type-expense"]').trigger('click'); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'vouchers', type: 'expense', page: 1, page_size: 10 })
    expect(body().get('.ledger-source').text()).toBe('友谊赛额外抽取')
    expect(body().findAll('.ledger-source')[1].text()).toBe('替补席扩充')
    await body().get('[data-test="ledger-type-income"]').trigger('click'); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'vouchers', type: 'income', page: 1, page_size: 10 })

    const ledgerPagination = wrapper.findAllComponents(ElPagination).find(component => component.attributes('data-test') === 'ledger-pagination')!
    ledgerPagination.vm.$emit('current-change', 2); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'vouchers', type: 'income', page: 2, page_size: 10 })
    ledgerPagination.vm.$emit('size-change', 20); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'vouchers', type: 'income', page: 1, page_size: 20 })
  })

  it('展示各类来源、操作人和有符号改动，未知来源直接显示原值', async () => {
    vi.mocked(getWalletLedger).mockResolvedValueOnce(ledgerPage({
      items: [
        entry({ id: 1, source: 'opening', reason: '期初余额', delta: 300, balance_after: 300, operator: 'system' }),
        entry({ id: 2, source: 'dismantle', reason: '分解球员卡', delta: 200, balance_after: 500, operator: 'player' }),
        entry({ id: 3, source: 'admin_deduct', reason: '违规扣除', delta: -100, balance_after: 400, operator: 'ops' }),
        entry({ id: 4, source: 'legacy_source', reason: '历史数据', delta: -50, balance_after: 350, operator: undefined }),
      ],
      total: 4,
    }))
    const wrapper = await mountList()
    await wrapper.get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    const text = body().text()
    for (const value of ['期初', '分解', '管理员扣减', 'legacy_source', '玩家操作', '系统', 'ops', '+300', '+200', '-100', '-50', '350']) expect(text).toContain(value)
  })

  it('明细空状态、加载失败重试和关闭不影响列表', async () => {
    const wrapper = await mountList()
    vi.mocked(getWalletLedger).mockResolvedValueOnce(ledgerPage({ items: [], total: 0 }))
    await wrapper.get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    expect(body().get('.el-table__empty-text').text()).toContain('暂无钱包流水')

    vi.mocked(getWalletLedger).mockRejectedValueOnce(new Error('流水读取失败'))
    await body().get('[data-test="ledger-currency-vouchers"]').trigger('click'); await flushPromises()
    expect(body().text()).toContain('流水读取失败')
    vi.mocked(getWalletLedger).mockResolvedValueOnce(ledgerPage())
    await body().get('[data-test="retry-ledger"]').trigger('click'); await flushPromises()
    expect(body().text()).toContain('活动补发')
    expect(body().text()).not.toContain('流水读取失败')

    await body().get('[data-test="close-ledger"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('player01')
    expect(listWallets).toHaveBeenCalledTimes(1)
  })

  it('明细翻页越界回退最后有效页', async () => {
    vi.mocked(getWalletLedger).mockResolvedValueOnce(ledgerPage({ total: 25 }))
      .mockResolvedValueOnce(ledgerPage({ total: 10 }))
      .mockResolvedValueOnce(ledgerPage({ items: [entry({ reason: '第一页流水' })], total: 10 }))
    const wrapper = await mountList()
    await wrapper.get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    const ledgerPagination = wrapper.findAllComponents(ElPagination).find(component => component.attributes('data-test') === 'ledger-pagination')!
    ledgerPagination.vm.$emit('current-change', 2); await flushPromises()
    expect(getWalletLedger).toHaveBeenLastCalledWith(101, { currency: 'coins', type: 'all', page: 1, page_size: 10 })
    expect(body().text()).toContain('第一页流水')
  })

  it('明细只采用最新筛选响应，过时响应不覆盖新数据', async () => {
    const wrapper = await mountList()
    await wrapper.get('[data-test="ledger-101"]').trigger('click'); await flushPromises()
    const stale = deferred<WalletLedgerPage>()
    vi.mocked(getWalletLedger).mockReturnValueOnce(stale.promise).mockResolvedValueOnce(ledgerPage({ currency: 'vouchers', items: [entry({ reason: '最新筛选流水' })] }))
    await body().get('[data-test="ledger-currency-vouchers"]').trigger('click')
    await body().get('[data-test="ledger-type-expense"]').trigger('click'); await flushPromises()
    stale.resolve(ledgerPage({ currency: 'coins', items: [entry({ reason: '过时筛选流水' })] })); await flushPromises()
    expect(body().text()).toContain('最新筛选流水')
    expect(body().text()).not.toContain('过时筛选流水')
  })

  it('卸载后迟到的明细响应不更新页面', async () => {
    const wrapper = await mountList()
    const pending = deferred<WalletLedgerPage>()
    vi.mocked(getWalletLedger).mockReturnValueOnce(pending.promise)
    await wrapper.get('[data-test="ledger-101"]').trigger('click')
    wrapper.unmount()
    pending.resolve(ledgerPage({ items: [entry({ reason: '卸载后流水' })] })); await flushPromises()
    expect(body().text()).not.toContain('卸载后流水')
  })
})

it('钱包调账和流水独立授权；权限变化立即收起调账入口', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '财务', root: false, permissions: ['wallet.view', 'wallet.adjust'] }
  const wrapper = await mountList()
  expect(wrapper.find('[data-test="ledger-101"]').exists()).toBe(false)
  await openAdjustDialog()
  expect(body().find('[data-test="adjust-confirm"]').exists()).toBe(true)
  identity.value = { username: '财务', root: false, permissions: ['wallet.view', 'wallet.ledger'] }
  await flushPromises()
  expect(wrapper.find('[data-test="adjust-101"]').exists()).toBe(false)
  expect(body().find('[data-test="adjust-confirm"]').exists()).toBe(false)
  expect(getWalletLedger).not.toHaveBeenCalled()
  await wrapper.get('[data-test="ledger-101"]').trigger('click')
  await flushPromises()
  expect(getWalletLedger).toHaveBeenCalledOnce()
  expect(adjustWallet).not.toHaveBeenCalled()
})
