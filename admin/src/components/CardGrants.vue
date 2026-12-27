<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { listPlayers, request } from '../api'
import { qualities, type PlayerRecord } from '../types'
import { qualityName } from '../exchange'
import { createIdempotencyKey } from '../wallets'
import AttributeDetails from './AttributeDetails.vue'
import NationFace from './NationFace.vue'

interface GrantInput { version_id: number; level: number; quantity: number; reason: string }
interface Grant extends GrantInput {
  id: number; account_id: number; name: string; admin: string; created_at: number; card_ids: number[]
}
interface History { total: number; page: number; page_size: number; records: Grant[] }
const props = defineProps<{ account: { id: number; manager: string; club: string }; leaving?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const path = `/players/${props.account.id}/card-grants`
const catalog = shallowRef<PlayerRecord[]>([]), loading = ref(false), catalogError = ref('')
const keyword = ref(''), quality = ref<number | ''>(''), position = ref(''), page = ref(1)
const selected = shallowRef<PlayerRecord>()
const positions = computed(() => [...new Set(catalog.value.flatMap(p => p.positions))].sort())
const pageSize = 10
const matches = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  return catalog.value.filter(p => (!quality.value || p.quality === quality.value) &&
    (!position.value || p.positions.includes(position.value)) &&
    [p.name, p.code, p.id, p.player_id].some(value => String(value).toLowerCase().includes(q)))
})
watch([keyword, quality, position], () => { page.value = 1; selected.value = undefined })
let disposed = false
onBeforeUnmount(() => { disposed = true })
async function loadCatalog() {
  loading.value = true; catalogError.value = ''
  try {
    // The catalog's keyword filter does not search numeric IDs.
    const rows: PlayerRecord[] = []
    for (let next = 1; ; next++) {
      if (!can('teams.grant')) return
      const { items, total } = await listPlayers({ page: next, page_size: 50 })
      if (disposed) return
      rows.push(...items)
      if (!items.length || rows.length >= total) break
    }
    catalog.value = rows.filter(p => Number.isSafeInteger(p.id) && p.id > 0)
  } catch (e) { catalogError.value = (e as Error).message }
  finally { loading.value = false }
}
onMounted(() => { if (can('teams.grant')) void loadCatalog(); else if (can('teams.records')) void loadHistory() })

const history = shallowRef<History>(), reading = ref(false), historyError = ref('')
async function loadHistory(next = 1) {
  if (!can('teams.records') || reading.value || sending.value) return
  reading.value = true; historyError.value = ''
  try {
    const data = await request<History>(`${path}?page=${next}&page_size=10`)
    if (data.records.some(r => r.account_id !== props.account.id)) throw new Error('发卡记录账号不匹配')
    history.value = data
  } catch (e) { historyError.value = (e as Error).message }
  finally { reading.value = false }
}

const level = ref(1), quantity = ref(1), reason = ref('')
const trimmed = computed(() => reason.value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, ''))
const length = computed(() => [...trimmed.value].length)
const valid = computed(() => selected.value && Number.isInteger(level.value) && level.value >= 1 && level.value <= 9 &&
  Number.isInteger(quantity.value) && quantity.value >= 1 && quantity.value <= 100 &&
  length.value >= 1 && length.value <= 200 && !/\p{Surrogate}/u.test(trimmed.value))
const order = shallowRef<GrantInput>(), receipt = shallowRef<Grant>()
const sending = ref(false), error = ref(''), key = ref('')
function review() {
  if (!can('teams.grant') || !valid.value || !selected.value || order.value || receipt.value || props.leaving) return
  error.value = ''
  order.value = { version_id: selected.value.id, level: level.value, quantity: quantity.value, reason: trimmed.value }
}
function confirmLeave() {
  return !sending.value && !key.value && (!order.value || window.confirm('放弃本次发卡确认？'))
}
defineExpose({ confirmLeave })
function abandon() {
  if (!sending.value && window.confirm('请先核对发卡记录。关闭将丢失重试键，重新发卡可能重复到账。确定关闭？')) emit('close')
}
async function send() {
  const body = order.value
  if (!can('teams.grant') || !body || sending.value || receipt.value || disposed || props.leaving || reading.value) return
  sending.value = true; error.value = ''; history.value = undefined; historyError.value = ''
  key.value ||= createIdempotencyKey()
  try {
    const result = await request<Grant>(path, 'POST', body, {
      headers: { 'Idempotency-Key': key.value }, signal: AbortSignal.timeout(15000),
    })
    if (result?.account_id !== props.account.id || result.version_id !== body.version_id || result.level !== body.level ||
        result.quantity !== body.quantity || !Array.isArray(result.card_ids) || result.card_ids.length !== body.quantity) {
      throw new Error('发卡回执与原单不符')
    }
    receipt.value = result; order.value = undefined; key.value = ''
  } catch (e) {
    const status = (e as {status?: number}).status
    if (status && status >= 400 && status < 500 && status !== 408 && status !== 409) {
      key.value = ''; order.value = undefined
    }
    error.value = (e as Error).message
  } finally { sending.value = false }
}
</script>

<template>
  <el-dialog :model-value="true" :title="can('teams.grant') ? '发送球员卡' : '发卡记录'" width="min(920px,96vw)" top="5vh" :close-on-click-modal="false"
    :show-close="!sending && !key" :close-on-press-escape="!sending && !key" :before-close="() => confirmLeave() && emit('close')">
    <div class="grant">
      <header><strong>账号 #{{ account.id }} · 经理 {{ account.manager }} · 球队 {{ account.club }}</strong>
        <el-button v-if="can('teams.records')" :loading="reading" :disabled="sending" @click="loadHistory()">发卡记录</el-button>
      </header>
      <p v-if="historyError" role="alert">{{ historyError }}</p>
      <section v-if="can('teams.records') && history" class="history">
        <p v-if="!history.records.length">暂无发卡记录</p>
        <article v-for="r in history.records" :key="r.id">
          <strong>#{{ r.id }} · {{ r.name }}（版本 #{{ r.version_id }}）+{{ r.level }} × {{ r.quantity }} 张</strong>
          <div>{{ new Date(r.created_at).toLocaleString() }} · {{ r.admin }} · {{ r.reason }}</div>
          <details><summary>卡实例编号</summary>{{ r.card_ids.join('、') }}</details>
        </article>
        <header><el-pagination :disabled="reading" :total="history.total" :current-page="history.page" :page-size="10" layout="total, prev, pager, next" @current-change="loadHistory" />
          <el-button v-if="can('teams.grant')" link @click="history = undefined">收起记录</el-button></header>
      </section>
      <div v-if="receipt" role="status">
        <strong>发送成功 · 记录 #{{ receipt.id }} · {{ receipt.name }} +{{ receipt.level }} × {{ receipt.quantity }} 张</strong>
        <p>卡实例编号：{{ receipt.card_ids.join('、') }}</p>
      </div>
      <template v-else-if="can('teams.grant')">
        <template v-if="!order">
          <div class="filters">
            <input v-model="keyword" name="cardKeyword" aria-label="搜索球员卡" placeholder="球员名、版本名 / 代码或编号">
            <select v-model="quality" name="quality" aria-label="品质"><option value="">全部品质</option><option v-for="q in qualities" :key="q.value" :value="q.value">{{ q.label }}</option></select>
            <select v-model="position" name="position" aria-label="位置"><option value="">全部位置</option><option v-for="p in positions" :key="p">{{ p }}</option></select>
          </div>
          <p v-if="loading">正在读取球员目录…</p>
          <p v-else-if="catalogError" role="alert">{{ catalogError }} <el-button @click="loadCatalog">重新加载</el-button></p>
          <p v-else-if="!matches.length">未找到符合条件的球员卡</p>
          <div v-else :key="page" class="results">
            <article v-for="p in matches.slice((page-1)*pageSize,page*pageSize)" :key="p.id" class="entry">
              <NationFace :player="p" thumbnail />
              <div><strong>{{ p.name }} · {{ p.code }}</strong><br>球员 #{{ p.player_id }} · 版本 #{{ p.id }} · {{ qualityName(p.quality) }} · {{ p.positions.join('/') }} · 评分 {{ p.rating }}</div>
              <el-button :disabled="selected?.id === p.id" @click="selected = p">{{ selected?.id === p.id ? '已选' : '选用' }}</el-button>
            </article>
          </div>
          <el-pagination v-if="matches.length" v-model:current-page="page" :total="matches.length" :page-size="pageSize" layout="total, prev, pager, next" />
        </template>
        <section v-if="selected" class="preview">
          <div class="faceplate" :style="{borderColor:qualities.find(q => q.value === selected?.quality)?.color}">
            <NationFace :player="selected" thumbnail />
            <strong>{{ selected.name }} +{{ level }}</strong>{{ qualityName(selected.quality) }} · {{ selected.rating }}
          </div>
          <div><strong>{{ selected.code }} · 版本 #{{ selected.id }}</strong>
            <p>{{ selected.country }} · {{ selected.club }} · {{ selected.positions.join('/') }}</p>
            <AttributeDetails title="版本基础属性" :values="selected.base_attributes" :totals="selected.base_stats" />
            <p>{{ selected.skill || '无技能' }} <span v-if="selected.skill_level">Lv.{{ selected.skill_level }}</span> {{ selected.skill_description }}</p>
          </div>
        </section>
        <div v-if="!order" class="filters">
          <label>强化（+1～9）<input v-model.number="level" name="level" type="number" min="1" max="9"></label>
          <label>数量（1～100）<input v-model.number="quantity" name="quantity" type="number" min="1" max="100"></label>
          <label class="reason">发卡原因（必填，{{ length }}/200）<textarea v-model="reason" name="reason" rows="2" required /></label>
        </div>
        <div v-else class="review"><strong>请再次核对：{{ selected?.name }} +{{ order.level }} × {{ order.quantity }} 张</strong><p>原因：{{ order.reason }}</p></div>
        <p v-if="error" role="alert">{{ error }}<span v-if="key">。结果未确认，请先查看发卡记录或按原单重试。</span></p>
      </template>
    </div>
    <template #footer>
      <el-button v-if="!order" @click="emit('close')">{{ receipt ? '完成' : '取消' }}</el-button>
      <el-button v-if="can('teams.grant') && !order && !receipt" type="primary" :disabled="!valid || leaving" @click="review">核对发卡</el-button>
      <template v-if="order && can('teams.grant')">
        <el-button v-if="!key" @click="order = undefined">返回修改</el-button>
        <el-button v-else :disabled="sending" @click="abandon">放弃重试并关闭</el-button>
        <el-button type="primary" :loading="sending" :disabled="reading || leaving" @click="send">{{ key && !sending ? '原单重试' : '确认发送' }}</el-button>
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.grant{display:grid;gap:14px;max-height:68vh;overflow:auto;overflow-wrap:anywhere;font-size:15px}
header,.entry,.filters,.preview{display:flex;align-items:center;gap:12px}
header,.filters{flex-wrap:wrap;justify-content:space-between}
.filters>input,.reason,.entry div{flex:1;min-width:200px}
label,.faceplate{display:grid;gap:6px}
input,select,textarea{font:inherit;color:inherit;padding:9px;border:1px solid #d5ded8;border-radius:6px;background:white}
.results,.history{max-height:26vh;overflow:auto}
article{padding:9px 4px;border-bottom:1px solid #e1ebe5;line-height:1.55}
.preview,.history,.review{padding:12px;background:#f4f9f6;border-radius:8px}
.faceplate{flex:none;width:128px;text-align:center;justify-items:center;border:2px solid;border-radius:10px;background:white;padding:8px}
.faceplate .face{width:72px;height:72px}
p{margin:6px 0}.review{white-space:pre-wrap}[role=alert]{color:#a73529}
.el-pagination{overflow:auto}summary{cursor:pointer;color:var(--el-color-primary)}
@media(max-width:600px){.preview{flex-wrap:wrap}.grant{grid-template-columns:minmax(0,1fr)}}
</style>
