import { groups, summary, uniform, type Attributes } from './attributes'
import { dimensions, skillKinds, type AlbumBond, type AlbumConfig, type AlbumSkill } from './album'
import { skillKey } from './albumConfig'

export function level(b: AlbumBond, counts: Record<number, number>) {
  if (!b.members.length) return 0
  const min = Math.min(...b.members.map(id => counts[id] || 0))
  const next = b.tiers.findIndex(t => t.count > min)
  return next < 0 ? b.tiers.length : next
}

export function fullCounts(bonds: AlbumBond[]) {
  const counts: Record<number,number> = {}
  for (const b of bonds) for (const id of b.members) {
    counts[id] = Math.max(counts[id] || 0, b.tiers.at(-1)?.count || 0)
  }
  return counts
}

export function teamSummary(config: AlbumConfig) {
  const active = config.bonds.filter(b => b.enabled)
  if (!active.length) return ''
  const { totals } = effects(config,active,[],fullCounts(active),{version:'',position:'',country:''},uniform(100))
  return '满档全队加成（各项基值 100，不含指定目标）：' + Object.values(dimensions).map((d,i) => `${d} +${totals[i].delta}`).join('、')
}

export function effects(config: AlbumConfig, included: AlbumBond[], equipped: AlbumBond[], counts: Record<number, number>,
  target: { version: string; position: string; country: string }, base: Attributes) {
  const fixed = uniform(0), percent = uniform(0), after = { ...base }
  const sources = new Set<string>(), skills = new Map<string, AlbumSkill>()
  const keys = Object.keys(dimensions)
  for (const b of config.bonds) {
    if (!included.includes(b)) continue
    const n = level(b, counts)
    if (!n) continue
    for (const a of b.tiers[n - 1].bonuses) {
      if (a.scope !== 'all' && (!a.target || target[a.scope] !== a.target)) continue
      sources.add(b.name)
      groups.forEach((group,i) => {
        for (const [k] of group) {
          if (a.stat !== keys[i] && a.stat !== k) continue
          fixed[k] += Number(a.fixed)
          percent[k] += Number(a.percent)
        }
      })
    }
    if (!equipped.includes(b)) continue
    for (const tier of b.tiers.slice(0,n)) for (const s of tier.skills) {
      const key = skillKey(s)
      if (Object.hasOwn(skillKinds,s.kind) && !skills.has(key)) skills.set(key, s)
    }
  }
  const rows = groups.flat().map(([k,name]) => {
    const f = config.fixed_cap ? Math.min(config.fixed_cap,fixed[k]) : fixed[k]
    const p = config.percent_cap ? Math.min(config.percent_cap,percent[k]) : percent[k]
    const delta = Math.round(base[k] * p / 100) + f
    after[k] = Number(base[k]) + delta
    return { k, name, fixed: fixed[k], percent: percent[k], f, p, delta, value: after[k] }
  })
  const before = summary(base)
  return { rows, sources: [...sources], skills: [...skills.values()], totals: summary(after).map((value,i) => ({ value, delta: value - before[i] })) }
}
