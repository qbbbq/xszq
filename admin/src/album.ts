import { groups } from './attributes'
import { qualityName } from './exchange'

export const dimensions = { attack: '进攻', defense: '防守', organization: '组织', body: '身体', goalkeeping: '守门' }
export const stats: Record<string,string> = { ...dimensions, ...Object.fromEntries(groups.flat()) }
export const scopes = { all: '全队', position: '位置', version: '指定版本', country: '国籍' }
export const positions = { FW: '前锋', MF: '中场', DF: '后卫', GK: '门将' }
export const skillKinds = { genius: '天才领域', king: '王者之心', duo: '双骄时代' }
export const ruleKinds = { first: '首次入册', star: '单卡升星', milestone: '收藏里程碑', title: '称号', event: '限时活动' }
export const rewardKinds = { vouchers: '点券', item: '指定道具', card: '指定版本', random_card: '随机球员卡', random_item: '随机道具' }
export const ranges = { 0: '橙卡和元老卡', 3: '橙卡', 4: '元老卡' }

export interface AlbumSource {
  version_id: number; name: string; quality: number; portrait_file: string
  pool: string; bp: number; group_size: number
}
export interface AlbumReward {
  kind: keyof typeof rewardKinds; id: number; amount: number; level: number; quality: number; item_ids: number[]
}
export interface AlbumRule {
  key: string; name: string; enabled: boolean; kind: keyof typeof ruleKinds
  quality: keyof typeof ranges; count: number; start: number; end: number; rewards: AlbumReward[]
}
export interface AlbumBonus {
  stat: string; scope: keyof typeof scopes; target: string; fixed: number; percent: number
}
export interface AlbumSkill {
  kind: string; name: string; target: number; partner: number; chance: number
  percent: number; duration: number; cooldown: number; limit: number
}
export interface AlbumTier {
  count: number; bonuses: AlbumBonus[]; skills: AlbumSkill[]; rewards: AlbumReward[]
}
export interface AlbumBond {
  key: string; name: string; enabled: boolean; members: number[]; tiers: AlbumTier[]
}
export interface AlbumConfig {
  revision: number; fixed_cap: number; percent_cap: number; rules: AlbumRule[]; bonds: AlbumBond[]
}

export const versionName = (id: number, sources: AlbumSource[]) => {
  const source = sources.find(s => s.version_id === id)
  return source ? `${source.name} #${id}` : `#${id}`
}
export function rewardText(r: AlbumReward, sources: AlbumSource[]) {
  const label = {
    vouchers: '点券', item: `道具 #${r.id}`, card: `${versionName(r.id, sources)} +${r.level}`,
    random_card: `随机${qualityName(r.quality)}卡 +${r.level}`, random_item: `随机道具 (${r.item_ids?.join('、')})`,
  }
  return `${label[r.kind]} × ${r.amount}`
}
export function beijingTime(seconds: number) {
  if (!Number.isSafeInteger(seconds) || seconds < 0 || seconds > 253402300799) return ''
  return new Date((seconds + 8 * 3600) * 1000).toISOString().split('.')[0]
}
