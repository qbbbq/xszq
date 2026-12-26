<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { request } from '../api'
import { integer } from '../exchange'
import { beijingTime, rewardText, versionName, type AlbumConfig, type AlbumReward, type AlbumSource } from '../album'
import { level } from '../albumPreview'

interface Audit { revision: number; operator: string; created_at: number }
interface Progress {
  sequence: number; counts: Record<number,number>; events: Record<string,number>
  equipped: string[]; titles: string[]; title: string
}
interface Receipt {
  sequence: number; created_at: number; rewards: AlbumReward[]; unlocked: string[]
  cards: { card_id: number; version_id: number; level: number; experience: number }[]
}
interface Records { view: { config: AlbumConfig; progress: Progress }; receipts: Receipt[] }
const props = defineProps<{ mode: 'records' | 'audits'; sources: AlbumSource[] }>()
const owner = ref(''), error = ref(''), busy = ref(false)
const audits = ref<Audit[]>(), records = ref<Records>()
const progress = computed(() => records.value?.view.progress)
const config = computed(() => records.value?.view.config)
const ruleName = (key: string) => config.value?.rules.find(r => r.key === key)?.name || key
const bondName = (key: string) => config.value?.bonds.find(b => b.key === key)?.name || key
const time = (sec: number) => beijingTime(sec).replace('T',' ')
let epoch = 0
watch(owner, () => { epoch++; records.value = undefined; error.value = ''; busy.value = false }, { flush: 'sync' })
async function query() {
  if (busy.value) return
  const current = ++epoch
  busy.value = true
  error.value = ''
  try {
    if (props.mode === 'audits') {
      audits.value = (await request<{items: Audit[]}>('/album/audits')).items
    } else {
      records.value = undefined
      if (!/^[1-9]\d*$/.test(owner.value) || !integer(Number(owner.value))) { error.value = '请输入有效的账号 ID'; return }
      const data = await request<Records>(`/album/records?owner=${owner.value}`)
      if (epoch === current) records.value = data
    }
  } catch (e) {
    if (epoch === current) error.value = (e as Error).message
  } finally { if (epoch === current) busy.value = false }
}
onMounted(() => { if (props.mode === 'audits') query() })
</script>

<template>
  <p role="alert" v-if="error">{{ error }}</p>
  <template v-if="mode === 'audits'">
    <div class="tools"><h3>配置操作记录</h3><el-button :loading="busy" @click="query">刷新审计</el-button></div>
    <div v-if="audits?.length" class="scroll"><table>
      <thead><tr><th>版本</th><th>操作人</th><th>保存时间（北京时间）</th></tr></thead>
      <tbody><tr v-for="a in audits" :key="a.revision"><td>{{ a.revision }}</td><td>{{ a.operator }}</td><td>{{ time(a.created_at) }}</td></tr></tbody>
    </table></div>
    <p v-else-if="audits">暂无操作记录</p>
  </template>
  <template v-else>
    <form class="tools" @submit.prevent="query">
      <label>账号 ID <input name="owner" v-model.trim="owner" inputmode="numeric" /></label>
      <el-button type="primary" native-type="submit" :loading="busy">查询记录</el-button>
    </form>
    <template v-if="progress && config && records">
      <h3>进度版本 {{ progress.sequence }} · 配置版本 {{ config.revision }}</h3>
      <p>永久收藏 {{ Object.keys(progress.counts).length }} 种 · {{ Object.values(progress.counts).reduce((a,b) => a+b,0) }} 张</p>
      <p>装备组合：{{ progress.equipped.map(bondName).join('、') || '无' }}</p>
      <p>当前称号：{{ ruleName(progress.title) || '无' }} · 已解锁：{{ progress.titles.map(ruleName).join('、') || '无' }}</p>
      <h3>版本明细</h3>
      <div class="fields"><span v-for="(count,id) in progress.counts" :key="id">{{ versionName(Number(id),sources) }} · {{ count }} 张</span></div>
      <h3>组合进度</h3>
      <div class="fields"><span v-for="b in config.bonds.filter(b => b.enabled)" :key="b.key">{{ b.name }} · {{ level(b,progress.counts) }} / {{ b.tiers.length }} 档</span></div>
      <h3>活动新增</h3>
      <div class="fields"><span v-for="(count,k) in progress.events" :key="k">{{ ruleName(k) }}（{{ k }}）· {{ count }} 张</span></div>
      <h3>入册收据 · 北京时间</h3>
      <p v-if="!records.receipts.length">暂无入册收据</p>
      <details class="stage" v-for="r in records.receipts" :key="r.sequence">
        <summary>#{{ r.sequence }} · {{ time(r.created_at) }} · 入册 {{ r.cards.length }} 张</summary>
        <p>达成：{{ r.unlocked.join('、') || '无' }}</p>
        <p>实发：{{ r.rewards.map(a => rewardText(a,sources)).join('、') || '无' }}</p>
        <p v-for="c in r.cards" :key="c.card_id">实例 #{{ c.card_id }} · {{ versionName(c.version_id,sources) }} · 强化 +{{ c.level }} · 经验 {{ c.experience }}</p>
      </details>
    </template>
  </template>
</template>
