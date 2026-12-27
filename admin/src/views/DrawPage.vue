<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { request } from '../api'
import { checkDraw, editDraw, percent, pools, type Draft, type DrawAdmin, type DrawConfig, type Pool } from '../draw'
import DrawReports from './DrawReports.vue'

const tabs = { ...pools, records: '抽卡记录', stats: '产出统计', audit: '发布审计' }
const tab = ref<keyof typeof tabs>('orange')
const data = ref<DrawAdmin>()
const drafts = ref<Partial<Record<Pool, Draft>>>({})
const busy = ref(false), saving = ref(false), error = ref(''), notice = ref(''), search = ref('')
const draft = computed(() => tab.value === 'orange' || tab.value === 'veteran' ? drafts.value[tab.value] : undefined)
const writable = computed(() => can('draw.edit') && data.value?.can_write === true)
const options = computed(() => draft.value ? data.value!.options[draft.value.pool] : [])
const checked = computed(() => draft.value && checkDraw(draft.value, options.value))
const selected = computed(() => new Set(draft.value?.version_ids))
const available = computed(() => new Map(options.value.map(o => [o.version_id,o])))
const missing = computed(() => [...selected.value].filter(id => !available.value.has(id)))
const filtered = computed(() => options.value.filter(o => `${o.version_id} ${o.name} ${o.position} ${o.rating}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const selectedOptions = computed(() => options.value.filter(o => selected.value.has(o.version_id)))
const remaining = computed(() => {
  const special = new Set(draft.value?.specials.map(s => s.version_id))
  return selectedOptions.value.filter(o => !special.has(o.version_id))
})
function selectVersions(include: boolean, id?: number) {
  if (!draft.value || !writable.value || busy.value) return
  const ids = new Set(selected.value)
  for (const value of id === undefined ? filtered.value.map(o => o.version_id) : [id]) {
    if (include) ids.add(value)
    else ids.delete(value)
  }
  draft.value.version_ids = [...ids]
}
const original = computed(() => data.value?.configs.find(c => c.pool === draft.value?.pool))
const conflicts = ref(new Set<Pool>())
const stale = computed(() => {
  const d = draft.value
  return d && (!d.catalog_snapshot || conflicts.value.has(d.pool) ||
    original.value?.catalog_snapshot !== d.catalog_snapshot || original.value.revision !== d.revision)
})
const same = (a: Draft | undefined, b: Draft) => JSON.stringify(a) === JSON.stringify(b)
const dirty = (c: DrawConfig) => !same(drafts.value[c.pool], editDraw(c))
// The server permits a switch-off despite invalid members only if nothing else changed.
const onlyDisable = computed(() => original.value?.enabled && same(draft.value, editDraw({ ...original.value, enabled:false })))
function confirmLeave() {
  return !saving.value && (!data.value?.configs.some(dirty) || window.confirm('放弃未发布的卡池修改？'))
}
defineExpose({ confirmLeave })

async function load(keepDrafts = false) {
  if (!keepDrafts && !confirmLeave()) return
  busy.value = true
  error.value = ''
  if (!keepDrafts) notice.value = ''
  try {
    const next = await request<DrawAdmin>('/draw')
    for (const c of next.configs) {
      const old = data.value?.configs.find(o => o.pool === c.pool)
      if (!keepDrafts || !next.can_write || !old || (!dirty(old) && !conflicts.value.has(c.pool))) {
        drafts.value[c.pool] = editDraw(c)
        conflicts.value.delete(c.pool)
      }
    }
    data.value = next
  } catch (e) {
    error.value = (e as Error).message
    if ((e as { status?: number }).status === 403) data.value = undefined
  } finally { busy.value = false }
}
onMounted(() => load())

async function publish() {
  if (!writable.value || busy.value || stale.value || !checked.value || (checked.value.error && !onlyDisable.value)) return
  const input = checked.value.config
  if (!window.confirm(`确认发布${pools[input.pool]}配置？${input.enabled ? '' : '发布后将停用该池。'}`)) return
  saving.value = busy.value = true
  error.value = notice.value = ''
  try {
    const saved = await request<DrawConfig>('/draw','PUT',input)
    drafts.value[saved.pool] = editDraw(saved)
    Object.assign(original.value!, saved)
    notice.value = `${pools[saved.pool]}已发布，版本 ${saved.revision}`
    await load(true)
  } catch (e) {
    const { status, message } = e as Error & { status?: number }
    if (status === 409) conflicts.value.add(input.pool)
    else error.value = message
    if (status === 403) data.value = undefined
  } finally { saving.value = busy.value = false }
}
</script>

<template>
  <main class="page-content draw">
    <div class="page-heading">
      <div><h1>抽卡管理</h1><p>各卡池独立发布，价格单位为点券。{{ data && !writable ? '当前为只读权限' : '' }}</p></div>
      <div class="tools">
        <el-button :disabled="busy" @click="load()">重新加载</el-button>
        <el-button v-if="writable && draft" type="primary" :disabled="busy || stale || (!!checked?.error && !onlyDisable)" @click="publish">发布配置</el-button>
      </div>
    </div>
    <nav v-if="data" class="tools">
      <el-button v-for="(label,key) in tabs" :key="key" :type="tab === key ? 'primary' : 'default'" :disabled="busy" @click="tab = key; search = ''">{{ label }}</el-button>
    </nav>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="stale" role="alert">卡池版本或球员目录快照已失效，草稿已保留。请重新加载并复核分档后再发布。</p>
    <template v-if="data">
      <section v-if="tab === 'records' || tab === 'stats' || tab === 'audit'" class="panel"><DrawReports :key="tab" :kind="tab" /></section>
      <fieldset v-else-if="draft && checked" :key="draft.pool" class="panel" :disabled="busy || !writable">
        <div class="tools">
          <strong>配置版本 {{ draft.revision }}{{ original && dirty(original) ? ' · 未发布' : '' }}</strong>
          <label>名称 <input name="name" v-model="draft.name" /></label>
          <label>单抽 <input type="number" name="single_price" v-model.number="draft.single_price" /></label>
          <label>十连 <input type="number" name="ten_price" v-model.number="draft.ten_price" /></label>
          <label><input type="checkbox" v-model="draft.enabled" /> 启用</label>
        </div>
        <p v-if="data.diagnostics[draft.pool]" class="warning">{{ data.diagnostics[draft.pool] }}</p>
        <h3>概率合计 {{ percent(checked.total) }}% · {{ checked.total }} / 10000</h3>
        <p v-if="checked.error" role="alert">{{ checked.error }}{{ onlyDisable ? '（仅停用原配置，可发布）' : '' }}</p>
        <div class="columns">
          <section>
            <h3>评分区间</h3>
            <div v-for="(b,i) in draft.bands" :key="i" class="tools band">
              <input type="number" aria-label="最低分" v-model.number="b.min" /> 至 <input type="number" aria-label="最高分" v-model.number="b.max" />
              <label><input inputmode="decimal" name="band" aria-label="区间概率" v-model="b.percent" /> %</label>
              <span>有效 {{ checked.counts[i] }} 人</span>
              <el-button v-if="writable" text type="danger" @click="draft.bands.splice(i,1)">删除</el-button>
            </div>
            <el-button v-if="writable" :disabled="draft.bands.length >= 20" @click="draft.bands.push({ min:80,max:99,percent:'0.00' })">新增区间</el-button>
          </section>
          <section>
            <h3>独立概率 · 不参与区间分配</h3>
            <div v-for="(s,i) in draft.specials" :key="i" class="tools">
              <select v-model="s.version_id" aria-label="独立版本">
                <option v-if="!selected.has(s.version_id) || !available.has(s.version_id)" :value="s.version_id">#{{ s.version_id }} 不可用</option>
                <option v-for="o in selectedOptions" :key="o.version_id" :value="o.version_id">#{{ o.version_id }} {{ o.name }}</option>
              </select>
              <label><input inputmode="decimal" name="special" aria-label="独立概率" v-model="s.percent" /> %</label>
              <el-button v-if="writable" text type="danger" @click="draft.specials.splice(i,1)">删除</el-button>
            </div>
            <el-button v-if="writable" :disabled="!remaining.length" @click="draft.specials.push({ version_id:remaining[0].version_id,percent:'0.00' })">新增独立版本</el-button>
          </section>
        </div>
        <h3>版本白名单 · 已选 {{ selected.size }} 个</h3>
        <div v-if="writable" class="tools">
          <input type="search" v-model="search" placeholder="版本 ID、姓名、位置或评分" />
          <el-button @click="selectVersions(true)">选中筛选结果</el-button>
          <el-button @click="selectVersions(false)">移除筛选结果</el-button>
        </div>
        <div class="versions">
          <label v-for="id in missing" :key="id" class="warning"><input type="checkbox" checked :value="id" @change="selectVersions(false,id)" /> #{{ id }} 已失效</label>
          <label v-for="o in filtered" :key="o.version_id"><input type="checkbox" :checked="selected.has(o.version_id)" :value="o.version_id" @change="selectVersions(!selected.has(o.version_id),o.version_id)" /> #{{ o.version_id }} {{ o.name }} · {{ o.position }} / {{ o.rating }}</label>
        </div>
      </fieldset>
    </template>
  </main>
</template>

<style>
.draw {
  & .panel { min-width:0; padding:20px; margin:16px 0 }
  & .tools, & .page-heading { display:flex; align-items:center; gap:12px; flex-wrap:wrap }
  & .tools { margin-bottom:12px }
  & .tools .el-button { margin-left:0 }
  & input:not([type=checkbox]), & select { max-width:100%; border:1px solid #d5ded8; border-radius:6px; height:36px; padding:0 8px; font:inherit; color:#243b2c; background:white }
  & input[type=number] { width:125px }
  & .band input[type=number], & input[inputmode=decimal] { width:80px }
  & h3 { margin:18px 0 }
  & .columns, & .versions { display:grid; gap:16px; grid-template-columns:repeat(auto-fit,minmax(min(100%,440px),1fr)) }
  & .columns section, & .versions { background:#f6faf7; padding:0 16px 16px; border-radius:8px; min-width:0 }
  & .versions { grid-template-columns:repeat(auto-fill,minmax(min(100%,260px),1fr)); max-height:360px; overflow:auto; padding-top:16px }
  & .warning, & [role=alert] { color:#ad3729 }
}
</style>
