<script setup lang="ts">
import { ref } from 'vue'
import { request } from '../api'
import { categories, rewardText, type QuestTask, type Reward } from '../quests'

const events = { claim: '任务领奖', mail: '邮件补发', attachment: '附件领取', draw: '抽卡' }
type Result = {
  state: { daily_activity: number; weekly_activity: number; beginner: boolean; remaining: number
    cards: { id: number; quality: number; level: number }[]
    tasks: (QuestTask & { progress: number; claimed: boolean; locked: boolean; period: string; expires: number })[] }
  records: { kind: keyof typeof events; at: number; task_id: string; rewards: Reward[] }[]
}
const owner = ref(''), result = ref<Result>(), error = ref(''), busy = ref(false)
const time = (ms: number) => ms ? new Date(ms).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false }) : '长期'
async function search() {
  if (busy.value) return
  result.value = undefined
  if (!/^[1-9]\d*$/.test(owner.value) || !Number.isSafeInteger(Number(owner.value))) {
    error.value = '请输入正整数玩家 ID'
    return
  }
  busy.value = true
  error.value = ''
  try { result.value = await request<Result>(`/quests/records?owner_id=${owner.value}`) }
  catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
</script>

<template>
  <form class="tools" @submit.prevent="search">
    <input v-model.trim="owner" :disabled="busy" inputmode="numeric" aria-label="玩家 ID" placeholder="玩家 ID" @input="result = undefined; error = ''" />
    <el-button type="primary" native-type="submit" :loading="busy">查询</el-button>
    <span role="alert">{{ error }}</span>
  </form>
  <template v-if="result">
    <h3>玩家 #{{ owner }} · 日活跃 {{ result.state.daily_activity }} · 周活跃 {{ result.state.weekly_activity }}</h3>
    <p>{{ result.state.beginner ? '有新手资格' : '无新手资格' }} · 剩余 {{ result.state.remaining }} 抽</p>
    <p>累计抽卡：{{ result.state.cards?.map(c => `#${c.id}（品质 ${c.quality}，+${c.level}）`).join('、') || '暂无' }}</p>
    <h3>任务进度</h3>
    <div class="scroll"><table>
      <thead><tr><th>任务</th><th>类型</th><th>周期</th><th>截止（北京时间）</th><th>进度</th><th>状态</th></tr></thead>
      <tbody><tr v-for="t in result.state.tasks" :key="t.id"><td>{{ t.name }} · {{ t.id }}</td><td>{{ categories[t.category] }}</td><td>{{ t.period }}</td><td>{{ time(t.expires) }}</td><td>{{ t.progress }} / {{ t.target }}</td><td>{{ t.claimed ? '已领取' : t.locked ? '未解锁' : t.progress >= t.target ? '可领取' : '进行中' }}</td></tr></tbody>
    </table></div>
    <p v-if="!result.state.tasks?.length">暂无任务</p>
    <h3>奖励日志 · 最近 200 条</h3>
    <div class="scroll"><table>
      <thead><tr><th>北京时间</th><th>操作</th><th>任务 ID</th><th>奖励</th></tr></thead>
      <tbody><tr v-for="(r,i) in result.records" :key="i"><td>{{ time(r.at) }}</td><td>{{ events[r.kind] }}</td><td>{{ r.task_id }}</td><td>{{ rewardText(r.rewards) }}</td></tr></tbody>
    </table></div>
    <p v-if="!result.records?.length">暂无日志</p>
  </template>
</template>
