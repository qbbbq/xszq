import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi, afterEach } from 'vitest'
import { identity } from '../access'
import { request } from '../api'
import SkillStudio from './SkillStudio.vue'
vi.mock('../api', () => ({ request: vi.fn() }))
const props={ id:88, name:'锁定', trigger:'intercept' }
const book={revision:0,history:[],published:null}
const plan={version:1,skill_id:88,name:props.name,trigger:props.trigger,scenes:['approach','wreath','return'].map(kind=>({kind,ms:600,text:'',power:3,color:'#ddcc55'}))}
afterEach(()=>{identity.value=null;vi.useRealTimers();vi.restoreAllMocks();vi.mocked(request).mockReset()})
it('分镜传入比赛引擎，继续修改不丢原稿，保存及确认发布分别执行',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval']})
  const draft={number:1,operator:'甲',prompt:'罗花圈',plan}
  const saved={revision:1,history:[draft],published:null}
  const call=vi.mocked(request).mockResolvedValueOnce({book,ai:true}).mockResolvedValueOnce(plan).mockRejectedValueOnce(Error('不合规')).mockResolvedValueOnce(saved).mockResolvedValueOnce({...saved,revision:2,published:draft})
  const view=mount(SkillStudio,{props,attachTo:document.body});await flushPromises()
  const bridge=view.get('iframe').element.contentWindow as Window & {__skillStudioReady:boolean;__skillStudio:string}
  bridge.__skillStudioReady=true;vi.advanceTimersByTime(110)
  await view.get('textarea').setValue('罗花圈');await view.get('[data-generate]').trigger('click');await flushPromises()
  expect(JSON.parse(bridge.__skillStudio)).toMatchObject({plan,seek_ms:0,speed:1,playing:true})
  await view.get('.strip button:nth-child(2)').trigger('click');expect(JSON.parse(bridge.__skillStudio)).toMatchObject({seek_ms:900,playing:false})
  await view.get('textarea').setValue('改成蓝色');await view.get('[data-revise]').trigger('click');await flushPromises()
  expect(call.mock.calls[2][2]).toMatchObject({scenes:plan.scenes,mode:'ai',prompt:'改成蓝色'})
  expect(view.text()).toContain('不合规');expect(view.get('.strip').text()).toContain('罗花圈')
  await view.get('[data-save]').trigger('click');await flushPromises();expect(call.mock.calls[3][2]).toMatchObject({action:'save',revision:0,prompt:'罗花圈',plan})
  vi.spyOn(window,'confirm').mockReturnValue(true);await view.get('[data-publish]').trigger('click');await flushPromises()
  expect(call.mock.calls[4][2]).toEqual({action:'publish',revision:1,number:1});expect(view.text()).toContain('实战 V1');view.unmount()
})
it('只读可查看分镜但无生成、保存或发布入口',async()=>{
  identity.value={username:'viewer',permissions:['skills.view'],root:false}
  vi.mocked(request).mockResolvedValueOnce({book:{...book,history:[{number:1,operator:'甲',prompt:'原稿',plan}]},ai:false})
  const view=mount(SkillStudio,{props});await flushPromises()
  expect(view.get('.strip').text()).toContain('罗花圈');expect(view.find('[data-generate],[data-publish],[data-save],[data-fine]').exists()).toBe(false);view.unmount()
})
it('显示服务来源，改稿后可撤销到上次分镜，不重复请求模型',async()=>{
  const newPlan={...plan,scenes:['approach','wind','fire','return'].map(kind=>({...plan.scenes[0],kind}))}
  const call=vi.mocked(request).mockResolvedValueOnce({book,ai:true,provider:'DeepSeek'}).mockResolvedValueOnce(plan).mockResolvedValueOnce(newPlan)
  const view=mount(SkillStudio,{props});await flushPromises()
  expect(view.get('[aria-label="生成方式"]').text()).toContain('DeepSeek')
  for(const text of ['罗花圈','旋风蓄力，火焰射门']){
    await view.get('textarea').setValue(text);await view.get('[data-generate]').trigger('click');await flushPromises()
  }
  expect(call.mock.calls[2][2]).toEqual({mode:'ai',scenes:[],prompt:'旋风蓄力，火焰射门'})
  expect(view.get('.strip').text()).toContain('旋风');expect(view.get('.strip').text()).toContain('火焰')
  await view.get('[data-undo]').trigger('click')
  expect(view.get('.strip').text()).toContain('罗花圈');expect(view.get('textarea').element.value).toBe('旋风蓄力，火焰射门')
  expect(call).toHaveBeenCalledTimes(3);view.unmount()
})
it('没有配置模型时只使用本地样例，提示两种新增特效',async()=>{
  const call=vi.mocked(request).mockResolvedValueOnce({book,ai:false,provider:''}).mockResolvedValueOnce(plan)
  const view=mount(SkillStudio,{props});await flushPromises()
  expect(view.get('[aria-label="生成方式"] option').attributes('disabled')).toBeDefined()
  expect(view.text()).toContain('旋风、火焰')
  await view.get('textarea').setValue('旋风蓄力，火焰射门');await view.get('[data-generate]').trigger('click');await flushPromises()
  expect(call.mock.calls[1][2]).toMatchObject({mode:'local',scenes:[]});view.unmount()
})
it('相同结果不覆盖、不清空、不重试；仅改变颜色仍可预览并撤销',async()=>{
  const {view,call}=await editFixture()
  const recolored={...plan,scenes:plan.scenes.map((s,i)=>i===1?{...s,color:'#112233'}:s)}
  call.mockResolvedValueOnce({...plan,scenes:plan.scenes.map(s=>({...s,color:s.color.toUpperCase()}))}).mockResolvedValueOnce(recolored)
  await view.get('textarea').setValue('换成蓝色闪电')
  await view.get('textarea').trigger('keydown',{key:'Enter',ctrlKey:true});await flushPromises()
  expect(call.mock.calls[1][2]).toEqual({mode:'ai',prompt:'换成蓝色闪电',scenes:[]})
  expect(view.get('[role=alert]').text()).toContain('完全相同')
  expect(view.get('textarea').element.value).toBe('换成蓝色闪电');expect(view.text()).toContain('正在预览 V7')
  expect(view.find('[data-undo]').exists()).toBe(false);expect(call).toHaveBeenCalledTimes(2)
  await view.get('textarea').setValue('只改颜色');await view.get('[data-revise]').trigger('click');await flushPromises()
  expect(view.get('[role=status]').text()).toContain('顺序未变');expect(view.find('[data-undo]').exists()).toBe(true)
  expect(call).toHaveBeenCalledTimes(3);view.unmount()
})
it('首次播放结束显示关键镜头；手动回放则保留回场画面',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval']})
  const {view,call}=await editFixture()
  const bridge=view.get('iframe').element.contentWindow as Window & {__skillStudioReady:boolean;__skillStudio:string;__skillStudioTime:number}
  call.mockResolvedValueOnce({...plan,scenes:['approach','focus','lightning','impact','return'].map(kind=>({...plan.scenes[0],kind}))})
  await view.get('textarea').setValue('蓝色闪电');await view.get('[data-generate]').trigger('click');await flushPromises()
  bridge.__skillStudioReady=true;vi.advanceTimersByTime(110)
  bridge.__skillStudioTime=3000;vi.advanceTimersByTime(110)
  expect(JSON.parse(bridge.__skillStudio)).toMatchObject({seek_ms:1500,playing:false})
  await view.get('[data-showcase-replay]').trigger('click');bridge.__skillStudioTime=3000;vi.advanceTimersByTime(110);await flushPromises()
  expect(view.get('.controls small').text()).toBe('3.000 / 3.000 s');view.unmount()
})
async function editFixture(scenes=plan.scenes){
  const draft={number:7,operator:'甲',prompt:'原始描述',plan:{...plan,scenes}}
  const saved={revision:8,history:[draft],published:draft}
  const call=vi.mocked(request).mockResolvedValueOnce({book:saved,ai:true})
  const view=mount(SkillStudio,{props,attachTo:document.body});await flushPromises()
  return {view,call,draft}
}
it('修改已发布镜头只产生新草稿，停在中段，不调用模型；撤销恢复版本',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval']})
  const {view,call,draft}=await editFixture()
  const bridge=view.get('iframe').element.contentWindow as Window & {__skillStudioReady:boolean;__skillStudio:string}
  bridge.__skillStudioReady=true;vi.advanceTimersByTime(110)
  await view.get('.strip button:nth-child(2)').trigger('click')
  await view.get('[aria-label="分镜时长"]').setValue('1500')
  expect(JSON.parse(bridge.__skillStudio)).toMatchObject({seek_ms:1350,playing:false})
  expect(view.get('.controls small').text()).toBe('1.350 / 2.700 s')
  expect(view.text()).toContain('草稿区');expect(view.get('[data-publish]').attributes('disabled')).toBeDefined()
  expect(draft.plan.scenes[1].ms).toBe(600)
  await view.get('[data-undo]').trigger('click');expect(view.text()).toContain('正在预览 V7')
  expect(JSON.parse(bridge.__skillStudio)).toMatchObject({seek_ms:900,plan})
  expect(call).toHaveBeenCalledTimes(1);view.unmount()
})
it('更换特效、改色、强度和台词，按修改后的顺序另存，原稿不变',async()=>{
  const {view,call,draft}=await editFixture()
  await view.get('.strip button:nth-child(2)').trigger('click')
  for(const [label,value] of [['画面','lightning'],['颜色','#317bfd'],['强度','5'],['台词','雷霆封锁']])await view.get(`[aria-label="分镜${label}"]`).setValue(value)
  await view.get('[data-insert]').trigger('click');await view.get('[data-left]').trigger('click')
  expect(view.get('.strip button:nth-child(2)').text()).toContain('镜头特写')
  await view.get('[data-right]').trigger('click');await view.get('[data-remove]').trigger('click')
  expect(view.get('[data-remove]').attributes('disabled')).toBeDefined()
  call.mockResolvedValueOnce({revision:9,history:[draft],published:draft})
  await view.get('[data-save]').trigger('click');await flushPromises()
  expect(call).toHaveBeenCalledTimes(2)
  expect(call.mock.calls[1][2]).toMatchObject({action:'save',revision:8,plan:{scenes:[plan.scenes[0],{kind:'lightning',ms:600,power:5,color:'#317bfd',text:'雷霆封锁'},plan.scenes[2]]}})
  expect(draft.plan.scenes[1].kind).toBe('wreath');view.unmount()
})
it('锁定起止镜、8镜及总长限制，拒绝超长和控制字符，不污染历史',async()=>{
  const scenes=[plan.scenes[0],...Array(6).fill(plan.scenes[1]),plan.scenes[2]].map(s=>({...s,ms:1250}))
  const {view,call}=await editFixture(scenes)
  for(const sel of ['[data-insert]','[data-remove]','[data-right]','[aria-label="分镜画面"]'])expect(view.get(sel).attributes('disabled')).toBeDefined()
  await view.get('.strip button:nth-child(8)').trigger('click');expect(view.get('[data-left]').attributes('disabled')).toBeDefined()
  for(const value of ['1251','0','300.5','2501']){
    await view.get('[aria-label="分镜时长"]').setValue(value);expect(view.get('.fine [role="alert"]').text()).toContain('10 秒')
    expect(view.get<HTMLInputElement>('[aria-label="分镜时长"]').element.value).toBe('1250')
  }
  for(const value of ['雷'.repeat(25),'甲\u007f乙']){
    await view.get('[aria-label="分镜台词"]').setValue(value);expect(view.get('.fine [role="alert"]').text()).toContain('24 字')
  }
  expect(view.find('[data-undo]').exists()).toBe(false)
  await view.get('[aria-label="分镜台词"]').setValue('⚽'.repeat(24));expect(view.find('[data-undo]').exists()).toBe(true)
  expect(call).toHaveBeenCalledTimes(1);view.unmount()
})
it('初始化失败时快捷键不能触发生成或保存',async()=>{
  const call=vi.mocked(request).mockRejectedValueOnce(Error('读取失败'))
  const view=mount(SkillStudio,{props});await flushPromises()
  await view.get('textarea').setValue('闪电');await view.get('textarea').trigger('keydown',{key:'Enter',ctrlKey:true});await flushPromises()
  expect(call).toHaveBeenCalledTimes(1);expect(view.get('[data-save]').attributes('disabled')).toBeDefined();view.unmount()
})
it.each([false,true])('撤回已滚出历史的实战版本后，当前稿或撤销恢复稿均需另存，精调=%s',async edited=>{
  const live={number:1,operator:'甲',prompt:'旧版',plan}
  const call=vi.mocked(request).mockResolvedValueOnce({book:{revision:27,published:live,history:[]},ai:false}).mockResolvedValueOnce({revision:28,published:null,history:[]})
  const view=mount(SkillStudio,{props});await flushPromises()
  const confirm=vi.spyOn(window,'confirm').mockReturnValueOnce(true).mockReturnValue(false)
  if(edited)await view.get('[aria-label="分镜时长"]').setValue('1234')
  await view.get('[data-withdraw]').trigger('click');await flushPromises()
  if(edited)await view.get('[data-undo]').trigger('click')
  expect(view.text()).toContain('草稿区');expect(view.get('[data-save]').text()).toBe('保存草稿')
  expect(view.vm.canLeave()).toBe(false);expect(confirm).toHaveBeenCalledTimes(2);expect(call).toHaveBeenCalledTimes(2);view.unmount()
})