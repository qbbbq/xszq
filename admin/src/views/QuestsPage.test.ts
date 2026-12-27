import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { configError, newTask, type QuestConfig } from '../quests'
import { walletSourceLabel } from '../wallets'
import QuestsPage from './QuestsPage.vue'

function fixture(): QuestConfig {
  return { revision: 7, tasks: [{ ...newTask('daily'), id: 'login', name: '每日登录', activity: 10 }],
    draw: { enabled: true, count: 5, rounds: 1, level: 1, mode: 'independent', quality: 3, guarantees: 1,
      positions: [], repeat: true, weights: [55,35,10,0,0,0,0,0], pool: [] } }
}

async function open() {
  const fetch = vi.fn().mockResolvedValueOnce(Response.json(fixture()))
  vi.stubGlobal('fetch', fetch)
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  const view = mount(QuestsPage, { global: { plugins: [ElementPlus] } })
  await flushPromises()
  expect(fetch).toHaveBeenCalledWith('/admin/api/quests', expect.objectContaining({ method: 'GET' }))
  async function click(label: string) {
    await view.findAll('button').find(b => b.text() === label)!.trigger('click')
    await flushPromises()
  }
  return { fetch, view, click }
}

it('任务数值边界、非日周积分、宝箱指标和抽卡约束', () => {
  const c = fixture(), t = c.tasks[0]
  Object.assign(t, { target: 1000000, activity: 1000, sort: 100000, stage: 1 })
  expect(configError(c)).toBe('')
  for (const patch of [{ target: 0 }, { target: 1000001 }, { target: 1.5 }, { activity: 1001 }, { activity: -1 },
    { category: 'beginner' as const }, { sort: -1 }, { sort: 100001 }, { stage: 0 }, { id: 'BAD' }, { metric: 'activity' as const }]) {
    expect(configError({ ...c, tasks: [{ ...t, ...patch }] })).toBeTruthy()
  }
  c.draw.mode = 'fixed'
  c.draw.positions = [6]
  expect(configError(c)).toContain('位置')
  c.draw.positions = [5]
  expect(configError(c)).toBe('')
  c.draw.weights[0] = 54
  expect(configError(c)).toContain('权重')
  expect(walletSourceLabel('quest')).toBe('任务奖励')
})

it('任务禁发金币，点券和卡片数量遵守服务端上限', () => {
  const c = fixture(), r = c.tasks[0].rewards[0]
  expect(r.kind).toBe('vouchers')
  r.amount = 1_000_000_000
  expect(configError(c)).toBe('')
  r.amount++
  expect(configError(c)).toBeTruthy()
  Object.assign(r, { kind: 'coins', amount: 1 })
  expect(configError(c)).toBeTruthy()
  Object.assign(r, { kind: 'card', amount: 100, level: 1, id: 105 })
  expect(configError(c)).toBe('')
  r.amount++
  expect(configError(c)).toBeTruthy()
})

it('跨页保留修改，全量保存旧版本、完整宝箱字段和数字版本 ID', async () => {
  const { view, fetch, click } = await open()
  await click('启用')
  await click('活跃宝箱')
  await click('新增宝箱')
  await view.get('[name=id]').setValue('daily_10')
  await view.get('[name=name]').setValue('日宝箱')
  await view.get('[name=target]').setValue(10)
  await click('新手抽卡')
  await view.get('[name=pool]').setValue('101,abc')
  await click('保存全部配置')
  expect(view.text()).toContain('正整数版本 ID')
  expect(fetch).toHaveBeenCalledTimes(1)
  await view.get('[name=pool]').setValue('101, 105')
  const expected = fixture()
  expected.tasks[0].enabled = true
  expected.tasks.push({ id: 'daily_10', name: '日宝箱', category: 'daily_chest', description: '', enabled: false, sort: 0,
    metric: 'activity', activity: 0, target: 10, stage: 1, chain: '', start: 0, end: 0, resend: true,
    rewards: [{ kind: 'vouchers', id: 0, level: 0, amount: 1 }] })
  expected.draw.pool = [101,105]
  fetch.mockResolvedValueOnce(Response.json({ ...expected, revision: 8 }))
  await click('保存全部配置')
  expect(fetch.mock.calls[1][1].method).toBe('PUT')
  expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual(expected)
  expect(view.text()).toContain('版本 8')
  expect(view.text()).not.toContain('未保存')
})

it('稳定 ID 不可编辑，版本冲突保留草稿，删除和离开需要确认', async () => {
  const { view, fetch, click } = await open()
  await click('编辑')
  expect(view.get('[name=id]').attributes('disabled')).toBeDefined()
  await view.get('[name=name]').setValue('新名称')
  fetch.mockResolvedValueOnce(Response.json({ error: 'conflict' }, { status: 409 }))
  await click('保存全部配置')
  expect(view.text()).toContain('草稿已保留')
  vi.mocked(window.confirm).mockReturnValue(false)
  expect(view.vm.confirmLeave()).toBe(false)
  await click('删除')
  expect(view.text()).toContain('新名称')
  vi.mocked(window.confirm).mockReturnValue(true)
  await click('删除')
  expect(view.text()).toContain('暂无配置')
})

it('按玩家 ID 查询快照和四类日志，更换玩家清除旧结果', async () => {
  const { view, fetch, click } = await open()
  await click('玩家进度与日志')
  const input = view.get('input')
  await input.setValue('-1')
  await view.get('form').trigger('submit')
  expect(fetch).toHaveBeenCalledTimes(1)
  fetch.mockResolvedValueOnce(Response.json({ state: { daily_activity: 10, weekly_activity: 20, beginner: true, remaining: 3,
    tasks: [{ ...fixture().tasks[0], progress: 1, claimed: true }], cards: [{ id: 105, quality: 3, level: 1 }] },
    records: ['claim','mail','attachment','draw'].map(kind => ({ kind, at: 123456789, task_id: 'login', rewards: [{ kind: 'coins', amount: 1 }] })) }))
  await input.setValue('17')
  await view.get('form').trigger('submit')
  await flushPromises()
  expect(fetch.mock.calls[1][0]).toBe('/admin/api/quests/records?owner_id=17')
  for (const label of ['已领取','任务领奖','邮件补发','附件领取','抽卡','#105','金币 × 1']) expect(view.text()).toContain(label)
  await input.setValue('18')
  expect(view.text()).not.toContain('#105')
})

it('只读仍能查看任务详情和抽卡配置，不可增删改', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '只读', root: false, permissions: ['quests.view'] }
  const { view, click, fetch } = await open()
  await click('查看')
  expect(view.get('[name=name]').element.matches(':disabled')).toBe(true)
  expect(view.text()).not.toContain('保存全部配置')
  await click('新手抽卡')
  expect(view.get('[name=pool]').element.matches(':disabled')).toBe(true)
  expect(fetch).toHaveBeenCalledOnce()
})
