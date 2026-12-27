<script setup lang="ts">
import { can } from '../access'
import NationFace from '../components/NationFace.vue'
import PortraitPicker from '../components/PortraitPicker.vue'
import type { PortraitPair } from '../types'
import PortraitReview from '../components/PortraitReview.vue'
import { missing, usePortraitReview } from '../portraitReview'
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { deletePlayer, getPlayer, getPlayerCountries, getPositions, listPlayers, request } from '../api'
import type { PlayerQuery, PlayerRecord, PositionOption } from '../types'
import { playerTypeByQuality, playerTypes, qualities, skillLabels } from '../types'
import { groupPositions } from '../validation'
import PlayerEditor from '../components/PlayerEditor.vue'
import Resistance from '../components/Resistance.vue'
import AttributeDetails from '../components/AttributeDetails.vue'
import AttributeReport from '../components/AttributeReport.vue'
import EquipmentEditor from '../components/EquipmentEditor.vue'
import { sourceLabel } from '../attributes'
const equipmentOpen = ref(false)
const reportOpen = ref(false)
const hiddenPlayer = ref<{ id: number; name: string }>()
async function growth(row: PlayerRecord) {
  if (!can('players.edit')) return
  const path = `/players/${row.id}/growth`
  try {
    const { factor } = await request<{factor:number}>(path)
    const { value } = await ElMessageBox.prompt('仅调整等级成长，范围 0.01～5.00，不改变基础属性和强化。', `${row.name} · 定制成长`, {
      inputValue:(factor/100).toFixed(2), inputValidator:v=> /^\d(\.\d{1,2})?$/.test(v) && +v>0 && +v<=5 || '请输入 0.01～5.00，最多两位小数',
      confirmButtonText:'保存',cancelButtonText:'取消'
    })
    if (!can('players.edit')) return
    await request(path,'PUT',{factor:Math.round(Number(value)*100)})
    ElMessage.success('成长系数已保存')
  } catch (e) { if (e instanceof Error) ElMessage.error(e.message) }
}

const emptyFilters = () => ({ keyword: '', quality: undefined as number | undefined, position: '', country: '', player_type: undefined as PlayerQuery['player_type'], missing_portrait:undefined as 1|undefined })
const filters = reactive(emptyFilters())
const countries = ref<string[]>([])
const clubs = ref<string[]>([])
const nextId = ref(0)
const countriesError = ref('')
let countriesRequest = 0
const query = ref<PlayerQuery>({ page: 1, page_size: 20 })
const rows = ref<PlayerRecord[]>([])
const positions = ref<PositionOption[]>([])
const groups = computed(() => groupPositions(positions.value))
const total = ref(0)
const loading = ref(false)
const error = ref('')
const positionsError = ref('')
const editorOpen = ref(false)
const selectedId = ref<number | null>(null)
const deleting = ref<number | null>(null)
let requestId = 0
let alive = true
const quality = (value: number) => qualities.find(q => q.value === value)
const filtered = computed(() => !!(query.value.keyword || query.value.quality || query.value.position || query.value.country || query.value.player_type || query.value.missing_portrait))
const {results,search:matchPhotos}=usePortraitReview()
const portraitRow=ref<PlayerRecord>(), batch=ref<PlayerRecord[]>([])
async function reviewMissing(){
  if (!can('players.portrait')) return
  loading.value=true
  try {
    const data=await listPlayers({...query.value,page:1,page_size:50,missing_portrait:1})
    if(!alive)return
    batch.value=data.items.filter(missing)
    if(!batch.value.length){ElMessage.info('当前查询范围内没有缺少头像的球员');return}
    if(data.total>50)ElMessage.info('本批审核前 50 人，可按国籍或姓名缩小范围')
    void matchPhotos(batch.value)
  }catch(e){ElMessage.error((e as Error).message)}finally{loading.value=false}
}
async function bindPortrait(row:PlayerRecord,file:string,pair?:PortraitPair){
  if (!can('players.portrait')) throw new Error('没有修改头像的权限')
  await request(`/players/${row.id}/portrait`,'PUT',{file,previous:row.portrait_file,
    pair_id:pair?.id ?? '',previous_pair_id:row.portrait_pair?.id ?? '',previous_default:row.portrait_default})
}
const latestPortrait=ref<PlayerRecord>()
function confirmPortrait(){
  const row=latestPortrait.value ?? portraitRow.value
  return !!row && ((!latestPortrait.value && missing(row)) || window.confirm(`确认替换 ${row.name}（#${row.id}）${latestPortrait.value?'刚更新的':'现有'}头像？`))
}
async function replacePortrait(file:string,pair?:PortraitPair){
  const row=latestPortrait.value ?? portraitRow.value!
  try {await bindPortrait(row,file,pair)}
  catch(e){
    if((e as {status?:number}).status===409){
      const fresh=await getPlayer(row.id)
      if(fresh.id===row.id && portraitRow.value?.id===row.id){
        latestPortrait.value=fresh
        throw new Error('头像已变化，已读取最新资料。请重新确认是否替换。')
      }
    }
    throw e
  }
  ElMessage.success('头像已更新')
  void reload()
}

async function loadCountries() {
  const current = ++countriesRequest
  nextId.value = 0
  try {
    const result = await getPlayerCountries()
    if (!alive || current !== countriesRequest) return
    countries.value = result.items
    clubs.value = result.clubs
    nextId.value = result.next_id
    countriesError.value = ''
  } catch (failure) {
    if (alive && current === countriesRequest) countriesError.value = failure instanceof Error ? failure.message : '国籍、俱乐部和版本编号加载失败'
  }
}

async function loadPositions() {
  positionsError.value = ''
  try { const result = await getPositions(); if (alive) positions.value = result }
  catch (failure) { if (alive) positionsError.value = failure instanceof Error ? failure.message : '位置字典加载失败' }
}
async function reload() {
  const current = ++requestId
  loading.value = true; error.value = ''
  try {
    const result = await listPlayers({ ...query.value })
    if (current !== requestId || !alive) return
    const lastPage = Math.max(1, Math.ceil(result.total / query.value.page_size))
    if (query.value.page > lastPage) { query.value = { ...query.value, page: lastPage }; await reload(); return }
    rows.value = result.items; total.value = result.total
  } catch (failure) {
    if (current !== requestId || !alive) return
    rows.value = []; total.value = 0
    error.value = failure instanceof Error ? failure.message : '加载球员失败，请重试'
  } finally { if (current === requestId && alive) loading.value = false }
}
function search() {
  query.value = { ...filters, page: 1, page_size: query.value.page_size, keyword: filters.keyword.trim() }
  void reload()
}
function reset() { Object.assign(filters, emptyFilters()); query.value = { page: 1, page_size: query.value.page_size }; void reload() }
function changePage(page: number) { query.value = { ...query.value, page }; void reload() }
function changeSize(page_size: number) { query.value = { ...query.value, page: 1, page_size }; void reload() }
function edit(id: number | null) { selectedId.value = id; editorOpen.value = true }
function refresh() { void loadCountries(); void reload() }
function saved() { ElMessage.success('球员资料已保存'); refresh() }
async function remove(row: PlayerRecord) {
  if (deleting.value !== null || !row.deletable) return
  try { await ElMessageBox.confirm(`确定删除「${row.name}」版本 #${row.id} 吗？删除后无法恢复，版本编号仍保留，不能复用。`, '删除球员版本', { type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消', confirmButtonClass: 'el-button--danger' }) }
  catch { return }
  if (!alive) return
  deleting.value = row.id
  try {
    if (!can('players.delete')) return
    await deletePlayer(row.id)
    if (!alive) return
    const page = Math.max(1, Math.min(query.value.page, Math.ceil(Math.max(0, total.value - 1) / query.value.page_size)))
    query.value = { ...query.value, page }
    ElMessage.success('球员版本已删除'); void loadCountries(); await reload()
  } catch (failure) { if (alive) ElMessage.error(failure instanceof Error ? failure.message : '删除失败，请重试') }
  finally { if (alive) deleting.value = null }
}
onMounted(() => { void loadPositions(); refresh() })
onBeforeUnmount(() => { alive = false; requestId++ })
</script>

<template>
  <main class="page-content">
    <div class="page-heading"><div><h1>球员信息</h1><p>统一管理初始 926 个球员版本和后台新增版本。</p></div>
      <el-space wrap>
        <el-button v-if="can('players.portrait')" :disabled="loading" title="按当前查询条件向外部图库查询球员姓名或编号，最多 50 人" @click="reviewMissing">批量补全头像（联网）</el-button>
        <el-button @click="reportOpen = true">导入预览</el-button>
        <el-button v-if="can('items.view')" @click="equipmentOpen = true">装备属性</el-button>
        <el-button type="primary" :disabled="positions.length === 0 || !nextId" v-if="can('players.create')" data-test="add-player" @click="edit(null)"><span class="button-plus" aria-hidden="true">＋</span>新增球员</el-button>
      </el-space>
    </div>
    <el-dialog v-if="can('items.view')" v-model="equipmentOpen" title="装备属性" width="min(780px,96vw)" destroy-on-close :close-on-click-modal="false"><EquipmentEditor /></el-dialog>
    <el-dialog v-model="reportOpen" title="属性导入预览" width="min(780px,96vw)" destroy-on-close><AttributeReport /></el-dialog>
    <el-alert v-if="positionsError" :title="positionsError" type="error" :closable="false" class="form-error" show-icon><el-button text type="primary" @click="loadPositions">重新加载位置字典</el-button></el-alert>
    <el-alert v-if="countriesError" :title="countriesError" type="error" :closable="false" class="form-error" show-icon><el-button text type="primary" @click="loadCountries">重新加载国籍、俱乐部与编号</el-button></el-alert>
    <PortraitPicker v-if="portraitRow && can('players.portrait')" :key="portraitRow.id" :version-id="portraitRow.id" :name="portraitRow.name" :country="portraitRow.country"
      :file="portraitRow.portrait_file" :pair="portraitRow.portrait_pair" :rating="portraitRow.rating" :position="portraitRow.positions[0]" :quality="portraitRow.quality"
      :confirm-replace="confirmPortrait" :bind="replacePortrait" @saved="portraitRow=undefined" @close="portraitRow=undefined;latestPortrait && reload()">
      <template #conflict><div v-if="latestPortrait">当前头像：<NationFace :player="latestPortrait" thumbnail /> {{latestPortrait.name}}（#{{latestPortrait.id}}）</div></template>
    </PortraitPicker>
    <PortraitReview v-if="batch.length && can('players.portrait')" :rows="batch" :results="results" :save="bindPortrait" @close="batch=[];matchPhotos([]);reload()" />
    <section class="panel filter-panel" aria-label="球员查询">
      <form class="filter-row" @submit.prevent="search">
        <div class="filter-field search-field"><label for="filter-keyword">球员搜索</label><el-input id="filter-keyword" v-model="filters.keyword" placeholder="搜索球员姓名 / 版本代码" clearable :maxlength="64"><template #prefix><svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5" stroke="currentColor" stroke-width="1.6"/><path d="m16 16 4 4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg></template></el-input></div>
        <div class="filter-field"><label for="filter-quality">品质</label><el-select id="filter-quality" v-model="filters.quality" placeholder="全部品质" clearable data-test="filter-quality"><el-option v-for="q in qualities" :key="q.value" :label="q.label" :value="q.value" /></el-select></div>
        <div class="filter-field"><label for="filter-position">场上位置</label><el-select id="filter-position" v-model="filters.position" placeholder="全部位置" clearable data-test="filter-position"><el-option-group v-for="group in groups" :key="group.name" :label="group.name"><el-option v-for="item in group.items" :key="item.code" :label="`${item.name} ${item.code}`" :value="item.code" /></el-option-group></el-select></div>
        <div class="filter-field"><label for="filter-country">国籍</label><el-select id="filter-country" v-model="filters.country" placeholder="全部国籍" clearable filterable data-test="filter-country"><el-option v-for="country in countries" :key="country" :value="country" /></el-select></div>
        <div class="filter-field"><label for="filter-player-type">球员类型</label><el-select id="filter-player-type" v-model="filters.player_type" placeholder="全部类型" clearable data-test="filter-player-type"><el-option v-for="(label, key) in playerTypes" :key="key" :label="label" :value="key" /></el-select></div>
        <div class="filter-actions"><el-checkbox :model-value="filters.missing_portrait===1" @change="filters.missing_portrait=$event?1:undefined">缺少头像</el-checkbox><el-button type="primary" native-type="submit" data-test="search">查询</el-button><el-button data-test="reset" @click="reset">重置</el-button></div>
      </form>
    </section>
    <section class="panel table-panel" aria-label="球员资料列表">
      <div class="table-heading"><h2>球员列表 <span class="count-badge">{{ total }} 个版本</span></h2><div><span class="table-hint">按版本编号排序</span><el-button text data-test="refresh" aria-label="刷新球员列表" @click="refresh"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M20 7v5h-5M4 17v-5h5m10.4-3a8 8 0 0 0-13-3L4 9m16 6-2.4 3a8 8 0 0 1-13-3" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg></el-button></div></div>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="table-error" />
      <div v-loading="loading" class="table-wrap">
        <el-table :data="rows" row-key="id" :empty-text="loading ? '正在加载球员资料…' : error ? '加载失败，请点击刷新重试' : filtered ? '没有匹配的球员，请调整筛选条件' : '暂无球员，点击右上角新增'" style="width:100%">
          <el-table-column prop="id" label="版本编号" width="90"><template #default="{ row }"><span class="mono">#{{ row.id }}</span></template></el-table-column>
          <el-table-column label="球员" min-width="174"><template #default="{ row }"><div class="player-name-cell"><button v-if="can('players.portrait')" type="button" class="portrait-button" :aria-label="`设置${row.name}头像`" title="选择或上传头像" @click="latestPortrait=undefined;portraitRow=row"><NationFace :player="row" thumbnail /></button><NationFace v-else :player="row" thumbnail /><div><strong>{{ row.name }}</strong><small>{{ row.code }}</small></div></div></template></el-table-column>
          <el-table-column prop="player_id" label="球员编号" width="86"><template #default="{ row }"><span class="mono">{{ row.player_id }}</span></template></el-table-column>
          <el-table-column label="品质" width="90"><template #default="{ row }"><span class="quality-badge" :style="{ color: quality(row.quality)?.color }">{{ quality(row.quality)?.label }}</span></template></el-table-column>
          <el-table-column label="球员类型" width="96"><template #default="{ row }">{{ playerTypes[playerTypeByQuality[row.quality]] }}</template></el-table-column>
          <el-table-column label="位置名称" min-width="160"><template #default="{ row }">{{ row.position_names.join(' / ') }}</template></el-table-column>
          <el-table-column label="英文缩写" min-width="130"><template #default="{ row }"><span class="position-code">{{ row.position_abbreviation }}</span></template></el-table-column>
          <el-table-column label="评分" width="68"><template #default="{ row }"><span class="rating">{{ row.rating }}</span></template></el-table-column>
          <el-table-column label="基础属性" min-width="240"><template #default="{ row }"><AttributeDetails :title="`查看 · ${sourceLabel(row.attribute_source)}`" :values="row.base_attributes" :totals="row.base_stats" /></template></el-table-column>
          <el-table-column label="等级" width="96"><template #default="{ row }"><span class="mono">{{ row.level === null ? '未提供' : `LV.${row.level}` }}</span></template></el-table-column>
          <el-table-column label="技能 / 强化门槛" min-width="190"><template #default="{ row }: { row: PlayerRecord }">
            <div v-if="row.skill">{{ row.skill }}<span v-if="row.skill_level !== null"> +{{ row.skill_level }}</span></div>
            {{ skillLabels[row.skill_status] }}
          </template></el-table-column>
          <el-table-column label="源 ID（只读）" min-width="170" show-overflow-tooltip><template #default="{ row }">{{ row.source_id || '无' }}</template></el-table-column>
          <el-table-column prop="country" label="国籍" width="92" />
          <el-table-column prop="club" label="俱乐部" min-width="120" show-overflow-tooltip />
          <el-table-column label="操作" width="240" fixed="right"><template #default="{ row }"><el-button link type="primary" v-if="can('players.edit')" :data-test="`edit-${row.id}`" @click="edit(row.id)">编辑</el-button><el-button link type="primary" @click="hiddenPlayer = row">抵抗率</el-button><el-button v-if="can('players.edit') && [5,6,8].includes(row.quality)" link type="primary" @click="growth(row)">成长</el-button><el-tooltip v-if="can('players.delete')" :disabled="row.deletable" :content="row.delete_reason" placement="top"><span :title="row.delete_reason"><el-button link type="danger" :disabled="!row.deletable || deleting !== null" :loading="deleting === row.id" :data-test="`delete-${row.id}`" @click="remove(row)">删除</el-button></span></el-tooltip></template></el-table-column>
        </el-table>
      </div>
      <div class="table-pagination"><span>共 {{ total }} 条{{ filtered ? '匹配' : '球员版本' }}资料</span><el-pagination background :current-page="query.page" :page-size="query.page_size" :total="total" :page-sizes="[10, 20, 50]" layout="sizes, prev, pager, next" @current-change="changePage" @size-change="changeSize" /></div>
    </section>
    <p class="page-notice"><svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><circle cx="10" cy="10" r="7.5" stroke="currentColor"/><path d="M10 9v5m0-8v1" stroke="currentColor" stroke-linecap="round"/></svg>修改公共资料不会增减玩家资产。已被球员、卡片、发放记录或初始化和发卡配置引用的版本不能删除。</p>
    <PlayerEditor v-if="can(selectedId === null ? 'players.create' : 'players.edit')" v-model="editorOpen" :player-id="selectedId" :positions="positions" :countries="countries" :clubs="clubs" :next-id="nextId" @saved="saved" />
    <el-dialog title="隐藏属性 · 抵抗率" :model-value="!!hiddenPlayer" width="min(460px,95vw)" @close="hiddenPlayer = undefined">
      <Resistance v-if="hiddenPlayer" :key="hiddenPlayer.id" :id="hiddenPlayer.id" :name="hiddenPlayer.name" />
    </el-dialog>
  </main>
</template>
