import type { FormationInput, Place, Slot, Zone } from './types'
import { scopes, stats, zones } from './types'

const columns = ['wide_left', 'left', 'center', 'right', 'wide_right']
const codes = ['high', 'mid', 'low'].flatMap(row => columns.map(col => `${row}_${col}`))
export function validPlaces(items: Place[]) {
  return Array.isArray(items) && items.length === codes.length && codes.every((code, index) =>
    items.some(p => p?.code === code && p.row === Math.floor(index / 5) && p.column === index % 5 && typeof p.label === 'string' && p.label.trim()))
}

const layouts = [[], [7], [6, 8], [6, 7, 8], [5, 6, 8, 9], [5, 6, 7, 8, 9], [1, 2, 3, 11, 12, 13]]
  .map(indices => indices.map(i => codes[i]))

export function changeZone(slots: Slot[], slot: Slot, zone: Zone) {
  if (slot.zone === zone || slot.zone === 'goalkeeper' || zone === 'goalkeeper') return
  // Only rebalance standard layouts; preserve deliberate offsets and swaps.
  for (const group of [slot.zone, zone]) {
    const members = slots.filter(s => s.zone === group).sort((a, b) => codes.indexOf(a.place) - codes.indexOf(b.place))
    const standard = members.every((s, i) => s.place === layouts[members.length][i])
    const next = group === zone ? [...members, slot] : members.filter(s => s !== slot)
    const layout = layouts[next.length]
    if (standard) next.forEach((s, i) => { s.place = layout[i] })
    else if (group === zone) slot.place = layout.find(place => !members.some(s => s.place === place))!
  }
  slot.zone = zone
}

export function defaultFormation(): FormationInput {
  return { enabled: false, description: '', slots: [
    { slot_id: 1, zone: 'goalkeeper', place: 'mid_center', allowed_positions: ['GK'] },
    { slot_id: 2, zone: 'back', place: 'mid_center', allowed_positions: ['CB', 'CWP'] },
    { slot_id: 3, zone: 'midfield', place: 'mid_wide_left', allowed_positions: ['WM', 'LW', 'CM'] },
    { slot_id: 4, zone: 'midfield', place: 'mid_left', allowed_positions: ['CM', 'CAM'] },
    { slot_id: 5, zone: 'midfield', place: 'mid_right', allowed_positions: ['CDM', 'CM'] },
    { slot_id: 6, zone: 'midfield', place: 'mid_wide_right', allowed_positions: ['WM', 'RW', 'CM'] },
    { slot_id: 7, zone: 'front', place: 'mid_center', allowed_positions: ['CF', 'LW', 'RW'] },
  ], bonuses: [], counters: [] }
}
export const formationShape = (slots: Slot[]) => ['back', 'midfield', 'front'].map(zone => slots.filter(slot => slot.zone === zone).length).join('-')
export function toFormationInput(p: FormationInput): FormationInput {
  return { enabled: p.enabled, description: p.description.trim(), slots: p.slots.map(s => ({ slot_id: s.slot_id, zone: s.zone, place: s.place, allowed_positions: [...s.allowed_positions] })), bonuses: p.bonuses.map(b => ({ scope: b.scope, stat: b.stat, percent: b.percent })), counters: p.counters.map(c => ({ target_formation_id: c.target_formation_id, scope: c.scope, stat: c.stat, percent: c.percent })) }
}
const integer = (value: number, min: number, max: number) => Number.isSafeInteger(value) && value >= min && value <= max
const positionCodes = ['GK', 'CF', 'LW', 'RW', 'CM', 'WM', 'CAM', 'CDM', 'CB', 'LB', 'RB', 'CWP']
export function validateFormation(p: FormationInput, id?: number | null): string {
  if (Array.from(p.description).length > 500) return '阵型说明最多 500 个字符'
  if (p.slots.length !== 7 || new Set(p.slots.map(s => s.slot_id)).size !== 7) return '必须恰好有七个不重复编号的站位'
  if (p.slots.filter(s => s.zone === 'goalkeeper').length !== 1 || !p.slots.some(s => s.zone === 'back')) return '必须恰好有一个门将，且至少一个后卫站位'
  for (let i = 0; i < p.slots.length; i++) {
    const s = p.slots[i]
    if (!integer(s.slot_id, 1, 7) || !zones.some(z => z.value === s.zone)) return '站位编号或分区不合法'
    if (s.zone === 'goalkeeper' && s.place !== 'mid_center') return '门将位置固定在底部中央'
    if (!codes.includes(s.place)) return `站位 ${s.slot_id} 的固定位置无效`
    if (!s.allowed_positions.length || s.allowed_positions.length > 11 || new Set(s.allowed_positions).size !== s.allowed_positions.length || s.allowed_positions.some(c => !positionCodes.includes(c) || ((s.zone === 'goalkeeper') !== (c === 'GK')))) return `站位 ${s.slot_id} 的允许类型无效：门将仅 GK，外场不可选 GK`
    if (p.slots.slice(0, i).some(other => other.zone === s.zone && other.place === s.place)) return `站位 ${s.slot_id} 在同区内位置重复`
  }
  if (p.bonuses.length > 25 || p.counters.length > 100) return '增益最多 25 条，克制最多 100 条'
  for (const list of [p.bonuses, p.counters]) {
    const seen = new Set<string>()
    for (const r of list) {
      if (!scopes.some(s => s.value === r.scope) || !stats.some(s => s.value === r.stat) || !integer(r.percent, 1, 100)) return '规则范围、属性或百分比无效（1～100 整数）'
      const target = 'target_formation_id' in r ? Number(r.target_formation_id) : 0
      if ('target_formation_id' in r && (!integer(target, 1, Number.MAX_SAFE_INTEGER) || target === id)) return '请选择有效的克制目标，不能选择自己'
      const key = `${target}:${r.scope}:${r.stat}`
      if (seen.has(key)) return '存在重复的属性规则，请合并后保存'
      seen.add(key)
    }
  }
  return ''
}
