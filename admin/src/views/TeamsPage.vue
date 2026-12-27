<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, reactive, ref } from 'vue'
import { request } from '../api'
import { ElMessageBox } from 'element-plus'
import TeamDetail, { type Squad } from './TeamDetail.vue'
import BotProfiles from './BotProfiles.vue'
import CardGrants from '../components/CardGrants.vue'
import type { Formation, Place } from '../formations/types'

interface Team { id: number; manager: string; club: string; is_bot: boolean; score: number; formation: string }
const props = defineProps<{ leaving?: boolean }>()
const recipient = ref<Team>()
const grants = ref<InstanceType<typeof CardGrants>>()
function openGrants(row: Team) {
  if (!can('teams.grant') && !can('teams.records')) return
  if (props.leaving || recipient.value || row.is_bot !== false || !Number.isSafeInteger(row.id) || row.id < 1) return
  recipient.value = { ...row }
}
defineExpose({ confirmLeave: () => grants.value?.confirmLeave() ?? true })
interface Option { id: number; name: string; enabled: boolean }
interface Result {
  id?: number
  error?: string
  draft?: Squad & { style: string; target: number; formation: Formation }
}
const styles = ['攻守均衡', '进攻强势', '防守铁壁', '中场控制', '边路突破', '巨星带队']
const options = ref<Option[]>([])
const range = ref(false)
const form = reactive({ low: 560, high: 630, quantity: 1, tolerance: 5, style: '', formation_id: 0, manager: '', club: '' })
const filters = reactive({ keyword: '', kind: '', low: '', high: '', formation_id: '' })
const page = ref(1), total = ref(0), teams = ref<Team[]>([])
const busy = ref(false), loading = ref(false), error = ref(''), listError = ref('')
const rows = ref<Result[]>([]), preview = ref('')
const places = ref<Place[]>([]), detail = ref<Squad>(), selected = ref<Team[]>([]), outcome = ref('')
const profiles = ref<{ ids: number[]; batch: boolean }>()
function openProfiles(targets: Team[], batch: boolean) {
  if (busy.value || loading.value || !targets.length || targets.length > 100 || targets.some(t => !t.is_bot)) return
  outcome.value = ''
  profiles.value = { ids: targets.map(t => t.id), batch }
}
async function profilesSaved(updated: number) {
  profiles.value = undefined
  outcome.value = `已更新 ${updated} 名电脑玩家资料。`
  await load(page.value)
  if (page.value > 1 && !teams.value.length) await load(page.value - 1)
}
async function showTeam(id: number) {
  if (busy.value) return
  busy.value = true; listError.value = ''
  try { detail.value = await request<Squad>(`/teams/${id}`) }
  catch (e) { listError.value = (e as Error).message }
  finally { busy.value = false }
}
async function reroll(index: number) {
  if (!can('teams.create')) return
  if (!preview.value || busy.value) return
  busy.value = true; error.value = ''
  try { rows.value = (await request<{ items: Result[] }>('/teams/reroll', 'POST', {request_id: preview.value, index})).items }
  catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
async function manage(remove: boolean, targets: Team[]) {
  if (busy.value || !targets.length || targets.some(t => !t.is_bot)) return
  const action = remove ? '删除' : '重新生成'
  const names = targets.length === 1 ? `「${targets[0]!.club}」` : `选中的 ${targets.length} 支电脑球队`
  const note = remove ? '删除后无法恢复。' : '保留球队身份和分数，替换七名首发及阵型。'
  busy.value = true
  try {
    await ElMessageBox.confirm(`确定${action}${names}？${note}`, `${action}电脑球队`, {type: 'warning', confirmButtonText: `确认${action}`, cancelButtonText: '取消'})
    if (!can(remove ? 'teams.delete' : 'teams.edit')) return
    const data = await request<{items:Result[]}>(`/teams/${remove ? 'delete' : 'regenerate'}`, 'POST', {ids: targets.map(t => t.id)})
    const failures = data.items.filter(r => r.error)
    outcome.value = `${action}成功 ${data.items.length-failures.length} 支，失败 ${failures.length} 支。` + failures.map(r => `#${r.id} ${r.error}`).join('；')
    await load(page.value)
    if (page.value > 1 && !teams.value.length) await load(page.value - 1)
  } catch (e) { if (e instanceof Error) listError.value = e.message }
  finally { busy.value = false }
}
let lastQuery = 0
let retry: { key: string; id: string } | undefined
const summary = computed(() => {
  const scores = rows.value.flatMap(r => r.draft ? [r.draft.score] : [])
  const n = scores.length
  const outcome = `${preview.value ? '待保存' : '已保存'} ${n} 支，失败 ${rows.value.length - n} 支`
  return n ? `${outcome} · 最低 ${Math.min(...scores)} 分，最高 ${Math.max(...scores)} 分，平均 ${(scores.reduce((a,b) => a+b, 0) / n).toFixed(1)} 分` : outcome
})
async function load(p = 1) {
  const seq = ++lastQuery
  const params = new URLSearchParams({ page: String(p) })
  for (const [k,v] of Object.entries(filters)) if (v !== '') params.set(k, String(v))
  loading.value = true; listError.value = ''
  try {
    const data = await request<{ items: Team[]; total: number }>(`/teams?${params}`)
    if (seq === lastQuery) { teams.value = data.items; total.value = data.total; page.value = p }
  } catch (e) { if (seq === lastQuery) listError.value = (e as Error).message }
  finally { if (seq === lastQuery) loading.value = false }
}
async function generate(mode: 'direct' | 'preview' | 'confirm') {
  if (!can('teams.create')) return
  if (busy.value) return
  error.value = ''
  const confirm = mode === 'confirm'
  const input = { ...form, high: range.value ? form.high : form.low, preview: mode === 'preview' }
  if (!confirm && (![input.low, input.high, input.quantity, input.tolerance].every(Number.isInteger) || input.low > input.high)) {
    error.value = '请填写整数分数、误差和数量，最低分不能超过最高分'; return
  }
  const key = JSON.stringify(input)
  const id = confirm ? preview.value : retry?.key === key ? retry.id : crypto.randomUUID()
  if (!id) return
  if (!confirm) retry = { key, id }
  busy.value = true
  try {
    const body = confirm ? { request_id: id } : { ...input, request_id: id }
    const res = await request<{ items: Result[] }>(confirm ? '/teams/confirm' : '/teams/generate', 'POST', body)
    rows.value = res.items
    preview.value = mode === 'preview' ? id : ''
    retry = undefined
    if (!preview.value) await load()
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(async () => {
  void load()
  try {
    const [forms, positions] = await Promise.all([request<{ items: Option[] }>('/formations/options'), request<{items: Place[]}>('/formations/places')])
    options.value = forms.items; places.value = positions.items
  }
  catch { error.value = '阵型列表加载失败，请刷新页面重试' }
})
</script>

<template>
  <main class="page-content teams">
    <div class="page-heading"><div><h1>玩家管理</h1><p>综合阵容分数为七名首发球员的评分之和，不含装备和阵型效果。</p></div></div>
    <section v-if="can('teams.create')" class="panel">
      <h2>生成电脑玩家</h2>
      <fieldset :disabled="busy">
        <div class="fields">
          <label>分数模式<select v-model="range"><option :value="false">固定分数</option><option :value="true">分数区间</option></select></label>
          <label>{{ range ? '最低分' : '综合阵容分数' }}<input v-model.number="form.low" type="number" min="7" max="6993" /></label>
          <label v-if="range">最高分<input v-model.number="form.high" type="number" min="7" max="6993" /></label>
          <label>生成数量（1～100）<input v-model.number="form.quantity" type="number" min="1" max="100" /></label>
        </div>
        <details><summary>高级设置</summary><div class="fields">
          <label>允许误差（±）<input v-model.number="form.tolerance" type="number" min="0" max="6993" /></label>
          <label>战术风格<select v-model="form.style"><option value="">随机选择</option><option v-for="s in styles" :key="s">{{ s }}</option></select></label>
          <label>使用阵型<select v-model="form.formation_id"><option :value="0">自动匹配</option><option v-for="o in options.filter(o => o.enabled)" :key="o.id" :value="o.id">{{ o.name }}</option></select></label>
          <label>经理人昵称<input v-model.trim="form.manager" maxlength="60" placeholder="随机生成" /></label>
          <label>球队名称<input v-model.trim="form.club" maxlength="60" placeholder="随机生成" /></label>
        </div></details>
      </fieldset>
      <div class="actions"><span>一键生成将直接保存，预览有效期为 15 分钟。</span>
        <el-button :disabled="busy" @click="generate('preview')">{{ preview ? '全部重新生成' : '生成预览' }}</el-button>
        <el-button v-if="preview" type="primary" :loading="busy" :disabled="!rows.some(r => r.draft)" @click="generate('confirm')">确认保存预览</el-button>
        <el-button v-else type="primary" data-test="generate" :loading="busy" @click="generate('direct')">一键生成</el-button>
        <el-button v-if="preview" :disabled="busy" @click="preview = ''; rows = []">取消预览</el-button>
      </div>
      <div v-if="rows.length" class="results"><strong aria-live="polite">{{ summary }}</strong>
        <template v-for="(row,i) in rows" :key="i">
          <div class="actions">
            <span v-if="row.draft">{{ i+1 }}. {{ row.draft.club }} · {{ row.draft.manager }} · {{ row.draft.style }} · {{ row.draft.formation.name }} · {{ row.draft.score }} 分（目标 {{ row.draft.target }}）</span>
            <p v-else role="alert">{{ i+1 }}. {{ row.error }}</p>
            <el-button v-if="row.draft" :disabled="busy" @click="detail = row.draft">查看阵容</el-button>
            <el-button v-if="preview" :disabled="busy" @click="reroll(i)">单队重抽</el-button>
          </div>
        </template>
      </div>
    </section>
    <section class="panel">
      <h2>玩家列表 <small>共 {{ total }} 名</small></h2>
      <form class="fields" @submit.prevent="load()">
        <input v-model.trim="filters.keyword" maxlength="64" placeholder="玩家 ID、经理人昵称或球队" aria-label="搜索玩家" />
        <select v-model="filters.kind" aria-label="玩家类型"><option value="">全部玩家</option><option value="human">真实玩家</option><option value="bot">电脑玩家</option></select>
        <select v-model="filters.formation_id" aria-label="按阵型筛选"><option value="">全部阵型</option><option v-for="o in options" :key="o.id" :value="o.id">{{ o.name }}</option></select>
        <input v-model="filters.low" type="number" min="0" max="6993" aria-label="最低分" placeholder="最低分" />
        <input v-model="filters.high" type="number" min="0" max="6993" aria-label="最高分" placeholder="最高分" />
        <el-button native-type="submit" :loading="loading">查询</el-button>
      </form>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="listError" role="alert">{{ listError }}</p>
      <div class="fields"><span>已选 {{ selected.length }} 支电脑球队</span>
        <el-button :disabled="busy || loading || !selected.length || selected.length > 100" @click="openProfiles(selected, true)">批量预览资料</el-button>
        <el-button v-if="can('teams.edit')" :disabled="busy || !selected.length" @click="manage(false, selected)">批量重新生成阵容</el-button>
        <el-button v-if="can('teams.delete')" :disabled="busy || !selected.length" type="danger" plain @click="manage(true, selected)">批量删除</el-button>
      </div>
      <p v-if="outcome" role="status">{{ outcome }}</p>
      <el-table :data="teams" empty-text="暂无符合条件的玩家" stripe @selection-change="selected = $event">
        <el-table-column type="selection" width="46" :selectable="(row:Team) => row.is_bot" />
        <el-table-column prop="id" label="玩家 ID" width="100" />
        <el-table-column prop="manager" label="经理人昵称" min-width="145" />
        <el-table-column prop="club" label="球队名称" min-width="155" />
        <el-table-column label="玩家类型" width="120"><template #default="{row}"><el-tag :type="row.is_bot ? 'info' : 'success'">{{ row.is_bot ? '电脑玩家' : '真实玩家' }}</el-tag></template></el-table-column>
        <el-table-column prop="score" label="综合分数" width="110" sortable />
        <el-table-column label="阵型" width="120"><template #default="{row}">{{ row.formation || '待布阵' }}</template></el-table-column>
        <el-table-column label="操作" fixed="right" width="280"><template #default="{row}">
          <el-button link type="primary" :disabled="busy" @click="showTeam(row.id)">查看阵容</el-button>
          <template v-if="row.is_bot">
            <el-button link type="primary" :disabled="busy || loading" @click="openProfiles([row], false)">{{ can('teams.edit') ? '编辑资料' : '查看资料' }}</el-button>
            <el-button v-if="can('teams.edit')" link type="primary" :disabled="busy" @click="manage(false,[row])">重新生成阵容</el-button>
            <el-button v-if="can('teams.delete')" link type="danger" :disabled="busy" @click="manage(true,[row])">删除</el-button>
          </template>
          <el-button v-else-if="row.is_bot === false && (can('teams.grant') || can('teams.records'))" link type="primary" :disabled="busy || loading || leaving || !!recipient" @click="openGrants(row)">{{ can('teams.grant') ? '发送球员卡' : '发卡记录' }}</el-button>
        </template></el-table-column>
      </el-table>
      <el-pagination :total="total" :page-size="20" :current-page="page" layout="prev, pager, next" @current-change="load" />
    </section>
    <TeamDetail v-if="detail" :team="detail" :options="options" :places="places" @close="detail = undefined" />
    <BotProfiles v-if="profiles" v-bind="profiles" @close="profiles = undefined" @saved="profilesSaved" />
    <CardGrants v-if="recipient && (can('teams.grant') || can('teams.records'))" ref="grants" :account="recipient" :leaving="leaving" @close="recipient = undefined" />
  </main>
</template>

<style scoped>
.teams section{padding:24px;margin-bottom:20px;min-width:0}
h2{font-size:19px;margin:0 0 18px}small,.actions span{color:#65786c;font-weight:400;font-size:14px}
fieldset{margin:0;padding:0;border:none;min-width:0}
.fields,.actions{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
.fields{margin-bottom:18px}.fields label{display:grid;gap:8px;font-size:15px}
input,select{width:168px;max-width:100%;height:40px;padding:0 11px;border:1px solid #d5ded8;border-radius:6px;color:#243b2c;background:white;font:inherit}
input:focus,select:focus{outline:2px solid #20866b}form input[type=number]{width:106px}
summary{cursor:pointer;color:#166b50;padding:8px 0;overflow-wrap:anywhere}details .fields{margin-top:10px}
.actions{margin-top:12px}.actions span{margin-right:auto}.actions .el-button{margin:0}
.results{background:#f4f9f6;max-height:350px;overflow:auto;border-radius:8px;padding:16px;margin-top:16px}
[role=alert]{color:#a73529;margin:10px 0}.el-pagination{justify-content:flex-end;margin-top:16px;overflow:auto}
</style>
