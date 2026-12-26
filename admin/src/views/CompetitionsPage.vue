<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { request } from '../api'
import LeagueControl from './LeagueControl.vue'
import { stats, type FormationPreviewResult } from '../formations/types'
import AttributeDetails from '../components/AttributeDetails.vue'
interface RecordRow {
  id: number; kind: 'friendly' | 'challenge'; clubs: string[]; ratings: number[]; shapes: string[]; score: number[]; started_at: number
}
const labels = { friendly: '友谊赛', challenge: '玩家挑战赛' }
const rows = ref<RecordRow[]>([]), kind = ref(''), page = ref(1), busy = ref(false), error = ref('')
const detail = ref<RecordRow & { names: string[][]; rules: FormationPreviewResult }>()
async function load(n: number, id?: number) {
  if (busy.value) return
  busy.value = true; error.value = ''
  try {
    if (id) detail.value = await request(`/contests/${id}`)
    else {
      rows.value = (await request<{ items: RecordRow[] }>(`/contests?kind=${kind.value}&page=${n}`)).items
      page.value = n
    }
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(() => load(1))
</script>
<template>
  <main class="page-content">
    <div class="page-heading"><div><h1>赛事管理</h1><p>按开赛时间查看比赛结果及双方实际生效的阵型规则。</p></div></div>
    <LeagueControl />
    <section class="panel">
      <el-radio-group v-model="kind" :disabled="busy" @change="load(1)">
        <el-radio-button value="">全部战报</el-radio-button><el-radio-button v-for="(name,k) in labels" :key="k" :value="k">{{ name }}</el-radio-button>
      </el-radio-group>
      <el-button :loading="busy" @click="load(1)">刷新</el-button>
      <p v-if="error" role="alert">{{ error }}</p>
      <el-table :data="rows" empty-text="暂无已完成比赛" stripe>
        <el-table-column label="开赛时间" min-width="180"><template #default="{ row }">{{ new Date(row.started_at*1000).toLocaleString('zh-CN') }}</template></el-table-column>
        <el-table-column label="赛事" width="128"><template #default="{ row }">{{ labels[row.kind as RecordRow['kind']] }}</template></el-table-column>
        <el-table-column label="主队" min-width="150"><template #default="{ row }">{{ row.clubs[0] }} · {{ row.ratings[0] }} 分</template></el-table-column>
        <el-table-column label="比分" width="86"><template #default="{ row }"><b>{{ row.score.join(' : ') }}</b></template></el-table-column>
        <el-table-column label="客队" min-width="150"><template #default="{ row }">{{ row.clubs[1] }} · {{ row.ratings[1] }} 分</template></el-table-column>
        <el-table-column label="操作" width="120"><template #default="{ row }"><el-button link type="primary" :disabled="busy" @click="load(page,row.id)">开赛属性</el-button></template></el-table-column>
      </el-table>
      <div class="pages"><el-button :disabled="busy || page===1" @click="load(page-1)">上一页</el-button>第 {{ page }} 页<el-button :disabled="busy || rows.length<10" @click="load(page+1)">下一页</el-button></div>
    </section>
    <el-dialog :model-value="!!detail" title="开赛属性 · 加成前 → 加成后" width="min(1080px,96vw)" @close="detail=undefined">
      <template v-if="detail"><section v-for="(side,i) in [detail.rules.left,detail.rules.right]" :key="i">
        <h3>{{ detail.clubs[i] }} · {{ side.formation.name }} · {{ detail.ratings[i] }} 分</h3>
        <el-table :data="side.slots">
          <el-table-column label="首发球员" min-width="220"><template #default="{row}">{{ detail?.names[i]?.[row.slot_id-1] }}
            <AttributeDetails v-if="row.final_attributes" title="开赛子项" :before="row.base_attributes" :values="row.final_attributes" :totals="row.final_stats" />
          </template></el-table-column>
          <el-table-column label="站位" prop="label" min-width="155" />
          <el-table-column v-for="(stat,j) in stats" :key="stat.value" :label="stat.label" min-width="124"><template #default="{row}">{{ row.base_stats[j] }} → {{ row.final_stats[j] }}<small v-if="row.bonus_percent[j] || row.reduction_percent[j]">增益 {{ row.bonus_percent[j] }}% · 克制 {{ row.reduction_percent[j] }}%</small></template></el-table-column>
        </el-table>
      </section></template>
    </el-dialog>
  </main>
</template>
<style scoped>
.panel{padding:22px}.el-radio-group{margin:0 18px 16px 0}.pages{display:flex;gap:18px;align-items:center;justify-content:flex-end;margin-top:18px}small{display:block;font-size:14px;color:#167458}h3{margin:18px 0}p[role=alert]{color:#a73826}
</style>
