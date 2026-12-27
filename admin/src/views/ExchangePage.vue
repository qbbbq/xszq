<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { getItemPermissions, request } from '../api'
import { qualities } from '../types'
import { createIdempotencyKey, formatWalletTime } from '../wallets'
import { currentItem, directions, integer, kinds, maxStock, qualityName, ruleFields, statuses, validateTiers, type ItemPermission, type Product, type Rules, type Tier } from '../exchange'
import ExchangeProduct from '../components/ExchangeProduct.vue'
import ExchangeDaily from '../components/ExchangeDaily.vue'
import AttributeDetails from '../components/AttributeDetails.vue'

import EquipmentEditor from '../components/EquipmentEditor.vue'
const equipmentOpen = ref(false)
const props = defineProps<{ items?: boolean }>()
const tabs = { shop: '常驻商品', daily: '每日精选', rules: '交易规则', listings: '玩家挂单', history: '交易流水' }
const tab = ref<keyof typeof tabs>('shop')
const paged = computed(() => !props.items && !['daily','rules'].includes(tab.value))
const defaultFilters = { kind: '', status: '', direction: '', quality: '', level: '' }
const filters = ref<Record<string, string>>({ ...defaultFilters })
let applied = new URLSearchParams()
const page = ref(1)
const size = 20
const total = ref(0)
type Asset = ItemPermission & { available: number; frozen: number; locked: boolean }
type Snapshot = { id: number; name: string; kind: keyof typeof kinds; item?: number; unit_price: number; quality?: number; level?: number }
type Listing = Snapshot & { seller_id: number; status: keyof typeof statuses; quantity: number; remaining: number; expires_at: number }
type Trade = Snapshot & { listing_id: number; seller_id: number; buyer_id: number; direction: keyof typeof directions; quantity: number; total: number; fee: number; net: number; created_at: number }
type Page = { total: number; products?: (Product & Snapshot)[]; listings?: Listing[]; trades?: Trade[] }
const rows = shallowRef<(Product | Listing | Trade)[]>([])
const itemRows = shallowRef<ItemPermission[]>([])
const product = ref<Product>()
const rules = ref<Rules>()
const tiers = ref<Tier[]>([])
const config = computed(() => tab.value === 'rules' ? rules.value : tiers.value)
let original = ''
const ownerInput = ref<number>()
const owner = ref<number>()
const item = ref(101)
const quantity = ref(1)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const loadError = ref('')
const empty = computed(() => loading.value ? '正在加载…' : loadError.value ? '加载失败，请重试' : '暂无匹配记录')
let alive = true
let confirming = false
onBeforeUnmount(() => { alive = false; if (confirming) ElMessageBox.close() })
onMounted(() => { void load() })

async function load(next = 1) {
  if (loading.value || !alive) return
  loading.value = true
  loadError.value = ''
  rows.value = []
  try {
    if (props.items) {
      itemRows.value = []
      itemRows.value = owner.value
        ? (await request<{ items: Asset[] }>(`/exchange/items/${owner.value}`)).items.filter(p => currentItem(p.item))
        : await getItemPermissions()
    } else if (!paged.value) {
      if (tab.value === 'rules') rules.value = await request<Rules>('/exchange/rules')
      else tiers.value = (await request<{tiers: Tier[]}>('/exchange/daily')).tiers
      original = JSON.stringify(config.value)
    } else {
      const params = new URLSearchParams(applied)
      if (tab.value === 'shop') params.set('status', 'permanent')
      params.set('page_size', String(size))
      params.set('page', String(next))
      const result = await request<Page>(`/exchange/${tab.value}?${params}`)
      const last = Math.max(1, Math.ceil(result.total / size))
      if (next > last) {
        loading.value = false
        await load(last)
        return
      }
      page.value = next
      total.value = result.total
      rows.value = result.products ?? result.listings ?? result.trades ?? []
    }
  } catch (e) { loadError.value = (e as Error).message; total.value = 0 }
  finally { loading.value = false }
}
function search() {
  if (loading.value || busy.value) return
  error.value = ''
  if (props.items) {
    if (!ownerInput.value || !integer(ownerInput.value)) return error.value = '请输入有效的玩家 ID'
    owner.value = ownerInput.value
  } else {
    const params = new URLSearchParams()
    for (const [key, raw] of Object.entries(filters.value)) {
      const value = String(raw).trim()
      if (!value) continue
      if (['seller_id','buyer_id','min_price','max_price'].includes(key) && (!/^\d+$/.test(value) || !integer(Number(value)))) return error.value = '玩家 ID 与价格必须为正整数'
      params.set(key, value)
    }
    if (params.has('max_price') && Number(params.get('min_price')) > Number(params.get('max_price'))) return error.value = '最低价不能高于最高价'
    applied = params
  }
  void load()
}

type Action = 'item-permissions' | 'grant' | 'cancel' | 'product' | 'rules' | 'daily' | 'refresh'
const pending = shallowRef<{ action: Action; body: unknown; key: string }>()
const locked = computed(() => busy.value || !!pending.value)
async function confirm(message: string) {
  confirming = true
  try {
    await ElMessageBox.confirm(message, '请确认操作', { type: 'warning', confirmButtonText: '确认', cancelButtonText: '取消' })
    return alive
  } catch { return false }
  finally { confirming = false }
}
async function confirmLeave() {
  if (busy.value || confirming) return false
  if (pending.value) return confirm('写入结果尚未确认，离开将丢失重试键。请核对结果后再操作，确定离开？')
  if (product.value || (!props.items && !paged.value && original && original !== JSON.stringify(config.value))) return confirm('未保存的编辑将丢失，确定离开？')
  return true
}
defineExpose({ confirmLeave })
async function changeTab(next: keyof typeof tabs) {
  if (next === tab.value || loading.value || !(await confirmLeave())) return
  tab.value = next
  pending.value = product.value = rules.value = undefined
  tiers.value = []
  original = error.value = ''
  filters.value = { ...defaultFilters }
  applied = new URLSearchParams()
  page.value = 1
  total.value = 0
  await load()
}
function allowed(action: Action) {
  if (action === 'grant') return can('items.grant')
  if (action === 'item-permissions') return can('items.edit')
  return can(action === 'cancel' ? 'exchange.cancel' : 'exchange.edit')
}
async function submit(action: Action, body: unknown, warning?: string) {
  if (!allowed(action)) return
  if (locked.value || loading.value || confirming || !alive) return
  if (warning && !(await confirm(warning))) return
  if (!alive || !allowed(action)) return
  // 超时后只能原键重放已确认的快照，不能从当前表单重组请求。
  pending.value = { action, body: JSON.parse(JSON.stringify(body)), key: createIdempotencyKey() }
  await send()
}
async function send() {
  if (!pending.value || busy.value || !allowed(pending.value.action)) return
  const { action, body, key } = pending.value
  busy.value = true
  error.value = ''
  try {
    const result = await request<{id?: number}>(`/exchange/${action}`, 'POST', body, { headers: { 'Idempotency-Key': key } })
    if (!alive) return
    pending.value = undefined
    product.value = undefined
    ElMessage.success(action === 'refresh' ? `已刷新至批次 #${result.id}` : action === 'daily' ? '已保存，下批生效' : '操作成功')
    if (action === 'grant') quantity.value = 1
    if (action !== 'refresh') await load(action === 'product' && !(body as Product).id ? 1 : page.value)
  } catch (e) {
    const { status, message } = e as Error & { status?: number }
    error.value = message
    if (status && status >= 400 && status < 500 && status !== 408) {
      pending.value = undefined
      if (status === 409 && (action === 'product' || action === 'cancel')) {
        product.value = undefined
        error.value += '，请重新核对最新库存与状态后再操作。'
        await load(page.value)
      }
    }
  } finally { busy.value = false }
}
function saveRules() {
  const r = rules.value!
  for (const key of Object.keys(ruleFields) as (keyof Rules)[]) {
    const [label,min,max] = ruleFields[key]
    if (!integer(r[key], min, max)) return error.value = `${label}须为 ${min} 至 ${max} 的整数`
  }
  if (r.min_price > r.max_price) return error.value = '最低单价不能高于最高单价'
  void submit('rules', r)
}
function saveDaily() {
  error.value = validateTiers(tiers.value)
  if (!error.value) void submit('daily', { tiers: tiers.value.map(t => t.quality ? t : { quality: 0, count: t.count, unit_price: t.unit_price, stock: t.stock }) })
}
function togglePermission({ item, name, tradable }: ItemPermission) {
  void submit('item-permissions', { item, tradable: !tradable }, tradable
    ? `关闭全服「${name}」玩家交易？将强制撤销该道具所有有效挂单，仅释放未成交余量。重新开启不会恢复旧单。`
    : `开启全服「${name}」玩家交易？已撤销的挂单不会恢复。`)
}
function grant() {
  if (!owner.value || ownerInput.value !== owner.value) return error.value = '请先查询目标玩家'
  if (!integer(quantity.value, 1, maxStock)) return error.value = '发放数量须为 1 至 10 亿的整数'
  const selected = itemRows.value.find(p => p.item === item.value)
  if (!selected) return error.value = '请选择道具'
  void submit('grant', { owner_id: owner.value, item: item.value, quantity: quantity.value }, `向玩家 #${owner.value} 发放「${selected.name}」× ${quantity.value}？`)
}
</script>

<template>
  <main class="page-content exchange">
    <div class="page-heading"><div><h1>{{ items ? '道具管理' : '交易所管理' }}</h1><p>{{ items ? '玩家交易权限全服生效，不影响商城、发放、持有或使用。按玩家 ID 查询余额后可发放。' : '管理系统商城与玩家交易，所有价格均以点券计。' }}</p></div>
      <el-button v-if="items && can('items.view')" @click="equipmentOpen=true">装备属性</el-button>
    </div>
    <el-dialog v-if="items && can('items.view')" v-model="equipmentOpen" title="装备属性" width="min(780px,96vw)" destroy-on-close :close-on-click-modal="false"><EquipmentEditor /></el-dialog>
    <div v-if="!items" class="wallet-choice-group tabs">
      <button v-for="(label,k) in tabs" :key="k" class="wallet-choice" :class="{active: tab === k}" :disabled="loading || locked" @click="changeTab(k)">{{ label }}</button>
    </div>
    <el-alert v-if="loadError" type="error" :closable="false" :title="loadError"><el-button text @click="load(page)">重新加载</el-button></el-alert>
    <div v-if="error" class="feedback">
      <el-alert type="error" :title="error" :closable="false" />
      <template v-if="pending && allowed(pending.action)"><p>结果尚未确认，请勿重复创建操作。</p><el-button type="primary" @click="send">重试原请求</el-button></template>
    </div>
    <fieldset :disabled="locked || loading" :inert="locked || loading" :aria-busy="busy || loading">
      <template v-if="items">
        <form class="panel editor fields" @submit.prevent="search">
          <label>玩家 ID<input v-model.number="ownerInput" type="number" name="owner_id" min="1"></label><el-button type="primary" native-type="submit">查询</el-button>
          <el-button v-if="owner" @click="owner = undefined; error = ''; load()">返回全服交易权限</el-button>
        </form>
        <section v-if="can('items.grant') && owner && !loadError && !loading" class="panel editor fields">
          <label>发放给玩家 #{{ owner }}<select v-model="item" name="item"><option v-for="p in itemRows" :key="p.item" :value="p.item">{{ p.name }}</option></select></label>
          <label>发放数量<input v-model.number="quantity" name="quantity" type="number" min="1" :max="maxStock"></label>
          <el-button type="primary" :disabled="ownerInput !== owner" @click="grant">确认发放</el-button>
        </section>
      </template>
      <template v-else-if="paged">
        <ExchangeProduct v-if="product && can('exchange.edit')" :product="product" @close="product = undefined; error = ''" @save="submit('product', $event)" />
        <form v-else class="panel editor fields" @submit.prevent="search">
          <label>商品名称<input v-model="filters.name" placeholder="输入名称"></label>
          <label>类型<select v-model="filters.kind"><option value="">全部</option><option v-for="(v,k) in kinds" :key="k" :value="k">{{ v }}</option></select></label>
          <template v-if="tab !== 'shop'">
            <label>卖家 ID<input v-model="filters.seller_id" name="seller_id" inputmode="numeric"></label>
            <label v-if="tab === 'listings'">状态<select v-model="filters.status"><option value="">全部</option><option v-for="(v,k) in statuses" :key="k" :value="k">{{ v }}</option></select></label>
            <template v-else>
              <label>买家 ID<input v-model="filters.buyer_id" inputmode="numeric"></label>
              <label>方向<select v-model="filters.direction"><option value="">全部</option><option v-for="(v,k) in directions" :key="k" :value="k">{{ v }}</option></select></label>
            </template>
          </template>
          <el-button type="primary" native-type="submit">查询</el-button><el-button @click="filters = { ...defaultFilters }; search()">重置</el-button>
          <details><summary>更多筛选</summary><div class="fields">
            <label>品质<select v-model="filters.quality"><option value="">全部</option><option v-for="q in qualities" :key="q.value" :value="String(q.value)">{{ q.label }}</option></select></label>
            <label>等级<select v-model="filters.level"><option value="">全部</option><option v-for="i in 9" :key="i" :value="String(i)">+{{ i }}</option></select></label>
            <label>位置<input v-model="filters.position" placeholder="CF / GK / FW"></label>
            <label>最低价<input v-model="filters.min_price" inputmode="numeric"></label><label>最高价<input v-model="filters.max_price" inputmode="numeric"></label>
          </div></details>
        </form>
      </template>
      <section v-else-if="tab === 'rules' && rules" class="panel editor">
        <h2>玩家交易规则</h2><p class="muted">100 基点 = 1%。已有挂单的费率和到期时间不变。</p>
        <div class="fields"><label v-for="([label,min,max],k) in ruleFields" :key="k">{{ label }}<input :disabled="!can('exchange.edit')" v-model.number="rules[k]" type="number" :name="k" :min="min" :max="max"></label></div>
        <el-button v-if="can('exchange.edit')" type="primary" @click="saveRules">保存规则</el-button>
      </section>
      <ExchangeDaily v-else-if="tab === 'daily' && tiers.length" v-model="tiers" @save="saveDaily" @refresh="submit('refresh', {}, '按已保存配置立即换批？未保存的修改不会生效，旧批商品将立即失效。')" />
      <p v-else class="muted">{{ empty }}</p>
      <section v-if="(paged || items) && !product" class="panel table-panel">
        <div class="table-heading">
          <h2>{{ items ? (owner ? `玩家 #${owner} 的道具` : '全服交易权限') : tabs[tab] }}</h2>
          <el-button v-if="items" text @click="load()">刷新</el-button>
          <div v-if="paged"><el-button text @click="load(page)">刷新</el-button><el-button v-if="tab === 'shop' && can('exchange.edit')" type="primary" @click="error = ''; product = { kind: 'item', stock: 1, unit_price: 1, enabled: true, quote_version: 0, stock_version: 0 }">新增商品</el-button></div>
        </div>
        <div class="table-wrap">
          <el-table :key="owner ?? tab" :data="items ? itemRows : rows" :empty-text="empty">
            <template v-if="items">
              <el-table-column prop="item" label="编号" width="85"/>
              <el-table-column prop="name" label="道具" min-width="155"/>
              <el-table-column prop="usage" label="用途" min-width="240"/>
              <el-table-column label="玩家交易" width="110"><template #default="{row}">{{ row.tradable ? '允许' : '禁止' }}</template></el-table-column>
              <template v-if="owner">
                <el-table-column prop="available" label="可用" min-width="120"/><el-table-column prop="frozen" label="冻结" min-width="120"/>
                <el-table-column label="锁定"><template #default="{row}">{{ row.locked ? '已锁定' : '未锁定' }}</template></el-table-column>
              </template>
              <el-table-column v-else label="全服操作" fixed="right" width="130"><template #default="{row}">
                <el-button v-if="can('items.edit')" link :type="row.tradable ? 'danger' : 'primary'" @click="togglePermission(row)">{{ row.tradable ? '关闭交易' : '开启交易' }}</el-button>
              </template></el-table-column>
            </template>
            <template v-else>
              <el-table-column prop="id" label="ID" width="90"/>
              <el-table-column label="商品" min-width="230"><template #default="{row}">
                <strong>{{ row.name }}</strong> {{ row.level ? `+${row.level}` : '' }}<div class="muted">{{ kinds[row.kind as keyof typeof kinds] }} {{ row.kind === 'item' ? `#${row.item}` : qualityName(row.quality) }} {{ row.version_id ? `#${row.version_id}` : '' }}</div>
                <div v-if="row.kind === 'card' && row.experience != null">经验 {{ row.experience }}</div>
                <AttributeDetails v-if="row.kind === 'card' || row.kind === 'gear'" :title="row.kind === 'card' ? '版本基础属性' : '装备加成'" :values="row.attributes" :totals="row.stats" />
              </template></el-table-column>
              <el-table-column prop="unit_price" label="点券单价" min-width="130"/>
              <template v-if="tab === 'shop'">
                <el-table-column prop="stock" label="库存余量" min-width="130"/>
                <el-table-column label="状态" width="110"><template #default="{row}">{{ row.enabled ? '已上架' : '已下架' }}</template></el-table-column>
                <el-table-column label="操作" fixed="right" width="170"><template #default="{row}">
                  <span v-if="row.kind === 'item' && !currentItem(row.item)" class="muted">旧报价（只读）</span>
                  <el-button v-else-if="can('exchange.edit')" link type="primary" @click="error = ''; product = { ...row }">编辑</el-button>
                  <el-button v-if="can('exchange.edit') && row.kind === 'card' && !row.enabled" link type="primary" @click="error = ''; product = { ...row, id: undefined, quote_version: 0, stock_version: 0 }">调整等级</el-button>
                </template></el-table-column>
              </template>
              <template v-else>
                <el-table-column label="卖家 ID" width="110"><template #default="{row}">{{ row.seller_id || '系统' }}</template></el-table-column>
                <el-table-column prop="quantity" label="数量" min-width="100"/>
                <template v-if="tab === 'listings'">
                  <el-table-column prop="remaining" label="余量" min-width="100"/>
                  <el-table-column label="状态" width="130"><template #default="{row}">{{ statuses[row.status as keyof typeof statuses] }}</template></el-table-column>
                  <el-table-column label="到期时间" width="190"><template #default="{row}">{{ formatWalletTime(row.expires_at) }}</template></el-table-column>
                  <el-table-column label="操作" fixed="right" width="120"><template #default="{row}"><el-button v-if="can('exchange.cancel') && row.status === 'active'" link type="danger" @click="submit('cancel', { listing_id: row.id }, `强制下架玩家 #${row.seller_id} 的挂单 #${row.id}（${row.name}）并释放余量？`)">强制下架</el-button></template></el-table-column>
                </template>
                <template v-else>
                  <el-table-column prop="buyer_id" label="买家 ID" width="110"/><el-table-column prop="listing_id" label="挂单/商品 ID" width="145"/>
                  <el-table-column label="方向" width="120"><template #default="{row}">{{ directions[row.direction as keyof typeof directions] }}</template></el-table-column>
                  <el-table-column prop="total" label="总额" min-width="125"/><el-table-column prop="fee" label="手续费" min-width="110"/><el-table-column prop="net" label="卖方实收" min-width="125"/>
                  <el-table-column label="成交时间" width="190"><template #default="{row}">{{ formatWalletTime(row.created_at) }}</template></el-table-column>
                </template>
              </template>
            </template>
          </el-table>
        </div>
        <div v-if="paged" class="table-pagination"><span>共 {{ total }} 条</span><el-pagination background :current-page="page" :page-size="size" :total="total" layout="prev, pager, next" @current-change="load" /></div>
      </section>
    </fieldset>
  </main>
</template>

<style>
.exchange fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
.exchange fieldset[disabled] { opacity: .7; }
.exchange .tabs { flex-wrap: wrap; margin-bottom: 20px; max-width: 100%; }
.exchange .editor { padding: 22px 24px; margin-bottom: 20px; }
.exchange .editor h2 { font-size: 18px; }
.exchange .fields { display: flex; align-items: end; flex-wrap: wrap; gap: 16px; margin-bottom: 20px; }
.exchange .fields label { display: grid; gap: 9px; color: #67756b; max-width: 100%; }
.exchange input:not([type=checkbox]), .exchange select { height: 40px; width: 170px; max-width: 100%; border: 1px solid var(--el-border-color); border-radius: 7px; background: white; font: inherit; color: #283731; padding: 0 10px; }
.exchange select[name=version_id] { width: 310px; }
.exchange input:focus, .exchange select:focus { outline: 1px solid var(--el-color-primary); }
.exchange details { width: 100%; }
.exchange summary { cursor: pointer; color: var(--el-color-primary); }
.exchange details .fields { margin: 16px 0 0; }
.exchange .feedback { position: sticky; top: 0; z-index: 5; background: white; margin-bottom: 16px; padding: 10px; }
.exchange .el-alert { margin-bottom: 12px; }
</style>
