import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi, afterEach } from 'vitest'
import { identity } from '../access'
import { request } from '../api'
import SkillStudio from './SkillStudio.vue'
import SkillsPage from '../views/SkillsPage.vue'
vi.mock('../api', () => ({request:vi.fn()}))
const props={id:91,name:'横扫',trigger:'intercept'}
const end={color:'#62E8FF',power:5,text:'',ms:1200}
const sweep={version:1,skill_id:91,name:'横扫',trigger:'intercept',scenes:['approach','sweep','return'].map((kind,i)=>({...end,kind,ms:[620,1800,420][i]})),outcomes:{down:end,injury:{...end,ms:2100},exit:{...end,ms:6100}}}
const empty={book:{revision:0,history:[],published:null},ai:true,sweep}
afterEach(()=>{identity.value=null;vi.useRealTimers();vi.restoreAllMocks();vi.mocked(request).mockReset()})
it('非拦截技能也能独立预览横扫；返回保留原稿、时间、输入，预览不生成或写入',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval']})
  const prior={...sweep,name:'原传球',trigger:'pass',scenes:sweep.scenes.map(s=>s.kind==='sweep'?{...s,kind:'fire'}:s),outcomes:undefined}
  const book={revision:1,history:[{number:1,prompt:'原稿',plan:prior,operator:'测试'}],published:null}
  const api=vi.mocked(request).mockResolvedValueOnce({...empty,book})
  const v=mount(SkillStudio,{props:{...props,trigger:'pass',name:prior.name},attachTo:document.body});await flushPromises()
  const w=v.get('iframe').element.contentWindow as Window & {__skillStudioReady:boolean;__skillStudio:string}
  w.__skillStudioReady=true;vi.advanceTimersByTime(110)
  await v.get('textarea').setValue('保留这次输入');await v.findAll('.strip button')[1].trigger('click')
  expect(v.find('[data-sweep-original]').exists()).toBe(false)
  expect(v.get('[aria-label="分镜画面"]').text()).not.toContain('横扫')
  await v.get('[data-sweep-preview]').trigger('click')
  expect(v.find('[data-save],[data-publish],[data-generate],[data-outcome="exit"]').exists()).toBe(false)
  for(const [kind,total] of [['injury',4940],['down',4040],['',2840]]){
    await v.get(`[data-outcome="${kind}"]`).trigger('click')
    expect(JSON.parse(w.__skillStudio)).toMatchObject({plan:sweep,outcome:kind,playing:true})
    expect(v.get('[aria-label="定位画面"]').attributes('max')).toBe(String(total))
  }
  await v.get('[data-sweep-preview]').trigger('click')
  expect(JSON.parse(w.__skillStudio)).toMatchObject({plan:{name:prior.name},outcome:'',playing:false,seek_ms:1520})
  expect(v.get('textarea').element.value).toBe('保留这次输入');expect(api).toHaveBeenCalledTimes(1);v.unmount()
})
it('一键横扫不用 AI，禁止重复刀光和罗花圈；可改色，续改传入完整结果',async()=>{
  const api=vi.mocked(request).mockResolvedValueOnce(empty).mockResolvedValueOnce(sweep).mockRejectedValueOnce(Error('模拟超时'))
  const v=mount(SkillStudio,{props});await flushPromises();await v.get('[data-sweep-original]').trigger('click');await flushPromises()
  expect(api.mock.calls[1][2]).toMatchObject({mode:'local',scenes:[],prompt:expect.stringContaining('横扫')})
  expect(v.find('[data-outcome="exit"]').exists()).toBe(false)
  await v.findAll('.strip button')[1].trigger('click');await v.get('[aria-label="分镜颜色"]').setValue('#abcdef')
  await v.get('[data-insert]').trigger('click')
  for(const k of ['wreath','sweep']){await v.get('[aria-label="分镜画面"]').setValue(k);expect(v.text()).toContain('横扫仅用于拦截')}
  await v.get('[data-undo]').trigger('click');await v.get('textarea').setValue('只调整刀光颜色');await v.get('[data-revise]').trigger('click');await flushPromises()
  expect(api.mock.calls[2][2]).toMatchObject({mode:'ai',scenes:[sweep.scenes[0],{...sweep.scenes[1],color:'#abcdef'},sweep.scenes[2]],outcomes:sweep.outcomes});v.unmount()
})
it('横扫概率模板保持原名、发动率，不保存，只打击单名持球人；剩余无伤，越界拦截，模板可切换',async()=>{
  const contact={chance:5800,target:'random',injury:0,exit:0,down:0,loss:0,count:2,duration:180,exclude_keeper:false}
  const edit={revision:0,skill:'原名',config:{trigger:'intercept',cooldown:3000,contact,effects:[],yellow:0,red:0}}
  const api=vi.mocked(request).mockResolvedValue([{id:91,builtin:true,enabled:true,edit}])
  const v=mount(SkillsPage);await flushPromises();await v.get('[data-edit]').trigger('click')
  await v.get('[data-sweep-odds]').trigger('click');expect(api).toHaveBeenCalledTimes(1);expect(v.get('[data-sweep-miss]').text()).toContain('无伤 40%')
  const down=v.findAll('label').find(l=>l.text().trim()==='倒地 %')!.get('input')
  await down.setValue(85);await v.get('form').trigger('submit');expect(v.get('[role=status]').text()).toContain('不能超过 100%');expect(api).toHaveBeenCalledTimes(1)
  await down.setValue(35);await v.get('form').trigger('submit');await flushPromises()
  expect(api.mock.calls[1][2]).toMatchObject({skill:'原名',config:{contact:{allow_miss:true,exclusive:true,down:3500,injury:2000,exit:0,loss:5,count:1,injury_roll_seconds:3,target:'opponent',chance:5800}}})
  await v.get('[data-sweep-odds]').trigger('click');await v.get('[data-wreath-odds]').trigger('click');expect(v.find('[data-sweep-miss]').exists()).toBe(false);v.unmount()
})
it('从罗花圈的伤退镜头切换到历史横扫，不带入伤退',async()=>{
  const old={...sweep,scenes:sweep.scenes.map(s=>s.kind==='sweep'?{...s,kind:'wreath'}:s)}
  const history=[old,sweep].map((plan,i)=>({plan,number:2-i,operator:'测试',prompt:'演示'}))
  vi.mocked(request).mockResolvedValueOnce({...empty,book:{revision:2,history,published:null}})
  const v=mount(SkillStudio,{props});await flushPromises()
  await v.get('[data-outcome="exit"]').trigger('click');await v.get('[aria-label="恢复历史版本"]').setValue('1')
  expect(v.find('[data-outcome="exit"]').exists()).toBe(false)
  expect(v.get('[data-outcome="down"]').attributes('aria-pressed')).toBe('true');v.unmount()
})
it('只读用户仅可预览样片且不能应用模板',async()=>{
  identity.value={username:'viewer',permissions:['skills.view'],root:false}
  vi.mocked(request).mockResolvedValueOnce(empty);const v=mount(SkillStudio,{props});await flushPromises();await v.get('[data-sweep-preview]').trigger('click');expect(v.text()).toContain('独立样片');expect(v.find('[data-save],[data-sweep-original],[data-ending-edit]').exists()).toBe(false);v.unmount()
})