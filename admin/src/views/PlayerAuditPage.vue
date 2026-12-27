<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { request } from '../api'
import { qualities, playerTypeByQuality } from '../types'
import { auditChanges, auditDrafts, ranges, validDraft, type AuditRow, type Draft } from '../playerAudit'

const rows = ref<AuditRow[]>([])
const selected = ref<AuditRow[]>([])
const drafts = ref<Draft[]>([])
const last = ref<{ receipt: string; drafts: Draft[] }>()
const busy = ref(false)
const error = ref('')
const dialog = ref(false)
const undo = ref(false)
const keyword = ref('')
const issue = ref('异常版本')
const page = ref(1)
const size = 20
const quality = (q: number) => qualities.find(x => x.value === q)
const issues = computed(() => [...new Set(rows.value.flatMap(r => r.issues))])
const filtered = computed(() => rows.value.filter(r =>
  (issue.value === '全部版本' || (issue.value === '异常版本' ? r.issues.length : r.issues.includes(issue.value))) &&
  [r.name, r.country, r.code, r.id, r.player_id].some(x => String(x).toLowerCase().includes(keyword.value.trim().toLowerCase()))))
const visible = computed(() => filtered.value.slice((page.value - 1) * size, page.value * size))
const changes = computed(() => auditChanges(drafts.value))
const changed = computed(() => drafts.value.filter(d => d.quality !== d.row.quality || d.rating !== d.row.rating))
const canSave = computed(() => changed.value.length > 0 && (undo.value || changed.value.every(validDraft)))
watch([keyword, issue], () => { page.value = 1 })
watch(visible, () => { selected.value = [] })

async function reload() {
  busy.value = true
  error.value = ''
  try {
    rows.value = (await request<{ items: AuditRow[] }>('/player-audit')).items
    if (!['全部版本', '异常版本', ...issues.value].includes(issue.value)) issue.value = '异常版本'
    page.value = Math.max(1, Math.min(page.value, Math.ceil(filtered.value.length / size)))
  } catch (e) {
    rows.value = []
    error.value = e instanceof Error ? e.message : '检测失败'
  } finally { busy.value = false }
}
function preview(mode: 'manual' | 'rating' | 'quality' | 'undo', items = selected.value) {
  undo.value = mode === 'undo'
  drafts.value = mode === 'undo' ? last.value?.drafts ?? [] : auditDrafts(items, mode)
  dialog.value = drafts.value.length > 0
}
async function submit() {
  if (!can(undo.value ? 'audit.rollback' : 'audit.edit')) return
  if (busy.value || !canSave.value) return
  busy.value = true
  try {
    if (undo.value) {
      await request('/player-audit/rollback', 'POST', { receipt: last.value?.receipt })
      last.value = undefined
    } else {
      const { receipt } = await request<{ receipt: string }>('/player-audit', 'POST', { items: changes.value })
      last.value = { receipt, drafts: changed.value }
    }
    dialog.value = false
    ElMessage.success(undo.value ? '已回滚' : `已修改 ${changes.value.length} 个版本`)
    await reload()
  } catch (e) { ElMessage.error(e instanceof Error ? e.message : '提交失败，请重新检测') }
  finally { busy.value = false }
}
onMounted(reload)
</script>

<template>
  <main class="page-content">
    <div class="page-heading">
      <div><h1>品质审查</h1><p>已检测 {{ rows.length }} 个版本，{{ rows.filter(r => r.issues.length).length }} 个存在异常。检测不会修改资料。</p></div>
      <el-space wrap>
        <el-button v-if="last && can('audit.rollback')" :disabled="busy" data-test="undo" @click="preview('undo')">回滚最近一批</el-button>
        <el-button type="primary" :loading="busy" @click="reload">重新检测</el-button>
      </el-space>
    </div>
    <section class="panel filter-panel audit-filters">
      <el-input v-model="keyword" clearable placeholder="姓名 / 国籍 / 编号 / 版本代码" aria-label="搜索版本" />
      <el-select v-model="issue" aria-label="检测结果">
        <el-option v-for="option in ['全部版本', '异常版本', ...issues]" :key="option" :value="option" />
      </el-select>
    </section>
    <section class="panel table-panel">
      <div class="table-heading">
        <h2>检测结果 <span v-if="can('audit.edit')" class="count-badge">本页已选 {{ selected.length }}</span></h2>
        <el-space v-if="can('audit.edit')" wrap>
          <el-button :disabled="busy || !selected.length" @click="preview('rating')">按品质修正评分</el-button>
          <el-button :disabled="busy || !selected.length" type="primary" @click="preview('quality')">按评分修正品质</el-button>
        </el-space>
      </div>
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
      <div v-loading="busy" class="table-wrap">
        <el-table :data="visible" row-key="id" empty-text="没有符合条件的版本" @selection-change="selected = $event">
          <el-table-column v-if="can('audit.edit')" type="selection" :selectable="(r: AuditRow) => r.editable" width="44" />
          <el-table-column label="球员 / 版本" min-width="180"><template #default="{ row }">
            <strong>{{ row.name }}</strong> #{{ row.id }}<small>身份 {{ row.player_id }} · {{ row.code }}</small>
          </template></el-table-column>
          <el-table-column prop="country" label="国籍" width="100" />
          <el-table-column label="品质" width="90"><template #default="{ row }"><span class="quality-badge" :style="{ color: quality(row.quality)?.color }">{{ quality(row.quality)?.label }}</span></template></el-table-column>
          <el-table-column prop="rating" label="评分" width="70" />
          <el-table-column label="检测项" min-width="210"><template #default="{ row }">{{ row.issues.join('、') || '正常' }}</template></el-table-column>
          <el-table-column label="修正建议" min-width="145"><template #default="{ row }">
            <template v-if="row.editable && row.fixed !== row.rating">评分 {{ row.fixed }}<span v-if="row.suggested"> 或 {{ quality(row.suggested)?.label }}</span></template>
            <span v-else>无</span>
          </template></el-table-column>
          <el-table-column label="操作" fixed="right" width="96"><template #default="{ row }">
            <el-button v-if="can('audit.edit') && row.editable" link type="primary" :data-test="`edit-${row.id}`" @click="preview('manual', [row])">编辑</el-button>
            <span v-else>{{ playerTypeByQuality[row.quality] === 'custom' ? '定制只读' : '只读' }}</span>
          </template></el-table-column>
        </el-table>
      </div>
      <div class="table-pagination"><span>共 {{ filtered.length }} 个版本</span><el-pagination v-model:current-page="page" background layout="prev, pager, next" :pager-count="5" :total="filtered.length" :page-size="size" /></div>
    </section>
    <p class="page-notice">仅修正品质和评分。80 分推荐球星，保留已有优秀卡；元老仅可调整评分，定制卡不参与修正。</p>
    <el-dialog v-model="dialog" :title="undo ? '回滚差异预览' : '编辑与差异预览'" width="min(850px, 96vw)" :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy" destroy-on-close>
      <p>{{ undo ? '恢复至上次提交前的值。若旧值已变化，整批取消。' : '仅提交有变化的版本。仅在本页可撤销全库最近一批，刷新或服务重启后失效。' }}</p>
      <div class="drafts">
        <el-alert v-if="!undo && changed.length < drafts.length" :title="`未变化的 ${drafts.length - changed.length} 个版本将跳过`" :closable="false" />
        <div v-for="d in drafts" :key="d.row.id" class="draft">
          <div><strong>{{ d.row.name }}</strong> #{{ d.row.id }}<small>{{ d.row.code }}</small></div>
          <div v-if="undo">{{ quality(d.quality)?.label }} {{ d.rating }} → {{ quality(d.row.quality)?.label }} {{ d.row.rating }}</div>
          <template v-else>
            <span>{{ quality(d.row.quality)?.label }} {{ d.row.rating }} →</span>
            <el-select v-model="d.quality" :disabled="busy || d.row.quality === 4" aria-label="目标品质">
              <el-option v-for="q in qualities.filter(q => playerTypeByQuality[q.value] === playerTypeByQuality[d.row.quality])" :key="q.value" :value="q.value" :label="q.label" />
            </el-select>
            <el-input-number v-model="d.rating" :disabled="busy" :min="1" :max="999" :precision="0" aria-label="目标评分" />
            <span :class="{ invalid: !validDraft(d) }">{{ validDraft(d) ? (d.row.rating === d.rating && d.row.quality === d.quality ? '无变化' : '已调整') : `需 ${ranges[d.quality].join('–')} 分` }}</span>
          </template>
        </div>
      </div>
      <template #footer>
        <el-button :disabled="busy" @click="dialog = false">取消</el-button>
        <el-button type="primary" v-if="can(undo ? 'audit.rollback' : 'audit.edit')" data-test="submit" :disabled="!canSave" :loading="busy" @click="submit">确认{{ undo ? '回滚' : '修改' }} {{ changes.length }} 项</el-button>
      </template>
    </el-dialog>
  </main>
</template>

<style scoped>
.audit-filters, .draft { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.audit-filters > * { width: min(100%, 270px); }
small { display: block; color: #62756d; overflow-wrap: anywhere; }
.drafts { max-height: 52vh; overflow: auto; }
.draft { padding: 14px 0; border-top: 1px solid #e3ebe7; }
.draft > div:first-child { flex: 1 1 155px; }
.draft .el-select { width: 108px; }
.draft .el-input-number { width: 134px; }
.invalid { color: var(--el-color-danger); }
</style>
