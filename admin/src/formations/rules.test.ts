import { describe, expect, it } from 'vitest'
import { defaultFormation, formationShape, toFormationInput, validateFormation, changeZone } from './rules'

describe('阵型表单规则', () => {
  it('按站位分区命名，不按球员类型统计', () => {
    const input = defaultFormation()
    expect(formationShape(input.slots)).toBe('1-4-1')
    expect(validateFormation(input)).toBe('')
    input.slots[2].allowed_positions = ['CF', 'LW', 'RW', 'CM', 'CAM']
    expect(validateFormation(input)).toBe('')
    expect(formationShape(input.slots)).toBe('1-4-1')
    input.slots[6].zone = 'midfield'
    expect(formationShape(input.slots)).toBe('1-5-0')
  })
  it('校验七人、门将、后场和重叠，序列化不泄露自动字段', () => {
    const input = defaultFormation()
    expect(validateFormation({ ...input, slots: input.slots.slice(1) })).not.toBe('')
    input.slots[1].allowed_positions = ['GK']
    expect(validateFormation(input)).not.toBe('')
    input.slots[1].allowed_positions = ['CB']
    input.slots[1].zone = 'front'
    expect(validateFormation(input)).toContain('后卫')
    input.slots[1].zone = 'back'
    input.slots[0].place = 'mid_left'
    expect(validateFormation(input)).toContain('门将')
    input.slots[0].place = 'mid_center'
    input.slots[2].place = 'unknown'
    expect(validateFormation(input)).toContain('位置')
    input.slots[2].place = input.slots[3].place
    expect(validateFormation(input)).toContain('重复')
    const source = { ...defaultFormation(), name: '伪造名称', id: 1 }
    Object.assign(source.slots[0], { label: '旧名称', x: 60, y: 300 })
    const payload = toFormationInput(source)
    expect(payload.slots[0]).toEqual({ slot_id: 1, zone: 'goalkeeper', place: 'mid_center', allowed_positions: ['GK'] })
    expect(Object.keys(payload).sort()).toEqual(['enabled', 'description', 'slots', 'bonuses', 'counters'].sort())
    payload.slots[0].allowed_positions.push('CF')
    expect(source.slots[0].allowed_positions).toEqual(['GK'])
  })
  it('跨区保留手动设置的靠前位置，只为新成员选空位', () => {
    const { slots } = defaultFormation()
    slots[6].place = 'high_center'
    changeZone(slots, slots[2], 'front')
    expect(slots[6].place).toBe('high_center')
    expect(slots[2].place).not.toBe('high_center')
  })
  it('连续跨区从五列到六后卫两排，门将不可换区', () => {
    const input = defaultFormation()
    const slots = input.slots
    expect(slots[0].place).toBe('mid_center')
    changeZone(slots, slots[0], 'back')
    changeZone(slots, slots[1], 'goalkeeper')
    for (const slot of slots.slice(2, 6)) changeZone(slots, slot, 'back')
    expect(formationShape(slots)).toBe('5-0-1')
    expect(slots.slice(1, 6).map(s => s.place).sort()).toEqual(['mid_center','mid_left','mid_right','mid_wide_left','mid_wide_right'])
    changeZone(slots, slots[6], 'back')
    expect(validateFormation(input)).toBe('')
    expect(formationShape(slots)).toBe('6-0-0')
    expect(slots.filter(s => s.place.startsWith('high_'))).toHaveLength(3)
    expect(slots.filter(s => s.place.startsWith('low_'))).toHaveLength(3)
  })
})
