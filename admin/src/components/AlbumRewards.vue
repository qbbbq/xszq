<script setup lang="ts">
import { can } from '../access'
import { ref } from 'vue'
import { qualities } from '../types'
import { rewardKinds, versionName, type AlbumReward, type AlbumSource } from '../album'
import { newReward, maxReward } from '../albumConfig'
import NationPicker from './NationPicker.vue'

defineProps<{ rewards: AlbumReward[]; sources: AlbumSource[]; items: Record<number,string> }>()
const picking = ref<AlbumReward>()
</script>

<template>
  <div class="tools"><strong>达成奖励 · {{ rewards.length }}</strong><el-button plain v-if="can('album.edit')" @click="rewards.push(newReward())">添加奖励</el-button></div>
  <div class="fields inset" v-for="(r,i) in rewards" :key="i">
    <label>奖励类型<select v-model="r.kind" name="rewardKind" @change="Object.assign(r, newReward(r.kind))">
      <option v-for="(label,k) in rewardKinds" :key="k" :value="k">{{ label }}</option>
    </select></label>
    <label v-if="r.kind === 'item'">道具<select v-model="r.id"><option v-for="(name,id) in items" :key="id" :value="Number(id)">#{{ id }} {{ name }}</option></select></label>
    <template v-if="r.kind === 'card'">
      <label>奖励版本 ID<input type="number" min="1" v-model.number="r.id" /></label>
      <el-button v-if="can('album.edit') && can('players.view')" @click="picking = r">选卡 {{ r.id ? versionName(r.id, sources) : '' }}</el-button>
    </template>
    <label v-if="r.kind === 'random_card'">随机品质<select v-model="r.quality"><option v-for="q in qualities" :key="q.value" :value="q.value">{{ q.label }}</option></select></label>
    <label v-if="r.kind === 'random_card' || r.kind === 'card'">强化等级<input type="number" min="1" max="9" v-model.number="r.level" /></label>
    <label>数量<input type="number" name="amount" min="1" :max="maxReward(r.kind)" v-model.number="r.amount" /></label>
    <el-button type="danger" text v-if="can('album.edit')" @click="rewards.splice(i,1)">移除奖励</el-button>
    <div v-if="r.kind === 'random_item'" class="wide tools">
      <strong>等概率道具池 · {{ r.item_ids.length ? `每种 ${Number((100/r.item_ids.length).toFixed(4))}%` : '请选择道具' }}</strong>
      <label v-for="(name,id) in items" :key="id"><input type="checkbox" v-model="r.item_ids" :value="Number(id)" /> #{{ id }} {{ name }}</label>
    </div>
    <small v-if="r.kind === 'random_card'" class="wide">按品质等概率抽取可发放版本，不含商城专属。保存时由服务端检查奖池。</small>
  </div>
  <NationPicker v-if="picking && can('album.edit') && can('players.view')" @choose="picking.id = $event.id; picking = undefined" @close="picking = undefined" />
</template>
