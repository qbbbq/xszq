<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import { request } from '../api'
import { can } from '../access'

const props = defineProps<{ id:number; name:string; trigger:string }>()
const labels = { approach:'球场接近', focus:'镜头特写', wreath:'罗花圈', aura:'气场', wolf:'狼影', lightning:'闪电', wind:'旋风', fire:'火焰', impact:'碰撞', shockwave:'冲击波', return:'回到比赛' }
type Scene = {kind:keyof typeof labels; ms:number; power:number; color:string; text:string}
type Plan = {version:1; skill_id:number; name:string; trigger:string; scenes:Scene[]}
type Draft = {number:number; operator:string; created:number; prompt:string; plan:Plan}
type Book = {revision:number; history:Draft[]; published:Draft|null}
type Bridge = Window & {__skillStudio?:string; __skillStudioReady?:boolean; __skillStudioTime?:number}
const endpoint=`/skills/${props.id}/animation`
const editable=computed(()=>can('skills.edit'))
const book=shallowRef<Book>({revision:0,history:[],published:null})
const plan=shallowRef<Plan>(), selected=ref(0), ready=ref(false), loaded=ref(false), ai=ref(false)
const busy=ref(false), error=ref(''), message=ref(''), input=ref(''), direction=ref(''), local=ref(true)
const frame=ref<HTMLIFrameElement>(), current=ref(0), speed=ref(1), playing=ref(false), late=ref(false), reload=ref(0)
const duration=computed(()=>plan.value?.scenes.reduce((n,f)=>n+f.ms,0)??0)
const mismatch=computed(()=>!!plan.value && (plan.value.name!==props.name||plan.value.trigger!==props.trigger))
const draft=computed(()=>book.value.history.find(d=>d.number===selected.value))
const provider=ref('')
const undo=shallowRef<{plan:Plan; selected:number; direction:string; prompt:string; index?:number}>()
function undoGeneration(){
  const prev=undo.value
  if(!prev||busy.value)return
  plan.value=prev.plan;selected.value=prev.selected;direction.value=prev.direction
  if(!input.value)input.value=prev.prompt
  error.value='';message.value='已恢复上一次分镜。';undo.value=undefined
  if(prev.index!==undefined)jump(prev.index,true);else replay()
}
const abort=new AbortController()
let timer=0, seq=0, started=Date.now()
function transmit(at=current.value,run=playing.value){
  current.value=Math.round(at);playing.value=run
  if(!ready.value||!plan.value)return
  const w=frame.value?.contentWindow as Bridge|null
  if(w)w.__skillStudio=JSON.stringify({seq:++seq,plan:plan.value,playing:run,speed:speed.value,seek_ms:current.value})
}
function updateClock(){
  const w=frame.value?.contentWindow as Bridge|null
  try {
    if(!w?.__skillStudioReady){ready.value=false;late.value=Date.now()-started>30000;return}
    if(!ready.value){ready.value=true;late.value=false;transmit();return}
    if(playing.value&&typeof w.__skillStudioTime==='number'){
      current.value=w.__skillStudioTime
      if(current.value>=duration.value)playing.value=false
    }
  } catch {ready.value=false;late.value=true}
}
function retry(){ready.value=false;late.value=false;started=Date.now();reload.value++}
function replay(){focusIndex.value=0;editHint.value='';transmit(0,true)}
function canLeave(){return (!plan.value || !!selected.value || window.confirm('当前分镜尚未保存，确定放弃？'))}
defineExpose({canLeave})
function restore(d:Draft){if(canLeave())choose(d)}
function choose(d:Draft){
  undo.value=undefined;selected.value=d.number;direction.value=d.prompt;plan.value=d.plan;message.value='';error.value='';replay()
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
const effects=(Object.keys(labels) as Scene['kind'][]).filter(k=>k!=='approach'&&k!=='return')
const limitMs=computed(()=>Math.min(2500,10000-duration.value+(shot.value?.ms??0)))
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
  if(scenes.length<3||scenes.length>8||scenes.reduce((n,s)=>n+s.ms,0)>10000||scenes.some((s,i)=>
    !Number.isInteger(s.ms)||s.ms<300||s.ms>2500||!Number.isInteger(s.power)||s.power<1||s.power>5||
    !/^#[0-9a-fA-F]{6}$/.test(s.color)||Array.from(s.text).length>24||/\p{Cc}/u.test(s.text)||
    (i===0?s.kind!=='approach':i===scenes.length-1?s.kind!=='return':!effects.some(kind=>kind===s.kind))
  )){editHint.value='请检查分镜：每镜 300–2500 毫秒，总长最多 10 秒，台词最多 24 字且不能含控制字符。';return}
  undo.value={plan:before,selected:selected.value,direction:direction.value,prompt:'',index:focusIndex.value}
  plan.value={...before,scenes};selected.value=0;error.value='';message.value='分镜已精调，尚未保存。'
  jump(index,true)
}
function tune(key:keyof Scene,event:Event){
  const field=event.target as HTMLInputElement|HTMLSelectElement
  const i=focusIndex.value,scene=shot.value
  if(!scene||!plan.value)return
  const value=key==='power'||key==='ms'?Number(field.value):field.value
  if(value!==scene[key])revise(plan.value.scenes.map((s,j)=>i===j?{...s,[key]:value}:s),i)
  field.value=String(shot.value![key])
}
function arrange(op:'insert'|'remove'|'left'|'right'){
  const scenes=plan.value?.scenes.slice()
  if(!scenes||!shot.value)return
  const i=focusIndex.value
  if(op==='insert'){
    const j=Math.min(i+1,scenes.length-1)
    scenes.splice(j,0,{kind:'focus',power:3,color:shot.value.color,ms:Math.min(700,10000-duration.value),text:''})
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
  const initial=book.value.history[0]??book.value.published
  if(initial)choose(initial)
})}
function generate(fresh:boolean){
  if(!loaded.value||!editable.value||!input.value.trim())return
  return task(async()=>{
    const prompt=input.value.trim()
    const result=await request<Plan>(endpoint+'/generate','POST',{mode:local.value?'local':'ai',prompt,scenes:fresh?[]:plan.value?.scenes??[]},{signal:abort.signal})
    undo.value=plan.value?{plan:plan.value,selected:selected.value,direction:direction.value,prompt}:undefined
    plan.value=result;direction.value=prompt;selected.value=0;input.value='';replay()
    message.value=(local.value?'本地样例':'AI 分镜')+'已生成，尚未保存。'
  })
}
function apply(action:'save'|'publish'|'withdraw'){
  if(!loaded.value||!editable.value||busy.value)return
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
      <div class="strip" v-if="plan">
        <button v-for="(scene,i) in plan.scenes" type="button" :key="i" :class="{active:active(i),chosen:editable&&focusIndex===i}" :aria-pressed="focusIndex===i" :style="{borderTopColor:scene.color}" @click="jump(i)">
          <small>0{{ i+1 }} · {{scene.ms/1000}}s</small><b>{{labels[scene.kind]}}</b><small>强度 {{scene.power}}/5</small><span v-if="scene.text">{{scene.text}}</span>
        </button>
      </div>
      <fieldset v-if="plan && shot && editable && !mismatch" class="fine" :disabled="busy" data-fine>
        <legend>精调第 {{focusIndex+1}} 镜 · {{labels[shot.kind]}}</legend>
        <div class="fields">
          <label>画面<select aria-label="分镜画面" :disabled="!middle" :value="shot.kind" @change="tune('kind',$event)">
            <option v-if="!middle" :value="shot.kind">{{labels[shot.kind]}}</option>
            <option v-for="kind in effects" :key="kind" :value="kind">{{labels[kind]}}</option>
          </select></label>
          <label>时长（毫秒）<input aria-label="分镜时长" type="number" min="300" :max="limitMs" step="1" :value="shot.ms" @change="tune('ms',$event)"></label>
          <label>强度<select aria-label="分镜强度" :value="shot.power" @change="tune('power',$event)"><option v-for="n in 5" :key="n" :value="n">{{n}} / 5</option></select></label>
          <label>颜色<input aria-label="分镜颜色" type="color" :value="shot.color" @change="tune('color',$event)"></label>
          <label class="caption">台词 · 最多 24 字<input aria-label="分镜台词" :value="shot.text" placeholder="留空不显示台词" @change="tune('text',$event)"></label>
        </div>
        <div class="actions">
          <button type="button" data-insert :disabled="plan.scenes.length>=8||duration>9700" @click="arrange('insert')">{{focusIndex===plan.scenes.length-1?'回场前加镜':'后加一镜'}}</button>
          <button type="button" data-left :disabled="!middle||focusIndex<=1" @click="arrange('left')">前移</button>
          <button type="button" data-right :disabled="!middle||focusIndex>=plan.scenes.length-2" @click="arrange('right')">后移</button>
          <button type="button" data-remove :disabled="!middle||plan.scenes.length<=3" @click="arrange('remove')">删镜</button>
          <small>{{plan.scenes.length}} / 8 镜 · 还可加 {{10000-duration}} 毫秒</small>
        </div>
        <small class="invalid" role="alert" v-if="editHint">{{editHint}}</small>
        <small v-else>点上方分镜选择，修改后停在该镜中段。仅改草稿，不调用模型。</small>
      </fieldset>
    </div>
    <aside>
      <div class="title"><b>分镜导演</b><small>{{book.published?`实战 V${book.published.number}`:'未发布'}}</small></div>
      <template v-if="editable">
        <select aria-label="生成方式" v-model="local" :disabled="busy"><option :value="false" :disabled="!ai">AI 对话{{ai?(provider?' · '+provider:''):'（未配置）'}}</option><option :value="true">本地样例 · 不调用 AI</option></select>
        <small v-if="local">支持花圈、狼影、气场、旋风、火焰、闪电、冲击波。动作由技能触发类型决定。</small>
        <small v-else>发送技能名、触发动作、当前分镜及本次描述到已配置的模型。</small>
        <div class="presets"><button type="button" v-for="p in ['罗花圈，七人鞠躬后回场','黑狼与气场','旋风蓄力，火焰射门','加蓝色闪电，更强']" :key="p" :disabled="busy" @click="input=p">{{p}}</button></div>
        <div v-if="direction" class="quote">{{direction}}</div>
        <textarea aria-label="动画描述" v-model="input" maxlength="800" :disabled="busy" rows="4" placeholder="描述开场、动作和回场，也可以接着说想改什么…" @keydown.ctrl.enter.prevent="generate(!plan)" />
        <div class="actions"><button type="button" data-generate class="primary" :disabled="busy||!loaded||!input.trim()" @click="generate(!plan)">{{busy?'处理中…':plan?'继续修改':'生成动画'}}</button><button v-if="plan" type="button" :disabled="busy||!input.trim()" @click="generate(true)">重新创作</button><button v-if="undo" data-undo type="button" :disabled="busy" @click="undoGeneration">撤销改稿</button></div>
      </template>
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
      <div v-if="error" role="alert">{{error}} <button v-if="!loaded" type="button" @click="load">重试</button></div>
      <small role="status" v-if="message">{{message}}</small>
    </aside>
  </div>
</template>
<style scoped>
#skill-film-studio{display:grid;grid-template-columns:minmax(0,1fr) minmax(260px,30%);gap:18px;margin:14px 0;color:#dcf1e8;font:14px/1.45 system-ui}.viewer,aside{min-width:0}.screen{position:relative;aspect-ratio:16/9;overflow:hidden;border:1px solid #365449;border-radius:12px;background:#081b19}.screen iframe,.hint{width:100%;height:100%;border:none;position:absolute;inset:0}.hint{display:grid;align-content:center;justify-items:center;gap:10px;background:radial-gradient(ellipse at center,#193f36,#081b19);color:#a6c9bb}.hint strong{font-size:18px;color:#fff}.controls,.actions,.title,.presets,.strip{display:flex;align-items:center;gap:7px;flex-wrap:wrap}.controls{margin:12px 0}.controls input{flex:1;min-width:70px;accent-color:#a2ef88}.strip{align-items:stretch;display:grid;grid-template-columns:repeat(auto-fit,minmax(82px,1fr))}#skill-film-studio :is(button,select,textarea){font:inherit;color:inherit;border:1px solid #436358;border-radius:7px;padding:7px 10px;background:#18352f;max-width:100%;box-sizing:border-box}#skill-film-studio button:not(:disabled){cursor:pointer}#skill-film-studio button:disabled{opacity:.5}#skill-film-studio button:not(:disabled):hover,#skill-film-studio .active{background:#285346}#skill-film-studio .primary{background:#b4f082;color:#122918;font-weight:bold}#skill-film-studio .primary:hover:not(:disabled){background:#cdfba6}#skill-film-studio .strip button{display:grid;text-align:left;gap:5px;border-top-width:3px;overflow-wrap:anywhere}.strip .active{outline:1px solid #b4f082}.title{justify-content:space-between}.title b{font-size:16px}#skill-film-studio small{color:#abcbbe;font-size:12px}aside{display:flex;flex-direction:column;gap:10px;padding:14px;background:#132e28;border:1px solid #29493d;border-radius:12px}#skill-film-studio textarea::placeholder{color:#a3beb4}#skill-film-studio textarea{width:100%;resize:vertical}#skill-film-studio .presets button{font-size:12px;padding:4px 7px}.quote{border-left:2px solid #92cf70;padding-left:9px;max-height:84px;overflow:auto;overflow-wrap:anywhere}#skill-film-studio [role=alert]{color:#ffbdab}@media(max-width:900px){#skill-film-studio{grid-template-columns:1fr}}
.fine{min-width:0;margin:12px 0 0;padding:10px 12px;border:1px solid #365449;border-radius:10px;background:#112923}.fine legend{color:#c5f6ac;font-weight:600;padding:0 6px}.fields{display:grid;grid-template-columns:1.2fr 1.1fr 1fr 56px 2fr;gap:8px;margin:0 0 10px}.fine label{display:grid;min-width:0;gap:4px;font-size:12px;color:#abcbbe}#skill-film-studio .fine :is(input,select){width:100%;min-width:0;height:34px;color:#f3fff6;font-size:13px;box-sizing:border-box;border:1px solid #436358;background:#18352f;border-radius:6px;padding:4px 6px}.fine .actions{margin-bottom:6px}#skill-film-studio .fine .invalid{color:#ffbca0}#skill-film-studio .strip .chosen{box-shadow:inset 0 -3px #b4f082}@media(max-width:1100px){.fields{grid-template-columns:1.2fr 1.1fr 1fr 56px}.fields .caption{grid-column:1/-1}}@media(max-width:640px){.fields{grid-template-columns:1fr 1fr}}
</style>