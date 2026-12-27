import { currentItem, integer } from './exchange'
import type { Slot } from './formations/types'
import type { Reward } from './quests'
import type { PlayerRecord } from './types'
import { WALLET_MAX_AMOUNT } from './wallets'

export const statuses = { draft: '草稿', scheduled: '待开赛', active: '进行中', ended: '已结束', settled: '已结算' }
export const difficulties = ['普通', '困难', '精英', '大师', '传奇']
export interface Season {
  id: number; revision: number; status: keyof typeof statuses
  name: string; country: string; flag: string; start: number; end: number
  formation: string; players: number[]; free: number; limit: number; price: number
  levels: { enhance: number; skill: number; fixed: number; percent: number; first: Reward[]; repeat: Reward[] }[]
  ranks: { from: number; to: number; rewards: Reward[] }[]
}
interface MatchRow {
  id: number; owner_id: number; club: string; difficulty: number; score: [number, number]; time: number
  rewards: Reward[]; mailed: boolean
}
export interface NationHistory { board: MatchRow[]; records: MatchRow[] }

export function newSeason(): Season {
  const start = Math.ceil(Date.now() / 60000) * 60000
  return { id: 0, revision: 0, status: 'draft', name: '', country: '', flag: '', start, end: start + 7 * 86400000,
    formation: '', players: Array(7).fill(0), free: 5, limit: 10, price: 50, ranks: [],
    levels: [0,10,20,35,50].map((percent,i) => ({ enhance: 2*i+1, skill: 2*i+1, fixed: [0,10,20,30,50][i], percent, first: [], repeat: [] })) }
}

export const beijing = (ms: number) => Number.isFinite(ms) ? new Date(ms + 8*3600000).toISOString().slice(0,23) : ''
export const timestamp = (value: string) => Date.parse(value + '+08:00')

export function engineSlots(slots: Slot[]) {
  const order = { goalkeeper: 0, back: 1, midfield: 2, front: 3 }
  return [...slots].sort((a,b) => order[a.zone] - order[b.zone] || a.slot_id - b.slot_id)
}

export function sameCountry(p: PlayerRecord | undefined, country: string) {
  return !!country.trim() && p?.country?.trim() === country.trim()
}

export function hasNationSkill(p: PlayerRecord) {
  return !!p.skill && p.skill_status === 'implemented' && integer(p.skill_level ?? 0, 1, 9)
}
export function nationSkillLabel(p: PlayerRecord) {
  return hasNationSkill(p) ? p.skill : '未配置技能 · 仅基础能力'
}

export function playerError(p: PlayerRecord, slot: Slot) {
  if (!integer(p.quality, 2, 8) || p.quality === 7) return '需要紫卡及以上'
  if (!p.positions.some(pos => slot.allowed_positions.includes(pos))) return '位置不符'
  return ''
}

function validReward(r: Reward) {
  if (!integer(r.amount, 1, WALLET_MAX_AMOUNT)) return false
  if (r.kind === 'card') return integer(r.id) && integer(r.level, 1, 9) && r.amount <= 100
  return r.level === 0 && (r.kind === 'item' ? currentItem(r.id) : r.kind === 'vouchers' && r.id === 0)
}

export function seasonError(s: Season, slots: Slot[], players: Map<number, PlayerRecord>, published?: Season[]) {
  if ([s.name,s.country,s.flag,s.formation].some(v => !v.trim() || [...v].length > 64 || /[\x00-\x1f\x7f-\x9f]/.test(v)) || [...s.flag].length > 16)
    return '请填写名称、国家、国旗和阵型，国旗最多 16 字符，其余最多 64 字符'
  if (!integer(s.start, 0) || !integer(s.end, s.start + 1)) return '结束时间须晚于开始时间'
  if (published && s.end <= Date.now()) return '不能发布已过期的挑战赛'
  if (published?.some(x => x.status !== 'draft' && x.id !== s.id && x.start < s.end && x.end > s.start)) return '与已发布期数时间重叠'
  if (!integer(s.free,0,100) || !integer(s.limit,0,100) || !integer(s.price,1,1000000)) return '免费和购买次数须为 0 至 100，单价须为 1 至 1000000，均为整数'
  if (slots.length !== 7 || s.players.length !== 7) return '请选择有效的七人阵型'
  const seen = new Set<number>()
  for (const [i,id] of s.players.entries()) {
    const p = players.get(id)
    if (!integer(id) || !p || !integer(p.player_id)) return `第 ${i+1} 位请选择正式球员`
    if (!sameCountry(p,s.country)) return `${p.name}：国籍必须为${s.country}`
    if (seen.has(p.player_id)) return '同一球员的不同版本也不能重复上场'
    seen.add(p.player_id)
    const error = playerError(p, slots[i])
    if (error) return `${p.name}：${error}`
  }
  if (s.levels.length !== 5) return '须配置五档难度'
  for (const [i,l] of s.levels.entries()) {
    if (!integer(l.enhance,1,9) || !integer(l.skill,1,9) || !integer(l.fixed,0,1000) || !integer(l.percent,0,500))
      return `${difficulties[i]}：强化和技能 1 至 9，固定值 0 至 1000，百分比 0 至 500，均为整数`
    if (![...l.first,...l.repeat].every(validReward)) return `${difficulties[i]}：请检查奖励类型、编号、数量和等级`
  }
  let last = 0
  for (const r of [...s.ranks].sort((a,b) => a.from - b.from)) {
    if (!integer(r.from,last+1) || !integer(r.to,r.from)) return '排名从 1 开始，区间不能倒置或重叠'
    if (!r.rewards.every(validReward)) return '请检查排名奖励类型、编号、数量和等级'
    last = r.to
  }
  return ''
}
