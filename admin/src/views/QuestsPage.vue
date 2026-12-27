<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { request } from '../api'
import QuestRecords from '../components/QuestRecords.vue'
import { categories, chest, configError, kinds, metrics, modes, newTask, periodic, rewardText, type QuestConfig, type QuestTask } from '../quests'

const tabs = { tasks: '任务配置', chests: '活跃宝箱', draw: '新手抽卡', records: '玩家进度与日志' }
const tab = ref<keyof typeof tabs>('tasks')
const config = ref<QuestConfig>(), selected = ref<QuestTask>()
const draw = computed(() => config.value?.draw)
const busy = ref(false), error = ref(''), original = ref('')
const dirty = computed(() => !!config.value && JSON.stringify(config.value) !== original.value)
const rows = computed(() => config.value?.tasks.filter(t => chest(t.category) === (tab.value === 'chests')).sort((a,b) => a.sort - b.sort) ?? [])
const savedTasks = new WeakSet<QuestTask>()
const pool = ref(''), positions = ref('')
const parseList = (s: string) => s.trim() ? s.trim().split(/[,，\s]+/).map(v => /^\d+$/.test(v) ? Number(v) : NaN) : []

function confirmLeave() {
  return !busy.value && (!dirty.value || window.confirm('放弃未保存的任务、宝箱和抽卡配置？'))
}
defineExpose({ confirmLeave })

async function sync(save = false) {
  if (save && !can('quests.edit')) return
  if (busy.value || (!save && !confirmLeave())) return
  if (save && config.value) {
    error.value = configError(config.value)
    if (error.value || !window.confirm('确认全量保存任务、宝箱和抽卡配置？')) return
  }
  busy.value = true
  error.value = ''
  try {
    const data = save ? await request<QuestConfig>('/quests', 'PUT', config.value) : await request<QuestConfig>('/quests')
    data.draw.pool ??= []
    data.draw.positions ??= []
    data.tasks ??= []
    data.tasks = data.tasks.map(t => ({ ...newTask(t.category), ...t, rewards: t.rewards ?? [] }))
    config.value = data
    for (const t of config.value.tasks) savedTasks.add(t)
    original.value = JSON.stringify(data)
    pool.value = data.draw.pool.join(', ')
    positions.value = data.draw.positions.join(', ')
    selected.value = undefined
    if (save) ElMessage.success('配置已保存')
  } catch (e) {
    error.value = (e as { status?: number }).status === 409 ? '配置版本已更新，草稿已保留。请核对更改后重新加载。' : (e as Error).message
  } finally { busy.value = false }
}
onMounted(() => sync())

function add() {
  if (!config.value) return
  const tasks = config.value.tasks
  tasks.push(newTask(tab.value === 'chests' ? 'daily_chest' : 'daily'))
  selected.value = tasks[tasks.length - 1]
}
function remove(t: QuestTask) {
  if (!config.value || !window.confirm(`删除「${t.name || t.id || '未命名'}」？保存后生效。`)) return
  config.value.tasks.splice(config.value.tasks.indexOf(t), 1)
  if (selected.value === t) selected.value = undefined
}
function changeCategory(t: QuestTask) {
  if (!periodic(t.category)) t.activity = 0
  if (t.category !== 'limited') t.start = t.end = 0
  if (t.category !== 'achievement') { t.chain = ''; t.stage = 1 }
  t.resend = newTask(t.category).resend
}
function changeMode() {
  const d = draw.value!
  d.guarantees = d.mode === 'none' ? 0 : d.guarantees || 1
  if (d.mode !== 'none' && !d.quality) d.quality = 1
  positions.value = ''
  d.positions = []
}
const localTime = (ms: number) => ms ? new Date(ms + 28800000).toISOString().slice(0, 19) : ''
function timestamp(e: Event) {
  const value = (e.target as HTMLInputElement).value
  return value ? Date.parse(value + '+08:00') : 0
}
</script>

<template>
  <main class="page-content quests">
    <div class="page-heading">
      <div><h1>任务管理</h1><p>任务、活跃宝箱和新手抽卡统一保存。<template v-if="config">版本 {{ config.revision }}{{ dirty ? ' · 未保存' : '' }}</template></p></div>
      <div class="tools">
        <el-button :disabled="busy" @click="sync()">重新加载</el-button>
        <el-button type="primary" :loading="busy" :disabled="!dirty" v-if="can('quests.edit')" @click="sync(true)">保存全部配置</el-button>
      </div>
    </div>
    <div class="tools"><el-button v-for="(label,key) in tabs" :key="key" :type="key === tab ? 'primary' : 'default'" @click="tab = key; selected = undefined">{{ label }}</el-button></div>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <section v-if="tab === 'records'" class="panel"><QuestRecords /></section>
    <fieldset v-else-if="config && draw" class="panel" :disabled="busy || (tab === 'draw' && !can('quests.edit'))">
      <template v-if="tab === 'draw'">
        <h3>新手任务全部领取后解锁</h3>
        <div class="tools"><label><input type="checkbox" v-model="draw.enabled" /> 启用抽卡</label><label><input type="checkbox" v-model="draw.repeat" /> 允许重复</label></div>
        <div class="fields">
          <label>每轮抽数<input type="number" v-model.number="draw.count" min="1" max="20" /></label>
          <label>参与轮数<input type="number" v-model.number="draw.rounds" min="1" max="10" /></label>
          <label>球员卡等级<input type="number" v-model.number="draw.level" min="1" max="9" /></label>
          <label>保底方式<select v-model="draw.mode" @change="changeMode"><option v-for="(text,key) in modes" :key="key" :value="key">{{ text }}</option></select></label>
          <template v-if="draw.mode !== 'none'">
            <label>保底品质<input type="number" min="1" max="8" v-model.number="draw.quality" /></label>
            <label>保底数量<input type="number" min="1" :max="draw.count" v-model.number="draw.guarantees" /></label>
            <label v-if="draw.mode === 'fixed'">保底位置（从 1 开始）<input v-model="positions" placeholder="例如 1,5" @input="draw.positions = parseList(positions)" /></label>
          </template>
          <label class="wide">卡池版本 ID（逗号分隔，留空使用全部可用版本）<input v-model="pool" name="pool" placeholder="例如 101,102,105" @input="draw.pool = parseList(pool)" /></label>
        </div>
        <h3>品质权重 · 合计 {{ draw.weights.reduce((sum,w) => sum + Number(w), 0) }} / 100</h3>
        <div class="fields"><label v-for="i in 8" :key="i">品质 {{ i }}（%）<input type="number" min="0" max="100" v-model.number="draw.weights[i-1]" /></label></div>
      </template>
      <template v-else>
        <div class="tools"><el-button type="primary" plain v-if="can('quests.edit')" @click="add">{{ tab === 'tasks' ? '新增任务' : '新增宝箱' }}</el-button>
          <span>{{ tab === 'tasks' ? '新手按排序依次解锁，同链成就按阶段领取。' : '日常达标计入日、周活跃，周任务只计周活跃。' }}</span>
        </div>
        <article v-if="selected" class="editor">
          <fieldset class="detail-fields" :disabled="!can('quests.edit')">
          <div class="fields">
            <label>稳定 ID<input v-model.trim="selected.id" name="id" :disabled="savedTasks.has(selected)" maxlength="40" /></label>
            <label>名称<input v-model="selected.name" name="name" /></label>
            <label>类型<select v-model="selected.category" @change="changeCategory(selected)"><template v-for="(text,key) in categories" :key="key"><option v-if="chest(key) === (tab === 'chests')" :value="key">{{ text }}</option></template></select></label>
            <label v-if="tab === 'tasks'">统计指标<select v-model="selected.metric"><template v-for="(text,key) in metrics" :key="key"><option v-if="key !== 'activity'" :value="key">{{ text }}</option></template></select></label>
            <label>{{ tab === 'tasks' ? '任务目标' : '活跃门槛' }}<input v-model.number="selected.target" name="target" type="number" min="1" max="1000000" /></label>
            <label v-if="periodic(selected.category)">活跃积分<input v-model.number="selected.activity" type="number" min="0" max="1000" /></label>
            <label>排序<input v-model.number="selected.sort" type="number" min="0" max="100000" /></label>
            <template v-if="selected.category === 'achievement'">
              <label>成就链<input v-model.trim="selected.chain" /></label><label>阶段<input v-model.number="selected.stage" type="number" min="1" /></label>
            </template>
            <template v-if="selected.category === 'limited'">
              <label>开始（北京时间）<input type="datetime-local" step="1" :value="localTime(selected.start)" @change="selected.start = timestamp($event)" /></label>
              <label>结束（不含，北京时间）<input type="datetime-local" step="1" :value="localTime(selected.end)" @change="selected.end = timestamp($event)" /></label>
            </template>
            <label class="wide">描述<input v-model="selected.description" /></label>
          </div>
          <div class="tools">
            <label><input type="checkbox" v-model="selected.enabled" /> 启用</label>
            <label v-if="!['achievement','beginner'].includes(selected.category)"><input type="checkbox" v-model="selected.resend" /> 到期邮件补发</label>
            <el-button plain v-if="can('quests.edit')" @click="selected.rewards.push({kind:'vouchers', id:0, level:0, amount:1})">添加奖励</el-button>
          </div>
          <div class="fields" v-for="(r,i) in selected.rewards" :key="i">
            <label>奖励类型<select v-model="r.kind" @change="r.id = 0; r.level = r.kind === 'card' ? 1 : 0"><option v-for="(text,key) in kinds" :key="key" :value="key">{{ text }}</option></select></label>
            <label v-if="r.kind === 'card' || r.kind === 'item'">{{ r.kind === 'card' ? '版本 ID' : '道具编号' }}<input type="number" v-model.number="r.id" min="1" /></label>
            <label v-if="r.kind === 'card'">等级<input type="number" v-model.number="r.level" min="1" max="9" /></label>
            <label>数量<input type="number" v-model.number="r.amount" min="1" :max="r.kind === 'card' ? 100 : 1000000000" /></label>
            <el-button type="danger" text v-if="can('quests.edit')" @click="selected.rewards.splice(i,1)">移除奖励</el-button>
          </div>
          </fieldset>
          <el-button @click="selected = undefined">{{ can('quests.edit') ? '收起编辑' : '收起详情' }}</el-button>
        </article>
        <div class="scroll"><table>
          <thead><tr><th>排序</th><th>名称 / ID</th><th>类型</th><th>目标</th><th>积分</th><th>奖励</th><th>状态</th><th>操作</th></tr></thead>
          <tbody><tr v-for="t in rows" :key="config.tasks.indexOf(t)" :class="{current:t === selected}">
            <td>{{ t.sort }}</td><td>{{ t.name || '未命名' }}<small>{{ t.id }}</small></td><td>{{ categories[t.category] }}</td><td>{{ metrics[t.metric] }} × {{ t.target }}</td><td>{{ t.activity }}</td><td>{{ rewardText(t.rewards) }}</td><td>{{ t.enabled ? '启用' : '停用' }}</td>
            <td><el-button link type="primary" @click="selected = t">{{ can('quests.edit') ? '编辑' : '查看' }}</el-button><el-button link v-if="can('quests.edit')" @click="t.enabled = !t.enabled">{{ t.enabled ? '停用' : '启用' }}</el-button><el-button link type="danger" v-if="can('quests.edit')" @click="remove(t)">删除</el-button></td>
          </tr></tbody>
        </table></div>
        <p v-if="!rows.length">暂无配置</p>
      </template>
    </fieldset>
  </main>
</template>

<style>
.quests {
  & .detail-fields { padding:0; border:0; margin:0; min-width:0 }
  & .page-heading { flex-wrap:wrap }
  & .panel { min-width:0; margin:16px 0; padding:22px }
  & .tools { display:flex; gap:14px; align-items:center; flex-wrap:wrap; margin-bottom:14px }
  & .tools .el-button { margin-left:0 }
  & .editor { background:#f6faf7; padding:18px; margin-bottom:16px; border-radius:8px }
  & .fields { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,190px),1fr)); gap:16px; margin-bottom:18px; align-items:end }
  & .fields label { display:grid; gap:8px; min-width:0 }
  & .wide { grid-column:1/-1 }
  & input:not([type=checkbox]), & select { min-width:0; max-width:100%; height:40px; padding:0 10px; border:1px solid #d5ded8; background:white; border-radius:6px; font:inherit; color:#243b2c }
  & input:disabled { background:#eef2ef; color:#66786c }
  & h3 { margin:18px 0 }
  & .scroll { overflow:auto }
  & table { width:100%; border-collapse:collapse; text-align:left; white-space:nowrap }
  & th, & td { padding:14px; border-bottom:1px solid #e5ebe7 }
  & th, & tr.current { background:#eff7f2 }
  & small { display:block; margin-top:5px; color:#627969; font-size:14px }
  & [role=alert] { color:#ad3729 }
}
</style>
