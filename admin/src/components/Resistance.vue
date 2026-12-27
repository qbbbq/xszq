<script setup lang="ts">
import { can } from '../access'
import { onMounted, ref } from 'vue'
import { request } from '../api'
const props = defineProps<{ id: number; name: string }>()
interface Rate { default: number; rate: number; custom: boolean }
const current = ref<Rate>(), percent = ref<number>(), busy = ref(false), message = ref('')
async function update(reset?: boolean) {
  if (reset !== undefined && !can('players.edit')) return
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    const path = `/players/${props.id}/resistance`
    const data = reset === undefined ? await request<Rate>(path) :
      await request<Rate>(path, 'PUT', { reset, rate: reset ? 0 : Math.round(Number(percent.value) * 100) })
    current.value = data
    percent.value = data.rate / 100
    if (reset !== undefined) message.value = '已保存，仅影响新开赛的比赛。'
  } catch (e) { message.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(() => update())
</script>
<template>
  <form class="resistance" @submit.prevent="update(false)">
    <strong>{{ name }} · 版本 #{{ id }}</strong>
    <template v-if="current">
      <span>品质默认值 {{ (current.default / 100).toFixed(2) }}%　当前 {{ (current.rate / 100).toFixed(2) }}%（{{ current.custom ? '自定义' : '跟随品质' }}）</span>
      <template v-if="current.default && can('players.edit')">
        <label>抵抗率 <input v-model.number="percent" type="number" min="0" max="100" step="0.01" required :disabled="busy" /> %</label>
        <div><button type="submit" :disabled="busy">保存</button><button type="button" data-reset :disabled="busy" @click="update(true)">恢复默认值</button></div>
      </template>
      <span v-else-if="!current.default">该品质不具备抵抗能力。</span>
    </template>
    <span role="status">{{ message }}</span>
  </form>
</template>
<style scoped>
.resistance{display:grid;gap:18px;font-size:16px}.resistance input,.resistance button{font:inherit;border:1px solid #9eafb9;border-radius:6px;padding:0 12px;height:40px;margin-right:8px}.resistance button{cursor:pointer;background:white}.resistance button[type=submit]{color:white;background:#17685e}
</style>
