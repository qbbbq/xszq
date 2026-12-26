import { describe, expect, it } from 'vitest'
import { qualities } from './types'
import { emptyPlayerForm, positionAbbreviation, toCreatePayload, toUpdatePayload, validatePlayer } from './validation'

const options = [{ code: 'CF', name: '前锋', group: '前场' }, { code: 'LW', name: '左边锋', group: '前场' }, { code: 'RW', name: '右边锋', group: '前场' }, { code: 'CAM', name: '前腰', group: '中场' }]
const valid = () => ({ ...emptyPlayerForm(), id: 9001, player_id: 900, code: 'admin-test', name: ' 测试 ', quality: 5, positions: ['CF', 'LW', 'RW'], rating: 100, level: 30, country: '中国', club: '测试队', base_stats: [120, 80, 100, 110, 30], skill: '射门', skill_level: 7 })

describe('球员字段校验', () => {
  it('按服务端字节数校验生日，拒绝无效头像文件名和资料中的空字符', () => {
    expect(validatePlayer({ ...valid(), birthday: '年'.repeat(10) + '12', portrait_file: 'p_1-a.png' }, options, false)).toBe('')
    expect(validatePlayer({ ...valid(), birthday: '年'.repeat(11) }, options, false)).toContain('32 字节')
    for (const portrait_file of ['../test.png', 'test.jpg', 'a/b.png']) {
      expect(validatePlayer({ ...valid(), portrait_file }, options, false)).toContain('头像')
    }
    for (const field of ['birthday', 'birthday_note', 'bio', 'portrait_file', 'skill_description']) {
      expect(validatePlayer({ ...valid(), [field]: 'a\0b' }, options, false)).not.toBe('')
    }
  })
  it('按指定顺序提供八品质，等级可空', () => {
    expect(qualities.map(q => [q.value, q.label])).toEqual([[8,'至尊'],[5,'传奇'],[6,'时刻'],[4,'元老'],[3,'球星'],[2,'优秀'],[7,'不错'],[1,'绿色']])
    for (const { value } of qualities) expect(validatePlayer({ ...valid(), quality: value, level: null }, options, true)).toBe('')
    for (const patch of [{ quality: 9 }, { quality: 0 }, { level: 0 }, { level: 1000 }]) expect(validatePlayer({ ...valid(), ...patch }, options, true)).not.toBe('')
  })
  it('无技能不预设门槛，有技能仅允许1至9', () => {
    expect(emptyPlayerForm()).toMatchObject({ level: null, skill: '', skill_level: null, birthday: '', bio: '', portrait_file: '', skill_description: '' })
    const blank = { ...valid(), skill: ' ', skill_level: null }
    expect(validatePlayer(blank, options, true)).toBe('')
    expect(toCreatePayload(blank)).toMatchObject({ skill: '', skill_level: null })
    expect(validatePlayer({ ...blank, skill_level: 1 }, options, true)).not.toBe('')
    for (const skill_level of [null, 0, 1.5, 10]) expect(validatePlayer({ ...valid(), skill_level }, options, true)).not.toBe('')
    for (let skill_level = 1; skill_level <= 9; skill_level++) expect(validatePlayer({ ...valid(), skill_level }, options, true)).toBe('')
  })
  it('有序生成缩写并只发送可编辑字段', () => {
    expect(positionAbbreviation(['RW', 'CF'])).toBe('RW / CF')
    const form = { ...valid(), position_abbreviation: 'CF', legacy_position: 'FW' }
    expect(validatePlayer(form, options, true)).toBe('')
    const payload = toUpdatePayload(form)
    expect(Object.keys(payload).sort()).toEqual(['name', 'quality', 'positions', 'rating', 'level', 'country', 'club', 'base_attributes', 'skill', 'skill_level', 'birthday', 'birthday_note', 'bio', 'portrait_file', 'portrait_default', 'skill_description'].sort())
    expect(payload.name).toBe('测试')
    expect(toCreatePayload(form).id).toBe(9001)
    payload.positions.push('CAM')
    expect(form.positions).toHaveLength(3)
  })
  it.each([[], ['CF', 'LW', 'RW', 'CAM'], ['CF', 'CF'], ['FW']].map(positions => ({ positions })))('拒绝非法位置 $positions', ({ positions }) => {
    expect(validatePlayer({ ...valid(), positions }, options, true)).not.toBe('')
  })
  it('限制编号、五维及技能强化门槛', () => {
    const values = emptyPlayerForm().base_attributes
    expect(Object.keys(values)).toHaveLength(15)
    for (const base_attributes of [{}, { ...values, other: 0 }, ...[-1, 10000, 1.5, null].map(speed => ({ ...values, speed }))]) {
      expect(validatePlayer(Object.assign(valid(), { base_attributes }), options, true)).not.toBe('')
    }
    for (const patch of [{ id: Number.MAX_SAFE_INTEGER + 1 }, { base_stats: [1, 2] }, { base_stats: [1, 2, 3, 4, -1] }, { skill_level: 10 }, { rating: 1.5 }, { name: ' ' }]) {
      expect(validatePlayer({ ...valid(), ...patch }, options, true)).not.toBe('')
    }
  })
})
