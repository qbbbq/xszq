<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { request } from '../api'
import { can } from '../access'

const props=defineProps<{id:number;name:string;trigger:string;library?:boolean;initial?:Plan;initialPrompt?:string;autoTrigger?:boolean}>()
const emit=defineEmits<{trigger:[value:string]}>()
const formLabels={potato:'土豆',watermelon:'西瓜',star:'五角星',meteor:'陨石',custom:'组合图形'}
type Morph={shape:keyof typeof formLabels;size:number;spin:number;arc:number;parts?:unknown[]}
const labels = { approach:'球场接近', morph:'足球变形', focus:'镜头特写', wreath:'罗花圈', sweep:'横扫', aura:'气场', wolf:'狼影', lightning:'闪电', wind:'旋风', fire:'火焰', impact:'碰撞', shockwave:'冲击波', return:'回到比赛' }
type Scene = {kind:keyof typeof labels; ms:number; power:number; color:string; text:string;form?:Morph}
const endings={down:'倒地起身',injury:'受伤翻滚',exit:'伤退抬离'}
type ResultKey=keyof typeof endings
type Ending=Omit<Scene,'kind'|'form'>
type Outcomes=Record<ResultKey,Ending>
type Plan = {version:1; skill_id:number; name:string; trigger:string; scenes:Scene[]; outcomes?:Outcomes}
const outcome=ref<ResultKey|''>('')
function defaultSweepOutcomes():Outcomes{
  const all=defaultOutcomes();all.down={ms:1200,color:'#FFCE54',power:4,text:''};all.injury={ms:2100,color:'#FF985C',power:5,text:''};return all
}
function defaultOutcomes():Outcomes{
  return {down:{ms:2400,power:3,color:'#FFCC70',text:''},injury:{ms:4100,power:3,color:'#FF985C',text:''},exit:{ms:6100,power:3,color:'#F6D3AB',text:''}}
}
type Draft = {number:number; operator:string; created:number; prompt:string; plan:Plan}
type Book = {revision:number; history:Draft[]; published:Draft|null}
type Bridge = Window & {__skillStudio?:string; __skillStudioReady?:boolean; __skillStudioTime?:number}
const endpoint=props.library?'/skill-library/animation':`/skills/${props.id}/animation`
const editable=computed(()=>can('skills.edit'))
const book=shallowRef<Book>({revision:0,history:[],published:null})
const plan=shallowRef<Plan>()
const sweeping=computed(()=>!!plan.value?.scenes.some(s=>s.kind==='sweep'))
const visibleEndings=computed<Partial<Record<ResultKey,string>>>(()=>sweeping.value?{down:'直接倒地',injury:'受伤翻滚'}:endings)
const selected=ref(0), ready=ref(false), loaded=ref(false), ai=ref(false)
const busy=ref(false), error=ref(''), message=ref(''), input=ref(''), direction=ref(''), local=ref(true)
const frame=ref<HTMLIFrameElement>(), current=ref(0), speed=ref(1), playing=ref(false), late=ref(false), reload=ref(0)
const baseDuration=computed(()=>plan.value?.scenes.reduce((n,f)=>n+f.ms,0)??0)
const canBranch=computed(()=>![props.trigger,plan.value?.trigger].some(t=>t==='pass'||t==='mark'))
function pauseEditing(){if(playing.value)transmit(current.value,false)}
const ending=computed(()=>outcome.value?plan.value?.outcomes?.[outcome.value]:undefined)
const duration=computed(()=>baseDuration.value+(ending.value?.ms??0))
const mismatch=computed(()=>!!plan.value&&((!props.library&&plan.value.name!==props.name)||plan.value.trigger!==props.trigger))
const draft=computed(()=>book.value.history.find(d=>d.number===selected.value))
const provider=ref('')
const undo=shallowRef<{plan:Plan; selected:number; direction:string; prompt:string; index?:number; outcome?:ResultKey|''}>()
function undoGeneration(){
  const prev=undo.value
  if(!prev||busy.value)return
  if(props.library)emit('trigger',prev.plan.trigger)
  plan.value=prev.plan;outcome.value=prev.outcome??'';selected.value=prev.selected;direction.value=prev.direction
  if(!input.value)input.value=prev.prompt
  error.value='';message.value='已恢复上一次分镜。';undo.value=undefined
  if(prev.index!==undefined)jump(prev.index,true);else replay()
}
const abort=new AbortController()
let timer=0, seq=0, started=Date.now()
let highlight:number|undefined
function transmit(at=current.value,run=playing.value){
  highlight=undefined
  current.value=Math.round(at);playing.value=run
  if(!ready.value||!plan.value)return
  const w=frame.value?.contentWindow as Bridge|null
  if(w){
    w.__skillStudioTime=current.value
    const display=props.library?{...plan.value,name:props.name.trim()||'新技能'}:plan.value
    w.__skillStudio=JSON.stringify({seq:++seq,plan:display,outcome:outcome.value,playing:run,speed:speed.value,seek_ms:current.value})
  }
}
function updateClock(){
  const w=frame.value?.contentWindow as Bridge|null
  try {
    if(!w?.__skillStudioReady){ready.value=false;late.value=Date.now()-started>30000;return}
    if(!ready.value){
      ready.value=true;late.value=false
      const pending=highlight;transmit();highlight=pending;return
    }
    if(playing.value&&typeof w.__skillStudioTime==='number'){
      current.value=w.__skillStudioTime
      if(current.value>=duration.value){
        playing.value=false
        if(highlight!==undefined)jump(highlight,true)
      }
    }
  } catch {ready.value=false;late.value=true}
}
function retry(){ready.value=false;late.value=false;started=Date.now();reload.value++}
function replay(){focusIndex.value=0;editHint.value='';transmit(0,true)}
function canLeave(){return (!plan.value || !!selected.value || window.confirm('当前分镜尚未保存，确定放弃？'))}
const dirty=computed(()=>props.library&&(!!input.value.trim()||loaded.value&&JSON.stringify(plan.value)!==JSON.stringify(props.initial)))
function acceptSaved(next?:Plan){
  if(!props.library)return
  plan.value=next;message.value='';error.value='';undo.value=undefined
}
watch(()=>props.name,()=>{if(props.library&&plan.value)transmit()})
defineExpose({canLeave,plan,direction,busy,loaded,dirty,acceptSaved})
function restore(d:Draft){if(canLeave())choose(d)}
function choose(d:Draft){
  undo.value=undefined;selected.value=d.number;direction.value=d.prompt;plan.value=d.plan
  const last=sweeping.value&&outcome.value==='exit'?'':outcome.value
  outcome.value=canBranch.value&&d.plan.outcomes?(last||'down'):'';message.value='';error.value='';replay()
}
function changeVersion(event:Event){
  const select=event.target as HTMLSelectElement
  const version=book.value.history.find(d=>d.number===Number(select.value))
  if(version)restore(version)
  select.value=String(selected.value)
}
const focusIndex=ref(0)
const shot=computed(()=>plan.value?.scenes[focusIndex.value])
const middle=computed(()=>focusIndex.value>0 && focusIndex.value<(plan.value?.scenes.length??0)-1)
const effects=computed(()=>(Object.keys(labels) as Scene['kind'][]).filter(k=>k!=='approach'&&k!=='return'&&(k!=='sweep'||props.trigger==='intercept')&&(k!=='morph'||props.trigger==='shot')))
const limitMs=computed(()=>Math.min(2500,10000-baseDuration.value+(shot.value?.ms??0)))
const editHint=ref('')
function jump(i:number,mid=false){
  const scene=plan.value?.scenes[i]
  if(!scene)return
  focusIndex.value=i;editHint.value=''
  transmit(plan.value!.scenes.slice(0,i).reduce((n,f)=>n+f.ms,0)+(mid?Math.floor(scene.ms/2):0),false)
}
function revise(scenes:Scene[],index:number){
  const before=plan.value
  if(!before||busy.value||!editable.value||mismatch.value||!scenes[index])return
  if(scenes.filter(s=>s.kind==='morph').length>1||scenes.some(s=>s.form)&&scenes.some(s=>s.kind==='wreath')){editHint.value='变形仅允许一次，不能同时使用罗花圈。';return}
  const waves=scenes.filter(s=>s.kind==='sweep').length
  if(waves&&(before.trigger!=='intercept'||waves>1||scenes.some(s=>s.kind==='wreath'))){editHint.value='横扫仅用于拦截，每组分镜限一次，不能与罗花圈同用。';return}
  if(scenes.length<3||scenes.length>8||scenes.reduce((n,s)=>n+s.ms,0)>10000||scenes.some((s,i)=>
    !Number.isInteger(s.ms)||s.ms<300||s.ms>2500||!Number.isInteger(s.power)||s.power<1||s.power>5||
    !/^#[0-9a-fA-F]{6}$/.test(s.color)||Array.from(s.text).length>24||/\p{Cc}/u.test(s.text)||
    (i===0?s.kind!=='approach':i===scenes.length-1?s.kind!=='return':!effects.value.some(kind=>kind===s.kind))
  )){editHint.value='请检查分镜：每镜 300–2500 毫秒，总长最多 10 秒，台词最多 24 字且不能含控制字符。';return}
  undo.value={plan:before,selected:selected.value,direction:direction.value,prompt:'',index:focusIndex.value,outcome:outcome.value}
  const updated={...before,scenes}
  if(waves&&!sweeping.value){
    updated.outcomes??=defaultSweepOutcomes()
    if(outcome.value==='exit')outcome.value=''
  }
  plan.value=updated;selected.value=0;error.value='';message.value='分镜已精调，尚未保存。'
  jump(index,true)
}
function tune(key:keyof Scene,event:Event){
  const field=event.target as HTMLInputElement|HTMLSelectElement
  const i=focusIndex.value,scene=shot.value
  if(!scene||!plan.value)return
  const value=key==='power'||key==='ms'?Number(field.value):field.value
  if(value!==scene[key]){
    const next={...scene,[key]:value} as Scene
    if(key==='kind'){
      if(value==='morph')next.form={shape:'potato',size:90,spin:1,arc:56}
      else delete next.form
    }
    revise(plan.value.scenes.map((s,j)=>i===j?next:s),i)
  }
  field.value=String(shot.value![key])
}
function tuneForm(key:'size'|'spin'|'arc'|'shape',event:Event){
  const el=event.target as HTMLInputElement,scene=shot.value
  if(!scene?.form||!plan.value)return
  const form={...scene.form}
  if(key==='shape'){
    form.shape=el.value as Morph['shape'];if(form.shape!=='custom')delete form.parts
  }else{
    const n=Number(el.value)
    if(!Number.isInteger(n)||el.value===''||!el.checkValidity()){el.value=String(form[key]);return}
    form[key]=n
  }
  const i=focusIndex.value
  if(JSON.stringify(scene.form)!==JSON.stringify(form))revise(plan.value.scenes.map((s,j)=>i===j?{...s,form}:s),i)
}
function arrange(op:'insert'|'remove'|'left'|'right'){
  const scenes=plan.value?.scenes.slice()
  if(!scenes||!shot.value)return
  const i=focusIndex.value
  if(op==='insert'){
    const j=Math.min(i+1,scenes.length-1)
    scenes.splice(j,0,{kind:'focus',power:3,color:shot.value.color,ms:Math.min(700,10000-baseDuration.value),text:''})
    revise(scenes,j);return
  }
  if(!middle.value)return
  if(op==='remove'){scenes.splice(i,1);revise(scenes,Math.min(i,scenes.length-2));return}
  const j=i+(op==='left'?-1:1)
  if(j<1||j>=scenes.length-1)return
  scenes.splice(j,0,...scenes.splice(i,1));revise(scenes,j)
}
function active(i:number){const t=plan.value!.scenes.slice(0,i).reduce((n,f)=>n+f.ms,0);return current.value>=t && current.value<t+plan.value!.scenes[i].ms}
async function task(fn:()=>Promise<void>){
  if(busy.value)return
  busy.value=true;message.value=error.value=''
  try{await fn()}catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
function load(){return task(async()=>{
  const data=await request<{book:Book; ai:boolean; provider?:string}>(endpoint,'GET',undefined,{signal:abort.signal})
  if(!data?.book)throw Error('工作室暂不可用')
  book.value=data.book;ai.value=data.ai;provider.value=data.provider??'';local.value=!ai.value;loaded.value=true
  const initial=[...book.value.history,book.value.published].find(d=>d&&d.plan.name===props.name&&d.plan.trigger===props.trigger)
  if(initial)choose(initial)
  else if(props.library&&props.initial){plan.value=props.initial;direction.value=props.initialPrompt??'';outcome.value=plan.value.outcomes?'down':'';replay();highlight=keyScene(props.initial)}
})}
function selectEnding(key:ResultKey|''){
  if(!plan.value || busy.value || (key&&!plan.value.outcomes))return
  outcome.value=key;replay()
}
function setEndings(next?:Outcomes){
  const before=plan.value
  if(!before||!loaded.value||busy.value||!editable.value||mismatch.value)return
  undo.value={plan:before,selected:selected.value,direction:direction.value,prompt:'',outcome:outcome.value}
  const updated={...before}
  if(next)updated.outcomes=next;else delete updated.outcomes
  plan.value=updated;selected.value=0;error.value='';message.value='结果动作已更改，尚未保存。'
  selectEnding(next?(outcome.value||'down'):'')
}
function tuneEnding(key:keyof Ending,event:Event){
  const field=event.target as HTMLInputElement|HTMLSelectElement
  const before=ending.value,group=plan.value?.outcomes,k=outcome.value
  if(!before||!group||!k||!editable.value||busy.value||mismatch.value)return
  const value=key==='ms'||key==='power'?Number(field.value):field.value
  const after={...before,[key]:value}
  if(!Number.isInteger(after.ms)||after.ms<1000||after.ms>7000||!Number.isInteger(after.power)||after.power<1||after.power>5||!/^#[0-9a-fA-F]{6}$/.test(after.color)||Array.from(after.text).length>24||/\p{Cc}/u.test(after.text)){
    field.value=String(before[key]);editHint.value='结果时长须为 1000–7000 毫秒，强度 1–5，台词不超过 24 字且不能含控制字符。';return
  }
  if(before[key]===value)return
  setEndings({...group,[k]:after})
  transmit(baseDuration.value+Math.floor(after.ms/2),false)
}
function originalWreath(){
  if(!loaded.value||!editable.value||busy.value)return
  if(plan.value&&!selected.value&&!window.confirm('用原版罗花圈替换未保存分镜？可以撤销一步。'))return
  return generate(true,'罗花圈，七人鞠躬后回场')
}
function sameStyle(a?:Ending,b?:Ending){
  if(!a||!b)return a===b
  return a.ms===b.ms && a.power===b.power && a.text===b.text && a.color.toLowerCase()===b.color.toLowerCase()
}
function sameScene(a:Scene,b?:Scene){return a.kind===b?.kind&&sameStyle(a,b)&&JSON.stringify(a.form)===JSON.stringify(b.form)}
function samePlan(a:Plan,b:Plan){
  return a.name===b.name&&a.trigger===b.trigger&&a.skill_id===b.skill_id&&a.scenes.length===b.scenes.length&&
    a.scenes.every((s,i)=>sameScene(s,b.scenes[i]))&&
    (Object.keys(endings) as ResultKey[]).every(k=>sameStyle(a.outcomes?.[k],b.outcomes?.[k]))
}
function keyScene(next:Plan,previous?:Plan){
  // Prefer the changed effect over the common approach, contact and return.
  let best=1,score=-1
  for(let i=1;i<next.scenes.length-1;i++){
    const s=next.scenes[i],old=previous?.scenes[i]
    const change=previous?(old?.kind!==s.kind?30:!sameScene(s,old)?15:0):0
    const value=change+(['focus','impact','aura'].includes(s.kind)?0:6)+s.power
    if(value>score){best=i;score=value}
  }
  return best
}
function generate(fresh:boolean, preset?:string){
  if(!loaded.value||!editable.value||busy.value||!(preset||input.value.trim()))return
  return task(async()=>{
    const prompt=preset||input.value.trim(), offline=!!preset||local.value
    const group=!fresh&&plan.value?.outcomes
    const response=await request<Plan & {renderer?:string}>(endpoint+'/generate','POST',{...(props.library?{name:props.name.trim(),trigger:fresh&&props.autoTrigger?'auto':props.trigger}:{}),mode:offline?'local':'ai',prompt,scenes:fresh?[]:plan.value?.scenes??[],...(group?{outcomes:group}:{})},{signal:abort.signal})
    const {renderer,...result}=response
    if(abort.signal.aborted)return
    const previous=plan.value
    if(['pass','mark'].includes(result.trigger))delete result.outcomes
    const source=renderer==='native'?'引擎直接绘制 · 未调用模型':preset?'原版罗花圈':offline?'本地样例':'AI'
    if(previous&&samePlan(props.library?{...previous,skill_id:result.skill_id,name:result.name}:previous,result)){
      error.value=`${source}返回的分镜与当前版本完全相同。已保留原稿和描述，未自动重试。可以指定不同的特效或顺序。`
      return
    }
    const unchanged=previous&&previous.scenes.map(s=>s.form?.shape??s.kind).join()===result.scenes.map(s=>s.form?.shape??s.kind).join()
    undo.value=previous?{plan:previous,selected:selected.value,direction:direction.value,prompt:preset?'':prompt,outcome:outcome.value}:undefined
    if(props.library)emit('trigger',result.trigger)
    plan.value=result
    outcome.value=result.outcomes?(!fresh&&outcome.value||'down'):''
    if(sweeping.value&&(outcome.value==='exit'||fresh))outcome.value=result.outcomes?'injury':''
    direction.value=prompt;selected.value=0;if(!preset)input.value='';replay()
    if(sweeping.value&&fresh)highlight=result.scenes.findIndex(s=>s.kind==='sweep')
    else if(!outcome.value)highlight=keyScene(result,previous)
    const summary=result.scenes.slice(1,-1).map(s=>s.form?formLabels[s.form.shape]+'变形':labels[s.kind]).join(' → ')
    message.value=`${source} · ${summary}。${unchanged?'镜头类型和顺序未变，请核对参数或结尾。':''}尚未保存。`
  })
}
function apply(action:'save'|'publish'|'withdraw'){
  if(!loaded.value||!editable.value||busy.value)return
  if(props.library)return
  if(action!=='save'&&!window.confirm(action==='publish'?`确认将第 ${selected.value} 版用于实战？仅改变表现，不调整技能数值。`:'确认撤回？新加载的比赛将恢复默认表现。'))return
  return task(async()=>{
    const body={action,revision:book.value.revision,...(action==='save'?{plan:plan.value,prompt:direction.value}:action==='publish'?{number:selected.value}:{})}
    book.value=await request<Book>(endpoint,'PUT',body,{signal:abort.signal})
    if(action==='withdraw'){
      // A published snapshot may outlive the 20 retained history entries.
      const kept=(n:number)=>book.value.history.some(d=>d.number===n)
      if(selected.value&&!kept(selected.value))selected.value=0
      if(undo.value?.selected&&!kept(undo.value.selected))undo.value={...undo.value,selected:0}
    }
    if(action==='save')choose(book.value.history[0])
    message.value=action==='save'?'已保存草稿，不影响实战。':action==='publish'?'已审核发布。':'已撤回实战动画。'
  })
}
onMounted(()=>{void load();timer=window.setInterval(updateClock,100)})
onBeforeUnmount(()=>{abort.abort();window.clearInterval(timer)})
</script>
<template>
  <div id="skill-film-studio">
    <div class="viewer">
      <div class="screen">
        <iframe :key="reload" ref="frame" title="Godot 比赛实景预览" src="/admin/studio/index.html?skill_studio=1" />
        <div v-if="!ready || !plan" class="hint">
          <strong>{{late?'比赛画面暂不可用':!ready?'正在载入比赛引擎…':'等待第一组分镜'}}</strong>
          <span>{{late?'请检查同版本 Godot Web 导出目录。':!plan?'输入描述，或从历史版本中选择动画。':'引擎就绪后将自动播放。'}}</span>
          <button type="button" v-if="late" @click="retry">重新加载</button>
        </div>
      </div>
      <div class="controls">
        <button type="button" :disabled="!plan || !ready" @click="transmit(current>=duration?0:current,!playing)">{{ playing?'暂停':'播放' }}</button>
        <button type="button" :disabled="!plan" data-showcase-replay @click="replay">重播动画</button>
        <button type="button" @click="speed=speed===1?0.5:1;transmit()">{{ speed }}×</button>
        <input aria-label="定位画面" type="range" min="0" :max="duration" :value="current" :disabled="!plan" @input="transmit(+($event.target as HTMLInputElement).value,false)">
        <small>{{(current/1000).toFixed(3)}} / {{(duration/1000).toFixed(3)}} s</small>
      </div>
      <div class="endings" v-if="canBranch && plan?.outcomes">
        <div class="actions" aria-label="结果预览">
          <b>{{sweeping?'持球人':'回场后'}}</b>
          <button type="button" data-outcome="" :aria-pressed="outcome===''" @click="selectEnding('')">{{sweeping?'站稳 · 无伤':'无命中'}}</button>
          <button v-for="(name,k) in visibleEndings" :key="k" type="button" :data-outcome="k" :aria-pressed="outcome===k" @click="selectEnding(k)">{{name}} · {{plan.outcomes[k].ms/1000}}s</button>
        </div>
        <small v-if="sweeping">刀光扫过时全队依次后仰，只有持球人可能倒地或翻滚。实战结果以战报为准。</small>
        <small v-else>选择一种结果预览。实战只对战报中明确命中的对位球员播放结尾；抵抗成功、随机目标不匹配时只播公共段。</small>
        <fieldset v-if="ending && outcome && editable && !mismatch" class="fine" :key="outcome" :disabled="busy" @focusin="pauseEditing" data-ending-edit>
          <legend>{{visibleEndings[outcome]}} · 仅调整这个结尾</legend>
          <div class="fields">
            <label>时长（毫秒）<input aria-label="结果时长" type="number" min="1000" max="7000" step="1" :value="ending.ms" @change="tuneEnding('ms',$event)"></label>
            <label>强度<select aria-label="结果强度" :value="ending.power" @change="tuneEnding('power',$event)"><option v-for="n in 5" :key="n" :value="n">{{n}} / 5</option></select></label>
            <label>颜色<input aria-label="结果颜色" type="color" :value="ending.color" @change="tuneEnding('color',$event)"></label>
            <label class="caption">台词 · 最多 24 字<input aria-label="结果台词" :value="ending.text" placeholder="留空不显示台词" @change="tuneEnding('text',$event)"></label>
          </div>
          <button type="button" @click="transmit(baseDuration,true)">只播结尾</button>
        </fieldset>
      </div>
      <div class="strip" v-if="plan">
        <button v-for="(scene,i) in plan.scenes" type="button" :key="i" :class="{active:active(i),chosen:editable&&focusIndex===i}" :aria-pressed="focusIndex===i" :style="{borderTopColor:scene.color}" @click="jump(i,true)">
          <small>0{{ i+1 }} · {{scene.ms/1000}}s</small><b>{{labels[scene.kind]}}</b><small>强度 {{scene.power}}/5</small><span v-if="scene.text">{{scene.text}}</span>
        </button>
      </div>
      <fieldset v-if="plan && shot && editable && !mismatch" class="fine" :disabled="busy" @focusin="pauseEditing" data-fine>
        <legend>精调第 {{focusIndex+1}} 镜 · {{labels[shot.kind]}}</legend>
        <div class="fields">
          <label>画面<select aria-label="分镜画面" :disabled="!middle" :value="shot.kind" @change="tune('kind',$event)">
            <option v-if="!middle" :value="shot.kind">{{labels[shot.kind]}}</option>
            <option v-for="kind in effects" :key="kind" :value="kind">{{labels[kind]}}</option>
          </select></label>
          <label>时长（毫秒）<input aria-label="分镜时长" type="number" min="300" :max="limitMs" step="1" :value="shot.ms" @change="tune('ms',$event)"></label>
          <label>强度<select aria-label="分镜强度" :value="shot.power" @change="tune('power',$event)"><option v-for="n in 5" :key="n" :value="n">{{n}} / 5</option></select></label>
          <label>颜色<input aria-label="分镜颜色" type="color" :value="shot.color" @change="tune('color',$event)"></label>
          <template v-if="shot.form">
            <label>球体造型<select data-form-shape :value="shot.form.shape" @change="tuneForm('shape',$event)"><option v-for="(name,k) in formLabels" :key="k" :value="k" :disabled="k==='custom'&&!shot.form.parts">{{name}}</option></select></label>
            <label>大小（30～116）<input data-form-size type="number" min="30" max="116" :value="shot.form.size" @change="tuneForm('size',$event)"></label>
            <label>弧高<input data-form-arc type="number" min="0" max="100" :value="shot.form.arc" @change="tuneForm('arc',$event)"></label>
            <label>自转圈数<input data-form-spin type="number" min="-2" max="2" :value="shot.form.spin" @change="tuneForm('spin',$event)"></label>
          </template>
          <label class="caption">台词 · 最多 24 字<input aria-label="分镜台词" :value="shot.text" placeholder="留空不显示台词" @change="tune('text',$event)"></label>
        </div>
        <div class="actions">
          <button type="button" data-insert :disabled="plan.scenes.length>=8||baseDuration>9700" @click="arrange('insert')">{{focusIndex===plan.scenes.length-1?'回场前加镜':'后加一镜'}}</button>
          <button type="button" data-left :disabled="!middle||focusIndex<=1" @click="arrange('left')">前移</button>
          <button type="button" data-right :disabled="!middle||focusIndex>=plan.scenes.length-2" @click="arrange('right')">后移</button>
          <button type="button" data-remove :disabled="!middle||plan.scenes.length<=3" @click="arrange('remove')">删镜</button>
          <small>{{plan.scenes.length}} / 8 镜 · 还可加 {{10000-baseDuration}} 毫秒</small>
        </div>
        <small class="invalid" role="alert" v-if="editHint">{{editHint}}</small>
        <small v-else>点上方分镜选择，修改后停在该镜中段。仅改草稿，不调用模型。</small>
      </fieldset>
    </div>
    <aside>
      <div class="title"><b>分镜导演</b><small>{{book.published?`实战 V${book.published.number}`:'未发布'}}</small></div>
      <template v-if="editable">
        <button v-if="trigger==='intercept'" type="button" data-wreath-original :disabled="busy||!loaded" @click="originalWreath">套用原版罗花圈 · 三种结尾</button>
        <small v-if="trigger==='intercept'">原版短开场和动作直接取自比赛引擎，不调用 AI。概率请在「概率与伤害」中单独设置。</small>
        <small v-if="!canBranch">传球与盯防仅预览公共段，不对接球队友或未命中者展示伤害。</small>
        <button v-if="canBranch&&plan&&!mismatch" type="button" data-toggle-outcomes :disabled="busy" @click="setEndings(plan.outcomes?undefined:(sweeping?defaultSweepOutcomes():defaultOutcomes()))">{{sweeping?(plan.outcomes?'移除倒地和翻滚':'添加倒地和翻滚'):(plan.outcomes?'移除三种结尾':'添加三种结果动作')}}</button>
        <small v-if="!ai" class="ai-note" data-ai-note>AI 对话未启用。请管理员在服务端配置模型与凭据后重新打开工作室。不要在动画描述中填写密钥。</small>
        <select aria-label="生成方式" v-model="local" :disabled="busy"><option :value="false" :disabled="!ai">AI 对话{{ai?(provider?' · '+provider:''):'（未配置）'}}</option><option :value="true">本地样例 · 不调用 AI</option></select>
        <small v-if="local">支持射门变形（土豆、西瓜、五角星、陨石）、横扫（仅拦截）、花圈、狼影、气场、旋风、火焰、闪电、冲击波。动作由技能触发类型决定。</small>
        <small v-else>射门可变形为物体，内置造型直接绘制，其他造型由 AI 组合图形。还支持横扫（仅拦截）、特写、罗花圈、气场、狼影、闪电、旋风、火焰、碰撞和冲击波。基础动作由技能类型决定。技能名、触发动作及描述会发给模型，改稿时还会发送当前分镜和结尾。</small>
        <div class="presets"><button type="button" v-for="p in ['罗花圈，七人鞠躬后回场','黑狼与气场','旋风蓄力，火焰射门','加蓝色闪电，更强']" :key="p" :disabled="busy" @click="input=p">{{p}}</button></div>
        <div v-if="direction" class="quote">{{direction}}</div>
        <textarea aria-label="动画描述" v-model="input" maxlength="800" :disabled="busy" rows="4" placeholder="例如：球员射门时，足球变成一个巨大的土豆射向球门方向。" @keydown.ctrl.enter.prevent="generate(true)" />
        <div class="actions">
          <button type="button" data-generate class="primary" :disabled="busy||!loaded||!input.trim()" @click="generate(true)">{{busy?'处理中…':'生成新动画'}}</button>
          <button v-if="plan" type="button" data-revise :disabled="busy||!loaded||mismatch||!input.trim()" @click="generate(false)">改当前动画</button>
          <button v-if="undo" data-undo type="button" :disabled="busy" @click="undoGeneration">撤销改稿</button>
        </div>
        <small>新动画不沿用旧分镜或结尾。要保留原稿细改，请点「改当前动画」。</small>
        <div v-if="error" role="alert">{{error}} <button v-if="!loaded" type="button" @click="load">重试</button></div>
        <small role="status" v-if="message">{{message}}</small>
      </template>
      <template v-if="!library">
      <div class="title"><b>版本记录</b><small>{{selected?`正在预览 V${selected}`:'草稿区'}}</small></div>
      <select v-if="book.history.length" aria-label="恢复历史版本" :value="selected" :disabled="busy" @change="changeVersion">
        <option disabled value="0">选择历史版本</option><option v-for="d in book.history" :key="d.number" :value="d.number">V{{d.number}} · {{d.operator}} · {{d.prompt.slice(0,22)}}</option>
      </select>
      <small v-else>尚未保存版本</small>
      <button type="button" v-if="book.published" :disabled="busy" @click="restore(book.published)">查看实战版本</button>
      <div v-if="editable" class="actions">
        <button type="button" data-save :disabled="busy||!plan||mismatch" @click="apply('save')">{{selected?'另存为新版本':'保存草稿'}}</button>
        <button type="button" data-publish :disabled="busy||!ready||!draft||mismatch||selected===book.published?.number" @click="apply('publish')">审核发布</button>
        <button type="button" v-if="book.published" data-withdraw :disabled="busy" @click="apply('withdraw')">撤回</button>
      </div>
      <small v-if="mismatch">技能名称或触发方式不一致，请先保存技能配置再生成。</small>
      </template>
      <div v-if="!editable&&error" role="alert">{{error}} <button v-if="!loaded" type="button" @click="load">重试</button></div>
      <small v-if="library&&mismatch">已更换触发动作，请重新生成或改回原动作。</small>
      <small v-if="library">在下方填写信息，分镜与技能一起保存，不会直接发布到实战。</small>
    </aside>
  </div>
</template>
<style scoped>
#skill-film-studio{display:grid;grid-template-columns:minmax(0,1fr) minmax(260px,30%);gap:18px;margin:14px 0;color:#dcf1e8;font:14px/1.45 system-ui}.viewer,aside{min-width:0}.screen{position:relative;aspect-ratio:16/9;overflow:hidden;border:1px solid #365449;border-radius:12px;background:#081b19}.screen iframe,.hint{width:100%;height:100%;border:none;position:absolute;inset:0}.hint{display:grid;align-content:center;justify-items:center;gap:10px;background:radial-gradient(ellipse at center,#193f36,#081b19);color:#a6c9bb}.hint strong{font-size:18px;color:#fff}.controls,.actions,.title,.presets,.strip{display:flex;align-items:center;gap:7px;flex-wrap:wrap}.controls{margin:12px 0}.controls input{flex:1;min-width:70px;accent-color:#a2ef88}.strip{align-items:stretch;display:grid;grid-template-columns:repeat(auto-fit,minmax(82px,1fr))}#skill-film-studio :is(button,select,textarea){font:inherit;color:inherit;border:1px solid #436358;border-radius:7px;padding:7px 10px;background:#18352f;max-width:100%;box-sizing:border-box}#skill-film-studio button:not(:disabled){cursor:pointer}#skill-film-studio button:disabled{opacity:.5}#skill-film-studio button:not(:disabled):hover,#skill-film-studio .active{background:#285346}#skill-film-studio .primary{background:#b4f082;color:#122918;font-weight:bold}#skill-film-studio .primary:hover:not(:disabled){background:#cdfba6}#skill-film-studio .strip button{display:grid;text-align:left;gap:5px;border-top-width:3px;overflow-wrap:anywhere}.strip .active{outline:1px solid #b4f082}.title{justify-content:space-between}.title b{font-size:16px}#skill-film-studio small{color:#abcbbe;font-size:12px}aside{display:flex;flex-direction:column;gap:10px;padding:14px;background:#132e28;border:1px solid #29493d;border-radius:12px}#skill-film-studio textarea::placeholder{color:#a3beb4}#skill-film-studio textarea{width:100%;resize:vertical}#skill-film-studio .presets button{font-size:12px;padding:4px 7px}.quote{border-left:2px solid #92cf70;padding-left:9px;max-height:84px;overflow:auto;overflow-wrap:anywhere}#skill-film-studio [role=alert]{color:#ffbdab}@media(max-width:900px){#skill-film-studio{grid-template-columns:1fr}}
.fine{min-width:0;margin:12px 0 0;padding:10px 12px;border:1px solid #365449;border-radius:10px;background:#112923}.fine legend{color:#c5f6ac;font-weight:600;padding:0 6px}.fields{display:grid;grid-template-columns:1.2fr 1.1fr 1fr 56px 2fr;gap:8px;margin:0 0 10px}.fine label{display:grid;min-width:0;gap:4px;font-size:12px;color:#abcbbe}#skill-film-studio .fine :is(input,select){width:100%;min-width:0;height:34px;color:#f3fff6;font-size:13px;box-sizing:border-box;border:1px solid #436358;background:#18352f;border-radius:6px;padding:4px 6px}.fine .actions{margin-bottom:6px}#skill-film-studio .fine .invalid{color:#ffbca0}#skill-film-studio .strip .chosen{box-shadow:inset 0 -3px #b4f082}@media(max-width:1100px){.fields{grid-template-columns:1.2fr 1.1fr 1fr 56px}.fields .caption{grid-column:1/-1}}@media(max-width:640px){.fields{grid-template-columns:1fr 1fr}}
.endings{margin:0 0 14px;padding:12px;border:1px solid #426654;border-radius:10px;background:#0d241f}.endings>.actions{margin-bottom:6px}.endings .fields{grid-template-columns:1.3fr 1fr 60px 2fr}#skill-film-studio .endings button[aria-pressed=true]{background:#b4f082;color:#122918;font-weight:600}#skill-film-studio .ai-note{color:#f8d79b}@media(max-width:640px){.endings .fields{grid-template-columns:1fr 1fr}}
</style>