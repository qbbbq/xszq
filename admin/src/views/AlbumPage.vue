<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { getItemPermissions, request } from '../api'
import { beijingTime, ranges, rewardText, ruleKinds, versionName, type AlbumBond, type AlbumConfig, type AlbumRule, type AlbumSource } from '../album'
import { available, configError, sourceText, unixTime } from '../albumConfig'
import { teamSummary } from '../albumPreview'
import AlbumBondEditor from '../components/AlbumBondEditor.vue'
import AlbumRewards from '../components/AlbumRewards.vue'
import AlbumPreview from '../components/AlbumPreview.vue'
import AlbumHistory from '../components/AlbumHistory.vue'
import NationFace from '../components/NationFace.vue'

const tabs = { bonds: '球星羁绊', rules: '收藏奖励', special: '称号与活动', preview: '上限与效果预览', records: '玩家记录', audits: '操作审计' }
type Tab = keyof typeof tabs
const tab = ref<Tab>('bonds'), filter = ref('')
const config = ref<AlbumConfig>(), original = ref(''), busy = ref(false), error = ref(''), conflict = ref(false)
const dirty = computed(() => !!config.value && JSON.stringify(config.value) !== original.value)
const sources = ref<AlbumSource[]>([]), sourceError = ref(''), loadingSources = ref(false)
const pool = computed(() => available(sources.value))
const saved = new WeakSet<AlbumBond | AlbumRule>()
const bond = ref<AlbumBond>(), rule = ref<AlbumRule>()
const selected = computed(() => tab.value === 'bonds' ? bond.value : rule.value)
const items = ref<Record<number,string>>(Object.fromEntries(Array.from({length:9},(_,i) => [101+i,''])))
let requestedItems = false
const rows = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const list = tab.value === 'bonds' ? config.value?.bonds : config.value?.rules.filter(r => ['title','event'].includes(r.kind) === (tab.value === 'special'))
  return list?.filter(r => [r.key, r.name, ...('members' in r ? r.members.map(id => versionName(id,sources.value)) : [ruleKinds[r.kind]])].some(s => s.toLowerCase().includes(q))) || []
})
const issue = computed(() => config.value && !sourceError.value && !loadingSources.value ? configError(config.value,sources.value) : '')
function confirmLeave() {
  return !busy.value && (!dirty.value || window.confirm('放弃所有未保存的收藏与羁绊配置？'))
}
defineExpose({ confirmLeave })
function beforeUnload(e: BeforeUnloadEvent) {
  if (dirty.value) { e.preventDefault(); e.returnValue = true }
}
onMounted(() => { window.addEventListener('beforeunload',beforeUnload); sync() })
onBeforeUnmount(() => window.removeEventListener('beforeunload',beforeUnload))

async function loadSources() {
  if (loadingSources.value) return
  loadingSources.value = true
  try {
    const data = await request<{items: AlbumSource[]}>('/album/sources')
    if (!Array.isArray(data?.items)) throw new Error('来源响应异常')
    sources.value = data.items
    sourceError.value = ''
  } catch (e) { sourceError.value = (e as Error).message }
  finally { loadingSources.value = false }
}
async function sync(save = false) {
  if (save && !can('album.edit')) return
  if (busy.value || loadingSources.value) return
  if (save) {
    const c = config.value
    if (!c || !dirty.value || issue.value || sourceError.value || conflict.value) return
    const active = c.bonds.filter(b => b.enabled).map(b => b.name).join('、') || '无'
    if (!window.confirm(`确认全量保存版本 ${c.revision} 的配置？\n发布组合：${active}\n${teamSummary(c)}\n启用规则 ${c.rules.filter(r => r.enabled).length} 条。草稿不生效，停用不清除进度和已得奖励。`)) return
  } else if (!confirmLeave()) return
  busy.value = true
  error.value = ''
  try {
    const data = save ? await request<AlbumConfig>('/album','PUT',config.value) : await request<AlbumConfig>('/album')
    if (!Number.isSafeInteger(data?.revision) || !Array.isArray(data.bonds) || !Array.isArray(data.rules) ||
        (save && data.revision !== config.value!.revision + 1)) throw new Error('配置响应异常，请重新加载核对版本')
    const bondKey = bond.value?.key, ruleKey = rule.value?.key
    config.value = data
    original.value = JSON.stringify(data)
    for (const row of [...config.value.bonds,...config.value.rules]) saved.add(row)
    bond.value = config.value.bonds.find(b => b.key === bondKey)
    rule.value = config.value.rules.find(r => r.key === ruleKey)
    conflict.value = false
    if (save) ElMessage.success(`已保存配置版本 ${data.revision}`)
    else await loadSources()
  } catch (e) {
    const status = (e as {status?:number}).status
    if (status === 409) conflict.value = true
    else if (status === 403) error.value = '没有权限执行此操作，请联系管理员。'
    else error.value = (e as Error).message + (save ? '。修改已保留，请检查可发放版本、国籍、奖励池和商城来源。' : '')
  } finally { busy.value = false }
}
function open(row?: AlbumBond | AlbumRule) {
  if (tab.value === 'bonds') bond.value = row as AlbumBond | undefined
  else rule.value = row as AlbumRule | undefined
  if (row && !requestedItems) {
    requestedItems = true
    getItemPermissions().then(list => { for (const p of list) items.value[p.item] = p.name })
      .catch(() => { requestedItems = false }) // Item IDs remain usable without exchange permissions.
  }
}
function add() {
  const c = config.value!
  const common = { key: '', name: '', enabled: false }
  if (tab.value === 'bonds') {
    c.bonds.push({ ...common, members: [], tiers: [{count:1,bonuses:[],skills:[],rewards:[]}] })
    open(c.bonds.at(-1))
  } else {
    c.rules.push({ ...common, kind: tab.value === 'special' ? 'title' : 'first', quality: 0, count: 1, start: 0, end: 0, rewards: [] })
    open(c.rules.at(-1))
  }
}
function remove(row: AlbumBond | AlbumRule) {
  if (!window.confirm(`删除「${row.name || row.key || '未命名'}」？全量保存后生效，不应复用已删除的标识。`)) return
  const c = config.value!
  if ('members' in row) c.bonds.splice(c.bonds.indexOf(row),1)
  else c.rules.splice(c.rules.indexOf(row),1)
  open()
}
function changeKind(r: AlbumRule) {
  if (r.kind === 'first') r.count = 1
  r.start = r.kind === 'event' ? Math.floor(Date.now()/1000) : 0
  r.end = r.kind === 'event' ? r.start + 86400 : 0
}
function switchTab(next: Tab) {
  if (next !== tab.value) { filter.value = ''; tab.value = next; rule.value = undefined }
}
const unit = {first:'每版本首次',star:'每版本累计张数',milestone:'不同版本数',title:'不同版本数',event:'期内新增张数'}
</script>

<template>
  <main class="page-content album">
    <header class="page-heading">
      <div><h1>收藏与羁绊</h1><p v-if="config">配置版本 {{ config.revision }}{{ dirty ? ' · 未保存' : '' }}　{{ config.bonds.length }} 组羁绊 · {{ config.rules.length }} 条规则</p></div>
      <div class="tools">
        <el-button :disabled="busy || loadingSources" @click="sync()">重新加载</el-button>
        <el-button type="primary" :loading="busy" :disabled="!dirty || conflict || !!sourceError || loadingSources || !!issue" v-if="can('album.edit')" @click="sync(true)">保存全部配置</el-button>
      </div>
    </header>
    <div class="tools"><el-button v-for="(label,k) in tabs" :key="k" :type="tab === k ? 'primary' : 'default'" :disabled="busy" @click="switchTab(k)">{{ label }}</el-button></div>
    <p role="alert" v-if="conflict">配置版本冲突，草稿已保留。请核对修改并重新加载，不能覆盖其他管理员的新版本。</p>
    <p role="alert" v-if="error">{{ error }}</p>
    <p role="alert" v-if="sourceError">商城来源加载失败：{{ sourceError }}。无法核对发布条件。<el-button :loading="loadingSources" @click="loadSources">重试来源</el-button></p>
    <p role="alert" v-if="issue && dirty">{{ issue }}</p>
    <section class="panel" v-if="tab === 'records' || tab === 'audits'"><AlbumHistory :key="tab" :mode="tab" :sources="sources" /></section>
    <fieldset class="panel" v-else-if="config" :disabled="busy" :inert="busy">
      <template v-if="tab === 'preview'">
        <h3>全局加成上限</h3>
        <p class="hint">每项细分属性分别封顶，填 0 关闭该类上限。以下模拟不修改配置。</p>
        <div class="fields">
          <label>固定上限<input type="number" :disabled="!can('album.edit')" name="fixedCap" min="0" max="1000" v-model.number="config.fixed_cap" /></label>
          <label>百分比上限（%）<input type="number" :disabled="!can('album.edit')" name="percentCap" min="0" max="100" v-model.number="config.percent_cap" /></label>
        </div>
        <AlbumPreview :key="config.revision" :config="config" :sources="sources" :focus="bond" />
      </template>
      <template v-else-if="selected">
        <div class="tools"><el-button @click="open()">返回列表</el-button><strong>{{ selected.name || '未命名' }}</strong>
          <span class="badge" :class="{active:selected.enabled}">{{ selected.enabled ? '保存后启用' : '草稿' }}</span>
          <el-button v-if="tab === 'bonds'" @click="switchTab('preview')">预览效果</el-button>
          <el-button type="danger" text v-if="can('album.edit')" @click="remove(selected)">删除</el-button>
        </div>
        <fieldset class="detail-fields" :disabled="!can('album.edit')">
        <div class="fields">
          <label>稳定标识<input name="key" v-model.trim="selected.key" :disabled="saved.has(selected)" maxlength="64" placeholder="英文、数字、短横线、下划线" /></label>
          <label>名称<input name="name" v-model="selected.name" /></label>
          <label class="toggle"><input type="checkbox" name="enabled" v-model="selected.enabled" /> {{ tab === 'bonds' ? '发布组合' : '启用规则' }}</label>
        </div>
        <template v-if="tab === 'bonds' && bond">
          <p class="hint">取消发布将暂停属性和技能，保留玩家进度和已得奖励。所有修改需保存全部配置后生效。</p>
          <AlbumBondEditor v-if="!sourceError" :bond="bond" :sources="sources" :items="items" />
        </template>
        <template v-else-if="rule">
          <div class="fields">
            <label>规则类型<select v-model="rule.kind" name="kind" @change="changeKind(rule)">
              <template v-for="(label,k) in ruleKinds" :key="k"><option v-if="['event','title'].includes(k) === (tab === 'special')" :value="k">{{ label }}</option></template>
            </select></label>
            <label>收藏范围<select v-model="rule.quality" name="quality"><option v-for="(label,q) in ranges" :key="q" :value="Number(q)">{{ label }}</option></select></label>
            <label>{{ unit[rule.kind] }}<input type="number" min="1" max="1000000" name="count" :disabled="rule.kind === 'first'" v-model.number="rule.count" /></label>
          </div>
          <p v-if="!sourceError" class="hint">当前范围商城可达 {{ available(sources,rule.quality).size }} 种。奖励按稳定标识去重，普通调参不会重发。</p>
          <p v-if="rule.kind === 'title'">名称即展示称号，不增加战力，可不设置奖励。</p>
          <template v-if="rule.kind === 'event'">
            <p>只统计活动期间新增张数，结束后保留永久收藏。新一期请新增规则并使用新标识。</p>
            <div class="fields">
              <label>开始（北京时间，含）<input type="datetime-local" step="1" name="start" :value="beijingTime(rule.start)" @input="rule.start = unixTime(($event.target as HTMLInputElement).value)" /></label>
              <label>结束（北京时间，不含）<input type="datetime-local" step="1" name="end" :value="beijingTime(rule.end)" @input="rule.end = unixTime(($event.target as HTMLInputElement).value)" /></label>
            </div>
          </template>
          <AlbumRewards :rewards="rule.rewards" :sources="sources" :items="items" />
        </template>
        </fieldset>
        <p role="alert" v-if="issue">{{ issue }}</p>
      </template>
      <template v-else>
        <div class="tools">
          <el-button type="primary" plain v-if="can('album.edit')" @click="add">{{ tab === 'bonds' ? '新增组合' : '新增规则' }}</el-button>
          <input type="search" v-model="filter" :placeholder="tab === 'bonds' ? '组合、成员或版本 ID' : '名称、标识或类型'" />
          <template v-if="!sourceError"><span class="hint">商城可得：橙卡 {{ available(sources,3).size }} 种 · 元老卡 {{ available(sources,4).size }} 种</span>
            <el-button :loading="loadingSources" @click="loadSources">刷新来源</el-button></template>
        </div>
        <p class="hint">草稿仅后台可见。发布、停用和删除均在保存全部配置后生效。</p>
        <div v-if="rows.length" class="scroll"><table>
          <thead><tr><th>名称 / 标识</th><th>{{ tab === 'bonds' ? '成员与商城获取概率' : '类型与范围' }}</th><th>{{ tab === 'bonds' ? '各成员门槛' : '达成奖励' }}</th><th>状态</th><th>操作</th></tr></thead>
          <tbody><tr v-for="(row,i) in rows" :key="i">
            <td><strong>{{ row.name || '未命名' }}</strong><small>{{ row.key }}</small></td>
            <template v-if="'members' in row">
              <td><div class="tools member" v-for="id in row.members" :key="id">
                <NationFace :player="sources.find(s => s.version_id === id) || {portrait_file:''}" thumbnail />
                <div>{{ versionName(id,sources) }}<small :class="{warning: !sourceError && !pool.has(id)}">{{ sourceError || loadingSources ? '来源待核对' : sources.filter(s => s.version_id === id).map(sourceText).join('、') || '未入池 · 无法获取' }}</small></div>
              </div></td><td>{{ row.tiers.map(t => t.count).join(' / ') }} 张</td>
            </template>
            <template v-else>
              <td>{{ ruleKinds[row.kind] }} · {{ ranges[row.quality] }}<small>{{ unit[row.kind] }} {{ row.count }}</small>
                <small v-if="row.kind === 'event'">北京时间 {{ beijingTime(row.start).replace('T',' ') }} 至 {{ beijingTime(row.end).replace('T',' ') }}（不含）</small></td>
              <td>{{ row.rewards.map(r => rewardText(r,sources)).join('、') || '无' }}</td>
            </template>
            <td><span class="badge" :class="{active: row.enabled}">{{ row.enabled ? (tab === 'bonds' ? '发布' : '启用') : '草稿' }}</span></td>
            <td><div class="tools"><el-button link type="primary" @click="open(row)">{{ can('album.edit') ? '编辑' : '查看' }}</el-button>
              <el-button link v-if="can('album.edit')" @click="row.enabled = !row.enabled">{{ row.enabled ? '停用' : tab === 'bonds' ? '发布' : '启用' }}</el-button>
              <el-button link type="danger" v-if="can('album.edit')" @click="remove(row)">删除</el-button></div></td>
          </tr></tbody>
        </table></div>
        <p v-else>{{ filter ? '未找到匹配项' : '暂无配置' }}</p>
      </template>
    </fieldset>
  </main>
</template>

<style>
.album {
  & .detail-fields { padding:0; border:0; margin:0; min-width:0 }
  & .panel { min-width:0; padding:20px; margin:16px 0 }
  & .page-heading { flex-wrap:wrap }
  & .tools { display:flex; flex-wrap:wrap; align-items:center; gap:12px; margin:10px 0 }
  & .el-button { margin-left:0; max-width:100% }
  & .fields { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,175px),1fr)); align-items:end; gap:14px; margin:16px 0 }
  & .fields > label:not(.toggle) { display:grid; min-width:0; gap:7px }
  & .wide { grid-column:1/-1 }
  & .toggle { padding:10px }
  & input:not([type=checkbox]), & select { border:1px solid #d5ded8; background:white; border-radius:6px; padding:0 10px; font:inherit; color:#243b2c; min-width:0; max-width:100%; height:40px }
  & input:disabled { background:#eef2ef; color:#66786c }
  & input[type=checkbox] { accent-color:#167458 }
  & .scroll { overflow:auto }
  & table { width:100%; border-collapse:collapse; text-align:left }
  & td, & th { padding:12px; border-bottom:1px solid #e5ebe7; min-width:90px }
  & td input[type=number] { width:100px }
  & td .tools { flex-wrap:nowrap }
  & .member { white-space:nowrap }
  & th { background:#eff7f2; white-space:nowrap }
  & h3 { margin:18px 0 10px }
  & p, & summary { line-height:1.7; overflow-wrap:anywhere }
  & .inset { background:#f5faf7; padding:14px; border-radius:8px }
  & .stage { border:1px solid #dce7df; padding:14px; border-radius:8px; margin:12px 0 }
  & summary { cursor:pointer; color:#166347; font-weight:600 }
  & small, & .hint { display:block; color:#627969; font-size:14px; margin:5px 0 }
  & .warning, & [role=alert] { color:#ad3729 }
  & .badge { white-space:nowrap; background:#f1f3f2; color:#52655b; font-size:14px; padding:4px 9px; border-radius:5px }
  & .badge.active { background:#e1f6eb; color:#146342 }
  @media (max-width:760px) { & .panel, & .stage, & .inset { padding:10px } }
}
</style>
