<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { request } from '../api'

interface Policy { revision:number; block_direct:boolean; immune:boolean; allow_tackle?:boolean }
const passFirst=ref(true)
const path='/skill-conflicts'
const saved=ref<Policy>()
const penetrate=ref(true), immune=ref(false), busy=ref(false), message=ref('')
const dirty=computed(()=>!!saved.value && (penetrate.value===saved.value.block_direct || immune.value!==saved.value.immune || passFirst.value===!!saved.value.allow_tackle))
const example=computed(()=>!penetrate.value?'领域阻止进球，不触发倒流':immune.value?'穿透领域，免于倒流，进球有效':'穿透领域，按防守方技能概率判定倒流。倒流成功则越位，失败则进球有效')
function confirmLeave():boolean {
  return !busy.value && (!dirty.value || window.confirm('放弃未保存的冲突规则？'))
}
defineExpose({confirmLeave})
async function sync(write=false){
  if (write && !can('skills.edit')) return
  if(busy.value)return
  if(write){
    if(!saved.value || !dirty.value || !window.confirm(`保存冲突规则？\n穿透领域：${penetrate.value?'是':'否'}，免疫倒流：${immune.value?'是':'否'}，传球优先：${passFirst.value?'是':'否'}。仅影响新开赛的比赛。`))return
  }else if(!confirmLeave())return
  busy.value=true;message.value=''
  try{
    const p=write ? await request<Policy>(path,'PUT',{revision:saved.value!.revision,block_direct:!penetrate.value,immune:immune.value,allow_tackle:!passFirst.value}) : await request<Policy>(path)
    saved.value=p;penetrate.value=!p.block_direct;immune.value=p.immune;passFirst.value=!p.allow_tackle
    if(write)message.value='已保存，仅新开赛的比赛生效。'
  }catch(e){message.value=(e as Error).message+' 请重新读取后核对。'}
  finally{busy.value=false}
}
onMounted(()=>sync())
</script>
<template>
  <section aria-label="冲突规则">
    <h2>冲突规则 · 天外飞仙与传球</h2>
    <p>射门与传球规则互相独立，修改不影响普通射门和已开赛的比赛。</p>
    <fieldset v-if="saved" :disabled="busy || !can('skills.edit')">
      <legend>当前版本 {{saved.revision}} {{dirty?'· 未保存':''}}</legend>
      <div class="rule">
        <label><input type="checkbox" v-model="penetrate"/>穿透绝对领域</label>
        <span>默认开启 · 当前{{saved.block_direct?'关闭':'开启'}}</span>
        <button data-reset-domain :disabled="penetrate" @click="penetrate=true">恢复默认</button>
      </div>
      <div class="rule">
        <label><input type="checkbox" v-model="immune"/>免疫时光倒流</label>
        <span>默认关闭 · 当前{{saved.immune?'开启':'关闭'}}</span>
        <button :disabled="!immune" @click="immune=false">恢复默认</button>
      </div>
      <aside aria-live="polite"><b>试算：领域生效且对方倒流已就绪</b><br/>{{example}}。<br/>若领域未生效，{{immune?'直接进球有效':'仍按原概率判定倒流'}}。</aside>
      <div class="rule">
        <label><input data-pass-first type="checkbox" v-model="passFirst"/>无法抢断的传球优先于直接断球</label>
        <span>默认开启 · 当前{{saved.allow_tackle?'关闭':'开启'}}</span>
        <button :disabled="passFirst" @click="passFirst=true">恢复默认</button>
      </div>
      <aside aria-live="polite"><b>试算：传球的两项免疫均已开启</b><br/>{{passFirst?'跳过抢断，防守方不消耗冷却。':'防守方可尝试技能直接断球，失败后不再判普通抢断。'}}</aside>
      <button v-if="can('skills.edit')" data-save-conflicts :disabled="!dirty" @click="sync(true)">保存冲突规则</button>
    </fieldset>
    <button :disabled="busy" @click="sync()">重新读取</button>
    <span role="status">{{dirty&&!busy?'':message}}</span>
    <p v-if="dirty && message && !message.startsWith('已保存')" role="alert">{{message}}</p>
  </section>
</template>
<style scoped>
section{max-width:850px;background:white;border:1px solid #d8e4df;border-radius:10px;padding:20px}
h2{font-size:20px;margin:0}fieldset{border:0;padding:0;margin:22px 0 12px;min-width:0}legend{color:#146748;font-weight:bold}
.rule{display:flex;align-items:center;gap:16px;flex-wrap:wrap;border-bottom:1px solid #d8e4df;padding:12px 0}
label{display:flex;align-items:center;gap:10px;min-height:40px;cursor:pointer;font-weight:bold}input{width:20px;height:20px;accent-color:#146748}
span{color:#526960;margin-left:12px}.rule button{margin-left:auto}button{min-height:40px;padding:6px 14px;background:white;border:1px solid #bdd0c9;border-radius:6px;font:inherit;cursor:pointer}
button:disabled{opacity:.55;cursor:default}[data-save-conflicts]{background:#146748;color:white}aside{margin:20px 0;line-height:1.8;padding:16px;background:#e6f6ef;color:#11634a;border-radius:8px}
@media(max-width:900px){.rule{flex-direction:column;align-items:flex-start;gap:6px}.rule button,.rule span{margin:0}}
</style>
