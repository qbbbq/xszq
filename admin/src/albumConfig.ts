import { currentItem, integer } from './exchange'
import { WALLET_MAX_AMOUNT } from './wallets'
import {
  positions, ranges, rewardKinds, ruleKinds, scopes, skillKinds, stats,
  type AlbumBond, type AlbumConfig, type AlbumReward, type AlbumSkill, type AlbumSource,
} from './album'

export const unixTime = (value: string) => value ? Date.parse(value + '+08:00') / 1000 : NaN
export const obtainable = (s: AlbumSource) => [3, 4].includes(s.quality) && integer(s.bp, 1, 10000) && integer(s.group_size)
export function available(sources: AlbumSource[], quality = 0) {
  return new Set(sources.filter(s => obtainable(s) && (!quality || s.quality === quality)).map(s => s.version_id))
}
export function sourceText(s: AlbumSource) {
  if (!obtainable(s)) return `${s.pool} 未入池`
  const chance = s.bp / 100 / s.group_size
  const rate = chance < 0.000001 ? '<0.000001' : String(Number(chance.toFixed(6)))
  return `${s.pool} · 单人 ${rate}%（组 ${s.bp / 100}% ÷ ${s.group_size} 人）`
}
export function newReward(kind: AlbumReward['kind'] = 'vouchers'): AlbumReward {
  return { kind, amount: 1, id: kind === 'item' ? 101 : 0, level: kind === 'card' || kind === 'random_card' ? 1 : 0,
    quality: kind === 'random_card' ? 3 : 0, item_ids: [] }
}
export const maxReward = (kind: AlbumReward['kind']) => ['item', 'vouchers'].includes(kind) ? WALLET_MAX_AMOUNT : 100
const validName = (s: string) => !!s.trim() && Array.from(s).length <= 64
const keyPattern = /^[A-Za-z0-9_-]{1,64}$/
const unique = (ids: number[]) => new Set(ids).size === ids.length
function rewardError(rewards: AlbumReward[]) {
  for (const r of rewards) {
    if (!Object.hasOwn(rewardKinds, r.kind) || !integer(r.amount, 1, maxReward(r.kind))) return '请核对奖励类型和数量'
    if (r.kind === 'card' || r.kind === 'random_card' ? !integer(r.level, 1, 9) : r.level !== 0) return '卡片强化等级须为 1 至 9'
    if (r.kind === 'random_card' ? !integer(r.quality, 1, 8) : r.quality !== 0) return '请核对随机卡品质'
    if (r.kind === 'card' ? !integer(r.id) : r.kind === 'item' ? !currentItem(r.id) : r.id !== 0) return '请核对奖励版本或道具编号'
    if (r.kind === 'random_item' ? !r.item_ids.length || !unique(r.item_ids) || !r.item_ids.every(currentItem) : r.item_ids.length) return '随机道具池不能为空、重复或包含无效道具'
  }
  return ''
}

export function skillKey(s: AlbumSkill) {
  const pair = s.kind === 'duo' && s.partner < s.target ? [s.partner, s.target] : [s.target, s.partner]
  return `${s.kind}:${pair.join(':')}`
}
function tierError(b: AlbumBond, seen: Set<string>, i: number) {
  const t = b.tiers[i]
  if (!integer(t.count, 1, 1000000) || (i && t.count <= b.tiers[i - 1].count)) return '门槛须为 1 至 100 万的严格递增整数'
  for (const a of t.bonuses) {
    if (!Object.hasOwn(stats, a.stat) || !Object.hasOwn(scopes, a.scope) || !integer(a.fixed, 0, 1000) || !integer(a.percent, 0, 100) || !(a.fixed || a.percent)) return '属性、范围或加成无效，固定值和百分比不能同时为零'
    if (a.scope === 'all' && a.target !== '' || a.scope === 'position' && !Object.hasOwn(positions, a.target) ||
        a.scope === 'country' && (!validName(a.target) || a.target !== a.target.trim()) ||
        a.scope === 'version' && (!integer(Number(a.target)) || String(Number(a.target)) !== a.target)) return '请核对加成目标'
  }
  for (const s of t.skills) {
    if (!validName(s.name) || !keyPattern.test(s.kind)) return '请填写技能名称和有效类型'
    if (b.enabled && !Object.hasOwn(skillKinds, s.kind)) return '未实现的技能只能保存草稿'
    if (!b.members.includes(s.target) || (s.kind === 'duo' || s.partner !== 0) &&
        (['genius', 'king'].includes(s.kind) || s.partner === s.target || !b.members.includes(s.partner))) return '技能目标或搭档须为不同的组内成员，个人技能不能有搭档'
    if (!integer(s.chance, 1, 10000) || !integer(s.percent, 1, 100) || !integer(s.duration, 1, 5400) ||
        !integer(s.cooldown, 0, 5400) || !integer(s.limit, 1, 100)) return `请核对「${s.name}」的概率、增幅、持续、冷却和次数`
    const key = skillKey(s)
    if (seen.has(key)) return '技能重复，高档已继承低档技能'
    seen.add(key)
  }
  return rewardError(t.rewards)
}

export function configError(c: AlbumConfig, sources: AlbumSource[]) {
  if (!integer(c.revision, 1, Number.MAX_SAFE_INTEGER - 1)) return '配置版本无效'
  if (!integer(c.fixed_cap, 0, 1000) || !integer(c.percent_cap, 0, 100)) return '固定上限须为 0 至 1000，百分比上限须为 0 至 100 的整数'
  const keys = new Set<string>()
  for (const r of [...c.rules, ...c.bonds]) {
    if (!keyPattern.test(r.key) || keys.has(r.key)) return `「${r.name || r.key}」稳定标识须全局唯一，限 1 至 64 位英文、数字、短横线和下划线`
    keys.add(r.key)
    if (!validName(r.name)) return `${r.key}：名称须为 1 至 64 个字符`
  }
  const stages = new Set<string>()
  const pools = { 0: available(sources), 3: available(sources, 3), 4: available(sources, 4) }
  for (const r of c.rules) {
    const label = `${r.name}：`
    if (!Object.hasOwn(ruleKinds, r.kind) || ![0,3,4].includes(r.quality) || !integer(r.count, 1, 1000000) || (r.kind === 'first' && r.count !== 1)) return label + '请核对类型、品质和门槛（首藏固定 1）'
    if (r.kind === 'event' ? !integer(r.start, 0) || !integer(r.end, r.start + 1, 253402300799) : r.start !== 0 || r.end !== 0) return label + '活动结束时间须晚于开始时间，非活动不能设置时间'
    const error = rewardError(r.rewards)
    if (error) return label + error
    if (!r.enabled) continue
    if (r.kind !== 'title' && !r.rewards.length) return label + '启用前请添加奖励'
    if (r.kind === 'first' || r.kind === 'star') {
      for (const q of r.quality ? [r.quality] : [3,4]) {
        const stage = `${r.kind}:${q}:${r.count}`
        if (stages.has(stage)) return label + '同品质同档位重复启用'
        stages.add(stage)
      }
    }
    const need = ['milestone', 'title'].includes(r.kind) ? r.count : 1
    if (pools[r.quality].size < need) return `${label}${ranges[r.quality]}当前可达 ${pools[r.quality].size} 种，请调整范围或门槛`
  }
  for (const b of c.bonds) {
    if (b.members.length < 2 || !unique(b.members) || !b.members.every(id => integer(id))) return `${b.name}：至少需要两个不同的有效版本编号`
    if (!b.tiers.length) return `${b.name}：至少需要一档`
    if (b.enabled) {
      const missing = b.members.filter(id => !pools[0].has(id))
      if (missing.length) return `${b.name}：版本 ${missing.join('、')} 未入池，不能发布`
    }
    const seen = new Set<string>()
    for (let i = 0; i < b.tiers.length; i++) {
      const error = tierError(b, seen, i)
      if (error) return `${b.name} · 第 ${i + 1} 档：${error}`
    }
  }
  return ''
}
