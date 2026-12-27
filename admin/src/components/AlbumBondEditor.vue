<script setup lang="ts">
import { can } from '../access'
import { computed, ref } from 'vue'
import { integer, qualityName } from '../exchange'
import { positions, scopes, skillKinds, stats, versionName, type AlbumBond, type AlbumBonus, type AlbumSkill, type AlbumSource } from '../album'
import { obtainable, sourceText } from '../albumConfig'
import NationFace from './NationFace.vue'
import NationPicker from './NationPicker.vue'
import AlbumRewards from './AlbumRewards.vue'

const props = defineProps<{ bond: AlbumBond; sources: AlbumSource[]; items: Record<number,string> }>()
const search = ref(''), page = ref(1), picking = ref<AlbumBonus>(), browse = ref(!props.bond.members.length)
const members = computed(() => props.bond.members.map(id => ({ id, rows: props.sources.filter(s => s.version_id === id) })))
const matches = computed(() => {
  const q = search.value.trim().toLowerCase()
  return props.sources.filter(s => s.name.toLowerCase().includes(q) || String(s.version_id).includes(q))
})
const future = computed(() => {
  const id = Number(search.value)
  return integer(id) && String(id) === search.value.trim() && !props.sources.some(s => s.version_id === id) ? id : 0
})
function addTier() {
  const tiers = props.bond.tiers
  tiers.push({ count: (tiers.at(-1)?.count || 0) + 1, bonuses: [], skills: [], rewards: [] })
}
function changeSkill(s: AlbumSkill) {
  if (Object.hasOwn(skillKinds, s.kind)) s.name = skillKinds[s.kind as keyof typeof skillKinds]
  s.partner = s.kind === 'duo' ? props.bond.members.find(id => id !== s.target) || 0 : 0
}
const skillParams = [
  ['chance','概率（万分比）',1,10000], ['percent','增幅（%）',1,100], ['duration','持续（秒）',1,5400],
  ['cooldown','冷却（秒）',0,5400], ['limit','单场次数',1,100],
] as const
</script>

<template>
  <h3>组合成员 · {{ members.length }}</h3>
  <p class="hint">按球员版本绑定。每名成员都须达到同一档的张数，商城未入池的版本仅可用于草稿。</p>
  <div v-for="({id, rows},i) in members" :key="id" class="tools inset">
    <NationFace :player="rows[0] || { portrait_file: '' }" thumbnail />
    <strong>{{ versionName(id, sources) }}</strong>
    <span v-if="!rows.length" class="warning">未入池 · 无法获取</span>
    <span v-for="s in rows" :key="s.pool" :class="{warning: !obtainable(s)}">{{ qualityName(s.quality) }} · {{ sourceText(s) }}</span>
    <el-button type="danger" text @click="bond.members.splice(i,1)">移除成员</el-button>
  </div>
  <div class="tools">
    <input type="search" aria-label="搜索球员版本" v-model="search" placeholder="输入球员名称或版本 ID" @input="page = 1" />
    <el-button v-if="!search.trim()" @click="browse = !browse; page = 1">{{ browse ? '收起版本' : '浏览商城版本' }}</el-button>
    <span class="hint">商城版本 {{ matches.length }} 个</span>
    <el-button v-if="future" :disabled="bond.members.includes(future)" @click="bond.members.push(future)">添加未入池版本 #{{ future }}</el-button>
  </div>
  <div v-if="search.trim() || browse" class="inset">
    <div class="tools" v-for="s in matches.slice((page-1)*6, page*6)" :key="`${s.version_id}:${s.pool}`">
      <NationFace :player="s" thumbnail />
      <strong>{{ s.name }} #{{ s.version_id }}</strong>{{ qualityName(s.quality) }} · {{ sourceText(s) }}
      <el-button :disabled="bond.members.includes(s.version_id)" @click="bond.members.push(s.version_id)">{{ bond.members.includes(s.version_id) ? '已添加' : '添加成员' }}</el-button>
    </div>
    <p v-if="!matches.length">未找到商城版本，可输入完整版本 ID 创建草稿。</p>
    <div v-if="matches.length > 6" class="tools"><el-button :disabled="page === 1" @click="page--">上一页</el-button>{{ page }} / {{ Math.ceil(matches.length/6) }}<el-button :disabled="page*6 >= matches.length" @click="page++">下一页</el-button></div>
  </div>
  <h3>逐档配置</h3>
  <p class="hint">属性只取当前最高档，请填写完整加成。技能逐档继承，需装备组合；跨档奖励逐档发放，组合标识和门槛共同用于去重。</p>
  <details v-for="(tier,i) in bond.tiers" :key="i" :open="i === 0" class="stage">
    <summary>第 {{ i+1 }} 档 · 各 {{ tier.count }} 张　{{ tier.bonuses.map(a => `${stats[a.stat]} +${a.fixed} / +${a.percent}%`).join('、') || '无属性' }}　{{ tier.skills.map(s => s.name).join('、') }}　奖励 {{ tier.rewards.length }} 项</summary>
    <div class="tools">
      <label>各成员张数 <input type="number" name="tierCount" min="1" max="1000000" v-model.number="tier.count" /></label>
      <el-button type="danger" text @click="bond.tiers.splice(i,1)">移除档位</el-button>
    </div>
    <div class="tools"><strong>普通属性</strong><el-button plain @click="tier.bonuses.push({scope:'all',target:'',stat:'attack',fixed:1,percent:0})">添加属性</el-button></div>
    <div class="fields inset" v-for="(a,j) in tier.bonuses" :key="j">
      <label>属性<select v-model="a.stat" name="stat"><option v-for="(label,k) in stats" :key="k" :value="k">{{ label }}</option></select></label>
      <label>范围<select v-model="a.scope" name="scope" @change="a.target = a.scope === 'position' ? 'FW' : ''"><option v-for="(label,k) in scopes" :key="k" :value="k">{{ label }}</option></select></label>
      <label v-if="a.scope === 'position'">位置<select v-model="a.target"><option v-for="(label,k) in positions" :key="k" :value="k">{{ label }} {{ k }}</option></select></label>
      <label v-if="a.scope === 'country'">国籍<input v-model.trim="a.target" /></label>
      <template v-if="a.scope === 'version'">
        <label>版本 ID<input v-model.trim="a.target" name="target" inputmode="numeric" /></label>
        <el-button v-if="can('album.edit') && can('players.view')" @click="picking = a">搜索球员</el-button>
      </template>
      <label>固定值<input type="number" min="0" max="1000" v-model.number="a.fixed" /></label>
      <label>百分比（%）<input type="number" min="0" max="100" v-model.number="a.percent" /></label>
      <el-button text type="danger" @click="tier.bonuses.splice(j,1)">移除属性</el-button>
    </div>
    <div class="tools"><strong>新增技能</strong><el-button plain @click="tier.skills.push({kind:'genius',name:skillKinds.genius,target:bond.members[0] || 0,partner:0,chance:2500,percent:15,duration:30,cooldown:300,limit:3})">添加技能</el-button></div>
    <div class="fields inset" v-for="(s,j) in tier.skills" :key="j">
      <label>技能类型<select name="skillKind" :value="Object.hasOwn(skillKinds,s.kind) ? s.kind : ''" @change="s.kind = ($event.target as HTMLSelectElement).value; changeSkill(s)">
        <option value="genius">天才领域 · 突破</option><option value="king">王者之心 · 射门</option><option value="duo">双骄时代 · 同时上阵</option><option value="">未实现 · 仅草稿</option>
      </select></label>
      <label v-if="!Object.hasOwn(skillKinds,s.kind)">自定义技能标识<input v-model.trim="s.kind" /></label>
      <label>技能名称<input v-model="s.name" /></label>
      <label>目标<select v-model="s.target" name="skillTarget"><option v-for="id in bond.members" :key="id" :value="id">{{ versionName(id,sources) }}</option></select></label>
      <label v-if="!['genius','king'].includes(s.kind)">搭档<select v-model="s.partner" name="partner"><option v-if="s.kind !== 'duo'" :value="0">无</option><option v-for="id in bond.members" :key="id" :value="id" :disabled="id === s.target">{{ versionName(id,sources) }}</option></select></label>
      <label v-for="[k,label,min,max] in skillParams" :key="k">{{ label }} {{ k === 'chance' ? `${s.chance/100}%` : '' }}<input type="number" :name="k" :min="min" :max="max" v-model.number="s[k]" /></label>
      <el-button text type="danger" @click="tier.skills.splice(j,1)">移除技能</el-button>
    </div>
    <AlbumRewards :rewards="tier.rewards" :sources="sources" :items="items" />
  </details>
  <el-button plain @click="addTier">添加档位</el-button>
  <NationPicker v-if="picking && can('album.edit') && can('players.view')" title="选择属性目标版本" @choose="picking.target = String($event.id); picking = undefined" @close="picking = undefined" />
</template>
