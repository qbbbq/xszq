<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref, watch } from 'vue'
import { request } from '../api'
import SkillConflicts from '../components/SkillConflicts.vue'
import SkillStudio from '../components/SkillStudio.vue'
import SkillShowcase from '../components/SkillShowcase.vue'
import PlayRules, {emptyPlay} from '../components/PlayRules.vue'
import TransferRules from '../components/TransferRules.vue'
import { triggerNames, customSkillError, describeSkill, reductions, skillAttributes, statNames, type Effect, type SkillConfig, type SkillRow } from '../skills'

const rows=ref<SkillRow[]>([]), selected=ref<SkillRow>(), query=ref(''), onlyLive=ref(false)
const busy=ref(false), notice=ref(''), original=ref('')
const showBonus=ref(false), showTransfer=ref(false), showDamage=ref(false), showcase=ref(false)
const config=computed(()=>selected.value?.edit.config)
const editableProfile=computed(()=>selected.value?.builtin===false && !selected.value.locked)
const minimumMinutes=computed(()=>(selected.value?.min_cooldown ?? 2700)/60)
const form=ref<HTMLFormElement>()
const control=computed(()=>config.value?.control)
const protection=computed(()=>config.value?.protection)
function toggleAction(key:'control'|'protection'|'direct_save',event:Event){
  const c=config.value
  if(!c)return
  if(!(event.target as HTMLInputElement).checked)delete c[key]
  else if(key==='control')c.control={timing:'before',kind:'freeze',target:'opponent',chance:100,radius:0,count:1,seconds:5,stat:5,loss:0}
  else if(key==='protection')c.protection={injury:0,down:0,exit:0,seconds:0}
  else c.direct_save=0
}
function changeTarget(){
  const d=control.value
  if(!d)return
  d.radius=d.target==='area'?180:0
  d.count=1
}
const description=computed(()=>config.value?describeSkill(config.value):'')
const showcaseName=computed(()=>selected.value?.edit.skill||selected.value?.skill||'')
const transfer=computed(()=>config.value?.transfer?.seconds!==undefined && config.value.transfer.seconds>0 ? config.value.transfer : undefined)
type BonusKey='direct'|'aim'|'goal'|'save'
const bonusFields=computed<BonusKey[]>(()=>{
  const trigger=config.value?.trigger
  if(trigger==='intercept')return ['direct']
  if(trigger==='shot')return ['aim','goal']
  if(trigger==='save')return ['save']
  return []
})
const bonusLabels:Record<BonusKey,string>={direct:'直接断球率 %',aim:'射正加成（百分点）',goal:'进球加成（百分点）',save:'扑救加成（百分点）'}
watch(()=>config.value?.play?.mode,mode=>{
  const c=config.value
  if(c&&mode)Object.assign(c.contact,{target:'opponent',count:1,exclude_keeper:false})
})
const rebound=computed(()=>selected.value && [1000249,1000512].includes(selected.value.id) ? config.value?.rebound : undefined)
const actions={shot:'射门',intercept:'拦截',pass:'传球',dribble:'突破',save:'扑救',mark:'无球盯防'}
function syncFlags(c:SkillConfig|undefined){
  if(!c)return
  showBonus.value=!!(c.direct||c.aim||c.goal||c.save)
  showTransfer.value=!!(c.transfer&&c.transfer.seconds>0)
  showDamage.value=!!(c.contact?.allow_miss||c.yellow||c.red||c.contact?.injury||c.contact?.injury_roll_seconds||c.contact?.exit||c.contact?.down||(!editableProfile.value&&c.contact?.chance!==undefined&&c.contact.chance!==10000))
}
function toggleBonus(){
  const c=config.value
  if(!c||showBonus.value)return
  c.direct=c.aim=c.goal=c.save=0
}
function toggleTransfer(){
  const c=config.value
  if(!c)return
  if(showTransfer.value){
    if(!c.transfer||!c.transfer.seconds)c.transfer={stat:0,percent:5,seconds:300,ratio:100,from:'team',to:'team',from_keeper:true,to_keeper:true,weighted:false,stack:true,resist:false}
  }else delete c.transfer
}
function toggleDamage(){
  const c=config.value
  if(!c||showDamage.value)return
  if(!editableProfile.value)c.contact.chance=10000
  delete c.contact.exclusive
  clearMiss()
  Object.assign(c.contact,{injury:0,injury_roll_seconds:0,exit:0,down:0,loss:0,count:1,duration:180,exclude_keeper:false,target:c.play?.mode?'opponent':'random'})
  c.yellow=0;c.red=0
}
function useSweepOdds(){
  const c=config.value
  if(!c||busy.value||!can('skills.edit')||c.trigger!=='intercept')return
  showDamage.value=true
  Object.assign(c.contact,{exclusive:true,allow_miss:true,target:'opponent',count:1,exclude_keeper:false,down:4000,injury:2000,exit:0,duration:4,injury_roll_seconds:3,loss:5})
  notice.value='横扫示例：持球人受伤翻滚 20%、直接倒地 40%、无伤 40%。请按需调整，技能名和发动概率未改，尚未保存。'
}
function clearMiss(){
  if(config.value)delete config.value.contact.allow_miss
}
function useWreathOdds(){
  const c=config.value
  if(!c || busy.value || !can('skills.edit') || c.trigger==='mark')return
  clearMiss()
  Object.assign(c.contact,{exclusive:true,down:5000,injury:3000,exit:2000})
  if(c.trigger==='intercept')Object.assign(c.contact,{target:'opponent',count:1})
  notice.value='已填入倒地 50%、受伤 30%、伤退 20%，尚未保存。请核对受伤降幅、翻滚和倒地时长。'
}
function changeTrigger(){
  const c=config.value
  if(!c)return
  if(c.contact.allow_miss){clearMiss();delete c.contact.exclusive}
  c.play=emptyPlay()
  if(c.trigger!=='intercept')c.direct=0
  if(c.trigger!=='shot')c.aim=c.goal=0
  if(c.trigger!=='save'){c.save=0;delete c.direct_save}
  if(c.trigger!=='dribble'){delete c.control;delete c.protection}
  if(c.trigger==='pass'){
    if(c.contact.target==='opponent')c.contact.target='random'
  }
  if(c.trigger==='mark'){
    delete c.contact.exclusive
    Object.assign(c.play,{mode:'offball',radius:300})
    Object.assign(c.contact,{target:'opponent',count:1,down:0,exit:0,injury:0,injury_roll_seconds:0})
    if(!editableProfile.value)c.effects=[{scope:'opponent',kind:'stat',stat:0,percent:-10,seconds:120,exclude_keeper:false}]
  }
  if(!bonusFields.value.length)showBonus.value=false
}
function boost(){
  const c=config.value
  if(!c)return
  c.effects=c.effects.filter(e=>!(e.scope==='allies'&&e.kind==='stat'&&[0,2].includes(e.stat)))
  for(const stat of [0,2])c.effects.push({scope:'allies',kind:'stat',stat,percent:stat===0?15:20,seconds:600,exclude_keeper:false})
}
function changeStat(e:Effect,event:Event){
  const value=(event.target as HTMLSelectElement).value
  const index=skillAttributes.findIndex(([key])=>key===value)
  e.kind=index<0?'stat':'attribute'
  e.stat=index<0?Number(value):index
}
const risks={down:'倒地',injury:'受伤',exit:'直接伤退'} as const
const cards={yellow:'黄牌',red:'直接红牌'} as const
const matches=computed(()=>rows.value.filter(r=>(!onlyLive.value||r.enabled)&&`${r.name} ${r.skill} ${r.id}`.toLowerCase().includes(query.value.trim().toLowerCase())))
type Studio=InstanceType<typeof SkillStudio>
type Blueprint={id:number;edit:SkillRow['edit'];plan?:Studio['plan'];prompt?:string}
const library=ref(false), items=ref<Blueprint[]>([]),current=ref<Blueprint>(),studio=ref<Studio>()
const loadingLibrary=ref(false),autoTrigger=ref(false),studioKey=ref(0),libraryError=ref('')
const filtered=computed(()=>items.value.filter(b=>`${b.edit.skill} ${b.edit.skill_description} ${triggerNames[b.edit.config.trigger]}`.toLowerCase().includes(query.value.trim().toLowerCase())))
function blank():Blueprint{
  return {id:0,edit:{revision:0,reset:false,binding:'',enabled:false,skill:'',skill_level:1,skill_description:'',config:{
    trigger:'shot',cooldown:3000,direct:0,aim:0,goal:0,save:0,yellow:0,red:0,
    contact:{chance:10000,target:'opponent',count:1,exclude_keeper:false,injury:0,exit:0,down:0,loss:0,duration:180},
    effects:[],rebound:{chance:0,cooldown:0,miss:false,save:false,block:false}
  }}}
}
let listing=0
async function loadLibrary(){
  const seq=++listing
  loadingLibrary.value=true;libraryError.value=''
  try{const list=await request<Blueprint[]>('/skill-library');if(seq===listing)items.value=list}
  catch(e){if(seq===listing)libraryError.value=(e as Error).message}
  finally{if(seq===listing)loadingLibrary.value=false}
}
function switchPage(isLibrary:boolean,create=false){
  if(!confirmLeave())return
  showConflicts.value=false;showcase.value=false;notice.value='';query.value='';selected.value=undefined;current.value=undefined
  library.value=isLibrary
  if(isLibrary){void loadLibrary();if(create)openDraft(blank(),true)}
}
function openDraft(b:Blueprint, checked=false){
  if(!checked&&!confirmLeave())return
  notice.value='';current.value=b;autoTrigger.value=!b.id;studioKey.value++
  const row=cloneRow({id:b.id,edit:b.edit,skill:b.edit.skill,name:'技能库',source:'',builtin:false,enabled:false,custom:true})
  original.value=JSON.stringify(row);selected.value=row;syncFlags(row.edit.config)
}
function generated(trigger:string){
  if(!config.value||trigger===config.value.trigger)return
  config.value.trigger=trigger;changeTrigger()
}
async function saveDraft(row:SkillRow){
  const editor=studio.value
  if(!editor||editor.busy||!current.value)return
  // A failed studio status request must never erase a stored animation.
  const plan=editor.plan??current.value.plan
  if(plan&&plan.trigger!==row.edit.config.trigger){notice.value='动画和触发动作不同。请按新动作重新生成，或改回原触发动作。';return}
  busy.value=true;notice.value=''
  try{
    const saved=await request<Blueprint>('/skill-library','POST',{id:row.id,edit:row.edit,...(plan?{plan,prompt:editor.plan?editor.direction:current.value.prompt}:{} )})
    current.value=saved;autoTrigger.value=false
    selected.value=cloneRow({...row,id:saved.id,skill:saved.edit.skill,edit:saved.edit})
    original.value=JSON.stringify(selected.value)
    editor.acceptSaved(saved.plan)
    query.value='';items.value=[saved,...items.value.filter(x=>x.id!==saved.id)]
    notice.value=`「${saved.edit.skill}」已保存到技能库。可在球员信息中选择；不会自动启用，也不改动已绑定球员。`
    if(loadingLibrary.value)void loadLibrary()
  }catch(e){notice.value=(e as Error).message}
  finally{busy.value=false}
}
const conflicts=ref<InstanceType<typeof SkillConflicts>>()
const showConflicts=ref(false)
function confirmLeave(){
  if(conflicts.value)return conflicts.value.confirmLeave()
  if(busy.value||studio.value?.busy)return false
  const changed=!!selected.value&&JSON.stringify(selected.value)!==original.value
  return (!changed&&!studio.value?.dirty)||window.confirm('放弃未保存的技能调整？')
}
function toggleRules(){
  if(!confirmLeave())return
  selected.value=undefined;library.value=false;current.value=undefined;query.value=''
  showConflicts.value=!showConflicts.value
}
defineExpose({confirmLeave})
function cloneRow(row:SkillRow):SkillRow{
  const copy:SkillRow=JSON.parse(JSON.stringify(row))
  copy.edit.skill=copy.edit.skill||copy.skill
  return copy
}
function choose(row:SkillRow){
  if(!confirmLeave())return
  notice.value='';showcase.value=false
  const copy=cloneRow(row)
  original.value=JSON.stringify(copy);selected.value=JSON.parse(original.value)
  syncFlags(selected.value?.edit.config)
}
async function load(){
  rows.value=(await request<SkillRow[]>('/skills')).sort((a,b)=>Number(b.enabled)-Number(a.enabled)||a.id-b.id)
}
onMounted(()=>load().catch(e=>notice.value=e.message))
function bp(event:Event){return Math.round((event.target as HTMLInputElement).valueAsNumber*100)}
function checkFields(){
  if(!form.value)return false
  const fields=Array.from(form.value.querySelectorAll<HTMLInputElement>('input:invalid,textarea:invalid,select:invalid'))
  if(!fields.length)return true
  notice.value=fields.map(field=>{
    const section=field.closest('fieldset')?.querySelector('legend')?.textContent?.split(' · ')[0]
    const name=field.getAttribute('aria-label')||field.closest('label')?.firstChild?.textContent?.trim()||'输入项'
    const reason=field.validity.badInput?'请输入数字':field.validity.valueMissing?'未填写':
      field.validity.stepMismatch?'请输入'+(field.step==='0.01'?'最多两位小数':'整数'):`须为 ${field.min}～${field.max}`
    return `${section?section+' · ':''}${name}：${reason}`
  }).join('；')
  fields[0].focus()
  fields[0].scrollIntoView?.({block:'center'})
  return false
}
async function submit(mode:'save'|'reset'|'trial'|'toggle'){
  if (mode !== 'trial' && !can('skills.edit')) return
  const row=selected.value
  if(!row||row.locked||busy.value)return
  if(mode!=='reset'){
    if(!checkFields())return
    if(!row.edit.skill?.trim()){notice.value='请填写技能名称，不能全是空格。';return}
    const {trigger,effects,contact,transfer:drain,play,yellow,red}=row.edit.config
    if(contact.allow_miss&&(!contact.exclusive||trigger!=='intercept'||contact.target!=='opponent'||contact.count!==1||contact.exit!==0||contact.down+contact.injury>10000)){notice.value='横扫只对单名持球人结算，伤退须为 0，倒地与受伤合计不能超过 100%。';return}
    if(contact.exclusive && !contact.allow_miss && contact.injury+contact.exit+contact.down!==10000){notice.value='三选一模式下，倒地、受伤和伤退的概率之和必须为 100%。';return}
    if(contact.injury+contact.exit>10000){notice.value='受伤和直接伤退概率之和不能超过 100%。';return}
    if(yellow+red>10000){notice.value='黄牌和直接红牌概率之和不能超过 100%。';return}
    if(contact.target==='keeper'&&contact.exclude_keeper){notice.value='伤害目标为对方门将时，请取消勾选“排除门将”。';return}
    if(drain?.from==='opponent'&&trigger==='dribble'&&play?.mode!=='duel'){
      notice.value='属性掠夺：对方范围选了对位球员，请将接触对象改为贴身防守者，或更改掠夺范围。';return
    }
    if(trigger==='pass'&&effects.some(e=>e.scope==='opponent')){
      notice.value=`效果 ${effects.findIndex(e=>e.scope==='opponent')+1}：传球没有对位球员，请更改效果范围。`;return
    }
    if(trigger==='mark'&&!effects.length){notice.value='盯防需要添加效果。';return}
    if(effects.some(e=>e.kind==='attribute'&&e.percent===0)){
      notice.value=`效果 ${effects.findIndex(e=>e.kind==='attribute'&&e.percent===0)+1}：单项属性变化不能为 0。`;return
    }
    if(editableProfile.value){
      const live=mode==='trial'||(mode==='toggle'?!row.enabled:row.enabled)
      const error=customSkillError(row.edit.config,live)
      if(error){notice.value=error;return}
    }
  }
  if(library.value){if(mode==='save')await saveDraft(row);return}
  if(mode==='reset'&&!window.confirm(editableProfile.value?'清除配置并恢复原始技能资料？新比赛将不再启用此技能。':'恢复此版本的默认实战参数？'))return
  if(mode==='toggle'&&!window.confirm(`保存当前配置并${row.enabled?'停用':'启用'}「${row.edit.skill}」？仅影响新比赛。`))return
  if(mode==='save'&&row.enabled&&!rebound.value&&(editableProfile.value||transfer.value||row.edit.config.play&&['pass','intercept','mark','dribble'].includes(row.edit.config.trigger))&&!window.confirm(`保存${showcaseName.value}的发动条件与技能效果？仅影响新开赛的比赛。`))return
  if(mode==='save'&&rebound.value&&!window.confirm(`保存${showcaseName.value}的技能配置？补射概率 ${rebound.value.chance/100}%，独立冷却 ${rebound.value.cooldown/60} 分钟。仅影响新比赛。`))return
  busy.value=true;notice.value=''
  const path=`/skills/${row.id}`
  try{
    if(mode==='trial'){
      const x=await request<Record<string,number>>(path+'/trial','POST',row.edit)
      notice.value=`${x.games} 场固定阵容试用：发动 ${x.casts} 次，试用队进球 ${x.goals}，伤退 ${x.exit}，黄牌 ${x.yellow}，罚下 ${x.red}。未保存。`
      if(rebound.value)notice.value+=` 独立补射 ${x.rebounds??0} 次。`
      if(transfer.value)notice.value+=` 每场按 90 分钟折算：对方平均扣减 ${((x.loss_seconds??0)/5400/x.games).toFixed(2)} 点，本方平均获得 ${((x.gain_seconds??0)/5400/x.games).toFixed(2)} 点。`
    }else{
      const edit=mode==='reset'?JSON.parse(original.value).edit:{...row.edit}
      if(mode==='toggle')edit.enabled=!row.enabled
      await request(path,'PUT',{...edit,reset:mode==='reset'})
      await load()
      const saved=rows.value.find(r=>r.id===row.id)
      if(saved){
        const copy=cloneRow(saved)
        original.value=JSON.stringify(copy);selected.value=JSON.parse(original.value);syncFlags(selected.value?.edit.config)
      }
      notice.value=saved?.enabled?'已更新，仅新开赛的比赛生效。':mode==='reset'?'已恢复仅资料。':'草稿已保存，未启用实战。'
    }
  }catch(e){notice.value=(e as Error).message}
  finally{busy.value=false}
}
</script>
<template>
  <main class="skills">
    <header>
      <h1>技能管理</h1>
      <button type="button" data-create-skill v-if="can('skills.edit')" @click="switchPage(true,true)">＋ 新建技能</button>
      <button type="button" data-library :aria-pressed="library&&!showConflicts" @click="switchPage(true)">技能库</button>
      <button type="button" data-players :aria-pressed="!library&&!showConflicts" @click="switchPage(false)">球员技能</button>
      <button data-conflicts @click="toggleRules">{{showConflicts?'返回球员技能':'冲突规则'}}</button>
    </header>
    <SkillConflicts v-if="showConflicts" ref="conflicts" />
    <template v-else>
    <div v-if="library" class="toolbar"><input v-model="query" type="search" placeholder="搜索名称、动作或描述" aria-label="搜索技能库"/>共 {{filtered.length}} 个技能 · 选用时复制为独立草稿</div>
    <div v-else class="toolbar"><input v-model="query" type="search" placeholder="搜索球员、技能或版本号" aria-label="搜索技能"/><label><input v-model="onlyLive" type="checkbox"/>仅看已接入</label>共 {{ matches.length }} 个版本</div>
    <div class="layout" :class="{library}">
      <section v-if="library" class="list" aria-label="技能库">
        <p v-if="loadingLibrary">载入技能库…</p>
        <p v-else-if="libraryError">{{libraryError}} <button @click="loadLibrary">重试</button></p>
        <p v-else-if="!filtered.length">暂无匹配的技能</p>
        <button v-for="b in filtered" :key="b.id" type="button" data-draft :class="{current:current?.id===b.id}" @click="openDraft(b)">
          <b>{{b.edit.skill}}</b><small>{{triggerNames[b.edit.config.trigger]}} · +{{b.edit.skill_level}} · {{b.plan?'有动画':'待补动画'}}</small>
        </button>
      </section>
      <section v-else class="list" aria-label="技能清单">
        <button v-for="r in matches" :key="r.id" data-edit :class="{current:selected?.id===r.id}" @click="choose(r)">
          <b>{{ r.skill }}</b> · {{ r.name }}<small>#{{ r.id }}　{{ r.locked?'只读':!r.enabled?r.custom?'草稿':'仅资料':r.custom?'实战已启用':'实战默认' }}</small>
        </button>
        <p v-if="!matches.length">暂无匹配的技能</p>
      </section>
      <section class="detail">
        <p v-if="notice" role="status">{{ notice }}</p>
        <template v-if="selected && config">
          <template v-if="library && current">
            <h2>{{current.id?current.edit.skill:'新建技能'}}</h2>
            <p>① 输入描述，生成并预览动画。② 在下方填写技能信息。也可以先保存资料，稍后补动画。</p>
            <div class="draft-studio" :inert="busy">
              <SkillStudio :key="studioKey" ref="studio" library :id="current.id" :initial="current.plan" :initial-prompt="current.prompt" :auto-trigger="autoTrigger" :name="selected.edit.skill" :trigger="config.trigger" @trigger="generated"/>
            </div>
          </template>
          <template v-else>
            <h2>{{ selected.edit.skill || selected.skill }} · {{ selected.name }} <small>#{{ selected.id }}</small></h2>
            <p>图鉴原文：{{ selected.source }}</p>
          </template>
          <p v-if="selected.locked">版本绑定不匹配，仅展示资料，未启用实战。</p>
          <form v-else ref="form" novalidate @input="notice=''" @submit.prevent="submit('save')">
            <p v-if="editableProfile&&!library">{{selected.enabled?'实战已启用，停用后保留配置。':'未启用实战。保存草稿会更新展示资料，不会自动加成。'}}</p>
            <fieldset :disabled="busy || !can('skills.edit')"><legend>{{library?'技能信息':'版本技能'}}</legend>
              <label>技能名称<input data-skill-name :readonly="library&&!!current?.id" v-model.trim="selected.edit.skill" maxlength="64" required/></label>
              <template v-if="editableProfile">
                <label>同版本卡门槛 +<input data-skill-level v-model.number="selected.edit.skill_level" type="number" min="1" max="9" required/></label>
                <label>技能描述<textarea data-skill-description v-model="selected.edit.skill_description" rows="3" cols="36"/></label>
              </template>
            </fieldset>
            <p data-description><b>当前实战描述：</b>{{ description }}</p>
            <fieldset :disabled="busy || !can('skills.edit')"><legend>实战参数 · 减免后最低 {{ minimumMinutes }} 分钟</legend>
              <label>触发动作<select data-trigger v-model="config.trigger" :disabled="!!rebound||!!transfer||!!studio?.busy" @change="autoTrigger=false;changeTrigger()"><option v-for="(name,k) in actions" :key="k" :value="k">{{ name }}</option></select></label>
              <label>冷却（分钟）<input data-cd type="number" :min="minimumMinutes" max="90" required :value="config.cooldown/60" @input="config.cooldown=($event.target as HTMLInputElement).valueAsNumber*60"/></label>
              <label v-if="editableProfile">发动概率 %<input data-chance type="number" min="0" max="100" step="0.01" required :value="config.contact.chance/100" @input="config.contact.chance=bp($event)"/></label>
              <template v-if="bonusFields.length">
                <label><input data-bonus-toggle type="checkbox" v-model="showBonus" @change="toggleBonus"/>启用实战参数加成</label>
                <template v-if="showBonus">
                  <label v-for="k in bonusFields" :key="k">{{ bonusLabels[k] }}<input :data-bonus="k" v-model.number="config[k]" type="number" required :min="k==='save'?-100:0" max="100"/></label>
                </template>
              </template>
            </fieldset>
            <fieldset v-if="config.trigger==='save'" :disabled="busy || !can('skills.edit')"><legend>直接扑救</legend>
              <label><input data-direct-save-toggle type="checkbox" :checked="config.direct_save!==undefined" @change="toggleAction('direct_save',$event)"/>启用直接扑救</label>
              <label v-if="config.direct_save!==undefined">成功率 %<input data-direct-save v-model.number="config.direct_save" type="number" min="0" max="100" required/></label>
              <small>技能发动后先判定直接扑救，未命中时保留原扑救加成。</small>
            </fieldset>
            <template v-if="config.trigger==='dribble'">
              <fieldset :disabled="busy || !can('skills.edit')"><legend>突破控制</legend>
                <label><input data-control-toggle type="checkbox" :checked="!!control" @change="toggleAction('control',$event)"/>启用控制</label>
                <template v-if="control">
                  <label>时机<select data-control-timing v-model="control.timing"><option value="before">发动时</option><option value="after">突破成功后</option></select></label>
                  <label>状态<select data-control-kind v-model="control.kind"><option value="freeze">静止</option><option value="confuse">困惑</option></select></label>
                  <label>控制概率 %<input data-control-chance v-model.number="control.chance" type="number" min="0" max="100" required/></label>
                  <label>目标<select data-control-target v-model="control.target" @change="changeTarget"><option value="opponent">对位球员</option><option value="area">范围内对手（由近到远）</option></select></label>
                  <template v-if="control.target==='area'">
                    <label>半径（厘米）<input data-control-radius v-model.number="control.radius" type="number" min="1" max="1200" required/></label>
                    <label>人数上限<input data-control-count v-model.number="control.count" type="number" min="1" max="7" required/></label>
                  </template>
                  <label>持续秒数<input data-control-seconds v-model.number="control.seconds" type="number" min="1" max="5400" required/></label>
                  <label>降低属性<select data-control-stat v-model.number="control.stat"><option v-for="(name,i) in statNames" :key="name" :value="i">{{ name }}</option></select></label>
                  <label>降幅 %<input data-control-loss v-model.number="control.loss" type="number" min="0" max="100" required/></label>
                  <small>降幅为 0 时仍会使目标原地停留，无法拦截。</small>
                </template>
              </fieldset>
              <fieldset :disabled="busy || !can('skills.edit')"><legend>突破防护</legend>
                <label><input data-protection-toggle type="checkbox" :checked="!!protection" @change="toggleAction('protection',$event)"/>启用防护</label>
                <template v-if="protection">
                  <label>持续秒数（0 仅本次对抗）<input data-protection-seconds v-model.number="protection.seconds" type="number" min="0" max="5400" required/></label>
                  <label v-for="(name,k) in reductions" :key="k">{{ name }}减免（百分点）<input v-bind="{['data-protection-'+k]:''}" v-model.number="protection[k]" type="number" min="0" max="100" required/></label>
                  <small>发动时立即生效。各项概率最低减至 0，不减免红黄牌导致的离场。</small>
                </template>
              </fieldset>
            </template>
            <PlayRules v-if="config.play" v-model="config.play" :trigger="config.trigger" :disabled="busy || !can('skills.edit')" @boost="boost" />
            <label class="toggle"><input data-transfer-toggle type="checkbox" :disabled="busy || !can('skills.edit')" v-model="showTransfer" @change="toggleTransfer"/>启用属性掠夺</label>
            <TransferRules v-if="showTransfer && config.transfer && transfer" v-model="config.transfer" :trigger="config.trigger" :disabled="busy || !can('skills.edit')" />
            <fieldset v-if="rebound" :disabled="busy || !can('skills.edit')"><legend>补射 · 与首脚射门独立冷却</legend>
              <label>补射概率 %<input data-rebound-rate type="number" min="0" max="100" step="0.01" required :value="rebound.chance/100" @input="rebound.chance=bp($event)"/></label>
              <label>独立冷却（分钟）<input data-rebound-cd type="number" min="45" max="90" required :value="rebound.cooldown/60" @input="rebound.cooldown=($event.target as HTMLInputElement).valueAsNumber*60"/></label>
              <label><input type="checkbox" v-model="rebound.miss"/>本队射偏</label>
              <label><input type="checkbox" v-model="rebound.save"/>门将扑出</label>
              <label><input data-rebound-block type="checkbox" v-model="rebound.block"/>后卫封堵</label>
              <small>{{!rebound.chance||!(rebound.miss||rebound.save||rebound.block)?'补射已关闭。':'每次进攻最多补射一次。'}}领域挡球、越位和倒流不触发补射。</small>
            </fieldset>
            <fieldset :disabled="busy || !can('skills.edit')"><legend>概率与伤害 · {{config.contact.allow_miss?'横扫 · 保留无伤概率':config.contact.exclusive?'结果三选一':'受伤和伤退互斥'}}</legend>
              <label><input data-damage-toggle type="checkbox" v-model="showDamage" @change="toggleDamage"/>{{editableProfile?'启用伤害与判罚':'启用概率与伤害'}}</label>
              <button type="button" v-if="config.trigger==='intercept'" data-sweep-odds @click="useSweepOdds">横扫示例 · 受伤 20% / 倒地 40% / 无伤 40%</button>
              <template v-if="showDamage">
                <label v-if="!editableProfile">发动 %<input data-chance type="number" min="0" max="100" step="0.01" required :value="config.contact.chance/100" @input="config.contact.chance=bp($event)"/></label>
                <template v-if="config.trigger!=='mark'">
                  <label><input type="checkbox" data-exclusive v-model="config.contact.exclusive" @change="clearMiss">{{config.contact.allow_miss?'倒地、受伤、无伤三选一':'倒地、受伤、伤退三选一'}}</label>
                  <button type="button" data-wreath-odds @click="useWreathOdds">罗花圈比例 · 50 / 30 / 20%</button>
                  <small v-if="config.contact.allow_miss" data-sweep-miss>只对持球人抽一次。无伤 {{ (10000-config.contact.down-config.contact.injury)/100 }}%，抵抗或防护可额外免伤。其他球员只后仰，不受伤。取消勾选可退出横扫模式。</small>
                  <small v-else-if="config.contact.exclusive">合计 {{ (config.contact.down+config.contact.injury+config.contact.exit)/100 }}% / 100%。每名命中目标只抽一次，抵抗或防护后可能无效果。拦截模板针对对位球员。</small>
                  <small v-else>沿用原规则：受伤和伤退互斥，倒地可与受伤叠加。</small>
                </template>
                <label v-for="(name,k) in risks" :key="k">{{ name }} %<input type="number" min="0" max="100" step="0.01" required :disabled="!!config.contact.allow_miss&&k==='exit'" :value="config.contact[k]/100" @input="config.contact[k]=bp($event)"/></label>
                <label>伤害目标<select v-model="config.contact.target" :disabled="!!config.play?.mode||!!config.contact.allow_miss"><option value="keeper">对方门将</option><option value="opponent" :disabled="config.trigger==='pass'">对位球员</option><option value="random">随机对手</option></select></label>
                <label>人数<input v-model.number="config.contact.count" :disabled="!!config.contact.allow_miss" type="number" min="1" :max="config.contact.target==='random'?(config.contact.exclude_keeper?6:7):1" required/></label>
                <label>倒地秒数<input v-model.number="config.contact.duration" type="number" min="1" max="5400" required/></label>
                <label>受伤降幅 %<input v-model.number="config.contact.loss" type="number" :min="config.contact.injury>0?1:0" max="100" required/></label>
                <small v-if="config.contact.injury>0">已设置受伤概率，受伤降幅须为 1～100%。</small>
                <label>受伤翻滚时长（秒）<input data-injury-roll-seconds type="number" min="0" max="5400" step="1" required :value="config.contact.injury_roll_seconds ?? 0" @input="config.contact.injury_roll_seconds=($event.target as HTMLInputElement).valueAsNumber"/></label>
                <small>0 表示受伤不额外限制跑动，1～5400 秒为受伤后无法跑动的时长。翻滚属受伤表现，不再抽取另一种动画。</small>
                <label><input v-model="config.contact.exclude_keeper" type="checkbox"/>排除门将</label>
              </template>
            </fieldset>
            <fieldset v-if="showDamage" :disabled="busy || !can('skills.edit')"><legend>实际造成伤害后判罚</legend>
              <label v-for="(name,k) in cards" :key="k">{{ name }} %<input type="number" min="0" max="100" step="0.01" required :value="config[k]/100" @input="config[k]=bp($event)"/></label>
            </fieldset>
            <p v-if="editableProfile"><small>同一目标的同类同项效果不能重叠。本队包含自身，对方全队包含对位球员。0% 发动率仅可保存草稿。</small></p>
            <fieldset v-for="(e,i) in config.effects" :key="i" :disabled="busy || !can('skills.edit')"><legend>效果 {{ i+1 }}</legend>
              <label>范围<select v-model="e.scope"><option v-for="(n,k) in {self:'自身',allies:'本队',enemies:'对方全队',opponent:'对位球员'}" :key="k" :value="k" :disabled="k==='opponent'&&config.trigger==='pass'">{{ n }}</option></select></label>
              <label>类型<select :value="e.kind==='attribute'?'stat':e.kind" @change="e.kind=($event.target as HTMLSelectElement).value;e.stat=0;e.percent=e.kind==='stat'?5:e.kind==='shot_chance'?-5:0"><option v-for="(n,k) in {stat:'属性',shot_chance:'射门机会',stun:'眩晕',freeze:'静止',confuse:'困惑'}" :key="k" :value="k">{{ n }}</option></select></label>
              <label v-if="e.kind==='stat'||e.kind==='attribute'">属性<select data-effect-stat :value="e.kind==='attribute'?skillAttributes[e.stat]?.[0]:e.stat" @change="changeStat(e,$event)">
                <optgroup label="综合属性"><option v-for="(n,j) in statNames" :key="n" :value="j">{{ n }}</option></optgroup>
                <optgroup label="单项属性"><option v-for="[key,name] in skillAttributes" :key="key" :value="key">{{ name }}</option></optgroup>
              </select></label>
              <label v-if="['stat','attribute','shot_chance'].includes(e.kind)">变化 %<input v-model.number="e.percent" type="number" min="-100" :max="e.kind==='shot_chance'?-1:100" required/></label>
              <label>持续秒数<input v-model.number="e.seconds" type="number" min="1" max="5400" required/></label>
              <label><input v-model="e.exclude_keeper" type="checkbox"/>排除门将</label>
              <button type="button" @click="config.effects.splice(i,1)">移除效果</button>
            </fieldset>
            <button type="button" :disabled="busy||config.effects.length>=20" v-if="can('skills.edit')" @click="config.effects.push({scope:'self',kind:'stat',stat:0,percent:5,seconds:300,exclude_keeper:false})">＋ 添加效果</button>
            <div v-if="library" class="toolbar">
              <button type="submit" data-save-skill v-if="can('skills.edit')" :disabled="busy||studio?.busy">保存到技能库</button>
              <small>保存为草稿。绑定球员后，在「球员技能」启用规则并审核动画。</small>
            </div>
            <div v-else class="toolbar">
              <button v-if="can('skills.edit')" type="submit" :disabled="busy">{{selected.enabled?'保存配置':'保存草稿'}}</button>
              <button type="button" :disabled="busy" @click="submit('trial')">试用 100 场</button>
              <button v-if="editableProfile && can('skills.edit')" type="button" :disabled="busy" @click="submit('toggle')">{{selected.enabled?'停用实战':'启用实战'}}</button>
              <button type="button" :disabled="busy" data-showcase @click="showcase=true">技能展示动画</button>
              <button type="button" :disabled="busy" v-if="can('skills.edit')" @click="submit('reset')">{{editableProfile?'恢复仅资料':'恢复默认'}}</button>
            </div>
            <SkillShowcase v-if="showcase" :skill-id="selected.id" :name="showcaseName" :config="config" :description="description" @close="showcase=false" />
          </form>
        </template>
        <p v-else>{{library?'选择左侧技能查看动画和资料，或点击「新建技能」。':'选择左侧版本，查看原始资料及实战参数。'}}</p>
      </section>
    </div>
    </template>
  </main>
</template>
<style scoped>
header{display:flex;gap:12px;align-items:baseline;flex-wrap:wrap}.skills header button[aria-pressed=true]{color:#11634a;border-color:#53a486;background:#e6f6ef}.skills [data-create-skill]{background:#146748;color:#fff}.draft-studio{background:#0d2423;border-radius:12px;padding:4px 16px;min-width:0}.library .list button{overflow-wrap:anywhere}.library .detail{min-width:0}.library .detail input[readonly]{background:#f1f5f4;color:#66776e}@media(min-width:901px){.layout.library{grid-template-columns:minmax(176px,20%) minmax(0,1fr)}}
.skills{padding:24px;overflow:auto;font-size:16px;min-height:0}.skills h1{font-size:26px;margin:0 0 16px}.skills h2{font-size:20px}.layout{display:grid;grid-template-columns:minmax(260px,32%) 1fr;gap:18px}.toolbar,fieldset{display:flex;flex-wrap:wrap;align-items:center;gap:12px;margin:16px 0}section,fieldset{background:white;border:1px solid #d8e4df;border-radius:10px;padding:16px;min-width:0}.list{overflow:auto;max-height:65vh;padding:6px;position:sticky;top:0}.skills :is(input:not([type=checkbox]),button,select){font:inherit;min-height:40px;padding:6px 10px;background:white;border:1px solid #bdd0c9;border-radius:6px}.skills button{cursor:pointer}.skills button:disabled{opacity:.55}.list button{display:block;width:100%;text-align:left;border:0;padding:14px}.list button:hover,.list .current,[role=status]{background:#e6f6ef;color:#11634a}.skills button[type=submit]{background:#146748;color:white}.skills small{font-size:14px;color:#60736c}.list small{display:block;margin-top:5px}.skills label{display:flex;gap:6px;align-items:center;flex-wrap:wrap}.skills input[type=number]{width:94px}.skills p{line-height:1.6}.skills legend{color:#146748;font-weight:bold}.skills .toggle{display:inline-flex;margin:0 16px 0 0;padding:4px 0}.skills [data-description]{padding:10px 14px;background:#e9f5f0;border:1px solid #c7e0d5;border-radius:8px;color:#173f33}@media(max-width:900px){.layout{grid-template-columns:1fr}.list{max-height:230px;position:static}}
.detail [role=status]{position:sticky;top:0;z-index:2;padding:10px 14px;border-radius:6px;overflow-wrap:anywhere}
.detail:has([role=status]) form :is(input,textarea,select):invalid{border-color:#bc392d;background:#fff3ef}
</style>
