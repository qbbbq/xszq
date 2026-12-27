<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { getPositions } from '../api'
import type { PositionOption } from '../types'
import { copyFormation, deleteFormation, formationOptions, formationPlaces, getFormation, listFormations, saveFormation } from '../formations/api'
import type { Formation, FormationOption, FormationQuery, Place } from '../formations/types'
import { scopeLabel, statLabel } from '../formations/types'
import { toFormationInput, validPlaces } from '../formations/rules'
import FormationEditor from '../formations/FormationEditor.vue'
import FormationPreview from '../formations/FormationPreview.vue'

const filters = reactive({ keyword: '', enabled: undefined as boolean | undefined })
const query = ref<FormationQuery>({ page: 1, page_size: 20 })
const rows = ref<Formation[]>([])
const total = ref(0)
const loading = ref(false)
const error = ref('')
const mutationError = ref('')
const positions = ref<PositionOption[]>([])
const places = ref<Place[]>([])
const placesError = ref('')
const placesLoading = ref(false)
const options = ref<FormationOption[]>([])
const positionsReady = ref(false)
const optionsReady = ref(false)
const positionsLoading = ref(false)
const optionsLoading = ref(false)
const positionsError = ref('')
const optionsError = ref('')
const editorOpen = ref(false)
const previewOpen = ref(false)
const selectedId = ref<number | null>(null)
const editor = ref<InstanceType<typeof FormationEditor> | null>(null)
type Action = 'copy' | 'toggle' | 'delete'
const mutation = ref<{ id: number; action: Action } | null>(null)
const busy = computed(() => mutation.value !== null || editorOpen.value || previewOpen.value)
const ready = computed(() => positionsReady.value && optionsReady.value && places.value.length > 0)
const filtered = computed(() => !!query.value.keyword || query.value.enabled !== undefined)
let alive = true
let requestId = 0
let positionsRequestId = 0
let optionsRequestId = 0
let confirming = false

async function loadPlaces() {
  if (placesLoading.value) return
  placesLoading.value = true
  placesError.value = ''
  try {
    const items = await formationPlaces()
    if (!alive) return
    if (!validPlaces(items)) throw new Error('固定位置字典不完整，请重新加载')
    places.value = [...items].sort((a, b) => a.row - b.row || a.column - b.column)
  } catch (failure) {
    if (alive) placesError.value = failure instanceof Error && failure.message || '固定站位加载失败'
  } finally { if (alive) placesLoading.value = false }
}
async function loadPositions() {
  const current = ++positionsRequestId
  positionsLoading.value = true; positionsReady.value = false; positionsError.value = ''
  try {
    const result = await getPositions()
    if (!alive || current !== positionsRequestId) return
    positions.value = result
    positionsReady.value = result.length > 0
    if (!result.length) positionsError.value = '位置字典为空，请重新加载'
  } catch (failure) {
    if (alive && current === positionsRequestId) positionsError.value = failure instanceof Error ? failure.message : '位置字典加载失败'
  } finally { if (alive && current === positionsRequestId) positionsLoading.value = false }
}
async function loadOptions() {
  const current = ++optionsRequestId
  optionsLoading.value = true; optionsReady.value = false; optionsError.value = ''
  try {
    const result = await formationOptions()
    if (!alive || current !== optionsRequestId) return
    options.value = result; optionsReady.value = true
  } catch (failure) {
    if (alive && current === optionsRequestId) optionsError.value = failure instanceof Error ? failure.message : '阵型选项加载失败'
  } finally { if (alive && current === optionsRequestId) optionsLoading.value = false }
}
async function reload() {
  if (!alive) return
  const current = ++requestId
  const requested = { ...query.value }
  loading.value = true; error.value = ''
  try {
    const result = await listFormations(requested)
    if (!alive || current !== requestId) return
    const lastPage = Math.max(1, Math.ceil(result.total / requested.page_size))
    if (requested.page > lastPage) { query.value = { ...requested, page: lastPage }; await reload(); return }
    rows.value = result.items; total.value = result.total
  } catch (failure) {
    if (!alive || current !== requestId) return
    rows.value = []; total.value = 0
    error.value = failure instanceof Error ? failure.message : '阵型列表加载失败，请重试'
  } finally { if (alive && current === requestId) loading.value = false }
}
async function refresh() {
  if (!alive || busy.value) return
  await Promise.all([reload(), loadOptions()])
}
function search() {
  if (busy.value) return
  query.value = { page: 1, page_size: query.value.page_size, keyword: filters.keyword.trim(), enabled: filters.enabled }
  void reload()
}
function reset() {
  if (busy.value) return
  filters.keyword = ''; filters.enabled = undefined
  query.value = { page: 1, page_size: query.value.page_size }; void reload()
}
function changePage(page: number) {
  if (busy.value || page === query.value.page) return
  query.value = { ...query.value, page }; void reload()
}
function changeSize(page_size: number) {
  if (busy.value || page_size === query.value.page_size) return
  query.value = { ...query.value, page: 1, page_size }; void reload()
}
function edit(id: number | null) {
  if (!alive || busy.value || !ready.value) return
  selectedId.value = id; editorOpen.value = true
}
function preview() {
  if (!alive || busy.value || !optionsReady.value || !options.value.length) return
  previewOpen.value = true
}
async function saved() {
  if (!alive) return
  ElMessage.success('阵型模板已保存')
  await Promise.all([reload(), loadOptions()])
}
function deleteReason(row: Formation) {
  return row.referenced_by.length ? `被以下模板的克制规则引用，不能删除：${row.referenced_by.map(source => `${source.name} #${source.id}`).join('、')}。请先解除引用。` : ''
}
function summary(row: Formation) {
  const bonuses = row.bonuses.map(rule => `${scopeLabel(rule.scope)}${statLabel(rule.stat)} +${rule.percent}%`)
  const counters = row.counters.map(rule => `克制 ${options.value.find(option => option.id === rule.target_formation_id)?.name ?? `#${rule.target_formation_id}`}：${scopeLabel(rule.scope)}${statLabel(rule.stat)} -${rule.percent}%`)
  const count = new Set(row.counters.map(rule => rule.target_formation_id)).size
  return `克制目标 ${count} 个；${[...bonuses, ...counters].join('；') || '未设置增益或克制'}`
}
async function mutate(row: Formation, action: Action) {
  if (!alive || busy.value || (action === 'delete' && row.referenced_by.length)) return
  // The lock includes the confirmation wait, not just the subsequent request.
  mutation.value = { id: row.id, action }; mutationError.value = ''
  const verb = action === 'copy' ? '复制' : action === 'delete' ? '删除' : row.enabled ? '停用' : '启用'
  const detail = action === 'copy' ? '将创建一个新名称的副本，复制默认停用。' : action === 'delete' ? '删除后无法恢复，被其他模板或球队引用时服务端将拒绝删除。' : '停用后，使用该阵型的球队需要重新布阵才能参赛。'
  try {
    confirming = true
    try { await ElMessageBox.confirm(`确定${verb}「${row.name}」吗？${detail}`, `${verb}阵型模板`, { type: 'warning', confirmButtonText: `确认${verb}`, cancelButtonText: '取消', ...(action === 'delete' ? { confirmButtonClass: 'el-button--danger' } : {}) }) }
    catch { return }
    finally { confirming = false }
    if (!alive || !can(action === 'copy' ? 'formations.create' : action === 'delete' ? 'formations.delete' : 'formations.edit')) return
    if (action === 'copy') {
      const result = await copyFormation(row.id)
      if (!alive) return
      ElMessage.success(`已复制为「${result.name}」（默认停用）`)
    } else if (action === 'delete') {
      await deleteFormation(row.id)
      if (!alive) return
      query.value = { ...query.value, page: Math.max(1, Math.min(query.value.page, Math.ceil(Math.max(0, total.value - 1) / query.value.page_size))) }
      ElMessage.success('阵型模板已删除')
    } else {
      const latest = await getFormation(row.id)
      if (!alive) return
      const input = toFormationInput(latest)
      input.enabled = !row.enabled
      await saveFormation(row.id, input)
      if (!alive) return
      ElMessage.success(`阵型模板已${verb}`)
    }
    await Promise.all([reload(), loadOptions()])
  } catch (failure) { if (alive) mutationError.value = failure instanceof Error ? failure.message : `${verb}失败，请重试` }
  finally { if (alive) mutation.value = null }
}
async function confirmLeave(): Promise<boolean> {
  if (!alive || mutation.value !== null) return false
  return editorOpen.value ? (await editor.value?.confirmLeave()) ?? false : true
}
defineExpose({ confirmLeave })
onMounted(() => { void loadPlaces(); void loadPositions(); void loadOptions(); void reload() })
onBeforeUnmount(() => {
  alive = false; requestId++; positionsRequestId++; optionsRequestId++
  if (confirming || editorOpen.value) ElMessageBox.close()
})
</script>

<template>
  <main class="page-content">
    <div class="page-heading">
      <div><h1>阵型模板</h1><p>管理七人站位、阵型增益与克制规则。友谊赛和玩家挑战赛使用开赛时的配置。</p></div>
      <div class="filter-row"><el-button data-test="preview" :disabled="busy || !optionsReady || !options.length" @click="preview">双阵型预览</el-button><el-button type="primary" v-if="can('formations.create')" data-test="add-formation" :disabled="busy || !ready" @click="edit(null)"><span class="button-plus" aria-hidden="true">+</span>新增阵型</el-button></div>
    </div>
    <el-alert v-if="placesError" :title="placesError" type="error" :closable="false" show-icon class="form-error"><el-button text type="primary" data-test="retry-places" @click="loadPlaces">重新加载固定位置</el-button></el-alert>
    <el-alert v-if="positionsError" :title="positionsError" type="error" :closable="false" show-icon class="form-error"><el-button text type="primary" data-test="retry-positions" :loading="positionsLoading" @click="loadPositions">重新加载位置字典</el-button></el-alert>
    <el-alert v-if="optionsError" :title="optionsError" type="error" :closable="false" show-icon class="form-error"><el-button text type="primary" data-test="retry-options" :loading="optionsLoading" @click="loadOptions">重新加载阵型选项</el-button></el-alert>
    <el-alert v-if="mutationError" :title="mutationError" type="error" :closable="false" show-icon class="form-error" />
    <section class="panel filter-panel" aria-label="阵型查询">
      <form class="filter-row" @submit.prevent="search">
        <div class="filter-field search-field"><label for="formation-keyword">阵型搜索</label><el-input id="formation-keyword" v-model="filters.keyword" :disabled="busy" placeholder="搜索阵型名称 / 说明" clearable :maxlength="64" /></div>
        <div class="filter-field"><label for="formation-enabled">启停状态</label><el-select id="formation-enabled" v-model="filters.enabled" :disabled="busy" :value-on-clear="undefined" placeholder="全部状态" clearable><el-option label="启用" :value="true" /><el-option label="停用" :value="false" /></el-select></div>
        <div class="filter-actions"><el-button type="primary" native-type="submit" data-test="search" :disabled="busy">查询</el-button><el-button data-test="reset" :disabled="busy" @click="reset">重置</el-button></div>
      </form>
    </section>
    <section class="panel table-panel" aria-label="阵型模板列表">
      <div class="table-heading"><h2>阵型列表 <span class="count-badge">{{ total }} 个模板</span></h2><div><span class="table-hint">按模板编号排序</span><el-button text data-test="refresh" :disabled="busy" aria-label="刷新阵型列表" @click="refresh">刷新</el-button></div></div>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="table-error" />
      <div v-loading="loading" class="table-wrap" :aria-busy="loading">
        <el-table :data="rows" row-key="id" :empty-text="loading ? '正在加载阵型模板...' : error ? '加载失败，请点击刷新重试' : filtered ? '没有匹配的阵型，请调整筛选条件' : '暂无阵型，点击右上角新增'" style="width:100%">
          <el-table-column label="名称" min-width="145"><template #default="{ row }"><strong>{{ row.name }}</strong><div class="mono">#{{ row.id }}</div></template></el-table-column>
          <el-table-column label="人数" min-width="215"><template #default="{ row }">后卫 {{ row.back_count }} / 中场 {{ row.midfield_count }} / 前锋 {{ row.front_count }}<div class="field-hint">门将 1，共 7 人</div></template></el-table-column>
          <el-table-column label="状态" width="90"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
          <el-table-column label="说明" min-width="180" show-overflow-tooltip><template #default="{ row }">{{ row.description || '暂无说明' }}</template></el-table-column>
          <el-table-column label="增益克制摘要" min-width="260" show-overflow-tooltip><template #default="{ row }">{{ summary(row) }}</template></el-table-column>
          <el-table-column label="操作" width="230" fixed="right"><template #default="{ row }">
            <el-button link type="primary" v-if="can('formations.edit')" :data-test="`edit-${row.id}`" :disabled="busy || !ready" @click="edit(row.id)">编辑</el-button>
            <el-button link type="primary" v-if="can('formations.create')" :data-test="`copy-${row.id}`" :disabled="busy" :loading="mutation?.id === row.id && mutation?.action === 'copy'" @click="mutate(row, 'copy')">复制</el-button>
            <el-button link :type="row.enabled ? 'warning' : 'success'" v-if="can('formations.edit')" :data-test="`toggle-${row.id}`" :disabled="busy" :loading="mutation?.id === row.id && mutation?.action === 'toggle'" @click="mutate(row, 'toggle')">{{ row.enabled ? '停用' : '启用' }}</el-button>
            <el-tooltip v-if="can('formations.delete')" :disabled="!row.referenced_by.length" :content="deleteReason(row)" placement="top"><span :title="deleteReason(row)"><el-button link type="danger" :data-test="`delete-${row.id}`" :title="deleteReason(row)" :disabled="busy || !!row.referenced_by.length" :loading="mutation?.id === row.id && mutation?.action === 'delete'" @click="mutate(row, 'delete')">删除</el-button></span></el-tooltip>
          </template></el-table-column>
        </el-table>
      </div>
      <div class="table-pagination"><span>共 {{ total }} 条{{ filtered ? '匹配' : '阵型模板' }}资料</span><el-pagination background :disabled="busy" :current-page="query.page" :page-size="query.page_size" :total="total" :page-sizes="[10, 20, 50]" layout="sizes, prev, pager, next" @current-change="changePage" @size-change="changeSize" /></div>
    </section>
    <p class="page-notice">修改规则不会改变历史战报。被球队或克制规则引用的模板不能删除。</p>
    <FormationEditor v-if="can(selectedId === null ? 'formations.create' : 'formations.edit')" ref="editor" v-model="editorOpen" :formation-id="selectedId" :places="places" :positions="positions" :options="options" @saved="saved" />
    <FormationPreview v-model="previewOpen" :options="options" />
  </main>
</template>
