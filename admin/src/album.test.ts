import { expect, it } from 'vitest'
import { beijingTime, type AlbumConfig, type AlbumSource, type AlbumRule } from './album'
import { configError, sourceText, unixTime } from './albumConfig'
import { level, effects } from './albumPreview'
import { uniform } from './attributes'

const sources: AlbumSource[] = [103, 202].map(version_id => ({ version_id, name: '同名', quality: 3, portrait_file: '', pool: '橙卡商城', bp: 250, group_size: 4 }))
const rule: AlbumRule = { key: 'r', name: '首藏', kind: 'first', quality: 0, enabled: true, count: 1, start: 0, end: 0,
  rewards: [{ kind: 'random_item', id: 0, item_ids: [101, 109], quality: 0, amount: 100, level: 0 }] }

it('5/3/4 仅取各 3 张档，跨组分项叠加封顶，取整后求五维差，联动反向去重', () => {
  const c = fixture(), b = c.bonds[0], counts = {103:5,202:3,303:4}
  b.members.push(303)
  b.tiers[0].bonuses.push({stat:'attack',scope:'all',target:'',fixed:40,percent:0})
  b.tiers.push({count:3,skills:[],rewards:[],bonuses:[
    {stat:'attack',scope:'position',target:'FW',fixed:1,percent:10},
    {stat:'speed',scope:'country',target:'巴西',fixed:100,percent:0},
  ]},{count:5,skills:[],bonuses:[],rewards:[]})
  c.bonds.push({ ...b,key:'b',name:'另一组',tiers:[{count:1,rewards:[],skills:[{...b.tiers[0].skills[0],target:202,partner:103}],
    bonuses:[{stat:'speed',scope:'version',target:'103',fixed:55,percent:15}]}] })
  expect(level(b,counts)).toBe(2)
  const preview = () => effects(c,c.bonds,c.bonds,counts,{version:'103',country:'阿根廷',position:'FW'},{...uniform(100),speed:103})
  expect(preview().skills).toHaveLength(1)
  expect(preview().rows[0]).toMatchObject({ fixed:56, percent:25, delta:71, value:174 })
  expect(preview().totals[0]).toEqual({value:132,delta:31})
  c.fixed_cap = c.percent_cap = 0
  expect(preview().rows[0].delta).toBe(82)
})
function fixture(): AlbumConfig {
  return { revision: 7, fixed_cap: 50, percent_cap: 20, rules: [structuredClone(rule)], bonds: [
    { key: 'duo', name: '双骄', enabled: false, members: [103,202], tiers: [{ count: 1, bonuses: [], rewards: [], skills: [
      { kind: 'duo', name: '双骄时代', target: 103, partner: 202, chance: 10000, percent: 100, duration: 5400, cooldown: 0, limit: 100 },
    ] }] },
  ] }
}
it('组概率除以人数，未入池不显示可得；北京时间与 Unix 秒无损往返', () => {
  expect(sourceText(sources[0])).toContain('0.625%')
  expect(sourceText({ ...sources[0], bp: 0 })).toContain('未入池')
  expect(sourceText({ ...sources[0], group_size: 0 })).toContain('未入池')
  expect(unixTime('2027-01-01T08:00:01')).toBe(1798761601)
  expect(beijingTime(1798761601)).toBe('2027-01-01T08:00:01')
})
it('仅发布时要求可得、已实现；跨档反向联动仍是重复', () => {
  const c = fixture(), b = c.bonds[0], skill = b.tiers[0].skills[0]
  const check = () => configError(c, sources)
  skill.kind = 'future'
  expect(check()).toBe('')
  b.enabled = true
  expect(check()).toContain('未实现')
  skill.kind = 'duo'
  expect(check()).toBe('')
  expect(configError(c, sources.slice(0,1))).toContain('202')
  b.tiers.push({ count: 2, rewards: [], bonuses: [], skills: [{ ...skill, target: 202, partner: 103 }] })
  expect(check()).toContain('重复')
  b.tiers[1].skills = []
  b.tiers[1].count = 1
  expect(check()).toContain('递增')
})
it('规则和羁绊共享键空间，品质交集不能重复首藏，里程碑必须可达', () => {
  const c = fixture(), r = c.rules[0]
  c.rules.push({ ...r, quality: 3, key: 'duo' })
  expect(configError(c, sources)).toContain('标识')
  c.rules[1].key = 'orange'
  expect(configError(c, sources)).toContain('重复')
  Object.assign(r, { kind: 'milestone', count: 3 })
  expect(configError(c, sources)).toContain('可达')
  r.enabled = false
  expect(configError(c, sources)).toBe('')
})
it('校验奖励、上限、时间、目标和技能边界，草稿不能绕过结构检查', () => {
  const c = fixture(), t = c.bonds[0].tiers[0]
  for (const patch of [{ amount: 101 }, { item_ids: [] }, { item_ids: [109,109] }, { item_ids: [100] }, { id: 1 },
    { kind: 'card' as const, id: 3, level: 10, item_ids: [] }, { kind: 'random_card' as const, quality: 9, level: 1, item_ids: [] }]) {
    t.rewards = [{ ...rule.rewards[0], ...patch }]
    expect(configError(c, sources)).toBeTruthy()
  }
  t.rewards = []
  const original = t.skills[0]
  for (const patch of [{ chance: 0 }, { chance: 10001 }, { partner: 103 }, { target: 1 }, { limit: 101 }, { cooldown: -1 }, { duration: 0 }, { percent: 101 }]) {
    t.skills = [{ ...original, ...patch }]
    expect(configError(c, sources)).toBeTruthy()
  }
  t.skills = []
  t.bonuses = [{ stat: 'speed', scope: 'version', target: '0103', fixed: 0, percent: 1 }]
  expect(configError(c, sources)).toBeTruthy()
  t.bonuses[0].target = '103'
  expect(configError(c, sources)).toBe('')
  expect(configError({ ...c, fixed_cap: 1001 }, sources)).toBeTruthy()
  expect(configError({ ...c, percent_cap: 0.1 }, sources)).toBeTruthy()
  Object.assign(c.rules[0], { kind: 'event', start: 10, end: 10 })
  expect(configError(c, sources)).toBeTruthy()
})
