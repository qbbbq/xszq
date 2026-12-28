import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi, afterEach } from 'vitest'
import { identity } from '../access'
import { request } from '../api'
import SkillStudio from './SkillStudio.vue'
import SkillsPage from '../views/SkillsPage.vue'
vi.mock('../api', () => ({ request: vi.fn() }))
const props={ id:88,name:'罗花圈',trigger:'intercept' }
const end={color:'#EEEEEE',power:3,text:'',ms:2400}
const plan={version:1,skill_id:88,name:props.name,trigger:props.trigger,scenes:['approach','wreath','return'].map((kind,i)=>({...end,kind,ms:[1350,1900,480][i]})),outcomes:{down:end,injury:{...end,ms:4100},exit:{...end,ms:6100}}}
const draft={number:1,operator:'甲',prompt:'原版',plan}
const book={revision:1,history:[draft],published:draft}
afterEach(()=>{identity.value=null;vi.useRealTimers();vi.restoreAllMocks();vi.mocked(request).mockReset()})
it('原版模板强制本地，切换三种结果与无命中，时长独立于基础分镜',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval']})
  const call=vi.mocked(request).mockResolvedValueOnce({book:{revision:0,history:[],published:null},ai:true}).mockResolvedValueOnce(plan)
  const v=mount(SkillStudio,{props,attachTo:document.body});await flushPromises()
  const bridge=v.get('iframe').element.contentWindow as Window & {__skillStudioReady:boolean;__skillStudio:string}
  bridge.__skillStudioReady=true;vi.advanceTimersByTime(110)
  await v.get('[data-wreath-original]').trigger('click');await flushPromises()
  expect(call.mock.calls[1][2]).toMatchObject({mode:'local',scenes:[]})
  for(const [key,ms] of [['down',6130],['injury',7830],['exit',9830],['',3730]]){
    await v.get(`[data-outcome="${key}"]`).trigger('click')
    expect(JSON.parse(bridge.__skillStudio)).toMatchObject({outcome:key,playing:true,seek_ms:0})
    expect(v.get('[aria-label="定位画面"]').attributes('max')).toBe(String(ms))
  }
  expect(call).toHaveBeenCalledTimes(2);v.unmount()
})
it('分支编辑只改所选结尾，撤销保持历史，续改和保存都带三种动作',async()=>{
  const call=vi.mocked(request).mockResolvedValueOnce({book,ai:true}).mockRejectedValueOnce(Error('模拟超时')).mockResolvedValueOnce(book)
  const v=mount(SkillStudio,{props});await flushPromises()
  await v.get('[data-outcome="injury"]').trigger('click')
  await v.get('[aria-label="结果时长"]').setValue('7001');expect(v.text()).toContain('1000–7000')
  await v.get('[aria-label="结果时长"]').setValue('2800');expect(v.get('[aria-label="定位画面"]').attributes('max')).toBe('6530')
  await v.get('[data-undo]').trigger('click');expect(v.text()).toContain('正在预览 V1')
  await v.get('[aria-label="结果台词"]').setValue('痛！');await v.get('[aria-label="结果强度"]').setValue('5')
  await v.get('textarea').setValue('只改受伤颜色');await v.get('[data-revise]').trigger('click');await flushPromises()
  const outcomes={...plan.outcomes,injury:{...plan.outcomes.injury,text:'痛！',power:5}}
  expect(call.mock.calls[1][2]).toMatchObject({mode:'ai',outcomes})
  expect(v.get('[data-publish]').attributes('disabled')).toBeDefined()
  await v.get('[data-save]').trigger('click');await flushPromises()
  expect(call.mock.calls[2][2]).toMatchObject({action:'save',plan:{outcomes}})
  expect(draft.plan.outcomes.injury.text).toBe('');v.unmount()
})
it('从已发布原版生成新动画不发送旧分镜或三种结尾，撤销可恢复',async()=>{
  const fresh={...plan,scenes:plan.scenes.map(s=>s.kind==='wreath'?{...s,kind:'fire'}:s),outcomes:undefined}
  const call=vi.mocked(request).mockResolvedValueOnce({book,ai:true}).mockResolvedValueOnce(fresh)
  const v=mount(SkillStudio,{props});await flushPromises()
  await v.get('textarea').setValue('火焰');await v.get('[data-generate]').trigger('click');await flushPromises()
  expect(call.mock.calls[1][2]).toEqual({mode:'ai',prompt:'火焰',scenes:[]})
  expect(v.find('[data-outcome]').exists()).toBe(false)
  await v.get('[data-undo]').trigger('click');expect(v.find('[data-outcome]').exists()).toBe(true);v.unmount()
})
it('传球与盯防不把受伤结尾预览到队友身上',async()=>{
  for(const trigger of ['pass','mark']){
    vi.mocked(request).mockResolvedValueOnce({book,ai:false})
    const v=mount(SkillStudio,{props:{...props,trigger}});await flushPromises()
    expect(v.find('[data-toggle-outcomes],[data-wreath-original],[data-outcome]').exists()).toBe(false)
    expect(v.text()).toContain('仅预览公共段');v.unmount()
  }
})
it('只读账号能看三个结尾，不能套用或改稿',async()=>{
  identity.value={username:'viewer',permissions:['skills.view'],root:false}
  vi.mocked(request).mockResolvedValueOnce({book,ai:false});const v=mount(SkillStudio,{props});await flushPromises()
  expect(v.findAll('[data-outcome]')).toHaveLength(4);expect(v.find('[data-ending-edit],[data-toggle-outcomes],[data-wreath-original]').exists()).toBe(false);v.unmount()
})
it('概率模板仅填入草稿，合计不足时阻止保存，关闭伤害清理开关',async()=>{
  const contact={chance:10000,target:'random',injury:2500,exit:100,down:1200,loss:10,count:2,duration:180,exclude_keeper:false}
  const edit={revision:0,skill:'罗花圈',config:{trigger:'intercept',cooldown:3000,contact,effects:[],yellow:200,red:100}}
  const call=vi.mocked(request).mockResolvedValue([{id:88,builtin:true,enabled:true,edit}])
  const v=mount(SkillsPage);await flushPromises();await v.get('[data-edit]').trigger('click')
  await v.get('[data-exclusive]').setValue(true);await v.get('form').trigger('submit');expect(v.get('[role=status]').text()).toContain('100%')
  await v.get('[data-wreath-odds]').trigger('click');expect(call).toHaveBeenCalledTimes(1)
  await v.get('form').trigger('submit');await flushPromises()
  expect(call.mock.calls[1][2]).toMatchObject({config:{contact:{exclusive:true,down:5000,injury:3000,exit:2000,target:'opponent',count:1,loss:10}}})
  await v.get('[data-damage-toggle]').setValue(false);await v.get('form').trigger('submit');await flushPromises()
  const writes=call.mock.calls.filter(([,method])=>method==='PUT')
  expect(writes).toHaveLength(2)
  expect((writes[1][2] as typeof edit).config.contact).not.toHaveProperty('exclusive');v.unmount()
})