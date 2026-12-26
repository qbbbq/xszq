<script setup lang="ts">
import { computed, ref } from 'vue'
import { dimensions, positions, versionName, type AlbumBond, type AlbumConfig, type AlbumSource } from '../album'
import { effects, fullCounts, level } from '../albumPreview'
import { uniform } from '../attributes'
import NationPicker from './NationPicker.vue'
import type { PlayerRecord } from '../types'

const props = defineProps<{ config: AlbumConfig; sources: AlbumSource[]; focus?: AlbumBond }>()
const included = ref(props.config.bonds.filter(b => b.enabled || b === props.focus))
const hasSkill = (b: AlbumBond) => b.tiers.some(t => t.skills.length)
const equipped = ref(included.value.filter(hasSkill).sort((a,b) => Number(b === props.focus) - Number(a === props.focus)).slice(0,3))
const counts = ref(fullCounts(props.config.bonds))
const members = computed(() => [...new Set(included.value.flatMap(b => b.members))])
function clearCounts() {
  for (const id of Object.keys(counts.value)) counts.value[Number(id)] = 0
}
const target = ref({ version: String(props.focus?.members[0] || members.value[0] || ''), position: 'FW', country: '' })
const base = ref(uniform(100)), picking = ref(false)
function pick(p: PlayerRecord) {
  target.value = { version: String(p.id), country: p.country, position: p.legacy_position }
  base.value = { ...p.base_attributes }
  picking.value = false
}
const result = computed(() => effects(props.config, included.value, equipped.value, counts.value, target.value, base.value))
function gap(b: AlbumBond) {
  const tier = b.tiers[level(b, counts.value)]
  if (!tier) return '已满档'
  return b.members.filter(id => counts.value[id] < tier.count).map(id => `${versionName(id,props.sources)} 差 ${tier.count - counts.value[id]} 张`).join('、')
}
</script>

<template>
  <h3>模拟收藏</h3>
  <p class="hint">仅用于预览，不会写入配置或玩家记录。同一版本共用张数，属性自动生效。最多装备 3 组技能，个人技能每人最多 2 个，联动不占个人槽。</p>
  <div class="tools"><el-button @click="counts = fullCounts(config.bonds)">全部满档</el-button><el-button @click="clearCounts">清空张数</el-button></div>
  <div class="scroll"><table>
    <thead><tr><th>参与预览</th><th>装备技能 {{ equipped.length }}/3</th><th>最高档</th><th>下档缺口</th></tr></thead>
    <tbody><tr v-for="(b,i) in config.bonds" :key="i">
      <td><label><input type="checkbox" v-model="included" :value="b" @change="equipped = equipped.filter(x => included.includes(x))" /> {{ b.name }}{{ b.enabled ? '' : '（草稿）' }}</label></td>
      <td><input v-if="hasSkill(b)" type="checkbox" :aria-label="`装备${b.name}`" v-model="equipped" :value="b" :disabled="!included.includes(b) || (!equipped.includes(b) && equipped.length >= 3)" /></td>
      <td>{{ included.includes(b) ? level(b,counts) : '-' }}</td><td>{{ included.includes(b) ? gap(b) : '' }}</td>
    </tr></tbody>
  </table></div>
  <div class="fields"><label v-for="id in members" :key="id">{{ versionName(id, sources) }}（张）<input type="number" min="0" :name="`count-${id}`" v-model.number="counts[id]" /></label></div>
  <p>已装备且解锁的技能（去重）</p>
  <p v-for="(s,i) in result.skills" :key="i">{{ s.name }} · {{ versionName(s.target,sources) }} {{ s.partner ? `与 ${versionName(s.partner,sources)} 同时上阵` : '本人上阵' }} · 概率 {{ s.chance/100 }}% · 增幅 {{ s.percent }}% · 持续 {{ s.duration }} 秒 · 冷却 {{ s.cooldown }} 秒 · 每场 {{ s.limit }} 次</p>
  <p class="hint" v-if="!result.skills.length">暂无可用技能，未实现技能不生效。</p>
  <h3>目标球员 · 加成汇总</h3>
  <div class="fields">
    <label>版本 ID<input v-model.trim="target.version" inputmode="numeric" /></label>
    <label>上场位置<select v-model="target.position" name="previewPosition"><option v-for="(name,k) in positions" :key="k" :value="k">{{ name }}</option></select></label>
    <label>国籍<input v-model.trim="target.country" /></label>
    <el-button @click="picking = true">导入球员基础属性</el-button>
  </div>
  <p>属性来源：{{ result.sources.join('、') || '无匹配组合' }}</p>
  <p class="hint">基值默认 100，可调整为成长、强化和装备后的数值。百分比合并取整后再加固定值，不含阵型及临场效果。</p>
  <div class="tools inset"><strong v-for="(name,k,i) in dimensions" :key="k">{{ name }} {{ result.totals[i].value }}（+{{ result.totals[i].delta }}）</strong></div>
  <div class="scroll"><table>
    <thead><tr><th>细分</th><th>基值</th><th>固定 / 生效</th><th>百分比 / 生效</th><th>加成</th><th>合计</th></tr></thead>
    <tbody><tr v-for="r in result.rows" :key="r.k">
      <td>{{ r.name }}</td><td><input type="number" min="0" :aria-label="`${r.name}基值`" v-model.number="base[r.k]" /></td>
      <td :class="{warning:r.fixed !== r.f}">{{ r.fixed }} / {{ r.f }}</td><td :class="{warning:r.percent !== r.p}">{{ r.percent }}% / {{ r.p }}%</td><td>+{{ r.delta }}</td><td>{{ r.value }}</td>
    </tr></tbody>
  </table></div>
  <NationPicker v-if="picking" title="选择预览球员" @choose="pick" @close="picking = false" />
</template>
