<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { getItemPermissions, getPlayer, request } from '../api'
import { listFormations } from '../formations/api'
import type { Formation } from '../formations/types'
import type { ItemPermission } from '../exchange'
import { rewardText, type Reward } from '../quests'
import type { PlayerRecord } from '../types'
import { beijing, difficulties, engineSlots, newSeason, sameCountry, seasonError, statuses, timestamp, type NationHistory, type Season } from '../nations'
import NationPitch from '../components/NationPitch.vue'
import NationPicker from '../components/NationPicker.vue'
import NationRewards from '../components/NationRewards.vue'

const seasons = ref<Season[]>([]), season = ref<Season>(), baseline = ref('')
const formations = ref<Formation[]>([]), items = ref<ItemPermission[]>([])
const players = ref(new Map<number, PlayerRecord>())
const picker = ref<Reward>()
const busy = ref(false), error = ref('')
const history = ref<NationHistory>()
const tab = ref<'config' | 'board' | 'records'>('config')
const readonly = computed(() => !can('nations.edit') || season.value?.status !== 'draft')
const slots = computed(() => engineSlots(formations.value.find(f => f.name === season.value?.formation)?.slots ?? []))
const actions = {save:'保存草稿', publish:'发布', withdraw:'撤回', end:'提前结束'}

function confirmLeave() {
  return !busy.value && (!season.value || JSON.stringify(season.value) === baseline.value || window.confirm('放弃未保存的国家挑战赛修改？'))
}
defineExpose({confirmLeave})

async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { await work() }
  catch (e) {
    error.value = (e as {status?:number}).status === 409 ? '版本、状态或发布时间冲突，请重新加载后核对' : (e as Error).message
  } finally { busy.value = false }
}

async function open(s: Season) {
  baseline.value = JSON.stringify(s)
  season.value = JSON.parse(baseline.value)
  history.value = undefined
  tab.value = 'config'
  const missing = s.players.filter(id => id && !players.value.has(id))
  const results = await Promise.allSettled(missing.map(getPlayer))
  for (const result of results) {
    if (result.status === 'fulfilled') players.value.set(result.value.id, result.value)
    else error.value = '部分球员资料不可用，请重新加载或替换球员'
  }
}

async function loadFormations() {
  const all: Formation[] = []
  for (let page = 1; ; page++) {
    const data = await listFormations({page, page_size:50, enabled:true})
    all.push(...data.items)
    if (!data.items.length || all.length >= data.total) return all
  }
}
function reload() {
  if (!confirmLeave()) return
  run(async () => {
    const [data, templates, goods] = await Promise.all([request<{seasons:Season[]}>('/nations'), loadFormations(), getItemPermissions()])
    seasons.value = data.seasons
    formations.value = templates
    items.value = goods
    players.value.clear()
    await open(data.seasons.find(s => s.id === season.value?.id) ?? data.seasons[0] ?? newSeason())
  })
}
onMounted(reload)

function switchSeason(id: number) {
  if (confirmLeave()) run(() => open(seasons.value.find(s => s.id === id) ?? newSeason()))
}
function choose(p: PlayerRecord) {
  if (picker.value) picker.value.id = p.id
  picker.value = undefined
}
function changeLineup(formation:string, ids:number[], player?:PlayerRecord) {
  if (!season.value || busy.value || readonly.value) return
  if (player) players.value.set(player.id, player)
  season.value.formation = formation
  season.value.players = ids
  error.value = ''
}
function changeCountry(value: string) {
  const s = season.value
  const country = value.trim()
  if (!s || busy.value || readonly.value || s.country === country) return
  s.country = country
  s.players = s.players.map(id => sameCountry(players.value.get(id), country) ? id : 0)
  error.value = ''
}
function addRank() {
  const ranks = season.value!.ranks
  const from = Math.max(0,...ranks.map(r => r.to)) + 1
  ranks.push({from,to:from,rewards:[]})
}
function submit(action: keyof typeof actions) {
  if (!can('nations.edit')) return
  const s = season.value
  if (!s || busy.value) return
  if (action === 'save' || action === 'publish') {
    error.value = seasonError(s, slots.value, players.value, action === 'publish' ? seasons.value : undefined)
    if (error.value) return
  }
  if (action !== 'save' && !window.confirm(`确认${actions[action]}「${s.name}」？${action === 'end' ? '结束后无法恢复。' : ''}`)) return
  run(async () => {
    const saved = await request<Season>('/nations','PUT',{action,season:s})
    const index = seasons.value.findIndex(row => row.id === saved.id)
    if (index < 0) seasons.value.unshift(saved)
    else seasons.value[index] = saved
    await open(saved)
    ElMessage.success(`${actions[action]}成功`)
  })
}
function showHistory(key: 'records' | 'board') {
  run(async () => {
    tab.value = key
    history.value = undefined
    history.value = await request<NationHistory>(`/nations/records?season=${season.value!.id}`)
  })
}
</script>

<template>
  <main class="page-content nations">
    <header class="page-heading">
      <div><h1>国家挑战赛</h1><p>北京时间 · 开始时刻生效，结束时刻截止。发布后阵容与规则锁定。</p></div>
      <div class="row"><el-button :disabled="busy" @click="reload">重新加载</el-button><el-button type="primary" :disabled="busy || !season" v-if="can('nations.edit')" @click="switchSeason(0)">新建期数</el-button></div>
    </header>
    <div v-if="error" role="alert">{{ error }}</div>
    <template v-if="season">
      <section class="panel row controls">
        <select aria-label="期数" :value="season.id" :disabled="busy" @change="switchSeason(Number(($event.target as HTMLSelectElement).value)); ($event.target as HTMLSelectElement).value = String(season.id)">
          <option v-if="!season.id" :value="0">新建草稿</option>
          <option v-for="s in seasons" :key="s.id" :value="s.id">#{{ s.id }} {{ s.name }} · {{ statuses[s.status] }}</option>
        </select>
        <small>版本 {{ season.revision }}</small>
        <el-button :disabled="busy" :type="tab === 'config' ? 'primary' : 'default'" @click="tab='config'">期数配置</el-button>
        <template v-if="['active','ended','settled'].includes(season.status)">
          <el-button :disabled="busy" :type="tab === 'records' ? 'primary' : 'default'" @click="showHistory('records')">战绩与发奖</el-button>
          <el-button :disabled="busy" :type="tab === 'board' ? 'primary' : 'default'" @click="showHistory('board')">传奇排名</el-button>
        </template>
        <template v-if="tab === 'config' && can('nations.edit')">
          <template v-if="!readonly">
            <el-button :disabled="busy" @click="submit('save')">保存草稿</el-button>
            <el-button type="primary" :disabled="busy" @click="submit('publish')">发布</el-button>
          </template>
          <el-button v-if="season.status === 'scheduled'" :disabled="busy" @click="submit('withdraw')">撤回</el-button>
          <el-button v-if="season.status === 'active'" type="danger" :disabled="busy" @click="submit('end')">提前结束</el-button>
        </template>
      </section>
      <fieldset v-if="tab === 'config'" :disabled="busy || readonly">
        <section class="panel">
          <h3>基本信息</h3>
          <div class="row">
            <label>赛事名称<input name="name" v-model.trim="season.name"></label>
            <label>国家<input name="country" :value="season.country" placeholder="例如 日本" @change="changeCountry(($event.target as HTMLInputElement).value)"></label>
            <label>国旗<input name="flag" v-model.trim="season.flag" placeholder="例如 JP"></label>
          </div>
          <div class="row">
            <label v-for="key in (['start','end'] as const)" :key="key">{{ key === 'start' ? '开始时间' : '结束时间（不含）' }}
              <input :name="key" type="datetime-local" step="0.001" :value="beijing(season[key])" @change="season[key] = timestamp(($event.target as HTMLInputElement).value)">
            </label>
          </div>
          <div class="row">
            <label>每日免费次数<input name="free" v-model.number="season.free" type="number" min="0" max="100"></label>
            <label>每日限购次数<input name="limit" v-model.number="season.limit" type="number" min="0" max="100"></label>
            <label>单次点券<input name="price" v-model.number="season.price" type="number" min="1" max="1000000"></label>
          </div>
        </section>
      </fieldset>
      <NationPitch v-if="tab === 'config'" :season="season" :formations="formations" :slots="slots" :players="players" :busy="busy" @change="changeLineup" />
      <fieldset v-if="tab === 'config'" :disabled="busy || readonly">
        <section class="panel">
          <h3>五档难度与胜场奖励</h3><small>全员 30 级，强化后五项属性先加百分比，再加固定值。首通与重复奖励不叠加，留空不发放。</small>
          <article v-for="(l,i) in season.levels" :key="i">
            <div class="row"><h4>{{ difficulties[i] }}</h4>
              <label>强化<input type="number" v-model.number="l.enhance" min="1" max="9"></label>
              <label>技能<input type="number" v-model.number="l.skill" min="1" max="9"></label>
              <label>百分比 (%)<input type="number" v-model.number="l.percent" min="0" max="500"></label>
              <label>固定值<input type="number" v-model.number="l.fixed" min="0" max="1000"></label>
            </div>
            <NationRewards v-for="key in (['first','repeat'] as const)" :key="key" :title="key==='first'?'首通':'重复'" :rewards="l[key]" :items="items" :readonly="readonly" @pick="picker=$event" />
          </article>
        </section>
        <section class="panel">
          <div class="row"><h3>传奇排名奖励</h3><el-button v-if="!readonly" @click="addRank">添加排名区间</el-button></div>
          <small>区间含首尾，结算后通过邮件发放。</small>
          <article v-for="(rank,i) in season.ranks" :key="i">
            <div class="row">
              <label>起始名次<input type="number" min="1" v-model.number="rank.from"></label>
              <label>截止名次<input type="number" min="1" v-model.number="rank.to"></label>
              <el-button v-if="!readonly" text type="danger" @click="season.ranks.splice(i,1)">移除区间</el-button>
            </div>
            <NationRewards title="排名奖励" :rewards="rank.rewards" :items="items" :readonly="readonly" @pick="picker=$event" />
          </article>
        </section>
      </fieldset>
      <section v-else-if="history" class="panel results">
        <h3>{{ tab==='board' ? '传奇排名' : '战绩与发奖' }} · {{ season.name }}</h3>
        <table><thead><tr><th v-if="tab==='board'">排名</th><th>场次</th><th>俱乐部 / 玩家</th><th>难度</th><th>比分</th><th>北京时间</th><th>奖励</th><th>发放</th></tr></thead>
          <tbody><tr v-for="(row,i) in history[tab]" :key="row.id">
            <td v-if="tab==='board'">{{ i+1 }}</td><td>#{{ row.id }}</td><td>{{ row.club }} #{{ row.owner_id }}</td><td>{{ difficulties[row.difficulty-1] }}</td>
            <td>{{ row.score.join(':') }}</td><td>{{ beijing(row.time).replace('T',' ') }}</td><td>{{ rewardText(row.rewards) }}</td>
            <td>{{ row.mailed ? '邮件' : row.rewards?.length ? '直接发放' : '无' }}</td>
          </tr></tbody>
        </table><p v-if="!history[tab]?.length">暂无记录</p>
      </section>
      <NationPicker v-if="picker && !readonly" @choose="choose" @close="picker=undefined" />
    </template>
  </main>
</template>

<style scoped>
.nations { font-size: 15px }
fieldset { min-width: 0; padding: 0; margin: 0; border: 0 }
.panel { padding: 20px; margin-bottom: 16px; min-width: 0 }
.nations :deep(.row) { display: flex; flex-wrap: wrap; gap: 12px; align-items: center; margin: 10px 0 }
.nations :deep(.el-button) { margin: 0 }
.nations :deep(label) { display: grid; gap: 6px; color: #52665c }
.nations fieldset :deep(input), .nations fieldset :deep(select), .controls select { min-width: 0; max-width: 100%; border: 1px solid #cedbd3; border-radius: 5px; padding: 8px; color: #243d32; background: white; font: inherit }
.nations :deep(input[type=number]) { width: 115px }
.nations fieldset :deep(small), .controls small { color: #65786f; font-size: 14px }
.nations :deep([role=alert]), b { color: #ac3929 }
[role=alert] { background: #fff1ed; padding: 12px; position: sticky; top: 0; z-index: 2 }
article { padding-top: 12px; border-top: 1px solid #e6ede9; margin-top: 16px }
h3, h4 { margin: 0; color: #245c48 }
.results { overflow: auto }
table { width: 100%; text-align: left; border-collapse: collapse; margin-top: 14px }
th, td { padding: 12px; border-bottom: 1px solid #edf1ee; white-space: nowrap }
th { background: #f2f7f4 }
@media (max-width: 760px) { .page-heading { flex-direction: column } .page-content, .panel { padding: 12px } .nations :deep(label) { max-width: 100% } }
</style>
