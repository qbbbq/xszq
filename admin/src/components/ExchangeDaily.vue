<script setup lang="ts">
import { can } from '../access'
import { maxPrice, maxStock, qualityName, type Tier } from '../exchange'
const tiers = defineModel<Tier[]>({ required: true })
defineEmits<{ save: []; refresh: [] }>()
</script>

<template>
  <section class="panel editor">
    <h2>每日精选 <span class="count-badge">计划 {{ tiers.reduce((n,t) => n + Number(t.count), 0) }} 件</span></h2>
    <p class="muted">北京时间零点换批，保存后下批生效。权重按同档占比分配，倍率 100 表示原价，售价向下取整。</p>
    <section v-for="t in tiers" :key="t.quality" class="tier" :inert="!can('exchange.edit')">
      <div class="fields">
        <h3>{{ qualityName(t.quality) || '装备' }}</h3>
        <label>数量（0 至 100）<input v-model.number="t.count" type="number" min="0" max="100"></label>
        <label>单品库存<input v-model.number="t.stock" type="number" min="1" :max="maxStock"></label>
        <label>基础价（点券）<input v-model.number="t.unit_price" type="number" min="1" :max="maxPrice"></label>
      </div>
      <div v-if="t.quality && t.weights && t.multipliers" class="levels">
        <table>
          <thead><tr><th>等级</th><th v-for="i in 9" :key="i">+{{ i }}</th></tr></thead>
          <tbody>
            <tr><th>权重</th><td v-for="i in 9" :key="i"><input v-model.number="t.weights[i-1]" type="number" min="0" max="1000000" :name="`weight-${t.quality}-${i}`" :aria-label="`${qualityName(t.quality)} +${i} 权重`"></td></tr>
            <tr><th>倍率 %</th><td v-for="i in 9" :key="i"><input v-model.number="t.multipliers[i-1]" type="number" min="1" max="1000000" :name="`multiplier-${t.quality}-${i}`" :aria-label="`${qualityName(t.quality)} +${i} 倍率`"></td></tr>
            <tr><th>售价</th><td v-for="i in 9" :key="i">{{ Math.floor(t.unit_price * t.multipliers[i-1] / 100) }}</td></tr>
          </tbody>
        </table>
      </div>
    </section>
    <el-button v-if="can('exchange.edit')" type="primary" @click="$emit('save')">保存配置</el-button><el-button v-if="can('exchange.edit')" @click="$emit('refresh')">手动刷新</el-button>
  </section>
</template>

<style scoped>
.tier { border-top: 1px solid var(--el-border-color); padding: 18px 0; }
.levels { overflow-x: auto; }
table { width: 100%; text-align: center; white-space: nowrap; }
th { padding: 6px; font-weight: 500; color: #67756b; }
.levels input { min-width: 100px; width: 100%; text-align: center; }
</style>
