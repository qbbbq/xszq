<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { request } from '../api'

interface State {
  id: number; phase: string; paused: boolean; humans: number; done: number; total: number; next_round: number
  config: { name: string; group_size: number; close_time: string; start_time: string; interval_minutes: number }
}
const phases: Record<string,string> = { idle: '未开启', signup: '报名中', closed: '报名截止', drawn: '等待补位', playing: '已排赛', rest: '已结算' }
const labels: Record<string,string> = { open: '开启联赛', close: '提前截止报名', group: '分组排赛', pause: '暂停', resume: '恢复', round: '立即执行下一轮', settle: '结算', next: '开启下届' }
const state = ref<State>(), busy = ref(false), error = ref('')
const actions = computed(() => {
  const v = state.value
  if (!v || !can('contests.edit')) return []
  if (v.phase === 'idle') return ['open']
  if (v.paused) return ['resume']
  if (v.phase === 'signup') return ['close', 'pause']
  if (v.phase === 'rest') return ['next', 'pause']
  if (v.phase === 'playing') return [v.next_round ? 'round' : 'settle', 'pause']
  return ['group', 'pause']
})
async function update(action = '') {
  if (busy.value || (action && !can('contests.edit'))) return
  const v = state.value
  const round = action === 'round' ? v?.next_round : 0
  if (action && !window.confirm(`确认${labels[action]}${round ? `（第 ${round} 轮）` : ''}？`)) return
  busy.value = true
  error.value = ''
  try {
    state.value = action ? await request<State>('/league', 'POST', { action, id: v?.id, round, confirm: true }) : await request<State>('/league')
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(() => update())
</script>
<template>
  <section class="panel league">
    <h2>每周联赛 <span v-if="state">{{ state.paused ? '已暂停' : phases[state.phase] }}</span></h2>
    <template v-if="state">
      <p>{{ state.config.name }} · 每组 {{ state.config.group_size }} 队 · 周五 {{ state.config.close_time }} 截止 · 周六 {{ state.config.start_time }} 起每 {{ state.config.interval_minutes }} 分钟一轮 · 周日结算后公布</p>
      <p v-if="state.id">真人报名 {{ state.humans }} 队　已完成 {{ state.done }} / {{ state.total }} 场<span v-if="state.next_round">　待执行第 {{ state.next_round }} 轮</span></p>
    </template>
    <div class="controls">
      <button v-for="action in actions" :key="action" :data-action="action" :disabled="busy" @click="update(action)">{{ labels[action] }}</button>
      <button :disabled="busy" @click="update()">刷新联赛</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
<style scoped>
.league{padding:22px;margin-bottom:18px}.league h2{font-size:20px;margin:0}.league h2 span{font-size:16px;color:#176c60}.league p{margin:12px 0;line-height:1.6}.controls{display:flex;flex-wrap:wrap;gap:12px;margin-top:14px}.controls button{font:inherit;cursor:pointer;background:white;color:#165c65;border:1px solid #93bcbf;border-radius:7px;padding:0 16px;min-height:40px}.controls button:first-child{color:white;background:#16665e}.controls button:disabled{opacity:.55;cursor:wait}.league [role=alert]{color:#aa302b}
</style>
