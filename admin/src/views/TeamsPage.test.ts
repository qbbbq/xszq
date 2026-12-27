import { identity } from '../access'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElTable } from 'element-plus'
import { expect, it, vi } from 'vitest'
import { listPlayers, request } from '../api'
import { botAvatar } from '../botAvatar'
import TeamsPage from './TeamsPage.vue'

vi.mock('../api', () => ({ request: vi.fn(), listPlayers: vi.fn() }))
const items = [7, 9].map(id => ({
  before: { id, manager: `原经理${id}`, club: `原队${id}`, avatar_seed: id },
  after: { id, manager: `新经理${id}`, club: `新队${id}`, avatar_seed: id + 10 },
}))
const teams = [7, 9, 11].map(id => ({ id, manager: '列表昵称', club: '列表球队', is_bot: id !== 11 }))
const api = vi.mocked(request)

async function setup() {
  api.mockReset().mockImplementation(async path => path.startsWith('/teams?') ? { items: teams, total: 3 } : { items: [] })
  const page = mount(TeamsPage, { global: { plugins: [ElementPlus], stubs: {
    ElDialog: { template: '<div><slot/><slot name="footer"/></div>' },
  } } })
  await flushPromises()
  const buttons = (text: string) => page.findAll('button').filter(b => b.text() === text)
  async function click(text: string) {
    await buttons(text)[0]!.trigger('click')
    await flushPromises()
  }
  return { page, buttons, click }
}

it('仅电脑玩家可编辑，从最新 before 改名改队且保留头像', async () => {
  const { page, buttons, click } = await setup()
  expect(buttons('编辑资料')).toHaveLength(2)
  expect(buttons('重新生成阵容')).toHaveLength(2)
  const item = items[0]!
  api.mockResolvedValueOnce({ items: [item] })
  await click('编辑资料')
  expect(api).toHaveBeenLastCalledWith('/teams/profiles/preview', 'POST', { ids: [7] })
  const manager = page.get<HTMLInputElement>('input[name=manager]')
  expect(manager.element.value).toBe('原经理7')
  await manager.setValue('   ')
  expect(buttons('保存资料')[0]!.attributes('disabled')).toBeDefined()
  await manager.setValue(' 新昵称 ')
  await page.get('input[name=club]').setValue('新球队')
  api.mockResolvedValueOnce({ updated: 1 })
  await click('保存资料')
  expect(api).toHaveBeenCalledWith('/teams/profiles', 'PUT', { items: [{ before: item.before, after: { ...item.before, manager: '新昵称', club: '新球队' } }] })
  expect(api).toHaveBeenLastCalledWith('/teams?page=1')
})

it('可单独换头像，过期时提示并刷新最新资料', async () => {
  const { page, buttons, click } = await setup()
  const { before, after } = items[0]!
  api.mockResolvedValueOnce({ items: [items[0]] })
  await click('编辑资料')
  await click('更换头像')
  expect(page.get('img').attributes('src')).toBe(botAvatar(after.avatar_seed))
  await click('恢复原头像')
  expect(page.get('img').attributes('src')).toBe(botAvatar(before.avatar_seed))
  expect(buttons('保存资料')[0]!.attributes('disabled')).toBeDefined()
  await click('更换头像')
  api.mockRejectedValueOnce(new Error('资料已过期'))
  await click('保存资料')
  expect(api).toHaveBeenLastCalledWith('/teams/profiles', 'PUT', { items: [{ before, after: { ...before, avatar_seed: after.avatar_seed } }] })
  expect(page.text()).toContain('资料已过期')
  api.mockResolvedValueOnce({ items: [{ before: after, after: before }] })
  await click('刷新资料')
  expect(page.get<HTMLInputElement>('input[name=club]').element.value).toBe(after.club)
})

it('批量对比后才提交预览快照，取消不写入', async () => {
  const { page, click, buttons } = await setup()
  expect(buttons('批量预览资料')[0]!.attributes('disabled')).toBeDefined()
  page.getComponent(ElTable).vm.$emit('selection-change', Array.from({ length: 101 }, (_, id) => ({ id, is_bot: true })))
  await page.vm.$nextTick()
  expect(buttons('批量预览资料')[0]!.attributes('disabled')).toBeDefined()
  page.getComponent(ElTable).vm.$emit('selection-change', teams.slice(0, 2))
  await page.vm.$nextTick()
  api.mockResolvedValueOnce({ items })
  await click('批量预览资料')
  expect(api).toHaveBeenLastCalledWith('/teams/profiles/preview', 'POST', { ids: [7, 9] })
  expect(page.text()).toContain('原经理7')
  expect(page.text()).toContain('新队9')
  expect(page.findAll('img')).toHaveLength(4)
  await click('取消')
  expect(api.mock.calls.some(([, method]) => method === 'PUT')).toBe(false)
  api.mockResolvedValueOnce({ items })
  await click('批量预览资料')
  api.mockResolvedValueOnce({ updated: 2 })
  await click('确认重新生成资料')
  expect(api).toHaveBeenCalledWith('/teams/profiles', 'PUT', { items })
  expect(page.text()).toContain('已更新 2 名电脑玩家资料')
})

it('仅查发卡记录不拉取球员目录，不显示发卡或电脑球队写操作', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '客服', root: false, permissions: ['teams.view', 'teams.records'] }
  const { page, buttons, click } = await setup()
  for (const label of ['一键生成', '编辑资料', '批量删除', '重新生成阵容', '发送球员卡']) expect(buttons(label)).toHaveLength(0)
  api.mockResolvedValueOnce({ records: [], total: 0, page: 1 })
  await click('发卡记录')
  expect(api).toHaveBeenLastCalledWith('/players/11/card-grants?page=1&page_size=10')
  expect(page.text()).toContain('暂无发卡记录')
  expect(page.find('[name=cardKeyword]').exists()).toBe(false)
  expect(listPlayers).not.toHaveBeenCalled()
})

it('只有发卡权时不展示记录入口，不请求历史', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '发卡员', root: false, permissions: ['teams.view', 'teams.grant'] }
  vi.mocked(listPlayers).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 })
  const { buttons, click } = await setup()
  await click('发送球员卡')
  expect(listPlayers).toHaveBeenCalledOnce()
  expect(buttons('核对发卡')).toHaveLength(1)
  expect(buttons('发卡记录')).toHaveLength(0)
  expect(api.mock.calls.some(([path]) => path.includes('card-grants'))).toBe(false)
})
