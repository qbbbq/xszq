<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { request } from '../api'

interface Kit {
  revision: number
  vouchers?: number
  items: { id: number; quantity: number }[]
  cards: { version_id: number; level: number; quantity: number }[]
  gear: { kind: string; level: number; quantity: number }[]
}
interface Options {
  items: { id: number; name: string }[]
  cards: { version_id: number; name: string; quality: number }[]
  gear: { kind: string; name: string }[]
}
const groups = { items: '道具', cards: '球员卡', gear: '装备' }
type Group = keyof typeof groups
const selected = ref<Partial<Record<Group, number | string>>>({})
const kit = ref<Kit>()
const baseline = ref('')
const dirty = computed(() => !!kit.value && JSON.stringify(kit.value) !== baseline.value)
const busy = ref(false)
const stale = ref(false)
const error = ref('')
const saved = ref(false)
const locked = computed(() => busy.value || stale.value || !can('starter.edit'))

function catalog(options: Options) {
  return {
    items: options.items.map(o => ({ value: o.id, label: `${o.name} #${o.id}` })),
    cards: options.cards.map(o => ({ value: o.version_id, label: `${o.name} · 版本 #${o.version_id} · 品质 ${o.quality}` })),
    gear: options.gear.map(o => ({ value: o.kind, label: `${o.name} · ${o.kind}` })),
  }
}
const choices = shallowRef(catalog({ items: [], cards: [], gear: [] }))
const labels = computed(() => {
  const result = new Map<string, string>()
  for (const [group, options] of Object.entries(choices.value)) {
    for (const o of options) result.set(`${group}:${o.value}`, o.label)
  }
  return result
})
function rowLabel(group: Group, row: Kit[Group][number]) {
  const key = 'id' in row ? row.id : 'version_id' in row ? row.version_id : row.kind
  return labels.value.get(`${group}:${key}`) ?? `未知${groups[group]} #${key}`
}
function add(group: Group) {
  const key = selected.value[group]
  if (!kit.value || locked.value || key == null) return
  if (group === 'items') kit.value.items.push({ id: Number(key), quantity: 1 })
  if (group === 'cards') kit.value.cards.push({ version_id: Number(key), level: 1, quantity: 1 })
  if (group === 'gear') kit.value.gear.push({ kind: String(key), level: 0, quantity: 1 })
  selected.value[group] = undefined
}
function total(data: Kit) {
  return [...data.cards, ...data.gear].reduce((n, row) => n + (Number(row.quantity) || 0), 0)
}
function validate(data: Kit) {
  if (!Number.isSafeInteger(data?.revision) || data.revision < 0) return '配置版本异常'
  if (data.vouchers !== undefined && (!Number.isSafeInteger(data.vouchers) || data.vouchers < 0 || data.vouchers > 9999999)) return '点券应为 0 至 9999999 的整数'
  if (![data.items, data.cards, data.gear].every(Array.isArray)) return '配置格式异常'
  if (data.items.some(row => !Number.isSafeInteger(row?.id)) || data.cards.some(row => !Number.isSafeInteger(row?.version_id)) ||
      data.gear.some(row => typeof row?.kind !== 'string' || !row.kind.trim())) return '物品标识异常'
  for (const group of Object.keys(groups) as Group[]) {
    const max = group === 'items' ? 9999 : 999
    const min = group === 'gear' ? 0 : 1
    const seen = new Set<string>()
    for (const [i, row] of data[group].entries()) {
      const name = `${groups[group]}第 ${i + 1} 行`
      if (!Number.isInteger(row.quantity) || row.quantity < 1 || row.quantity > max) return `${name}数量须为 1 至 ${max} 的整数`
      if (group !== 'items' && (!('level' in row) || !Number.isInteger(row.level) || row.level < min || row.level > 9))
        return `${name}等级须为 ${min} 至 9 的整数`
      const key = 'id' in row ? String(row.id) : `${'kind' in row ? row.kind : row.version_id}:${row.level}`
      if (seen.has(key)) return `${name}与前面的配置重复，请合并数量或调整等级`
      seen.add(key)
    }
  }
  return total(data) > 1000 ? '球员卡和装备合计不能超过 1000' : ''
}
const invalid = computed(() => kit.value ? validate(kit.value) : '')
function confirmLeave() {
  return !dirty.value || (!busy.value && window.confirm('新手物品尚未保存，确认放弃当前修改？'))
}
defineExpose({ confirmLeave })
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value) { event.preventDefault(); event.returnValue = true }
}
async function sync(save = false) {
  if (save && !can('starter.edit')) return
  if (busy.value) return
  const draft = kit.value
  if (save) {
    if (!draft || stale.value || !dirty.value || invalid.value) return
    if (!draft.vouchers && !draft.items.length && !draft.cards.length && !draft.gear.length && !window.confirm('确认清空新手物品？保存后新注册账号将不再获得这些物品。')) return
  } else if (!confirmLeave()) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    const [data, options] = await Promise.all([
      save ? request<Kit>('/starter-kit', 'PUT', draft) : request<Kit>('/starter-kit'),
      save ? choices.value : request<Options>('/starter-kit/options').then(catalog),
    ])
    if (validate(data) || (save && data.revision <= draft!.revision)) throw new Error('配置响应异常，请重新加载核对版本')
    choices.value = options
    selected.value = {}
    baseline.value = JSON.stringify(data)
    kit.value = data
    stale.value = false
    saved.value = save
  } catch (failure) {
    if (save && (failure as { status?: number })?.status === 409) stale.value = true
    else error.value = failure instanceof Error ? failure.message : '请求失败，请重试'
  } finally { busy.value = false }
}
onMounted(() => { window.addEventListener('beforeunload', beforeUnload); sync() })
onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))
</script>

<template>
  <main class="page-content">
    <div class="page-heading">
      <div><h1>新手物品</h1><p>保存后只影响新注册账号，不改变球员阵容和预设已佩戴装备。</p>
        <p v-if="kit">配置版本 {{ kit.revision }}{{ dirty ? ' · 未保存' : saved ? ' · 已保存' : '' }}　球员卡和装备合计 {{ total(kit) }} / 1000</p>
      </div>
      <div class="actions">
        <el-button :disabled="busy" @click="sync()">{{ busy && !kit ? '加载中…' : '重新加载' }}</el-button>
        <el-button type="primary" :disabled="locked || !dirty || !!invalid" v-if="can('starter.edit')" @click="sync(true)">保存配置</el-button>
      </div>
    </div>
    <el-alert v-if="stale" type="warning" title="版本冲突，当前修改已保留。请先记录修改，再重新加载最新配置。" :closable="false" />
    <el-alert v-if="error || invalid" type="error" :title="invalid || error" :closable="false" />
    <template v-if="kit">
      <section class="panel line" aria-label="点券">
        <label>新手点券 <el-input v-model.number="kit.vouchers" type="number" placeholder="0" name="vouchers" min="0" max="9999999" :disabled="locked" /></label>
        <small>注册时一次性发到钱包，填 0 不发放。</small>
      </section>
      <section v-for="(name, group) in groups" :key="group" class="panel" :aria-label="name">
        <div class="line">
          <h2>{{ name }} <small>{{ kit[group].length }} 项</small></h2>
          <el-select-v2 v-if="can('starter.edit')" v-model="selected[group]" :options="choices[group]" filterable clearable :disabled="locked"
            :placeholder="group === 'cards' ? '搜索球员名或版本编号' : `搜索${name}`" />
          <el-button :disabled="locked || selected[group] == null" v-if="can('starter.edit')" @click="add(group)">添加{{ name }}</el-button>
        </div>
        <p v-if="!kit[group].length" class="page-notice">不发放{{ name }}</p>
        <div v-for="(row, i) in kit[group]" :key="i" class="line entry">
          <span>{{ rowLabel(group, row) }}</span>
          <label v-if="'level' in row">等级 <el-input v-model.number="row.level" type="number" name="level" :min="group === 'gear' ? 0 : 1" max="9" :disabled="locked" /></label>
          <label>数量 <el-input v-model.number="row.quantity" type="number" name="quantity" min="1" :max="group === 'items' ? 9999 : 999" :disabled="locked" /></label>
          <el-button link type="danger" :disabled="locked" v-if="can('starter.edit')" @click="kit[group].splice(i, 1)">删除</el-button>
        </div>
      </section>
    </template>
  </main>
</template>

<style scoped>
.page-heading, .line { flex-wrap: wrap }
.panel { margin-top: 16px; padding: 18px 22px }
.line { display: flex; align-items: center; gap: 12px }
h2, .entry span { flex: 1 1 160px; overflow-wrap: anywhere }
h2 { font-size: 18px; margin: 0 }
small { font-weight: 400; color: #758379; margin-left: 6px }
.el-select-v2 { width: min(100%, 340px) }
.entry { border-top: 1px solid #e5ebe7; padding-top: 12px; margin-top: 12px }
.el-input { width: 96px }
.el-alert { margin-bottom: 12px }
</style>