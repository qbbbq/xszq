import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { beforeEach, expect, it, vi } from 'vitest'
import { listPlayers } from '../api'
import type { Slot } from '../formations/types'
import { testPlayer } from '../test-fixtures'
import type { PlayerPage, PlayerRecord } from '../types'
import NationPool from './NationPool.vue'

vi.mock('../api', () => ({ listPlayers: vi.fn() }))
const list = vi.mocked(listPlayers)
beforeEach(() => { list.mockReset() })

const slots: Slot[] = [
  { slot_id: 1, zone: 'back', place: '', allowed_positions: ['CB', 'CWP'] },
  { slot_id: 2, zone: 'front', place: '', allowed_positions: ['CF'] },
]
function player(id: number, positions = ['CB']): PlayerRecord {
  return { ...testPlayer(id), country:'日本', player_id: id + 100, name: `球员${id}`, positions, skill_status: 'implemented' }
}
function result(items: PlayerRecord[], total = items.length, page = 1): PlayerPage {
  return { items, total, page, page_size: 50 }
}
function render(used: number[] = []) {
  const wrapper = mount(NationPool, { global: { plugins: [ElementPlus] }, props: { slots, selected: 0, used, disabled: false, country:'日本' } })
  const click = (label: string) => wrapper.findAll('button').find(b => b.text() === label)!.trigger('click')
  const ids = () => wrapper.findAll('[data-id]').map(row => Number(row.attributes('data-id')))
  return { wrapper, click, ids }
}

it('适配、全部、搜索均受国家限制，切换后清理筛选条件', async () => {
  list.mockResolvedValue(result([player(1), {...player(2),country:'韩国'}, {...player(3),country:''}]))
  const {wrapper, click, ids} = render()
  await flushPromises()
  expect(ids()).toEqual([1])
  await click('全部')
  expect(ids()).toEqual([1])
  await wrapper.get('input').setValue('球员2')
  expect(ids()).toEqual([])
  await wrapper.setProps({country:'韩国'})
  expect(ids()).toEqual([2])
  await wrapper.setProps({country:''})
  expect(ids()).toEqual([])
})

it('合并服务端各页后按身份将已上阵的所有版本排在最后，再本地分页', async () => {
  const first = Array.from({ length: 50 }, (_, i) => player(i + 1))
  list.mockResolvedValueOnce(result(first, 52)).mockResolvedValueOnce(result([
    { ...player(51), player_id: 101 }, { ...player(52), skill: '绝对防线' },
  ], 52, 2))
  const { wrapper, click, ids } = render(first.map(p => p.player_id))
  await flushPromises()
  expect(ids()[0]).toBe(52)
  expect(wrapper.get('[data-id="1"]').text()).toContain('已上阵')
  await click('下一页')
  expect(ids()).not.toContain(52)
  await wrapper.get('input').setValue(' 防线 ')
  expect(ids()).toEqual([52])
  await wrapper.get('input').setValue('球员51')
  expect(wrapper.get('[data-id="51"]').text()).toContain('已上阵')
  await wrapper.setProps({ used: [] })
  expect(wrapper.text()).not.toContain('已上阵')
  expect(list.mock.calls.map(([q]) => q.page)).toEqual([1, 2])
})

it('展示全部版本，适配取位置交集，分线按所有实际位置筛选', async () => {
  list.mockResolvedValue(result([
    player(1, ['CAM', 'CWP']), player(2, ['RW']), player(3, ['GK']), player(4, ['LB']),
    { ...player(5), quality: 7 }, { ...player(6), skill_status: 'described' },
    { ...player(7), skill_level: null }, { ...player(8), player_id: 0 },
  ]))
  const { wrapper, click, ids } = render()
  await flushPromises()
  expect(wrapper.text()).toContain('7 人')
  const blue = wrapper.get('[data-id="5"]')
  expect(blue.attributes('disabled')).toBeDefined()
  await blue.trigger('dragstart')
  expect(wrapper.emitted('drag')).toBeUndefined()
  await wrapper.get('select[aria-label="技能状态"]').setValue('basic')
  expect(ids()).toEqual([6,7])
  expect(wrapper.text()).toContain('未配置技能')
  await wrapper.get('[data-id="6"]').trigger('click')
  expect(wrapper.emitted('choose')).toHaveLength(1)
  await wrapper.get('select[aria-label="球员品质"]').setValue('7')
  expect(ids()).toEqual([])
  await wrapper.get('select[aria-label="技能状态"]').setValue('live')
  expect(ids()).toEqual([5])
  await wrapper.get('select[aria-label="球员品质"]').setValue('0')
  await wrapper.get('select[aria-label="技能状态"]').setValue('')
  for (const [label, expected] of [['适配', [1,6,7]], ['全部', [1,2,3,4,5,6]], ['门将', [3]], ['后卫', [1,4,5,6,7]], ['中场', [1]], ['前锋', [2]]] as const) {
    await click(label)
    expect(ids()).toEqual(expected)
  }
  expect(list).toHaveBeenCalledTimes(1)
})

it('请求期间切换目标不重复加载，晚到的结果按最新选择和搜索显示', async () => {
  let resolve!: (data: PlayerPage) => void
  list.mockReturnValueOnce(new Promise<PlayerPage>(done => { resolve = done }))
  const { wrapper, ids, click } = render()
  await click('全部')
  await wrapper.setProps({ selected: 1 })
  await click('适配')
  await wrapper.get('input').setValue('球员2')
  resolve(result([player(21), player(22, ['CF']), player(3, ['CF'])]))
  await flushPromises()
  expect(ids()).toEqual([22])
  await wrapper.setProps({ selected: 0 })
  expect(ids()).toEqual([21,22,3])
  expect(list).toHaveBeenCalledTimes(1)
})

it('卸载后晚到的响应不再触发下一页请求', async () => {
  list.mockResolvedValueOnce(result([player(1)], 60))
  render().wrapper.unmount()
  await flushPromises()
  expect(list).toHaveBeenCalledTimes(1)
})

it('点击适配球员上阵，其他位置可拖动，拖放事件仅在开始与结束发出', async () => {
  const back = player(1), front = player(2, ['CF'])
  list.mockResolvedValue(result([back, front, player(3)]))
  const { wrapper, click } = render([103])
  await flushPromises()
  await click('全部')
  const row = (id: number) => wrapper.get(`[data-id="${id}"]`)
  await row(1).trigger('click')
  await row(2).trigger('click')
  await row(3).trigger('click')
  expect(wrapper.emitted('choose')).toEqual([[back]])
  const dataTransfer = { setData: vi.fn() }
  await row(2).trigger('dragstart', { dataTransfer })
  expect(dataTransfer.setData).toHaveBeenCalledWith('text/plain', '2')
  expect(wrapper.emitted('drag')).toEqual([[front]])
  expect(wrapper.emitted('end')).toBeUndefined()
  await row(2).trigger('dragend')
  expect(wrapper.emitted('end')).toEqual([[]])
  expect(row(3).attributes('draggable')).toBe('false')
  await wrapper.setProps({ disabled: true })
  expect(row(1).attributes('draggable')).toBe('false')
  await row(1).trigger('click')
  await row(1).trigger('dragstart', { dataTransfer })
  expect(wrapper.emitted('choose')).toHaveLength(1)
  expect(wrapper.emitted('drag')).toHaveLength(1)
})
