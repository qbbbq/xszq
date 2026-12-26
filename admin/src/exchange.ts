import { qualities } from './types'

export const kinds = { item: '道具', card: '球员卡', gear: '装备' }
export const gears = { boots: '球鞋', gloves: '手套', medal: '勋章' }
export const statuses = { active: '出售中', expired: '已过期', sold: '已售罄', cancelled: '已撤单', forced: '已强制下架' }
export const directions = { buy: '买入', sell: '卖出', system: '系统购买' }
export const qualityName = (id: number) => qualities.find(q => q.value === id)?.label
export type ItemPermission = { item: number; name: string; usage: string; tradable: boolean }
export const currentItem = (id: number) => integer(id, 101, 109)
export const maxPrice = 9_999_999_999
export const maxStock = 1_000_000_000
export const integer = (n: number, min = 1, max = Number.MAX_SAFE_INTEGER) => Number.isSafeInteger(n) && n >= min && n <= max
export interface Product {
  id?: number; kind: keyof typeof kinds; item?: number; gear_kind?: keyof typeof gears
  version_id?: number; level?: number; stock: number; unit_price: number; enabled: boolean
  quote_version: number; stock_version: number
}
export interface Tier {
  quality: number; count: number; stock: number; unit_price: number
  weights?: number[]; multipliers?: number[]
}
export const ruleFields = {
  min_price: ['最低单价', 1, maxPrice], max_price: ['最高单价', 1, maxPrice],
  max_listings: ['每人挂单上限', 1, 10000], hours: ['挂单时长（小时）', 1, 87600], fee_bps: ['手续费（基点）', 0, 10000],
} as const
export type Rules = Record<keyof typeof ruleFields, number>

export function validateTiers(tiers: Tier[]) {
  const required = [8,5,6,4,3,2,0]
  if (tiers.length !== required.length || required.some(q => !tiers.some(t => t.quality === q))) return '请完整配置六档球员与装备'
  for (const t of tiers) {
    const label = qualityName(t.quality) || '装备'
    if (!integer(t.count, 0, 100) || !integer(t.stock, 1, maxStock) || !integer(t.unit_price, 1, maxPrice)) return `${label}：请核对数量、库存和基础价`
    if (!t.quality) continue
    if (t.weights?.length !== 9 || !t.weights.every(w => integer(w, 0, 1000000)) || !t.weights.some(Boolean)) return `${label}：权重须为 0 至 100 万的整数，不能全零`
    if (t.multipliers?.length !== 9 || !t.multipliers.every(m => integer(m, 1, 1000000) && integer(Math.floor(t.unit_price * m / 100), 1, maxPrice))) return `${label}：请核对倍率与折算售价`
  }
  return ''
}
