<script setup lang="ts">
import {computed,ref,watch,onBeforeUnmount,nextTick} from 'vue'
import {request} from '../api'
import {can} from '../access'
import {triggerNames} from '../skills'
import type {SkillChoice} from '../types'
interface Item {choice:SkillChoice;skill:string;level:number;description:string;player:string;trigger:string}
const props=defineProps<{modelValue:string;disabled:boolean;playerId:number;original:string}>()
const emit=defineEmits<{'update:modelValue':[value:string];choice:[value?:SkillChoice,level?:number,description?:string]}>()
const options=ref<Item[]>([]),opened=ref(false),loading=ref(false),failed=ref(false),loaded=ref(false)
const cursor=ref(-1),query=ref(''),picked=ref<Item>(),field=ref<HTMLInputElement>(),list=ref<HTMLElement>()
const write=computed(()=>can('skills.edit'))
const norm=(s:string)=>s.normalize('NFKC').toLocaleLowerCase().replace(/\s+/g,'')
const matches=computed(()=>{
  const q=norm(query.value)
  return options.value.filter(v=>{
    if(!q)return true
    const name=norm(v.skill)
    if(name.includes(q)||norm(v.player).includes(q)||String(v.choice.id)===q)return true
    let at=0;for(const ch of q){const found=name.indexOf(ch,at);if(found<0)return false;at=found+1}return true
  })
})
const exact=computed(()=>options.value.filter(v=>norm(v.skill)===norm(props.modelValue)))
const isNew=computed(()=>!!props.modelValue.trim()&&norm(props.modelValue)!==norm(props.original)&&!picked.value&&!exact.value.length&&loaded.value)
const controller=new AbortController()
let pending:Promise<void>|undefined
function load(){
  if(loaded.value)return Promise.resolve()
  if(pending)return pending
  loading.value=true;failed.value=false
  pending=request<Item[]>('/player-skill-options','GET',undefined,{signal:controller.signal}).then(rows=>{
    if(!Array.isArray(rows))throw Error('技能清单暂不可用')
    options.value=rows;loaded.value=true
  }).catch(()=>{failed.value=true}).finally(()=>{loading.value=false;pending=undefined})
  return pending
}
function open(){if(props.disabled)return;opened.value=true;cursor.value=-1;query.value='';void load()}
function close(){opened.value=false;cursor.value=-1}
function typeIn(value:string){
  const replace=!!picked.value||!!props.original&&props.modelValue.trim()===props.original.trim()
  picked.value=undefined;query.value=value;cursor.value=-1;opened.value=true
  emit('update:modelValue',value)
  if(replace||!value.trim())emit('choice',undefined,value.trim()?1:undefined,'')
  else emit('choice')
  void load()
}
function pick(v:Item){
  picked.value=v;emit('update:modelValue',v.skill)
  emit('choice',write.value&&!(v.choice.source==='player'&&v.choice.id===props.playerId)?v.choice:undefined,v.level,v.description);close()
}
function key(e:KeyboardEvent){
  if(e.isComposing)return
  if(e.key==='Escape'&&opened.value){e.stopPropagation();close();return}
  if(e.key==='Enter'){
    e.preventDefault();if(cursor.value>=0&&matches.value[cursor.value])pick(matches.value[cursor.value]);else close();return
  }
  if(!['ArrowDown','ArrowUp'].includes(e.key))return
  e.preventDefault();if(!opened.value)open();if(!matches.value.length)return
  cursor.value=(cursor.value+(e.key==='ArrowDown'?1:cursor.value<0?0:-1)+matches.value.length)%matches.value.length
  void nextTick(()=>list.value?.querySelector('[aria-selected=true]')?.scrollIntoView?.({block:'nearest'}))
}
async function selection():Promise<SkillChoice|undefined>{
  const s=props.modelValue.trim()
  if(props.disabled||!s||!write.value)return
  if(picked.value?.skill===s){const x=picked.value.choice;return x.source==='player'&&x.id===props.playerId?undefined:x}
  if(s===props.original.trim())return
  await load()
  if(!loaded.value)throw Error('技能清单未载入，无法确认是否同名。请重新展开下拉框后保存。')
  if(exact.value.length){throw Error('已有同名技能，请从技能名称下拉框选择具体技能。')}
  return {source:'new',id:0,binding:'',revision:0}
}
watch(()=>props.disabled,locked=>{if(locked)close()})
watch([opened,loaded],()=>{
  if(opened.value&&loaded.value)void nextTick(()=>list.value?.parentElement?.scrollIntoView?.({block:'nearest'}))
})
onBeforeUnmount(()=>controller.abort())
defineExpose({selection})
</script>
<template>
  <div class="skill-combo" @focusout="(e)=>{if(!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node|null))close()}">
    <div class="line"><input ref="field" type="text" role="combobox" aria-label="技能名称" aria-autocomplete="list" :aria-expanded="opened" aria-controls="player-skills" :aria-activedescendant="cursor>=0?'skill-opt-'+cursor:undefined" id="player-skill" :disabled="disabled" maxlength="64" autocomplete="off" placeholder="搜索或输入新技能名称" :value="modelValue" @input="typeIn(($event.target as HTMLInputElement).value)" @focus="open" @click="!opened&&open()" @keydown="key" />
    <button v-if="modelValue&&!disabled" type="button" aria-label="清空技能" @mousedown.prevent @click="typeIn('');close()">×</button><button type="button" :disabled="disabled" aria-label="展开技能清单" @mousedown.prevent @click="opened?close():(field?.focus(),open())">⌄</button></div>
    <div v-if="opened&&!disabled" ref="list" id="player-skills" role="listbox" class="results">
      <div v-if="loading">正在载入技能…</div>
      <button v-else-if="failed" type="button" @mousedown.prevent @click="load">清单未载入 · 重试</button>
      <div v-if="isNew&&write" data-new-skill>＋ 保存时新建「{{modelValue.trim()}}」</div>
      <button v-for="(opt,i) in matches" :id="'skill-opt-'+i" :key="opt.choice.source+opt.choice.id" tabindex="-1" :aria-selected="cursor===i" role="option" type="button" @mousedown.prevent @click="pick(opt)">
        <b>{{opt.skill}}</b><small>{{opt.choice.source==='library'?'技能库':`${opt.player} #${opt.choice.id}`}} · {{triggerNames[opt.trigger]||'待配置'}} · +{{opt.level}}</small>
      </button>
      <div v-if="loaded&&!matches.length&&!(isNew&&write)">暂无匹配技能</div>
    </div>
    <small v-if="isNew&&write" class="notice">保存球员时将同步新建技能草稿</small>
    <small v-else-if="isNew&&!write" class="notice">仅可填写球员资料；新建技能需要技能编辑权限</small>
    <small v-else-if="picked" class="notice">{{write?'保存时复制为该球员的草稿，不自动启用':'仅填入技能资料'}} · {{picked.player||'技能库'}}</small>
  </div>
</template>
<style scoped>
.skill-combo{width:100%;min-width:0;position:relative;line-height:1.5}.line{display:flex;align-items:center;border:1px solid var(--el-border-color);border-radius:5px;overflow:hidden;color:var(--el-text-color-regular);background:var(--el-fill-color-blank)}.line:focus-within{border-color:var(--el-color-primary)}input,button{background:none;color:inherit;font:inherit;border:0}input{flex:1;width:0;height:30px;padding:0 10px;outline:0}button{cursor:pointer;padding:3px 9px}input:disabled,button:disabled{opacity:.65;cursor:not-allowed}.results{position:relative;max-height:234px;overflow-y:auto;border:1px solid var(--el-border-color-light);box-shadow:var(--el-box-shadow-light);background:var(--el-bg-color-overlay);border-radius:6px;margin-top:4px}.results>button,.results>div{display:flex;align-items:center;flex-wrap:wrap;gap:4px 12px;justify-content:space-between;width:100%;text-align:left;padding:8px 10px;overflow-wrap:anywhere}.results>button:hover,.results>button[aria-selected=true]{background:var(--el-fill-color-light);color:var(--el-color-primary)}small{color:var(--el-text-color-secondary)}.notice,.results>div{display:block;color:var(--el-color-primary);font-size:12px;margin-top:4px}
</style>