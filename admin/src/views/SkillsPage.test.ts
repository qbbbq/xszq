import { identity } from '../access'
import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi } from 'vitest'
import SkillsPage from './SkillsPage.vue'
import { request } from '../api'
vi.mock('../api', () => ({ request: vi.fn() }))
it('受伤翻滚按整数秒试用、保存和回填，不改概率或普通倒地时长',async()=>{
  const contact={chance:8725,target:'keeper',injury:2500,exit:100,down:1200,loss:10,count:1,duration:180,exclude_keeper:false}
  let edit={revision:0,skill:'测试',config:{trigger:'shot',cooldown:3000,contact,effects:[],yellow:200,red:100}}
  vi.mocked(request).mockReset().mockImplementation(async (_path,method,body)=>{
    if(method==='POST')return {games:100,casts:60,goals:40,exit:0,yellow:0,red:0}
    if(method==='PUT')edit=JSON.parse(JSON.stringify(body))
    return [{id:105,builtin:true,enabled:true,edit}]
  })
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  const roll=()=>view.get<HTMLInputElement>('[data-injury-roll-seconds]')
  const save=async()=>{await view.get('form').trigger('submit');await flushPromises()}
  expect(roll().element.value).toBe('0')
  expect(view.get('[data-description]').text()).not.toContain('翻滚')
  for(const value of ['','-1','1.5','5401']){
    await roll().setValue(value);await save()
    expect(view.get('[role=status]').text()).toContain('受伤翻滚时长')
    expect(request).toHaveBeenCalledTimes(1)
  }
  await roll().setValue('5400')
  expect(roll().element.validity.valid).toBe(true)
  await roll().setValue('7')
  expect(view.get('[data-description]').text()).toContain('守门−10%至终场，翻滚 7 秒，期间无法跑动')
  await view.get('[data-showcase]').trigger('click')
  expect(view.get('.chips').text()).toContain('受伤翻滚 7 秒')
  await view.get('[data-showcase-close]').trigger('click')
  await view.findAll('button').find(b=>b.text()==='试用 100 场')!.trigger('click');await flushPromises()
  const expected={...contact,injury_roll_seconds:7}
  expect(request).toHaveBeenLastCalledWith('/skills/105/trial','POST',expect.objectContaining({config:expect.objectContaining({contact:expected})}))
  await save()
  expect(edit.config.contact).toEqual(expected)
  expect(roll().element.value).toBe('7')
  await view.get('[data-trigger]').setValue('mark')
  expect(roll().element.value).toBe('0')
})
it('逐项提示空值、受伤降幅和概率冲突，关闭伤害后不提交隐藏的无效人数',async()=>{
  const contact={chance:10000,target:'random',injury:2500,exit:0,down:0,loss:0,count:1,duration:180,exclude_keeper:false}
  const config={trigger:'shot',cooldown:3000,contact,effects:[],yellow:0,red:0}
  const edit={revision:0,skill:'测试',skill_level:3,enabled:false,config}
  vi.mocked(request).mockReset().mockResolvedValue([{id:9001,builtin:false,enabled:false,edit}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  const save=async()=>{await view.get('form').trigger('submit');await flushPromises();return view.get('[role=status]').text()}
  const input=(name:string)=>view.findAll('label').find(l=>l.text().startsWith(name))!.get('input')
  await view.get('[data-skill-level]').setValue('')
  const message=await save()
  expect(message).toContain('同版本卡门槛 +：未填写')
  expect(message).toContain('受伤降幅 %：须为 1～100')
  await view.get('[data-skill-level]').setValue('3')
  await input('受伤降幅').setValue('10')
  await input('直接伤退').setValue('90')
  expect(await save()).toContain('概率之和')
  await input('人数').setValue('')
  await view.get('[data-injury-roll-seconds]').setValue('5')
  await view.get('[data-damage-toggle]').setValue(false)
  expect(await save()).toContain('草稿已保存')
  expect(request).toHaveBeenCalledWith('/skills/9001','PUT',expect.objectContaining({config:expect.objectContaining({contact:expect.objectContaining({count:1,injury:0,injury_roll_seconds:0,exit:0})})}))
  view.unmount()
})
it('自定义技能拦截双向重叠、零概率和排除自身的扑救，零概率仍可存草稿',async()=>{
  const team={scope:'allies',kind:'attribute',stat:7,percent:20,seconds:120,exclude_keeper:false}
  const self={...team,scope:'self',percent:10}
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(true)
  try{
    for(const [trigger,chance,effects,message] of [
      ['pass',10000,[team,self],'重叠'],['pass',10000,[self,team],'重叠'],
      ['save',10000,[{...self,exclude_keeper:true}],'排除门将'],['pass',0,[team],'发动概率'],
    ] as const){
      const config={trigger,cooldown:3000,contact:{chance},effects}
      const edit={revision:0,enabled:false,skill:'测试',skill_level:3,config}
      vi.mocked(request).mockReset().mockResolvedValue([{id:9001,builtin:false,enabled:false,edit}])
      const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
      for(const label of ['试用 100 场','启用实战']){
        await view.findAll('button').find(b=>b.text()===label)!.trigger('click');await flushPromises()
        expect(view.get('[role=status]').text()).toContain(message)
        expect(request).toHaveBeenCalledTimes(1)
      }
      await view.get('form').trigger('submit');await flushPromises()
      if(message==='重叠')expect(request).toHaveBeenCalledTimes(1)
      else expect(request).toHaveBeenCalledWith('/skills/9001','PUT',expect.objectContaining({enabled:false}))
      view.unmount()
    }
  }finally{confirm.mockRestore()}
})
it('仅资料版本编辑、试用、保存草稿、确认启用和停用恢复',async()=>{
  const config={trigger:'shot',cooldown:3000,contact:{chance:10000,target:'keeper'},effects:[]}
  const initial={revision:0,reset:false,binding:'v9001',enabled:false,skill:'原技能',skill_level:7,skill_description:'资料原文',config}
  let edit=initial
  vi.mocked(request).mockReset().mockImplementation(async (_path,method,body)=>{
    if(method==='POST')return {games:100,casts:60,goals:40,exit:0,yellow:0,red:0}
    if(method==='PUT'){
      const saved=JSON.parse(JSON.stringify(body))
      edit={...(saved.reset?initial:saved),revision:edit.revision+1}
    }
    return [{id:9001,name:'测试',skill:edit.skill,source:'资料原文',builtin:false,enabled:edit.enabled,custom:edit!==initial,edit}]
  })
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  const set=async(key:string,value:string|boolean)=>view.get(`[data-${key}]`).setValue(value)
  const click=async(text:string)=>{await view.findAll('button').find(b=>b.text()===text)!.trigger('click');await flushPromises()}
  const save=async()=>{await view.get('form').trigger('submit');await flushPromises()}
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(false)
  try{
    await set('skill-name','新技能');await set('skill-description','实战说明');await set('skill-level','4')
    await set('trigger','pass');await set('cd','55');await set('chance','87.25')
    await click('＋ 添加效果');await set('effect-stat','speed');await click('＋ 添加效果')
    expect(view.get('[data-effect-stat]').text()).toContain('手控球')
    expect(view.get('[data-description]').text()).toContain('速度+5%')
    await click('试用 100 场')
    expect(request).toHaveBeenLastCalledWith('/skills/9001/trial','POST',expect.objectContaining({binding:'v9001',revision:0,enabled:false}))
    expect(edit).toBe(initial)
    await save()
    expect(edit).toMatchObject({skill:'新技能',skill_level:4,skill_description:'实战说明',enabled:false,config:{cooldown:3300,trigger:'pass',contact:{chance:8725},effects:[{kind:'attribute',stat:0},{kind:'stat',stat:0}]}})
    expect(view.get<HTMLSelectElement>('[data-effect-stat]').element.value).toBe('speed')
    await set('damage-toggle',true);await set('damage-toggle',false)
    await click('启用实战');expect(edit.revision).toBe(1)
    confirm.mockReturnValue(true);await click('启用实战');expect(edit.enabled).toBe(true)
    expect(edit.config.contact.chance).toBe(8725)
    await click('停用实战');expect(edit.enabled).toBe(false);expect(edit.config.effects).toHaveLength(2)
    await click('恢复仅资料');expect(edit.skill).toBe('原技能')
  }finally{confirm.mockRestore()}
})
async function editDribble(){
  let edit={revision:0,reset:false,skill:'突破测试',config:{trigger:'dribble',cooldown:3000,contact:{chance:10000},effects:[]}}
  vi.mocked(request).mockReset().mockImplementation(async (_path,method,body)=>{
    if(method==='PUT')edit=JSON.parse(JSON.stringify(body))
    return [{id:46,name:'测试',skill:edit.skill,enabled:true,edit}]
  })
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  return {view,saved:()=>edit.config}
}
it('突破控制和防护完整保存重载，切换动作清理，直接扑救独立于加成',async()=>{
  const {view,saved}=await editDribble()
  const set=async(key:string,value:string|boolean)=>view.get(`[data-${key}]`).setValue(value)
  const save=async()=>{await view.get('form').trigger('submit');await flushPromises()}
  expect(view.find('[data-control-kind]').exists()).toBe(false)
  await set('control-toggle',true);await set('protection-toggle',true)
  const control={timing:'before',kind:'confuse',target:'area',chance:80,radius:180,count:3,seconds:5,stat:5,loss:20}
  const protection={injury:30,down:20,exit:10,seconds:0}
  for(const [key,value] of Object.entries(control))await set(`control-${key}`,String(value))
  for(const [key,value] of Object.entries(protection))await set(`protection-${key}`,String(value))
  await save();expect(saved()).toMatchObject({control,protection})
  expect(view.get('[data-description]').text()).toContain('全属性降低 20%')
  await view.get('[data-showcase]').trigger('click')
  expect(view.get('.chips').text()).toContain('发动时')
  expect(view.get('.chips').text()).toContain('困惑')
  expect(view.get('.chips').text()).toContain('受伤减免 30 个百分点')
  await view.get('[data-showcase-close]').trigger('click')
  await set('control-target','opponent');await set('control-timing','after');await set('control-loss','0');await save()
  expect(saved()).toMatchObject({control:{radius:0,count:1,timing:'after',loss:0}})
  expect(view.get('[data-description]').text()).toContain('突破成功后')
  await set('control-toggle',false);await set('protection-toggle',false);await save()
  expect(saved()).not.toHaveProperty('control');expect(saved()).not.toHaveProperty('protection')
  await set('control-toggle',true);await set('protection-toggle',true);await set('trigger','save')
  await set('direct-save-toggle',true)
  for(const rate of [0,100,35]){
    await set('direct-save',String(rate));await save()
    expect(saved()).toMatchObject({direct_save:rate})
    expect(view.get('[data-description]').text()).toContain(`直接扑救 ${rate}%`)
  }
  expect(saved()).not.toHaveProperty('control');expect(saved()).not.toHaveProperty('protection')
  await set('bonus-toggle',true);await view.get('[data-bonus="save"]').setValue('-10');await save()
  expect(saved()).toMatchObject({save:-10,direct_save:35})
  await view.get('[data-showcase]').trigger('click')
  expect(view.get('.chips').text()).toContain('直接扑救 35%')
  expect(view.get('.chips').text()).toContain('扑救成功率 -10 个百分点')
  expect(view.get('iframe[title="Godot 比赛实景预览"]').attributes('src')).toContain('skill_studio=1')
  await view.get('[data-showcase-close]').trigger('click')
  await set('direct-save-toggle',false);await save();expect(saved()).not.toHaveProperty('direct_save')
  await set('direct-save-toggle',true);await set('trigger','shot');await save();expect(saved()).not.toHaveProperty('direct_save')
})
it('控制、防护和直接扑救限制整数范围，非法参数不能试用',async()=>{
  const {view}=await editDribble()
  await view.get('[data-control-toggle]').setValue(true);await view.get('[data-protection-toggle]').setValue(true)
  await view.get('[data-control-target]').setValue('area')
  async function bounds(key:string,min:number,max:number){
    const field=view.get<HTMLInputElement>(`[data-${key}]`)
    for(const n of [min-1,min+.5,max+1,min,max]){
      await field.setValue(String(n));expect(field.element.checkValidity()).toBe(n===min||n===max)
    }
  }
  await bounds('control-radius',1,1200);await bounds('control-count',1,7);await bounds('control-seconds',1,5400)
  await bounds('protection-seconds',0,5400)
  for(const k of ['control-chance','control-loss','protection-injury','protection-down','protection-exit'])await bounds(k,0,100)
  await view.get('[data-trigger]').setValue('save');await view.get('[data-direct-save-toggle]').setValue(true)
  await bounds('direct-save',0,100);await view.get('[data-direct-save]').setValue('1.5')
  await view.findAll('button').find(b=>b.text()==='试用 100 场')!.trigger('click')
  expect(request).toHaveBeenCalledTimes(1)
})
it('按版本保存掠夺分配与倍率',async()=>{
  const transfer={stat:2,seconds:360,from:'team',to:'team',ratio:100,percent:4,weighted:false,stack:true,from_keeper:true,to_keeper:true,resist:false}
  const config={trigger:'pass',cooldown:3000,contact:{chance:10000},effects:[],transfer}
  vi.mocked(request).mockReset().mockResolvedValue([{id:1000287,name:'测试',skill:'志行风骨',enabled:true,edit:{revision:0,config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  await view.get('[data-ratio]').setValue(120);await view.get('[data-weighted]').setValue(true)
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(true)
  await view.get('form').trigger('submit');await flushPromises();confirm.mockRestore()
  expect(request).toHaveBeenCalledWith('/skills/1000287','PUT',expect.objectContaining({config:expect.objectContaining({transfer:{...transfer,weighted:true,ratio:120}})}))
})
it('传球模板独立编辑，切换盯人后清除免抢断',async()=>{
  const config={trigger:'pass',cooldown:3000,contact:{chance:10000,target:'random'},effects:[],play:{}}
  vi.mocked(request).mockReset().mockResolvedValue([{id:1000231,name:'哈维',skill:'手术刀',enabled:true,edit:{revision:0,config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  await view.get('[data-template="穿透防线"]').trigger('click')
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(true)
  await view.get('form').trigger('submit');await flushPromises()
  expect(request).toHaveBeenCalledWith('/skills/1000231','PUT',expect.objectContaining({config:expect.objectContaining({play:expect.objectContaining({safe:true,unstoppable:true,order:'lane',control:'freeze',seconds:120,count:2})})}))
  await view.get('[data-trigger]').setValue('mark')
  expect(view.text()).toContain('无球对手')
  expect(view.find('[data-template]').exists()).toBe(false)
  confirm.mockRestore()
})
it('补射单独调概率、冷却和封堵条件，取消确认不写入',async()=>{
  const rebound={chance:1800,cooldown:3000,miss:true,save:true,block:false}
  const edit={revision:3,reset:false,skill:'左右开弓',config:{trigger:'shot',cooldown:3000,contact:{chance:10000},effects:[],rebound}}
  vi.mocked(request).mockReset().mockResolvedValue([{id:1000512,name:'登贝莱',skill:'左右开弓',enabled:true,edit}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  await view.get('[data-rebound-cd]').setValue('55');await view.get('[data-rebound-rate]').setValue('19.25')
  await view.get('[data-rebound-block]').setValue(true)
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(false)
  await view.get('form').trigger('submit');expect(request).toHaveBeenCalledTimes(1)
  confirm.mockReturnValue(true);await view.get('form').trigger('submit');await flushPromises()
  expect(request).toHaveBeenCalledWith('/skills/1000512','PUT',{...edit,config:{...edit.config,rebound:{...rebound,cooldown:3300,chance:1925,block:true}}})
  confirm.mockRestore()
})
it('冲突规则逐项恢复、试算不写入、拒绝放弃、确认后保存', async()=>{
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(false)
  vi.mocked(request).mockReset().mockResolvedValueOnce([]).mockResolvedValueOnce({revision:4,block_direct:true,immune:true})
  const view=mount(SkillsPage)
  await view.get('[data-conflicts]').trigger('click');await flushPromises()
  expect(view.text()).toContain('领域阻止进球')
  await view.get('[data-reset-domain]').trigger('click')
  expect(view.text()).toContain('穿透领域，免于倒流，进球有效')
  await view.get('[data-conflicts]').trigger('click')
  expect(view.find('[data-reset-domain]').exists()).toBe(true)
  await view.get('[data-save-conflicts]').trigger('click')
  expect(request).toHaveBeenCalledTimes(2)
  confirm.mockReturnValue(true)
  vi.mocked(request).mockResolvedValueOnce({revision:5,block_direct:false,immune:true})
  await view.get('[data-save-conflicts]').trigger('click');await flushPromises()
  expect(request).toHaveBeenLastCalledWith('/skill-conflicts','PUT',{revision:4,block_direct:false,immune:true,allow_tackle:false})
  expect(view.text()).toContain('已保存')
  confirm.mockRestore()
})
it('按球员检索、按秒保存实战冷却', async () => {
  const edit = {revision:0,reset:false,config:{trigger:'shot',cooldown:3000,contact:{chance:10000},effects:[]}}
  vi.mocked(request).mockResolvedValue([{id:105,name:'梅西',skill:'蓝白加冕',enabled:true,edit}])
  const view=mount(SkillsPage)
  await flushPromises()
  await view.get('input[type=search]').setValue('梅西')
  await view.get('[data-edit]').trigger('click')
  await view.get('[data-cd]').setValue('55')
  await view.get('form').trigger('submit')
  expect(request).toHaveBeenCalledWith('/skills/105','PUT',expect.objectContaining({config:expect.objectContaining({cooldown:3300})}))
})
it('修改技能名称、设置负数扑救加成并实时更新描述', async () => {
  const config={trigger:'save',cooldown:3000,direct:0,aim:0,goal:0,save:0,yellow:0,red:0,contact:{chance:10000,injury:0,exit:0,down:0,duration:180,loss:0,count:1,target:'keeper',exclude_keeper:false},effects:[]}
  vi.mocked(request).mockReset().mockResolvedValue([{id:42,name:'测试门将',skill:'测试扑救',source:'原文',enabled:true,custom:false,edit:{revision:0,reset:false,skill:'测试扑救',config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  await view.get('[data-skill-name]').setValue('新扑救名')
  await view.get('[data-bonus-toggle]').setValue(true)
  await view.get('[data-bonus="save"]').setValue('-15')
  expect(view.get('[data-description]').text()).toContain('扑救成功率 -15 个百分点')
  await view.get('form').trigger('submit');await flushPromises()
  expect(request).toHaveBeenCalledWith('/skills/42','PUT',expect.objectContaining({skill:'新扑救名',config:expect.objectContaining({save:-15})}))
})
it('按技能配置启用或关闭实战参数、属性掠夺、概率与伤害', async () => {
  const config={trigger:'shot',cooldown:3000,direct:0,aim:10,goal:0,save:0,yellow:1500,red:300,contact:{chance:9000,injury:1000,exit:0,down:0,duration:180,loss:3,count:1,target:'keeper',exclude_keeper:false},effects:[]}
  vi.mocked(request).mockReset().mockResolvedValue([{id:43,name:'测试射手',skill:'测试射门',enabled:true,edit:{revision:0,reset:false,skill:'测试射门',config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  expect(view.get<HTMLInputElement>('[data-transfer-toggle]').element.checked).toBe(false)
  expect(view.get<HTMLInputElement>('[data-damage-toggle]').element.checked).toBe(true)
  expect(view.find('[data-bonus="aim"]').exists()).toBe(true)
  await view.get('[data-bonus-toggle]').setValue(false)
  await view.get('[data-transfer-toggle]').setValue(true)
  expect(view.find('[data-ratio]').exists()).toBe(true)
  await view.get('[data-damage-toggle]').setValue(false)
  expect(view.find('[data-rebound-rate]').exists()).toBe(false)
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(true)
  await view.get('form').trigger('submit');await flushPromises();confirm.mockRestore()
  expect(request).toHaveBeenCalledWith('/skills/43','PUT',expect.objectContaining({config:expect.objectContaining({aim:0,direct:0,goal:0,save:0,yellow:0,red:0,transfer:expect.objectContaining({percent:5,seconds:300}),contact:expect.objectContaining({chance:10000,injury:0,exit:0,down:0})})}))
})
it('添加效果属性下拉框包含全属性', async () => {
  const config={trigger:'pass',cooldown:3000,direct:0,aim:0,goal:0,save:0,yellow:0,red:0,contact:{chance:10000,injury:0,exit:0,down:0,duration:180,loss:0,count:1,target:'random',exclude_keeper:false},effects:[]}
  vi.mocked(request).mockReset().mockResolvedValue([{id:44,name:'测试传球',skill:'测试传球',enabled:true,edit:{revision:0,reset:false,skill:'测试传球',config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  const add=view.findAll('button').find(b=>b.text()==='＋ 添加效果')!
  await add.trigger('click')
  const stat=view.get('[data-effect-stat]')
  expect(stat.text()).toContain('全属性')
  await stat.setValue('5')
  await view.get('form').trigger('submit');await flushPromises()
  expect(request).toHaveBeenCalledWith('/skills/44','PUT',expect.objectContaining({config:expect.objectContaining({effects:[expect.objectContaining({stat:5})]})}))
})
it('技能展示动画可打开、重播和关闭', async () => {
  const config={trigger:'shot',cooldown:3000,direct:0,aim:20,goal:10,save:0,yellow:0,red:0,contact:{chance:10000,injury:0,exit:0,down:0,duration:180,loss:0,count:1,target:'keeper',exclude_keeper:false},effects:[]}
  vi.mocked(request).mockReset().mockResolvedValue([{id:45,name:'测试射手',skill:'展示射门',enabled:true,edit:{revision:0,reset:false,skill:'展示射门',config}}])
  const view=mount(SkillsPage);await flushPromises();await view.get('[data-edit]').trigger('click')
  await view.get('[data-showcase]').trigger('click')
  const dialog=view.get('[data-showcase-dialog]')
  expect(dialog.text()).toContain('展示射门')
  expect(dialog.text()).toContain('射正 +20 个百分点')
  expect(dialog.text()).toContain('射正 +20、射正后进球 +10 个百分点')
  await view.get('[data-showcase-replay]').trigger('click')
  expect(view.find('[data-showcase-dialog]').exists()).toBe(true)
  await view.get('[data-showcase-close]').trigger('click')
  expect(view.find('[data-showcase-dialog]').exists()).toBe(false)
})

it('只读可试用，但提交表单不会保存技能', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '查看', root: false, permissions: ['skills.view'] }
  const contact = { chance: 10000, target: 'keeper', injury: 0, exit: 0, down: 0, loss: 0, count: 1, duration: 180, exclude_keeper: false }
  const edit = { revision: 0, skill: '测试', config: { trigger: 'shot', cooldown: 3000, contact, effects: [], yellow: 0, red: 0 } }
  const api = vi.mocked(request).mockReset().mockResolvedValueOnce([{ id: 105, builtin: true, enabled: true, edit }])
  const view = mount(SkillsPage)
  await flushPromises()
  await view.get('[data-edit]').trigger('click')
  expect(view.find('button[type=submit]').exists()).toBe(false)
  expect(view.get('[data-skill-name]').element.matches(':disabled')).toBe(true)
  await view.get('form').trigger('submit')
  expect(api).toHaveBeenCalledOnce()
  api.mockResolvedValueOnce({ games: 100 })
  await view.findAll('button').find(b => b.text() === '试用 100 场')!.trigger('click')
  await flushPromises()
  expect(api).toHaveBeenLastCalledWith('/skills/105/trial', 'POST', expect.any(Object))
})
