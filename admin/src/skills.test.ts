import { describe, expect, it } from 'vitest'
import { customSkillError, describeSkill, type SkillConfig } from './skills'

const base: SkillConfig = {
  trigger: 'shot', cooldown: 3000, direct: 0, aim: 0, goal: 0, save: 0, yellow: 0, red: 0,
  contact: { chance: 10000, injury: 0, exit: 0, down: 0, duration: 180, loss: 0, count: 1, target: 'keeper', exclude_keeper: false },
  effects: [],
}

it('对方门将与排除门将互斥，草稿和实战均检查',()=>{
  const config={...base,aim:10,contact:{...base.contact,target:'keeper',exclude_keeper:true}}
  for(const live of [false,true])expect(customSkillError(config,live)).toContain('不能同时选择排除门将')
  config.contact.target='random'
  expect(customSkillError(config,true)).toBe('')
})

it('全属性覆盖五组而非单项，门将和外场可以分别配置',()=>{
  const team={scope:'allies',kind:'stat',stat:5,percent:10,seconds:60,exclude_keeper:false}
  const self={...team,scope:'self',stat:4}
  const c={...base,trigger:'save',effects:[team,self]}
  expect(customSkillError(c,true)).toContain('重叠')
  team.exclude_keeper=true
  expect(customSkillError(c,true)).toBe('')
  team.exclude_keeper=false
  self.kind='attribute'
  expect(customSkillError(c,true)).toBe('')
  const shot={...base,effects:[{...self,scope:'opponent',exclude_keeper:true}]}
  expect(customSkillError(shot,true)).toContain('排除门将')
  expect(customSkillError({...shot,aim:5},true)).toBe('')
})

describe('技能描述', () => {
  it('显示中场铁闸的跨属性收益', () => {
    const text = describeSkill({ ...base, trigger: 'intercept', cooldown: 900,
      transfer: { stat: 0, to_stat: 1, percent: 20, seconds: 600, ratio: 100, from: 'opponent', to: 'self', from_keeper: false, to_keeper: false, weighted: false, stack: true, resist: false },
    })
    expect(text).toContain('掠夺对方对位敌人进攻 20%，向本方发动者防守分配实际扣减的 100%')
  })
  it('随负数扑救加成、全属性效果和属性掠夺变化', () => {
    const save = describeSkill({ ...base, trigger: 'save', save: -15 })
    expect(save).toContain('扑救时发动率 100%，冷却 50 分钟')
    expect(save).toContain('扑救成功率 -15 个百分点')
    const text = describeSkill({
      ...base,
      effects: [{ scope: 'allies', kind: 'stat', stat: 5, percent: 10, seconds: 300, exclude_keeper: false }],
      transfer: { stat: 5, percent: 5, seconds: 300, ratio: 100, from: 'team', to: 'team', from_keeper: true, to_keeper: true, weighted: false, stack: true, resist: false },
    })
    expect(text).toContain('掠夺对方全队全属性 5%，向本方全队分配实际扣减的 100%，持续 5 分钟')
    expect(text).toContain('本队全属性+10%（5分钟）')
  })
})
