export const pools = { orange: '橙卡池', veteran: '元老池' }
export type Pool = keyof typeof pools
export interface DrawConfig {
  pool: Pool
  revision: number
  catalog_snapshot?: string
  name: string
  enabled: boolean
  single_price: number
  ten_price: number
  version_ids: number[]
  bands: { min: number; max: number; bp: number }[]
  specials: { version_id: number; bp: number }[]
}
interface DrawOption {
  version_id: number; name: string; quality: number; rating: number; position: string; portrait_file: string
}
export interface DrawAdmin {
  can_write: boolean
  configs: DrawConfig[]
  diagnostics: Partial<Record<Pool, string>>
  options: Record<Pool, DrawOption[]>
}
export interface DrawRound {
  round_id: number; owner_id: number; username: string; club: string; pool: Pool; revision: number
  mode: 'single' | 'ten'; status: 'pending' | 'result' | 'shown'; at: number; cost: number; wallet_entry_id: number
  cards: (DrawOption & { card_id: number; slot: number; level: number; growth_level: number; experience: number; star: boolean })[]
}
export interface DrawStat { pool: Pool; revision: number; version_id: number; count: number }
export interface DrawAudit {
  id: number; operator: string; at: number; pool: Pool; revision: number
  before: DrawConfig; after: DrawConfig; before_members: number[][] | null; after_members: number[][] | null
}

export function toBP(text: string) {
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(text)) return null
  const [whole, fraction = ''] = text.split('.')
  const bp = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  return bp <= 10000 ? bp : null
}
export const percent = (bp: number) => (bp / 100).toFixed(2)
export function editDraw(c: DrawConfig) {
  return { ...c, version_ids: [...c.version_ids],
    bands: c.bands.map(({ bp, ...row }) => ({ ...row, percent: percent(bp) })),
    specials: (c.specials ?? []).map(({ bp, version_id }) => ({ version_id, percent: percent(bp) })) }
}
export type Draft = ReturnType<typeof editDraw>

export function checkDraw(d: Draft, options: DrawOption[]) {
  let error = '', total = 0
  function parse(text: string) {
    const bp = toBP(text)
    if (bp === null) error ||= '概率须为 0 至 100，最多两位小数'
    total += bp ?? 0
    return bp ?? 0
  }
  const config = { ...d, name: d.name.trim(),
    bands: d.bands.map(({ min,max,percent }) => ({ min,max,bp:parse(percent) })),
    specials: d.specials.map(({ version_id,percent }) => ({ version_id,bp:parse(percent) })) }
  const { bands, specials, version_ids } = config
  if (!config.name || [...config.name].length > 64) error ||= '名称须为 1 至 64 个字符'
  if (![d.single_price,d.ten_price].every(p => Number.isInteger(p) && p >= 1 && p <= 9_999_999_999)) error ||= '价格须为 1 至 9999999999 的整数'
  if (!bands.length || bands.length > 20) error ||= '请设置 1 至 20 个区间'
  const slots = new Map<number, number>()
  const counts = bands.map(({ min,max }, i) => {
    if (!Number.isInteger(min) || !Number.isInteger(max) || min < 80 || max > 99 || min > max) error ||= '评分区间须为 80 至 99 的整数，最低分不能超过最高分'
    else for (let j = min; j <= max; j++) {
      if (slots.has(j)) error ||= `评分 ${j} 所在区间重叠`
      slots.set(j,i)
    }
    return 0
  })
  const selected = new Set(version_ids), special = new Set(specials.map(s => s.version_id))
  if (selected.size !== version_ids.length || selected.size > 10000) error ||= '白名单不能重复或超过 10000 个版本'
  if (special.size !== specials.length) error ||= '独立版本重复'
  if (d.pool === 'orange' && (!special.has(103) || !special.has(2601001))) error ||= '橙卡池必须包含独立版本 103 和 2601001'
  for (const id of special) if (!selected.has(id)) error ||= `独立版本 ${id} 不在白名单中`
  const byID = new Map(options.map(o => [o.version_id,o]))
  for (const id of selected) {
    const o = byID.get(id)
    if (!Number.isSafeInteger(id) || id < 1 || !o || o.quality !== (d.pool === 'orange' ? 3 : 4) || o.rating < 80 || o.rating > 99) {
      error ||= `版本 ${id} 已失效`
    } else if (!special.has(id)) {
      const i = slots.get(o.rating)
      if (i === undefined) error ||= `版本 ${id} 未落入评分区间`
      else counts[i]++
    }
  }
  if (bands.some((b,i) => b.bp > 0 && !counts[i])) error ||= '正概率区间不能没有有效球员'
  if (total !== 10000) error ||= '概率合计必须为 100.00%'
  return { config, counts, total, error }
}
