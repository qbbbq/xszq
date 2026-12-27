<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { adjustWallet, getWalletLedger, listWallets } from '../api'
import type {
  WalletAccount, WalletAdjustInput, WalletBalances, WalletCurrency, WalletDirection, WalletEntry,
  WalletLedgerAccount, WalletLedgerQuery, WalletLedgerType, WalletListQuery,
} from '../types'
import {
  createIdempotencyKey, formatWalletDelta, formatWalletTime, previewWalletBalance, validateWalletAdjustment,
  validateWalletAmount, walletCurrencyLabels, walletLedgerTypeLabels, walletOperatorLabel, walletReasonLength,
  walletSourceLabel,
} from '../wallets'

const filters = reactive({ keyword: '' })
const query = ref<WalletListQuery>({ page: 1, page_size: 20 })
const rows = ref<WalletAccount[]>([])
const total = ref(0)
const loading = ref(false)
const error = ref('')
const filtered = computed(() => !!query.value.keyword)
const emptyText = computed(() => loading.value ? '正在加载玩家钱包…' : error.value ? '加载失败，请点击刷新重试' : filtered.value ? '没有匹配的玩家，请调整筛选条件' : '暂无玩家钱包数据')
let requestId = 0
let alive = true

async function reload() {
  if (!alive) return
  const current = ++requestId
  const requested = { ...query.value }
  loading.value = true
  error.value = ''
  try {
    const result = await listWallets(requested)
    if (!alive || current !== requestId) return
    const lastPage = Math.max(1, Math.ceil(result.total / requested.page_size))
    if (requested.page > lastPage) {
      query.value = { ...requested, page: lastPage }
      await reload()
      return
    }
    rows.value = result.items
    total.value = result.total
  } catch (failure) {
    if (!alive || current !== requestId) return
    rows.value = []
    total.value = 0
    error.value = failure instanceof Error ? failure.message : '加载钱包列表失败，请重试'
  } finally {
    if (alive && current === requestId) loading.value = false
  }
}
function search() {
  query.value = { page: 1, page_size: query.value.page_size, keyword: filters.keyword.trim() }
  void reload()
}
function reset() {
  filters.keyword = ''
  query.value = { page: 1, page_size: query.value.page_size }
  void reload()
}
function changePage(page: number) {
  if (page === query.value.page) return
  query.value = { ...query.value, page }
  void reload()
}
function changeSize(page_size: number) {
  if (page_size === query.value.page_size) return
  query.value = { ...query.value, page: 1, page_size }
  void reload()
}

const adjustOpen = ref(false)
const adjustTarget = ref<WalletAccount | null>(null)
const adjustForm = reactive<{ currency: WalletCurrency; direction: WalletDirection; amount: string; reason: string }>({
  currency: 'coins', direction: 'grant', amount: '', reason: '',
})
const adjustError = ref('')
const saving = ref(false)
let adjustSession = 0
let adjustKey = ''
let adjustKeyFingerprint: string | null = null
let confirmingLeave = false

const adjustCurrentBalance = computed(() => {
  const target = adjustTarget.value
  if (!target) return 0
  return adjustForm.currency === 'coins' ? target.coins : target.vouchers
})
const adjustAmount = computed(() => validateWalletAmount(adjustForm.amount).amount)
const adjustPreviewAfter = computed(() => previewWalletBalance(adjustCurrentBalance.value, adjustForm.direction, adjustAmount.value))
const adjustPreviewText = computed(() => {
  const label = walletCurrencyLabels[adjustForm.currency]
  if (adjustPreviewAfter.value === null) return `${label}：输入数量后显示变动后余额`
  return `${label}：当前 ${adjustCurrentBalance.value} → 变动后 ${adjustPreviewAfter.value}`
})
const reasonLength = computed(() => walletReasonLength(adjustForm.reason))
watch(() => [adjustForm.currency, adjustForm.direction, adjustForm.amount, adjustForm.reason], () => {
  if (!saving.value) adjustError.value = ''
})

function openAdjust(row: WalletAccount) {
  if (!can('wallet.adjust')) return
  if (!alive || saving.value) return
  adjustSession++
  adjustTarget.value = row
  adjustForm.currency = 'coins'
  adjustForm.direction = 'grant'
  adjustForm.amount = ''
  adjustForm.reason = ''
  adjustError.value = ''
  saving.value = false
  adjustKey = createIdempotencyKey()
  adjustKeyFingerprint = null
  adjustOpen.value = true
}
function closeAdjust() {
  if (saving.value) return
  adjustOpen.value = false
  adjustSession++
  adjustKey = ''
  adjustKeyFingerprint = null
  adjustError.value = ''
}
function onAdjustToggle(value: boolean) {
  if (!value) closeAdjust()
}
async function submitAdjust() {
  if (!can('wallet.adjust')) return
  if (!alive || saving.value || !adjustOpen.value || !adjustTarget.value) return
  const target = adjustTarget.value
  const validation = validateWalletAdjustment({
    currency: adjustForm.currency,
    direction: adjustForm.direction,
    amount: adjustForm.amount,
    reason: adjustForm.reason,
    target,
  })
  if (validation.error) {
    adjustError.value = validation.error
    return
  }
  const input: WalletAdjustInput = {
    currency: adjustForm.currency,
    direction: adjustForm.direction,
    amount: validation.amount!,
    reason: validation.reason,
  }
  const fingerprint = JSON.stringify([target.id, input.currency, input.direction, input.amount, input.reason])
  if (adjustKeyFingerprint === null) adjustKeyFingerprint = fingerprint
  else if (adjustKeyFingerprint !== fingerprint) {
    adjustKey = createIdempotencyKey()
    adjustKeyFingerprint = fingerprint
  }
  const session = adjustSession
  const key = adjustKey
  saving.value = true
  adjustError.value = ''
  try {
    const result = await adjustWallet(target.id, input, key)
    if (!alive || session !== adjustSession) return
    adjustOpen.value = false
    adjustKey = ''
    adjustKeyFingerprint = null
    ElMessage.success(result.replayed ? '调账已确认，重复请求已重放' : '调账成功')
    const jobs: Promise<void>[] = [reload()]
    if (ledgerOpen.value && ledgerTarget.value?.id === target.id) jobs.push(loadLedger())
    await Promise.all(jobs)
  } catch (failure) {
    if (alive && session === adjustSession) adjustError.value = failure instanceof Error ? failure.message : '调账失败，请重试'
  } finally {
    if (alive && session === adjustSession) saving.value = false
  }
}

const ledgerOpen = ref(false)
const ledgerTarget = ref<WalletAccount | null>(null)
const ledgerAccount = ref<WalletLedgerAccount | null>(null)
const ledgerBalances = ref<WalletBalances>({ coins: 0, vouchers: 0 })
const ledgerCurrency = ref<WalletCurrency>('coins')
const ledgerType = ref<WalletLedgerType>('all')
const ledgerPage = ref(1)
const ledgerPageSize = ref(10)
const ledgerRows = ref<WalletEntry[]>([])
const ledgerTotal = ref(0)
const ledgerLoading = ref(false)
const ledgerError = ref('')
const ledgerEmptyText = computed(() => ledgerLoading.value ? '正在加载钱包流水…' : ledgerError.value ? '加载失败，请点击重试' : '暂无钱包流水')
const currencyOptions: WalletCurrency[] = ['coins', 'vouchers']
const ledgerTypeOptions: WalletLedgerType[] = ['all', 'income', 'expense']
let ledgerRequestId = 0

function openLedger(row: WalletAccount) {
  if (!can('wallet.ledger')) return
  if (!alive) return
  ledgerRequestId++
  ledgerTarget.value = row
  ledgerAccount.value = { id: row.id, username: row.username, manager: row.manager, club: row.club }
  ledgerBalances.value = { coins: row.coins, vouchers: row.vouchers }
  ledgerCurrency.value = 'coins'
  ledgerType.value = 'all'
  ledgerPage.value = 1
  ledgerPageSize.value = 10
  ledgerRows.value = []
  ledgerTotal.value = 0
  ledgerError.value = ''
  ledgerLoading.value = false
  ledgerOpen.value = true
  void loadLedger()
}
async function loadLedger() {
  if (!can('wallet.ledger')) return
  if (!alive || !ledgerTarget.value || !ledgerOpen.value) return
  const targetId = ledgerTarget.value.id
  const current = ++ledgerRequestId
  const requested: WalletLedgerQuery = {
    currency: ledgerCurrency.value,
    type: ledgerType.value,
    page: ledgerPage.value,
    page_size: ledgerPageSize.value,
  }
  ledgerLoading.value = true
  ledgerError.value = ''
  try {
    const result = await getWalletLedger(targetId, requested)
    if (!alive || current !== ledgerRequestId || !ledgerOpen.value) return
    const lastPage = Math.max(1, Math.ceil(result.total / requested.page_size))
    if (requested.page > lastPage) {
      ledgerPage.value = lastPage
      await loadLedger()
      return
    }
    ledgerRows.value = result.items
    ledgerTotal.value = result.total
    ledgerBalances.value = result.balances
    ledgerAccount.value = result.account
  } catch (failure) {
    if (!alive || current !== ledgerRequestId || !ledgerOpen.value) return
    ledgerRows.value = []
    ledgerTotal.value = 0
    ledgerError.value = failure instanceof Error ? failure.message : '加载钱包流水失败，请重试'
  } finally {
    if (alive && current === ledgerRequestId && ledgerOpen.value) ledgerLoading.value = false
  }
}
function closeLedger() {
  ledgerOpen.value = false
  ledgerRequestId++
  ledgerLoading.value = false
  ledgerError.value = ''
}
function onLedgerToggle(value: boolean) {
  if (!value) closeLedger()
}
function changeLedgerCurrency(currency: WalletCurrency) {
  if (currency === ledgerCurrency.value) return
  ledgerCurrency.value = currency
  ledgerPage.value = 1
  void loadLedger()
}
function changeLedgerType(type: WalletLedgerType) {
  if (type === ledgerType.value) return
  ledgerType.value = type
  ledgerPage.value = 1
  void loadLedger()
}
function changeLedgerPage(page: number) {
  if (page === ledgerPage.value) return
  ledgerPage.value = page
  void loadLedger()
}
function changeLedgerSize(page_size: number) {
  if (page_size === ledgerPageSize.value) return
  ledgerPageSize.value = page_size
  ledgerPage.value = 1
  void loadLedger()
}

async function confirmLeave(): Promise<boolean> {
  if (!alive) return false
  if (!adjustOpen.value) return true
  if (saving.value) return false
  try {
    confirmingLeave = true
    await ElMessageBox.confirm('调账内容尚未提交，确定离开钱包管理吗？', '离开钱包管理', { type: 'warning', confirmButtonText: '确定离开', cancelButtonText: '继续编辑' })
  } catch {
    return false
  } finally {
    confirmingLeave = false
  }
  if (!alive) return false
  closeAdjust()
  return true
}
defineExpose({ confirmLeave })

onMounted(() => { void reload() })
onBeforeUnmount(() => {
  alive = false
  requestId++
  ledgerRequestId++
  adjustSession++
  if (confirmingLeave) ElMessageBox.close()
})
</script>

<template>
  <main class="page-content wallets-page">
    <div class="page-heading">
      <div><h1>钱包管理</h1><p>查询玩家金币与点券余额，按账号发放或扣减，所有变动均写入只追加流水。</p></div>
    </div>
    <section class="panel filter-panel" aria-label="钱包查询">
      <form class="filter-row" @submit.prevent="search">
        <div class="filter-field search-field">
          <label for="wallet-keyword">账号 / 经理 / 俱乐部 / ID</label>
          <el-input id="wallet-keyword" v-model="filters.keyword" placeholder="搜索账号 / 经理 / 俱乐部" clearable :maxlength="64" data-test="wallet-keyword">
            <template #prefix><svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5" stroke="currentColor" stroke-width="1.6"/><path d="m16 16 4 4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg></template>
          </el-input>
        </div>
        <div class="filter-actions"><el-button type="primary" native-type="submit" data-test="search">查询</el-button><el-button data-test="reset" @click="reset">重置</el-button></div>
      </form>
    </section>
    <section class="panel table-panel" aria-label="玩家钱包列表">
      <div class="table-heading">
        <h2>玩家钱包 <span class="count-badge">{{ total }} 名玩家</span></h2>
        <div><span class="table-hint">已排除机器人账号</span><el-button text data-test="refresh" aria-label="刷新钱包列表" @click="reload"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M20 7v5h-5M4 17v-5h5m10.4-3a8 8 0 0 0-13-3L4 9m16 6-2.4 3a8 8 0 0 1-13-3" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>刷新</el-button></div>
      </div>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="table-error"><el-button text type="primary" data-test="retry-wallets" @click="reload">重新加载列表</el-button></el-alert>
      <div v-loading="loading" class="table-wrap wallet-table-wrap" :aria-busy="loading">
        <el-table :data="rows" row-key="id" :empty-text="emptyText" style="width:100%">
          <el-table-column label="ID" width="90"><template #default="{ row }"><span class="mono">#{{ row.id }}</span></template></el-table-column>
          <el-table-column label="账号" min-width="150" show-overflow-tooltip><template #default="{ row }"><strong class="wallet-account">{{ row.username || '未设置' }}</strong></template></el-table-column>
          <el-table-column label="经理" min-width="140" show-overflow-tooltip><template #default="{ row }">{{ row.manager || '—' }}</template></el-table-column>
          <el-table-column label="俱乐部" min-width="150" show-overflow-tooltip><template #default="{ row }">{{ row.club || '—' }}</template></el-table-column>
          <el-table-column label="金币" width="130"><template #default="{ row }"><span class="mono wallet-balance" :data-test="`coins-${row.id}`">{{ row.coins }}</span></template></el-table-column>
          <el-table-column label="点券" width="130"><template #default="{ row }"><span class="mono wallet-balance" :data-test="`vouchers-${row.id}`">{{ row.vouchers }}</span></template></el-table-column>
          <el-table-column label="操作" width="160" fixed="right"><template #default="{ row }">
            <el-button link type="primary" v-if="can('wallet.adjust')" :data-test="`adjust-${row.id}`" @click="openAdjust(row)">调账</el-button>
            <el-button link type="primary" v-if="can('wallet.ledger')" :data-test="`ledger-${row.id}`" @click="openLedger(row)">明细</el-button>
          </template></el-table-column>
        </el-table>
      </div>
      <div class="table-pagination"><span>共 {{ total }} 名玩家</span><el-pagination background :current-page="query.page" :page-size="query.page_size" :total="total" :page-sizes="[10, 20, 50]" layout="sizes, prev, pager, next" data-test="wallet-pagination" @current-change="changePage" @size-change="changeSize" /></div>
    </section>
    <p class="page-notice"><svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><circle cx="10" cy="10" r="7.5" stroke="currentColor"/><path d="M10 9v5m0-8v1" stroke="currentColor" stroke-linecap="round"/></svg>调账仅改变玩家金币或点券余额，每次变动都会记录管理员、原因、时间与变动前后余额；流水只追加，不可编辑或删除。</p>

    <el-dialog v-if="can('wallet.adjust')" :model-value="adjustOpen" title="钱包调账" width="680px" class="wallet-adjust-dialog" :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @update:model-value="onAdjustToggle">
      <template v-if="adjustTarget">
        <div class="wallet-target-card">
          <div class="wallet-target-head"><strong>{{ adjustTarget.username }}</strong><span class="mono">#{{ adjustTarget.id }}</span></div>
          <div class="wallet-target-meta">经理 {{ adjustTarget.manager || '—' }} · 俱乐部 {{ adjustTarget.club || '—' }}</div>
          <div class="wallet-target-balances">
            <div><span>当前金币</span><strong data-test="adjust-current-coins">{{ adjustTarget.coins }}</strong></div>
            <div><span>当前点券</span><strong data-test="adjust-current-vouchers">{{ adjustTarget.vouchers }}</strong></div>
          </div>
        </div>
        <el-alert v-if="adjustError" :title="adjustError" type="error" :closable="false" show-icon class="form-error" data-test="adjust-error" />
        <el-form label-position="top" :disabled="saving" @submit.prevent="submitAdjust">
          <div class="form-grid">
            <div class="wallet-field">
              <label>货币</label>
              <div class="wallet-choice-group" role="radiogroup" aria-label="调账货币">
                <button type="button" class="wallet-choice" :class="{ active: adjustForm.currency === 'coins' }" role="radio" :aria-checked="adjustForm.currency === 'coins'" :disabled="saving" data-test="adjust-currency-coins" @click="adjustForm.currency = 'coins'">金币</button>
                <button type="button" class="wallet-choice" :class="{ active: adjustForm.currency === 'vouchers' }" role="radio" :aria-checked="adjustForm.currency === 'vouchers'" :disabled="saving" data-test="adjust-currency-vouchers" @click="adjustForm.currency = 'vouchers'">点券</button>
              </div>
            </div>
            <div class="wallet-field">
              <label>方向</label>
              <div class="wallet-choice-group" role="radiogroup" aria-label="调账方向">
                <button type="button" class="wallet-choice" :class="{ active: adjustForm.direction === 'grant' }" role="radio" :aria-checked="adjustForm.direction === 'grant'" :disabled="saving" data-test="adjust-direction-grant" @click="adjustForm.direction = 'grant'">发放</button>
                <button type="button" class="wallet-choice" :class="{ active: adjustForm.direction === 'deduct' }" role="radio" :aria-checked="adjustForm.direction === 'deduct'" :disabled="saving" data-test="adjust-direction-deduct" @click="adjustForm.direction = 'deduct'">扣减</button>
              </div>
            </div>
          </div>
          <el-form-item label="数量" for="adjust-amount" required>
            <el-input id="adjust-amount" v-model="adjustForm.amount" placeholder="正整数，1～1,000,000,000" clearable :disabled="saving" data-test="adjust-amount" />
          </el-form-item>
          <el-form-item label="原因" for="adjust-reason" required>
            <el-input id="adjust-reason" v-model="adjustForm.reason" type="textarea" :rows="3" placeholder="请填写调账原因（1～100 个字符）" :disabled="saving" data-test="adjust-reason" />
            <div class="wallet-reason-meta"><span class="field-hint">原因去除首尾空白后 1～100 个字符，不支持控制字符。</span><span class="wallet-reason-count" data-test="reason-count">{{ reasonLength }}/100</span></div>
          </el-form-item>
          <div class="wallet-preview" data-test="adjust-preview" aria-live="polite">{{ adjustPreviewText }}</div>
        </el-form>
      </template>
      <template #footer>
        <el-button :disabled="saving" data-test="adjust-cancel" @click="closeAdjust">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="saving" data-test="adjust-confirm" @click="submitAdjust">确认调账</el-button>
      </template>
    </el-dialog>

    <el-drawer v-if="can('wallet.ledger')" :model-value="ledgerOpen" title="钱包明细" size="940px" class="wallet-drawer" @update:model-value="onLedgerToggle">
      <div v-if="ledgerTarget" class="ledger-body">
        <div class="ledger-summary">
          <div class="ledger-player">
            <strong>{{ ledgerAccount?.username || ledgerTarget.username }}</strong>
            <span class="mono">#{{ ledgerAccount?.id ?? ledgerTarget.id }}</span>
            <small>经理 {{ ledgerAccount?.manager || ledgerTarget.manager || '—' }} · 俱乐部 {{ ledgerAccount?.club || ledgerTarget.club || '—' }}</small>
          </div>
          <div class="ledger-balances">
            <div><span>金币</span><strong data-test="ledger-coins">{{ ledgerBalances.coins }}</strong></div>
            <div><span>点券</span><strong data-test="ledger-vouchers">{{ ledgerBalances.vouchers }}</strong></div>
          </div>
        </div>
        <div class="ledger-toolbar">
          <div class="wallet-choice-group" role="tablist" aria-label="明细货币">
            <button v-for="currency in currencyOptions" :key="currency" type="button" class="wallet-choice" :class="{ active: ledgerCurrency === currency }" role="tab" :aria-selected="ledgerCurrency === currency" :data-test="`ledger-currency-${currency}`" @click="changeLedgerCurrency(currency)">{{ walletCurrencyLabels[currency] }}</button>
          </div>
          <div class="wallet-choice-group" role="tablist" aria-label="明细类型">
            <button v-for="type in ledgerTypeOptions" :key="type" type="button" class="wallet-choice" :class="{ active: ledgerType === type }" role="tab" :aria-selected="ledgerType === type" :data-test="`ledger-type-${type}`" @click="changeLedgerType(type)">{{ walletLedgerTypeLabels[type] }}</button>
          </div>
          <el-button text data-test="refresh-ledger" @click="loadLedger">刷新明细</el-button>
        </div>
        <el-alert v-if="ledgerError" :title="ledgerError" type="error" :closable="false" show-icon class="table-error ledger-error"><el-button text type="primary" data-test="retry-ledger" @click="loadLedger">重试</el-button></el-alert>
        <div v-loading="ledgerLoading" class="table-wrap wallet-table-wrap ledger-table-wrap" :aria-busy="ledgerLoading">
          <el-table :data="ledgerRows" row-key="id" :empty-text="ledgerEmptyText" style="width:100%">
            <el-table-column label="时间" width="180"><template #default="{ row }"><span class="mono">{{ formatWalletTime(row.created_at) }}</span></template></el-table-column>
            <el-table-column label="来源" width="124"><template #default="{ row }"><span class="ledger-source">{{ walletSourceLabel(row.source) }}</span></template></el-table-column>
            <el-table-column label="原因" min-width="180" show-overflow-tooltip><template #default="{ row }">{{ row.reason }}</template></el-table-column>
            <el-table-column label="改动" width="112"><template #default="{ row }"><span class="mono" :data-test="`ledger-delta-${row.id}`">{{ formatWalletDelta(row.delta) }}</span></template></el-table-column>
            <el-table-column label="变动后余额" width="128"><template #default="{ row }"><span class="mono">{{ row.balance_after }}</span></template></el-table-column>
            <el-table-column label="操作人" width="150"><template #default="{ row }">{{ walletOperatorLabel(row.operator) }}</template></el-table-column>
          </el-table>
        </div>
        <div class="table-pagination ledger-pagination"><span>共 {{ ledgerTotal }} 条流水</span><el-pagination background :current-page="ledgerPage" :page-size="ledgerPageSize" :total="ledgerTotal" :page-sizes="[10, 20, 50]" layout="sizes, prev, pager, next" data-test="ledger-pagination" @current-change="changeLedgerPage" @size-change="changeLedgerSize" /></div>
      </div>
      <template #footer><el-button data-test="close-ledger" @click="closeLedger">关闭</el-button></template>
    </el-drawer>
  </main>
</template>
