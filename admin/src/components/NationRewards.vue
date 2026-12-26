<script setup lang="ts">
import type { Reward } from '../quests'
import type { ItemPermission } from '../exchange'
defineProps<{ title: string; rewards: Reward[]; items: ItemPermission[]; readonly: boolean }>()
defineEmits<{ pick: [reward: Reward] }>()
</script>

<template>
  <div class="row">
    <strong>{{ title }}</strong><small v-if="!rewards.length">不发放</small>
    <el-button v-if="!readonly" plain size="small" @click="rewards.push({kind:'vouchers', id:0, level:0, amount:1})">添加奖励</el-button>
  </div>
  <div class="row" v-for="(r,i) in rewards" :key="i">
    <select aria-label="奖励类型" v-model="r.kind" @change="r.id = 0; r.level = r.kind === 'card' ? 1 : 0">
      <option value="vouchers">点券</option><option value="item">道具</option><option value="card">球员卡</option>
    </select>
    <select v-if="r.kind === 'item'" v-model="r.id" aria-label="道具">
      <option :value="0">选择道具</option><option v-for="item in items" :key="item.item" :value="item.item">#{{ item.item }} {{ item.name }}</option>
    </select>
    <template v-if="r.kind === 'card'">
      <label>版本 ID<input type="number" min="1" v-model.number="r.id"></label>
      <el-button v-if="!readonly" @click="$emit('pick',r)">选卡</el-button>
      <label>等级<input type="number" min="1" max="9" v-model.number="r.level"></label>
    </template>
    <label>数量<input type="number" min="1" :max="r.kind === 'card' ? 100 : 1000000000" v-model.number="r.amount"></label>
    <el-button v-if="!readonly" text type="danger" @click="rewards.splice(i,1)">移除奖励</el-button>
  </div>
</template>
