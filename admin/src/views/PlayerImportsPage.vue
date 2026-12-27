<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { getPositions, request } from '../api'
import { groups, summary } from '../attributes'
import { japanCandidates, openFootball, parsePlayers, wikidata, type Candidate } from '../playerSources'
import { draft, localizeJapan, toRow, type Draft, type Batch, type Preview } from '../playerImports'
import { recommendQuality } from '../playerEstimate'
import { qualities, type PositionOption } from '../types'
import PortraitPicker from '../components/PortraitPicker.vue'
import PortraitReview from '../components/PortraitReview.vue'
import { identity, missing, usePortraitReview } from '../portraitReview'

const {results,search:matchPhotos}=usePortraitReview()
const portraitRow=ref<Draft>(), review=ref<Draft[]>([])
const match=(row:Draft)=>results.value[identity(row)]
async function attach(row:Draft,file:string){
  row.portrait_file=file;row.edited=true;invalidate()
}
function attachSingle(file:string){
  if(portraitRow.value)void attach(portraitRow.value,file)
  portraitRow.value=undefined
}

const candidates=ref<Draft[]>([]), positions=ref<PositionOption[]>([]), history=ref<Batch[]>([])
const team=ref('Japan'), country=ref('日本'), busy=ref(false), error=ref(''), showHistory=ref(false)
const editIndex=ref(-1), qid=ref(''), editing=ref<Draft>(), checks=ref<Preview[]>([])
const selected=computed(()=>candidates.value.filter(d=>d.included))
const rows=computed(()=>selected.value.map(toRow))
const stats=computed(()=>editing.value && toRow(editing.value))
const problems=computed(()=>checks.value.filter(p=>p.error).length)
const titles=['进攻','防守','组织','身体','守门']
const quality=(v:number)=>qualities.find(q=>q.value===v)?.label??'待确认'
let batchKey=''
function confirmLeave(){return !busy.value && (!candidates.value.length || window.confirm('放弃当前未导入的候选名单？'))}
defineExpose({confirmLeave})
async function run(work:()=>Promise<void>){
  if(busy.value)return
  busy.value=true;error.value=''
  try {await work()} catch(e){error.value=(e as Error).message} finally {busy.value=false}
}
function protectDraft(event:BeforeUnloadEvent){
  if(candidates.value.length){event.preventDefault();event.returnValue=true}
}
onMounted(()=>{
  window.addEventListener('beforeunload',protectDraft)
  run(async()=>{positions.value=await getPositions()})
})
onUnmounted(()=>window.removeEventListener('beforeunload',protectDraft))
function invalidate(){checks.value=[];batchKey='';error.value=''}
function load(work:()=>Promise<Candidate[]>){
  if(!confirmLeave())return
  run(async()=>{
    const data=await work()
    if(!data.length || data.length>100)throw Error('每批需 1 至 100 人，请检查球队名或拆分文件')
    candidates.value=data.map(draft);invalidate();void matchPhotos([])
  })
}
function online(){
  const name=team.value.trim(), nation=country.value.trim()
  if(!name||!nation){error.value='请填写英文队名和中文国籍';return}
  load(async()=>{
    const data=await openFootball(name,nation)
    return name.toLowerCase()==='japan' && nation==='日本' ? data.map(localizeJapan) : data
  })
}
function fileChanged(e:Event){
  const input=e.target as HTMLInputElement, file=input.files?.[0];input.value=''
  if(!file)return
  load(async()=>{
    if(file.size>1024*1024)throw Error('文件不得超过 1 MiB')
    return parsePlayers(await file.text(),file.name.toLowerCase().endsWith('.csv')?'csv':'json')
  })
}
function edit(i:number){
  editIndex.value=i;qid.value=''
  const d=candidates.value[i]
  editing.value={...d,positions:[...d.positions],attributes:{...d.attributes}}
}
function applyEdit(){
  if(!editing.value||busy.value)return
  if(Object.values(editing.value.attributes??{}).some(v=>v!=null && (!Number.isInteger(v)||v<0||v>9999))){
    ElMessage.error('基础属性须为 0 至 9999 的整数，留空可恢复推算');return
  }
  if(!Number.isInteger(editing.value.rating)||editing.value.rating<1||editing.value.rating>99){
    ElMessage.error('评分须为 1 至 99 的整数');return
  }
  const changed=identity(editing.value)!==identity(candidates.value[editIndex.value])
  if(changed){delete editing.value.portrait_file;delete editing.value.original_name}
  candidates.value[editIndex.value]={...editing.value,edited:true}
  if(changed)void matchPhotos([])
  editing.value=undefined;invalidate()
}
function suggest(){const d=editing.value!;d.quality=recommendQuality(d.rating,d.retired)}
function enrich(){
  const d=editing.value!
  run(async()=>{
    const extra=await wikidata(qid.value)
    if(!Object.keys(extra).length){ElMessage.warning('未取得可用数据，请核对编号或手动填写');return}
    if(editing.value===d && window.confirm(`将采用以下 Wikidata 信息，请确认身份一致：\n${[extra.country,extra.club,extra.birthday,extra.positions?.join('/')].filter(Boolean).join(' · ')}`))Object.assign(d,extra)
  })
}
function preview(){
  run(async()=>{
    checks.value=[];batchKey=crypto.randomUUID()
    const data=await request<{items:Preview[]}>('/player-imports/preview','POST',{key:batchKey,rows:rows.value})
    checks.value=data.items
  })
}
const canUpload = computed(() => can('imports.edit') && can('players.portrait'))
function commit(){
  if (!can('imports.edit')) return
  if(!batchKey || !rows.value.length || problems.value || checks.value.length!==rows.value.length)return
  const pending=selected.value.filter(missing).length
  if(!window.confirm(`确认创建 ${rows.value.length} 名球员？已绑定头像 ${rows.value.length-pending} 人。${pending?`另有 ${pending} 人将使用默认头像，可取消并先审核头像。`:''}未提供的属性使用推算值。不自动配置技能。`))return
  run(async()=>{
    const result=await request<Batch>('/player-imports','POST',{key:batchKey,rows:rows.value})
    ElMessage.success(`已导入 ${result.ids.length} 人`)
    candidates.value=[];void matchPhotos([]);invalidate();history.value=[result];showHistory.value=true
  })
}
function loadHistory(){run(async()=>{history.value=(await request<{items:Batch[]}>('/player-imports')).items;showHistory.value=true})}
</script>

<template>
  <main class="page-content imports" v-loading="busy">
    <header class="page-heading"><div><h1>球员数据中心</h1><p>先核对身份和评分，再预览入库。不会覆盖已有版本。</p></div>
      <div><el-button @click="showHistory=false">候选名单</el-button><el-button @click="loadHistory">导入历史</el-button></div>
    </header>
    <el-alert v-if="error" type="error" :closable="false" :title="error" />
    <section v-if="showHistory" class="panel">
      <h3>导入记录</h3><el-empty v-if="!history.length" description="暂无导入记录" />
      <details v-for="h in history" :key="h.key"><summary>{{new Date(h.time).toLocaleString()}} · {{h.ids.length}} 人 · {{h.key}}</summary>
        <p v-for="(r,i) in h.rows" :key="i">#{{h.ids[i]}} {{r.name}} · {{r.country}} · {{r.club}} · {{r.positions.join('/')}} · {{quality(r.quality)}} {{r.rating}} 分 · {{r.source}} / {{r.external_id}} · {{r.date}} · 推算 {{r.estimated.length}} 项 {{r.edited?'· 已人工调整':''}}</p>
      </details>
    </section>
    <template v-else>
      <section class="panel">
        <div class="actions"><el-button type="primary" @click="load(async()=>japanCandidates())">载入日本队 21 名候选</el-button>
          <label class="upload">导入 CSV / JSON<input type="file" accept=".csv,.json" @change="fileChanged"></label>
          <a href="https://www.jfa.jp/eng/samuraiblue/worldcup_2026/member.html" target="_blank" rel="noopener">核对日本足协名单</a></div>
        <p>日本候选来自 2026 世界杯名单，俱乐部为赛事时资料，位置与评分为游戏建议。导入后需另配实战技能才能参加国家挑战赛。</p>
        <div class="actions"><b>OpenFootball · 2026 世界杯</b><el-input v-model="team" aria-label="英文队名" placeholder="英文队名"/><el-input v-model="country" aria-label="中文国籍" placeholder="中文国籍"/><el-button @click="online">获取比赛名单</el-button></div>
        <details><summary>本地文件示例 · 每批最多 100 人</summary><pre>source,external_id,date,name,country,club,positions,rating,retired,speed,passing
manual,jp-001,2026-06-12,示例球员,日本,示例俱乐部,CM|CAM,78,false,76,82</pre>
          <p>JSON 使用对象数组，位置用字符串数组，细分属性放在 attributes 中。缺项按位置和评分推算。支持在编辑时按 Wikidata 编号补充资料。</p></details>
      </section>
      <section v-if="candidates.length" class="panel">
        <div class="actions"><h3>已选 {{rows.length}} / {{candidates.length}} 人</h3>
          <el-button v-if="canUpload" :disabled="!selected.some(missing)" @click="review=selected.filter(missing);matchPhotos(review)">联网匹配并审核头像</el-button>
          <el-button :disabled="!rows.length" @click="preview">预览并检测</el-button>
          <el-button type="primary" :disabled="!rows.length||checks.length!==rows.length||problems>0" v-if="can('imports.edit')" @click="commit">确认导入</el-button>
          <span v-if="checks.length">{{problems?`有 ${problems} 条需修正或取消勾选`:'检查通过，编号以实际入库为准'}}</span>
        </div>
        <p v-if="canUpload">点击头像可本地裁剪、上传，修改后请重新预览。仅点击联网匹配时向外部图库查询球员姓名或编号。</p>
        <el-table :data="candidates" max-height="550" stripe>
          <el-table-column width="54"><template #default="{row}"><el-checkbox v-model="row.included" :aria-label="`选择${row.name}`" @change="invalidate"/></template></el-table-column>
          <el-table-column v-if="canUpload" label="头像" width="90"><template #default="{row}">
            <button type="button" class="portrait-button" :aria-label="`设置${row.name}头像`" @click="portraitRow=row">
              <img v-if="row.portrait_file || match(row)?.preview" :src="row.portrait_file?`/admin/media/portraits/${row.portrait_file}`:match(row)?.preview" width="44" height="44" alt="">
              <small>{{row.portrait_file?'已审核':match(row)?.status || '上传'}}</small>
            </button>
          </template></el-table-column>
          <el-table-column label="球员 / 来源" min-width="165"><template #default="{row}">{{row.name}} <small>{{row.original_name}} · {{row.source}}</small></template></el-table-column>
          <el-table-column label="国籍 / 俱乐部" min-width="155"><template #default="{row}">{{row.country}}<small>{{row.club||'未提供'}}</small></template></el-table-column>
          <el-table-column label="位置" min-width="100"><template #default="{row}">{{row.positions.join('/')||'待填写'}}</template></el-table-column>
          <el-table-column label="品质 / 评分" width="110"><template #default="{row}">{{quality(row.quality)}} {{row.rating||''}}</template></el-table-column>
          <el-table-column label="攻 / 防 / 组 / 身 / 守" min-width="185"><template #default="{row}">{{summary(toRow(row).base_attributes).join(' / ')}}<small>推算 {{toRow(row).estimated.length}} 项{{row.edited?' · 已调整':''}}</small></template></el-table-column>
          <el-table-column label="检测结果" min-width="155"><template #default="{row}"><span v-if="row.included && checks.length" :class="{bad:checks[selected.indexOf(row)]?.error}">{{checks[selected.indexOf(row)]?.error || checks[selected.indexOf(row)]?.code}}</span>{{row.included?'':'已排除'}}</template></el-table-column>
          <el-table-column width="76" fixed="right"><template #default="{$index}"><el-button link type="primary" @click="edit($index)">编辑</el-button></template></el-table-column>
        </el-table>
      </section>
    </template>
    <PortraitPicker v-if="portraitRow && canUpload" :name="portraitRow.name" :country="portraitRow.country" :original-name="portraitRow.original_name" :initial="match(portraitRow)?.source" @saved="attachSingle" @close="portraitRow=undefined" />
    <PortraitReview v-if="review.length && canUpload" importing :rows="review" :results="results" :save="attach" @close="review=[];matchPhotos([])" />
    <el-dialog :model-value="!!editing" title="核对球员与基础属性" width="min(760px,95vw)" @close="editing=undefined">
      <template v-if="editing && stats">
        <div class="actions"><el-input v-model="qid" placeholder="Wikidata 编号，如 Q…"/><el-button :loading="busy" @click="enrich">查询补充资料</el-button></div>
        <div class="fields">
          <label>姓名<input v-model.trim="editing.name"></label><label>国籍<input v-model.trim="editing.country"></label><label>俱乐部（选填）<input v-model.trim="editing.club"></label>
          <label>来源<input v-model.trim="editing.source"></label><label>来源编号<input v-model.trim="editing.external_id"></label><label>数据日期<input type="date" v-model="editing.date"></label>
          <label>生日（选填）<input type="date" v-model="editing.birthday"></label>
          <label>位置（首项为主位置）<el-select multiple v-model="editing.positions"><el-option v-for="p in positions" :key="p.code" :value="p.code" :label="p.code"/></el-select></label>
          <label>评分<input type="number" min="1" max="99" v-model.number="editing.rating" @input="suggest"></label>
          <el-checkbox v-model="editing.retired" @change="suggest">退役球员</el-checkbox>
          <label>品质<select v-model="editing.quality"><option :value="0">待确认</option><option v-for="q in qualities.filter(q=>editing?.retired?q.value===4:[1,7,2,3].includes(q.value))" :key="q.value" :value="q.value">{{q.label}}</option></select></label>
        </div>
        <p>未填写项自动推算，清空手工数值可恢复推算。{{titles.join(' / ')}}：{{summary(stats.base_attributes).join(' / ')}}</p>
        <div class="fields" v-for="(group,i) in groups" :key="i">
          <label v-for="[key,name] in group" :key="key">{{name}} {{stats.estimated.includes(key)?'· 推算':''}}
            <input type="number" min="0" max="9999" :placeholder="String(stats.base_attributes[key])" :value="editing.attributes?.[key]" @input="editing.attributes![key]=($event.target as HTMLInputElement).value===''?undefined:Number(($event.target as HTMLInputElement).value)">
          </label>
        </div>
      </template>
      <template #footer><el-button @click="editing=undefined">取消</el-button><el-button type="primary" :disabled="busy" @click="applyEdit">应用到候选</el-button></template>
    </el-dialog>
  </main>
</template>

<style scoped>
.panel{padding:20px;margin:16px 0;min-width:0}.actions{display:flex;gap:12px;align-items:center;flex-wrap:wrap}.actions .el-input{width:155px}.actions .el-button{margin:0}
.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(165px,1fr));gap:12px;margin:12px 0}.fields label{display:grid;gap:5px;min-width:0}.fields input,.fields select{padding:7px;border:1px solid #cedbd3;border-radius:5px;min-width:0;font:inherit;color:#214838}
p,small,details{color:#587264;line-height:1.7;overflow-wrap:anywhere}small{display:block}a,summary,.upload{cursor:pointer;color:#18704e}summary{margin-top:12px}.bad{color:#b84228}pre{overflow:auto}.upload input{display:block;width:175px}
</style>
