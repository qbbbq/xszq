import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import FormationPitch from './FormationPitch.vue'
import { defaultFormation } from './rules'
import { testPlaces } from './testPlaces'

describe('阵型球场', () => {
  it('单前锋靠前、居中、靠后分别占用前场三行，其他分区不变', async () => {
    const slots = defaultFormation().slots
    const wrapper = mount(FormationPitch, { props: { slots, places: testPlaces, selected: 7 } })
    for (const [i, place] of ['high_center', 'mid_center', 'low_center'].entries()) {
      await wrapper.setProps({ slots: slots.map(s => s.slot_id === 7 ? { ...s, place } : s) })
      expect(wrapper.findAll<HTMLElement>('.pitch-row').map(r => Number(r.element.style.gridRow)))
        .toEqual([i + 1, 5, 8, 10])
    }
  })
  it('无前锋或无中场时保留对应分区，不把后续行上移', async () => {
    const slots = defaultFormation().slots
    const wrapper = mount(FormationPitch, { props: { slots, places: testPlaces, selected: 1 } })
    const rows = () => wrapper.findAll<HTMLElement>('.pitch-row').map(r => Number(r.element.style.gridRow))
    await wrapper.setProps({ slots: slots.map(s => s.zone === 'front' ? { ...s, zone: 'midfield' } : s) })
    expect(rows()).toEqual([5, 8, 10])
    await wrapper.setProps({ slots: slots.map(s => s.zone === 'midfield' ? { ...s, zone: 'back' } : s) })
    expect(rows()).toEqual([2, 8, 10])
  })
  it('2-3-1C 自上而下只显示有人的行，原生按钮可选择', async () => {
    const slots = defaultFormation().slots
    Object.assign(slots[1], { place: 'mid_left' })
    Object.assign(slots[2], { zone: 'back', place: 'mid_right' })
    Object.assign(slots[3], { place: 'high_left', allowed_positions: ['CAM'] })
    Object.assign(slots[4], { place: 'high_right', allowed_positions: ['CAM'] })
    Object.assign(slots[5], { place: 'low_center', allowed_positions: ['CDM'] })
    const wrapper = mount(FormationPitch, { props: { slots, places: [...testPlaces].reverse(), selected: 1 } })
    expect(wrapper.findAll('button[data-slot]')).toHaveLength(7)
    expect(wrapper.findAll('.pitch-row').map(row => row.findAll('button').map(b => b.attributes('data-slot'))))
      .toEqual([['7'], ['4','5'], ['6'], ['2','3'], ['1']])
    const card = wrapper.get('[data-slot="4"]')
    expect(card.text()).toContain('靠前左路')
    expect(card.text()).toContain('CAM')
    expect(card.text()).toContain('4')
    await card.trigger('click')
    expect(wrapper.emitted('select')).toEqual([[4]])
    expect(wrapper.text()).toContain('进攻方向')
    expect(wrapper.text()).not.toMatch(/拖动|坐标/)
  })
  it('五列含两翼，允许类型顺序不改变列，禁用时不可操作', async () => {
    const slots = defaultFormation().slots
    Object.assign(slots[6], { zone: 'midfield', place: 'mid_center' })
    const wrapper = mount(FormationPitch, { props: { slots, places: testPlaces, selected: 1, disabled: true } })
    const columns = () => wrapper.findAll('.pitch-row')[0].findAll('button').map(b => (b.element as HTMLElement).style.gridColumn)
    expect(columns()).toEqual(['1','2','3','4','5'])
    await wrapper.setProps({ slots: slots.map(s => ({ ...s, allowed_positions: [...s.allowed_positions].reverse() })) })
    expect(columns()).toEqual(['1','2','3','4','5'])
    await wrapper.get('[data-slot="3"]').trigger('click')
    expect(wrapper.emitted('select')).toBeUndefined()
  })
})
