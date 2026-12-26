<script setup lang="ts">
import { ref } from 'vue'
import FormationPitch from '../formations/FormationPitch.vue'
import AttributeDetails from '../components/AttributeDetails.vue'
import { scopeLabel, statLabel, stats, zoneLabel, type Formation, type FormationOption, type Place } from '../formations/types'

export interface Squad {
  club: string; manager: string; score: number; formation: Formation | null
  members: { player_id: number; name: string; rating: number; positions: string[]; stats: number[]; attributes?: import('../attributes').Attributes }[]
}
const props = defineProps<{ team: Squad; options: FormationOption[]; places: Place[] }>()
const emit = defineEmits<{ close: [] }>()
const selected = ref(1)
const target = (id: number) => props.options.find(o => o.id === id)?.name ?? `阵型 #${id}`
</script>

<template>
  <el-dialog :model-value="true" :title="team.club + ' · 球队阵容'" width="min(1150px, 96vw)" top="4vh" @close="emit('close')">
    <div class="squad-summary">经理人昵称：{{ team.manager }} · 综合分数 {{ team.score }} · {{ team.formation?.name ?? '尚未保存阵型' }}</div>
    <div class="squad-grid">
      <FormationPitch v-if="team.formation && places.length" :slots="team.formation.slots" :places="places" :selected="selected" @select="selected = $event">
        <template #card="{slot}">
          <strong>{{ team.members[slot.slot_id-1]?.name }}</strong>
          <span>{{ zoneLabel(slot.zone) }} · {{ team.members[slot.slot_id-1]?.rating }}</span>
        </template>
      </FormationPitch>
      <div class="squad-stats">
        <h3>首发球员 · 属性概览</h3>
        <div class="squad-scroll"><table><thead><tr><th>球员 / 位置</th><th>评分</th><th v-for="s in stats" :key="s.value">{{ s.label }}</th></tr></thead>
          <tbody><tr v-for="(p,i) in team.members" :key="i" :class="{ picked: selected === i+1 }" @click="selected=i+1">
            <td>{{ p.name }}<small>{{ p.positions.join(' / ') }}</small></td><td>{{ p.rating }}</td><td v-for="(n,j) in p.stats" :key="j">{{ n }}</td>
          </tr></tbody></table></div>
        <AttributeDetails v-if="team.members[selected-1]?.attributes" :title="`${team.members[selected-1].name} · 属性明细`" :values="team.members[selected-1].attributes" :totals="team.members[selected-1].stats" />
        <template v-if="team.formation">
          <h3>阵型增益</h3><span v-if="!team.formation.bonuses.length">暂无增益</span>
          <p v-for="b in team.formation.bonuses" :key="b.scope+b.stat">{{ scopeLabel(b.scope) }} · {{ statLabel(b.stat) }} +{{ b.percent }}%</p>
          <h3>阵型克制</h3><span v-if="!team.formation.counters.length">暂无克制</span>
          <p v-for="c in team.formation.counters" :key="c.target_formation_id+c.scope+c.stat">对阵 {{ target(c.target_formation_id) }}：对方{{ scopeLabel(c.scope) }} · {{ statLabel(c.stat) }} −{{ c.percent }}%</p>
        </template>
      </div>
    </div>
  </el-dialog>
</template>

<style scoped>
.squad-summary{font-size:16px;margin:6px 0 16px;overflow-wrap:anywhere}
.squad-grid{display:grid;grid-template-columns: minmax(515px,1fr) minmax(0,1fr);gap:22px;align-items:start}
.squad-stats:only-child{grid-column:1/-1}.squad-stats{min-width:0;font-size:16px}.squad-scroll{overflow:auto}
.squad-grid :deep(.pitch-slot strong){overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:100%;display:block}
table{width:100%;border-collapse:collapse;font-size:15px;font-variant-numeric:tabular-nums}th,td{padding:9px 6px;border-bottom:1px solid #e4ede7;text-align:center;white-space:nowrap}
td:first-child,th:first-child{text-align:left}small{display:block;color:#567563;font-size:14px}.picked{background:#e2f5eb}tbody tr{cursor:pointer}
h3{margin:20px 0 10px;font-size:17px}p{margin:6px 0}
@media(max-width:1100px){.squad-grid{grid-template-columns:minmax(0,1fr)}}
</style>
