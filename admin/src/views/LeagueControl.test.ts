import { identity } from '../access'
import { mount, flushPromises } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import LeagueControl from './LeagueControl.vue'
import { request } from '../api'

vi.mock('../api', () => ({ request: vi.fn() }))

it('开季需要确认且提交绑定当前赛季', async () => {
  const state = { phase: 'idle', id: 0, config: { name: '第1赛季联赛', group_size: 16 } }
  vi.mocked(request).mockResolvedValueOnce(state).mockResolvedValueOnce({ ...state, phase: 'signup', id: 1 })
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  const wrapper = mount(LeagueControl)
  await flushPromises()
  await wrapper.get('[data-action="open"]').trigger('click')
  expect(request).toHaveBeenCalledTimes(1)
  await wrapper.get('[data-action="open"]').trigger('click')
  await flushPromises()
  expect(request).toHaveBeenCalledWith('/league', 'POST', { action: 'open', id: 0, round: 0, confirm: true })
  expect(wrapper.text()).toContain('报名中')
  confirm.mockRestore()
})

it('只读账号可查联赛状态，不显示开季和强制执行入口', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '查看', root: false, permissions: ['contests.view'] }
  vi.mocked(request).mockReset().mockResolvedValueOnce({ phase: 'playing', id: 7, next_round: 2, config: { name: '测试联赛' } })
  const view = mount(LeagueControl)
  await flushPromises()
  expect(view.text()).toContain('测试联赛')
  expect(view.find('[data-action]').exists()).toBe(false)
  expect(request).toHaveBeenCalledExactlyOnceWith('/league')
})
