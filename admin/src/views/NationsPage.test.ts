import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import ElementPlus from 'element-plus'
import { mount, flushPromises } from '@vue/test-utils'
import { testPlayer } from '../test-fixtures'
import { beijing, engineSlots, newSeason, seasonError, timestamp, type Season } from '../nations'
import { walletSourceLabel } from '../wallets'
import type { Slot } from '../formations/types'
import type { PlayerRecord } from '../types'
import NationsPage from './NationsPage.vue'

const slots: Slot[] = ['GK','CB','RB','CM','LM','RM','CF'].map((pos,i) => ({
  slot_id: [1,6,7,3,4,5,2][i], zone: i===0?'goalkeeper':i<3?'back':i<6?'midfield':'front', place:'', allowed_positions:[pos]
}))
function fixture() {
  const players = new Map<number,PlayerRecord>(slots.map((slot,i) => [i+1,{...testPlayer(i+1),country:'日本',player_id:i+31,positions:slot.allowed_positions,skill_status:'implemented'}]))
  const s: Season = {...newSeason(),id:4,revision:2,name:'日本队',country:'日本',flag:'JP',formation:'2-3-1A',players:[...players.keys()]}
  return {s,players}
}

it('北京时间毫秒往返、引擎顺序、钱包来源', () => {
  expect(beijing(123)).toBe('1970-01-01T08:00:00.123')
  expect(timestamp(beijing(123))).toBe(123)
  expect(engineSlots([...slots].reverse())).toEqual(slots)
  expect(walletSourceLabel('nation')).toBe('国家挑战赛')
})

it('次数、单价、五档参数闭区间，仅限整数', () => {
  const {s,players} = fixture()
  for (const [target,key,min,max] of [[s,'free',0,100],[s,'limit',0,100],[s,'price',1,1000000],
    [s.levels[4],'skill',1,9],[s.levels[4],'enhance',1,9],[s.levels[4],'percent',0,500],[s.levels[4],'fixed',0,1000]] as const) {
    for (const n of [min-1,min+0.5,max+1,min,max]) {
      Object.assign(target,{[key]:n})
      expect(seasonError(s,slots,players) === '',`${key}=${n}`).toBe(n===min || n===max)
    }
  }
  expect(seasonError({...s,flag:'x'.repeat(17)},slots,players)).toContain('国旗')
  expect(seasonError({...s,levels:s.levels.slice(1)},slots,players)).toContain('五档')
})

it('身份去重，禁蓝绿卡、错位，允许未配置实战技能；仅发布禁止重叠，允许首尾相接', () => {
  const {s,players} = fixture()
  for (const patch of [{player_id:32},{quality:1},{quality:7},{positions:['CF']}]) {
    expect(seasonError(s,slots,new Map(players).set(1,{...players.get(1)!,...patch}))).toBeTruthy()
  }
  for (const patch of [{skill:''},{skill_level:null},{skill_status:'described' as const}]) {
    expect(seasonError(s,slots,new Map(players).set(1,{...players.get(1)!,...patch}))).toBe('')
  }
  const other = {...s,id:9,status:'scheduled' as const}
  expect(seasonError(s,slots,players,[other])).toContain('重叠')
  expect(seasonError(s,slots,players,[{...other,start:s.end,end:s.end+1}])).toBe('')
})

it('允许空奖励、点券、现有道具和卡；所有奖励禁金币，区间不能交叉', () => {
  const {s,players} = fixture()
  s.ranks = [{from:4,to:6,rewards:[]},{from:1,to:3,rewards:[]}]
  const level = s.levels[0]
  for (const list of [level.first,level.repeat,s.ranks[0].rewards]) {
    list.push({kind:'coins',amount:1,id:0,level:0})
    expect(seasonError(s,slots,players)).toContain('奖励')
    list[0].kind = 'vouchers'
    list.push({kind:'card',id:42,amount:100,level:9},{kind:'item',id:101,amount:2,level:0})
    expect(seasonError(s,slots,players)).toBe('')
  }
  level.first[1].amount = 101
  expect(seasonError(s,slots,players)).toContain('奖励')
  level.first[1].amount = 1
  s.ranks[0].from = 3
  expect(seasonError(s,slots,players)).toContain('重叠')
})

async function open(status: Season['status'] = 'draft') {
  const {s,players} = fixture()
  s.status = status
  const writes: {action:string;season:Season}[] = []
  const fetch = vi.fn(async (url:string,init:RequestInit) => {
    const path = url.slice('/admin/api'.length)
    if (init.method === 'PUT') {
      const body = JSON.parse(String(init.body))
      writes.push(body)
      return Response.json({...body.season,revision:body.season.revision+1,status:({publish:'scheduled',withdraw:'draft',end:'ended'} as Record<string,string>)[body.action] || 'draft'})
    }
    if (path === '/nations') return Response.json({seasons:[s,{...s,id:5,start:1,end:2,status:'settled'}]})
    if (path === '/formations/places') return Response.json({items:[]})
    if (path.startsWith('/formations?')) return Response.json({items:[{name:s.formation,slots:[...slots].reverse()}],total:1})
    if (path === '/exchange/item-permissions') return Response.json([{item:101,name:'道具一'}])
    if (path.startsWith('/players/')) return Response.json(players.get(Number(path.split('/').pop())))
    if (path.startsWith('/players?')) return Response.json({items:[{...players.get(1),id:91,player_id:91}],total:1,page:1})
    if (path === '/nations/records?season=4') {
      const row = {id:88,owner_id:44,club:'测试俱乐部',difficulty:5,score:[4,1],time:123,rewards:[{kind:'vouchers',amount:9,id:0,level:0}]}
      return Response.json({records:[row],board:[{...row,mailed:true}]})
    }
    throw Error(path)
  })
  vi.stubGlobal('fetch',fetch)
  const confirm = vi.spyOn(window,'confirm').mockReturnValue(true)
  const view = mount(NationsPage,{global:{plugins:[ElementPlus]},attachTo:document.body})
  await flushPromises()
  async function click(label:string) {
    await view.findAll('button').find(b => b.text() === label)!.trigger('click')
    await flushPromises()
  }
  return {s,view,click,fetch,writes,confirm}
}

it('换人、奖励、完整保存、按新版本发布和撤回', async () => {
  const {s,view,click,writes} = await open()
  expect(view.text()).toContain('默认头像')
  expect(view.findAll('[data-pitch-slot]')).toHaveLength(7)
  await view.get('[data-id="91"]').trigger('click')
  expect(writes).toHaveLength(0)
  await click('添加奖励')
  await view.get('[aria-label="奖励类型"]').setValue('item')
  await view.get('[aria-label="道具"]').setValue('101')
  await click('添加排名区间')
  await click('保存草稿')
  s.players[0] = 91
  s.levels[0].first.push({kind:'item',id:101,level:0,amount:1})
  s.ranks.push({from:1,to:1,rewards:[]})
  expect(writes).toEqual([{action:'save',season:s}])
  await click('发布')
  expect(writes[1]).toEqual({action:'publish',season:{...s,revision:3}})
  expect(view.get('fieldset').attributes('disabled')).toBeDefined()
  await click('撤回')
  expect(writes[2].action).toBe('withdraw')
  expect(view.text()).toContain('保存草稿')
})

it('下场后未补齐不能保存，还原只恢复阵容', async () => {
  const {s,view,click,writes} = await open()
  await view.get('[name=name]').setValue('改名')
  await click('下场')
  await click('保存草稿')
  expect(writes).toHaveLength(0)
  await click('还原阵容')
  await click('保存草稿')
  expect(writes[0].season).toEqual({...s,name:'改名'})
})

it('切换国家清除外籍首发，不能用还原绕开限制', async () => {
  const {view,click,writes} = await open()
  expect(view.text()).toContain('日本国家队球员库')
  await view.get('[name=country]').setValue('韩国')
  expect(view.findAll('.tile.empty')).toHaveLength(7)
  await click('还原阵容')
  await click('保存草稿')
  expect(writes).toEqual([])
  await view.get('[name=country]').setValue('日本')
  await click('还原阵容')
  expect(view.findAll('.tile.empty')).toHaveLength(0)
  const {s,players} = fixture()
  players.get(2)!.country=''
  expect(seasonError(s,slots,players)).toContain('国籍')
})

it('发布后可以查看场上球员，不能换人', async () => {
  const {view} = await open('active')
  const card = view.get('[data-pitch-slot="2"]')
  await card.trigger('click')
  expect(card.attributes('aria-pressed')).toBe('true')
  expect(view.find('.nation-pool').exists()).toBe(false)
  expect(view.text()).not.toContain('下场')
})

it('冲突保留编辑，切期可取消，新期清空旧阵容', async () => {
  const {view,fetch,click,confirm} = await open()
  await view.get('[name=name]').setValue('未保存')
  fetch.mockResolvedValueOnce(Response.json({error:'冲突'},{status:409}))
  await click('保存草稿')
  expect(view.text()).toContain('重新加载后核对')
  confirm.mockReturnValueOnce(false)
  await view.get('[aria-label="期数"]').setValue('5')
  expect(view.get<HTMLInputElement>('[name=name]').element.value).toBe('未保存')
  await click('新建期数')
  expect(view.text()).toContain('版本 0')
  expect(view.text()).not.toContain('默认头像')
})

it('战绩、排名邮件与提前结束', async () => {
  const {view,click,writes} = await open('active')
  await click('战绩与发奖')
  for (const text of ['测试俱乐部 #44','4:1','点券 × 9','直接发放']) expect(view.text()).toContain(text)
  await click('传奇排名')
  expect(view.text()).toContain('邮件')
  await click('期数配置')
  await click('提前结束')
  expect(writes[0].action).toBe('end')
  expect(view.text()).not.toContain('提前结束')
})

it('只读草稿可查看首发，不拉取换人候选目录或提供发布操作', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '只读', root: false, permissions: ['nations.view'] }
  const { view, fetch, writes } = await open()
  expect(view.findAll('[data-pitch-slot]')).toHaveLength(7)
  expect(view.find('[aria-label="下一阵型"]').exists()).toBe(false)
  expect(view.text()).not.toContain('保存草稿')
  expect(fetch.mock.calls.some(([url]) => url.includes('/players?'))).toBe(false)
  expect(writes).toHaveLength(0)
})
