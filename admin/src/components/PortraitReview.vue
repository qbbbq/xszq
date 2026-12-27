<script setup lang="ts" generic="T extends Subject">
import { computed, ref, shallowRef } from 'vue'
import { identity, type Subject, type Match } from '../portraitReview'
import { uploadCroppedPortrait } from '../portraitCrop'
import PortraitPicker from './PortraitPicker.vue'
import type { PortraitPair } from '../types'

const props=defineProps<{rows:T[]; results:Record<string,Match>; save:(row:T,file:string,pair?:PortraitPair)=>Promise<void>; importing?:boolean}>()
const emit=defineEmits<{close:[]}>()
const picked=shallowRef<T>()
const busy=ref(false), approved=ref(false), checked=ref<number[]>([])
const saved=ref<Record<number,string>>({}), errors=ref<Record<number,string>>({})
const match=(row:T)=>props.results[identity(row)]
const ready=computed(()=>props.rows.flatMap((r,i)=>!saved.value[i] && match(r)?.preview ? [i] : []))
function selectAll(value:boolean|string|number){checked.value=value?[...ready.value]:[];approved.value=false}
const uploaded:Record<number,string>={}
async function apply(i:number){
  const row=props.rows[i], m=match(row)
  try {
    if(!m?.source || !m.preview)return
    const name=uploaded[i] ??= await uploadCroppedPortrait(m.preview,m.source)
    await props.save(row,name)
    saved.value[i]=name
    checked.value=checked.value.filter(n=>n!==i)
    delete errors.value[i]
  } catch(e){errors.value[i]=(e as Error).message}
}
async function submit(){
  if(!approved.value||busy.value)return
  busy.value=true
  try {for(const i of [...checked.value])await apply(i)} finally {busy.value=false;approved.value=false}
}
async function manual(file:string,pair?:PortraitPair){
  const row=picked.value!
  const i=props.rows.indexOf(row)
  if(i<0)throw new Error('球员列表已变化，请重新选择')
  busy.value=true
  try {
    await props.save(row,file,pair)
    saved.value[i]=file
    checked.value=checked.value.filter(n=>n!==i)
    delete errors.value[i]
  } finally {busy.value=false}
}
</script>
<template>
  <el-dialog :model-value="true" title="批量补全头像" width="min(870px,96vw)" :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy && !picked" @close="emit('close')">
    <p>{{importing?'审核通过的头像将在确认导入球员时绑定。':'仅补充缺失头像，逐人保存，不覆盖已有专属头像。'}}请逐张核对人物与裁剪范围。</p>
    <el-checkbox :model-value="!!ready.length && checked.length===ready.length" :disabled="busy||!ready.length" @change="selectAll">全选当前可用的 {{ready.length}} 张</el-checkbox>
    <div class="photos">
      <div v-for="(row,i) in rows" :key="i" class="photo">
        <input type="checkbox" :aria-label="`选择${row.name}头像`" :value="i" v-model="checked" :disabled="busy||!ready.includes(i)" @change="approved=false">
        <img v-if="saved[i] || match(row)?.preview" :src="saved[i]?`/admin/media/portraits/${saved[i]}`:match(row).preview" alt="">
        <span v-else>{{match(row)?.status || '待补充'}}</span>
        <div><strong>{{row.name}}</strong> · {{row.country}}
          <div v-if="saved[i]">{{importing?'已加入候选':'已保存'}}</div>
          <div v-else-if="match(row)?.source">{{match(row).source!.name}} · {{match(row).source!.author}} · <a :href="match(row).source!.source" target="_blank" rel="noopener noreferrer">{{match(row).source!.license}}</a></div>
          <div v-if="errors[i]" class="error">{{errors[i]}}</div>
        </div>
        <el-button v-if="!saved[i]" :disabled="busy" @click="picked=row">裁剪 / 上传</el-button>
      </div>
    </div>
    <template #footer>
      <el-checkbox v-model="approved" :disabled="busy || !checked.length">已核对所选人物、裁剪和使用许可</el-checkbox>
      <el-button :disabled="busy" @click="emit('close')">完成（{{Object.keys(saved).length}}）</el-button>
      <el-button type="primary" :loading="busy" :disabled="!checked.length||!approved" @click="submit">应用所选 {{checked.length}} 张</el-button>
    </template>
    <PortraitPicker v-if="picked" :name="picked.name" :country="picked.country" :original-name="picked.original_name" :initial="match(picked)?.source" :version-id="importing ? undefined : picked.id" :bind="manual" @saved="picked=undefined" @close="picked=undefined" />
  </el-dialog>
</template>
<style scoped>
.photos{max-height:48vh;overflow:auto}.photo{display:grid;grid-template-columns:20px 72px 1fr auto;align-items:center;gap:12px;padding:8px 0;border-top:1px solid #e6ece9;overflow-wrap:anywhere;line-height:1.6}.photo img{width:72px;border-radius:6px}.error{color:#a82912}.photo a{color:#08724c}
</style>
