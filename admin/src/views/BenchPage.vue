<script setup lang="ts">
import { can } from '../access'
import { onMounted, ref } from 'vue'
import { request } from '../api'

const fields = {
  initial: '初始席位', step: '每次增加席位', price: '每次扩充价格（点券）', maximum: '最大席位',
}
type Rules = Record<keyof typeof fields | 'revision', number>
const rules = ref<Rules>()
const busy = ref(false)
const stale = ref(false)
const error = ref('')
const saved = ref(false)

function validate(rule: Rules) {
  if (!rule || !Number.isSafeInteger(rule.revision) || rule.revision < 1) return '规则版本异常，请重新加载'
  for (const key of Object.keys(fields) as (keyof typeof fields)[]) {
    const max = key === 'price' ? 100_000_000 : 1000
    if (!Number.isInteger(rule[key]) || rule[key] < 1 || rule[key] > max) {
      return `${fields[key]}必须是 1 至 ${max} 之间的整数`
    }
  }
  if (rule.initial + rule.step > rule.maximum) return '从初始席位开始必须能至少扩充一次，请调整增加数量或最大席位'
  return ''
}

async function sync(method: 'GET' | 'PUT') {
  if (method === 'PUT' && !can('bench.edit')) return
  if (busy.value) return
  saved.value = false
  error.value = ''
  if (method === 'PUT') {
    if (!rules.value || stale.value) return
    error.value = validate(rules.value)
    if (error.value) return
  }
  busy.value = true
  try {
    const result = await request<Rules>('/bench', method, method === 'PUT' ? rules.value : undefined)
    if (validate(result)) throw new Error('规则响应异常，请重新加载')
    rules.value = result
    stale.value = false
    saved.value = method === 'PUT'
  } catch (failure) {
    if (method === 'PUT' && (failure as { status?: number })?.status === 409) stale.value = true
    else error.value = failure instanceof Error ? failure.message : '请求失败，请重试'
  } finally { busy.value = false }
}

onMounted(() => sync('GET'))
</script>

<template>
  <main class="page-content">
    <div class="page-heading"><div><h1>替补席规则</h1><p>保存后按新规则报价。降低初始席位或上限不会收回玩家已获得的席位。</p></div></div>
    <form class="panel filter-panel" novalidate @submit.prevent="sync('PUT')">
      <template v-if="rules">
        <div v-for="(label, key) in fields" :key="key" class="filter-field">
          <label :for="`bench-${key}`">{{ label }}</label>
          <el-input :id="`bench-${key}`" v-model.number="rules[key]" :name="key" type="number" min="1"
            :max="key === 'price' ? 100000000 : 1000" :disabled="busy || stale || !can('bench.edit')" @input="saved = false; error = ''" />
        </div>
        <p class="page-notice">版本 {{ rules.revision }} · 席位数量为 1 至 1000。剩余席位不足一次扩充时，玩家无法购买。</p>
      </template>
      <el-alert v-if="stale" type="warning" title="规则版本已过期，请重新加载最新规则后再编辑。重新加载会替换当前输入。" :closable="false" />
      <el-alert v-if="error" type="error" :title="error" :closable="false" />
      <el-alert v-else-if="saved" type="success" title="替补席规则已保存" :closable="false" />
      <div class="actions">
        <el-button v-if="rules && can('bench.edit')" native-type="submit" type="primary" :disabled="busy || stale">保存规则</el-button>
        <el-button :disabled="busy" @click="sync('GET')">{{ busy && !rules ? '加载中…' : '重新加载' }}</el-button>
      </div>
    </form>
  </main>
</template>

<style scoped>
.filter-panel { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr)); gap: 20px; }
.filter-field { width: 100%; min-width: 0; }
.page-notice, .el-alert, .actions { grid-column: 1 / -1; }
</style>
