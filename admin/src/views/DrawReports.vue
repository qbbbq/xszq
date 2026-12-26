<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { request } from '../api'
import { pools, percent, type DrawAudit, type DrawConfig, type DrawRound, type DrawStat } from '../draw'

const props = defineProps<{ kind: 'records' | 'stats' | 'audit' }>()
const filter = reactive({ owner_id:'', username:'', club:'', pool:'', revision:'', from:'', to:'' })
const records = ref<DrawRound[]>([]), stats = ref<DrawStat[]>([]), audits = ref<DrawAudit[]>([])
const busy = ref(false), error = ref('')
const total = ref(0), cost = ref(0), awards = ref(0), page = ref(1)
const size = 20
let applied = new URLSearchParams()
const time = new Intl.DateTimeFormat('zh-CN', { timeZone:'Asia/Shanghai', dateStyle:'short', timeStyle:'medium' })
const statuses = { pending:'待选卡', result:'已发放', shown:'已展示' }

function query() {
  const params = new URLSearchParams()
  for (const [key,value] of Object.entries(filter)) {
    const v = value.trim()
    if (!v) continue
    if (key === 'owner_id' || key === 'revision') {
      if (!/^\d+$/.test(v) || !Number.isSafeInteger(Number(v)) || !Number(v)) throw new Error('账号 ID、配置版本须为正整数')
    }
    if (key === 'from' || key === 'to') {
      const ms = Date.parse(`${v}+08:00`)
      if (!Number.isSafeInteger(ms) || ms < 0 || (key === 'to' && !ms)) throw new Error('时间超出范围')
      params.set(key, String(ms))
    } else params.set(key,v)
  }
  if (params.has('to') && Number(params.get('from')) >= Number(params.get('to'))) throw new Error('结束时间须晚于开始时间')
  return params
}

async function load(next?: number) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const params = next ? new URLSearchParams(applied) : query()
    params.set('page', String(next ?? 1))
    params.set('page_size', String(size))
    const url = `/draw/${props.kind}?${params}`
    if (props.kind === 'records') {
      const result = await request<{ items:DrawRound[]; total:number; cost:number }>(url)
      records.value = result.items
      total.value = result.total
      cost.value = result.cost
    } else if (props.kind === 'stats') {
      const result = await request<{ items:DrawStat[]; total:number; cost:number; awards:number }>(url)
      stats.value = result.items
      total.value = result.total
      cost.value = result.cost
      awards.value = result.awards
    } else {
      const result = await request<{ items:DrawAudit[]; total:number }>(url)
      audits.value = result.items
      total.value = result.total
    }
    page.value = next ?? 1
    applied = params
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(() => load())

function snapshot(c: DrawConfig, members: number[][] | null): Record<string,string | number> {
  return { 版本:c.revision, 名称:c.name, 状态:c.enabled ? '启用' : '停用', 单抽:c.single_price, 十连:c.ten_price,
    白名单:c.version_ids.join(', '), 区间:c.bands.map(b => `${b.min}-${b.max}: ${percent(b.bp)}%`).join('；'),
    独立概率:c.specials?.map(s => `#${s.version_id}: ${percent(s.bp)}%`).join('；') || '无',
    分档成员:members?.map(ids => ids.join(', ') || '空').join(' / ') || '无' }
}
function changes(a: DrawAudit) {
  const before = snapshot(a.before,a.before_members), after = snapshot(a.after,a.after_members)
  return Object.keys(before).filter(k => before[k] !== after[k]).map(k => `${k}：${before[k]} → ${after[k]}`)
}
</script>

<template>
  <form class="tools" @submit.prevent="load()">
    <template v-if="kind !== 'audit'">
      <label>账号 ID <input name="owner_id" inputmode="numeric" v-model="filter.owner_id" /></label>
      <label>账号 <input name="username" maxlength="64" v-model="filter.username" /></label>
      <label>俱乐部 <input name="club" maxlength="64" v-model="filter.club" /></label>
    </template>
    <label>卡池 <select name="pool" v-model="filter.pool"><option value="">全部</option><option v-for="(name,id) in pools" :key="id" :value="id">{{ name }}</option></select></label>
    <label>配置版本 <input name="revision" inputmode="numeric" v-model="filter.revision" /></label>
    <label>开始（北京时间） <input type="datetime-local" step="0.001" name="from" v-model="filter.from" /></label>
    <label>结束（不含，北京时间） <input type="datetime-local" step="0.001" name="to" v-model="filter.to" /></label>
    <el-button type="primary" :disabled="busy" @click="load()">查询</el-button>
  </form>
  <p v-if="error" role="alert">{{ error }}</p>
  <div class="tools">
    <strong>共 {{ total }} {{ kind === 'stats' ? '组' : '条' }}</strong>
    <span v-if="kind !== 'audit'">扣款 {{ cost }} 点券</span><span v-if="kind === 'stats'">实发 {{ awards }} 张</span>
    <el-button :disabled="busy || page === 1" @click="load(page-1)">上一页</el-button>
    第 {{ page }} 页
    <el-button :disabled="busy || page * size >= total || page >= 1000000" @click="load(page+1)">下一页</el-button>
  </div>
  <div class="scroll" :aria-busy="busy">
    <table v-if="kind === 'records'">
      <thead><tr><th>轮次 / 北京时间</th><th>账号 / 俱乐部</th><th>卡池 / 配置版本</th><th>扣款 / 钱包流水</th><th>状态</th><th>实发球员 / 版本 ID / 卡片 ID</th></tr></thead>
      <tbody><tr v-for="r in records" :key="r.round_id">
        <td>#{{ r.round_id }} · {{ r.mode === 'ten' ? '十连' : '单抽' }}<br />{{ time.format(r.at) }}</td>
        <td>{{ r.username }} #{{ r.owner_id }}<br />{{ r.club }}</td><td>{{ pools[r.pool] }} / {{ r.revision }}</td>
        <td>{{ r.cost }} 点券 / #{{ r.wallet_entry_id }}</td><td>{{ statuses[r.status] }}</td>
        <td><div v-for="card in r.cards" :key="card.card_id">{{ card.name }} / {{ card.version_id }} / {{ card.card_id }}</div><span v-if="!r.cards?.length">未发放</span></td>
      </tr></tbody>
    </table>
    <table v-else-if="kind === 'stats'">
      <thead><tr><th>卡池</th><th>配置版本</th><th>球员版本 ID</th><th>实发张数</th></tr></thead>
      <tbody><tr v-for="s in stats" :key="`${s.pool}:${s.revision}:${s.version_id}`"><td>{{ pools[s.pool] }}</td><td>{{ s.revision }}</td><td>{{ s.version_id }}</td><td>{{ s.count }}</td></tr></tbody>
    </table>
    <table v-else>
      <thead><tr><th>操作人 / 北京时间</th><th>卡池 / 配置版本</th><th>发布前 → 发布后</th></tr></thead>
      <tbody><tr v-for="a in audits" :key="a.id">
        <td>{{ a.operator }}<br />{{ time.format(a.at) }}</td><td>{{ pools[a.pool] }} / {{ a.revision }}</td>
        <td class="diff"><div v-for="line in changes(a)" :key="line">{{ line }}</div></td>
      </tr></tbody>
    </table>
    <p v-if="!busy && !error && !total">暂无数据</p>
  </div>
</template>

<style scoped>
.scroll { overflow:auto }
table { width:100%; border-collapse:collapse; text-align:left; white-space:nowrap }
th, td { padding:14px; border-bottom:1px solid #e5ebe7; line-height:1.7; vertical-align:top }
th { background:#eff7f2 }
.diff { white-space:normal; overflow-wrap:anywhere; min-width:260px }
input:not([type=datetime-local]) { width:135px }
</style>
