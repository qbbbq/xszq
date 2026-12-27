<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { listPlayers } from '../api'
import { integer, qualityName } from '../exchange'
import type { Slot } from '../formations/types'
import { qualities } from '../types'
import { hasNationSkill, nationSkillLabel, playerError, sameCountry } from '../nations'
import type { PlayerRecord } from '../types'
import NationFace from './NationFace.vue'

const props = defineProps<{ country: string; slots: Slot[]; selected: number; used: number[]; disabled: boolean }>()
const emit = defineEmits<{ choose: [player: PlayerRecord]; drag: [player: PlayerRecord]; end: [] }>()

const lines: Record<string, string[]> = {
  门将: ['GK'], 后卫: ['CB', 'LB', 'RB', 'CWP'], 中场: ['CM', 'WM', 'CAM', 'CDM'], 前锋: ['CF', 'LW', 'RW'],
}
const filters = ['适配', '全部', ...Object.keys(lines)]
// 只在上阵时限制品质和位置，浏览时保留完整名单。
const anyPosition: Slot = { slot_id: 0, zone: 'back', place: '', allowed_positions: Object.values(lines).flat() }
const catalog = shallowRef<PlayerRecord[]>([])
const loading = ref(false), error = ref('')
let disposed = false
onUnmounted(() => { disposed = true })

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const records: PlayerRecord[] = []
    for (let page = 1; ; page++) {
      const { items, total } = await listPlayers({ page, page_size: 50 })
      if (disposed) return
      records.push(...items)
      if (!items.length || records.length >= total) break
    }
    catalog.value = records.filter(p => integer(p.id) && integer(p.player_id))
  } catch (e) {
    error.value = (e as Error).message || '球员库加载失败'
  } finally { loading.value = false }
}
onMounted(load)

const keyword = ref(''), filter = ref('全部'), page = ref(1)
const quality = ref(0), skill = ref('')
const pageSize = 6
const slot = computed(() => props.slots[props.selected])
watch([() => props.selected, slot, () => props.country], () => {
  keyword.value = ''
  filter.value = '全部'
  quality.value = 0
  skill.value = ''
  page.value = 1
})
watch([keyword, filter, quality, skill], () => { page.value = 1 })

const used = (p: PlayerRecord) => props.used.includes(p.player_id)
const blocked = (p: PlayerRecord) => props.disabled || used(p) || !!playerError(p, anyPosition)
const fits = (p: PlayerRecord) => !!slot.value && p.positions.some(pos => slot.value.allowed_positions.includes(pos))
const matches = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  const line = lines[filter.value]
  return catalog.value.filter(p => {
    if (!sameCountry(p, props.country)) return false
    if (quality.value && p.quality !== quality.value) return false
    if (skill.value && hasNationSkill(p) !== (skill.value === 'live')) return false
    if (filter.value === '适配' && (!fits(p) || playerError(p, anyPosition))) return false
    if (line && !p.positions.some(pos => line.includes(pos))) return false
    return !query || p.name.toLowerCase().includes(query) || p.skill.toLowerCase().includes(query)
  }).sort((a, b) => Number(used(a)) - Number(used(b)))
})
const pages = computed(() => Math.ceil(matches.value.length / pageSize))
const visible = computed(() => matches.value.slice((page.value - 1) * pageSize, page.value * pageSize))

function start(event: DragEvent, p: PlayerRecord) {
  if (blocked(p)) return event.preventDefault()
  event.dataTransfer?.setData('text/plain', String(p.id))
  emit('drag', p)
}
</script>

<template>
  <section class="nation-pool" aria-label="球员库">
    <div class="pool-heading"><strong>{{ country }}国家队球员库</strong><small>紫卡及以上可上阵</small></div>
    <el-input v-model="keyword" clearable aria-label="搜索球员姓名或技能" placeholder="搜索球员姓名或技能" />
    <div class="pool-selects">
      <select v-model="quality" aria-label="球员品质">
        <option :value="0">全部品质</option>
        <option v-for="q in qualities" :key="q.value" :value="q.value">{{ q.label }}</option>
      </select>
      <select v-model="skill" aria-label="技能状态">
        <option value="">全部技能状态</option><option value="live">已配置技能</option><option value="basic">未配置技能</option>
      </select>
    </div>
    <div class="pool-filters">
      <el-button v-for="label in filters" :key="label" :type="filter === label ? 'primary' : 'default'" :aria-pressed="filter === label"
        @click="filter = label">{{ label }}</el-button>
    </div>
    <div v-if="loading" role="status">正在加载球员库…</div>
    <div v-else-if="error" role="alert">{{ error }} <el-button type="primary" link @click="load">重试</el-button></div>
    <div v-else-if="!matches.length" role="status">{{ country ? '没有符合当前国籍和筛选条件的球员' : '请先填写活动国家' }}</div>
    <template v-else>
      <div class="pool-list">
        <button v-for="p in visible" :key="p.id" type="button" class="pool-player" :data-id="p.id"
          :disabled="blocked(p)" :draggable="!blocked(p)"
          :title="`${p.name} #${p.id} · ${qualityName(p.quality)} · ${p.positions.join('/')} · ${nationSkillLabel(p)}`"
          @click="!blocked(p) && fits(p) && emit('choose', p)" @dragstart="start($event, p)" @dragend="emit('end')">
          <NationFace :player="p" />
          <span class="pool-info">
            <b>{{ p.name }} <small>#{{ p.id }}</small></b>
            <small>{{ qualityName(p.quality) }} · {{ p.positions.join('/') }}</small>
            <small>{{ nationSkillLabel(p) }}</small>
          </span>
          <small :class="{ 'pool-ready': !blocked(p) && fits(p) }">
            {{ playerError(p, anyPosition) || (used(p) ? '已上阵' : disabled ? '只读' : fits(p) ? '上阵 ＋' : '可拖动') }}
          </small>
        </button>
      </div>
      <div class="pool-pages">
        <el-button :disabled="page === 1" @click="page--">上一页</el-button>
        <small aria-live="polite">{{ page }} / {{ pages }} · {{ matches.length }} 人</small>
        <el-button :disabled="page === pages" @click="page++">下一页</el-button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.nation-pool { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; line-height: 1.4; container-type: inline-size }
.pool-heading, .pool-pages { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 6px; overflow-wrap: anywhere }
.pool-heading strong { font-size: 17px; color: #245c48 }
.nation-pool small, .nation-pool [role=status] { color: #52665c; font-size: 14px }
.nation-pool [role=alert] { overflow-wrap: anywhere }
.pool-filters { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 4px }
.pool-filters button, .pool-pages button { padding: 0 6px; font-size: 14px; margin: 0 }
.pool-selects { display: grid; grid-template-columns: 1fr 1fr; gap: 6px }
.pool-selects select { min-width: 0; color: inherit; border: 1px solid var(--el-border-color); border-radius: 4px; background: white; padding: 6px }
.pool-list { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 6px }
.pool-player { display: grid; min-width: 0; grid-template-columns: 44px minmax(0, 1fr) auto; gap: 8px; align-items: center; text-align: left; color: inherit; background: white; padding: 7px 8px; border: 1px solid var(--el-border-color); border-radius: 7px; user-select: none }
.pool-player:enabled:hover, .pool-player:focus-visible { background: var(--el-color-primary-light-9); border-color: var(--el-color-primary) }
.pool-player:disabled { cursor: default; color: #52665c; background: #f5f7f8 }
.pool-player[draggable=true] { cursor: grab }
.pool-player > * { pointer-events: none }
.pool-info > * { display: block; overflow: hidden; white-space: nowrap; text-overflow: ellipsis }
.pool-info b small { font-weight: 400 }
.pool-player .pool-ready { color: var(--el-color-primary-dark-2); font-weight: 600 }
@container (max-width: 290px) {
  .pool-filters { grid-template-columns: repeat(3, minmax(0, 1fr)) }
  .pool-info > * { white-space: normal; overflow-wrap: anywhere }
}
</style>
