import type { WalletCurrency, WalletDirection, WalletLedgerType } from './types'

export const WALLET_MAX_AMOUNT = 1_000_000_000
export const WALLET_MAX_BALANCE = 9_999_999_999

export const walletCurrencyLabels: Record<WalletCurrency, string> = { coins: '金币', vouchers: '点券' }
export const walletDirectionLabels: Record<WalletDirection, string> = { grant: '发放', deduct: '扣减' }
export const walletLedgerTypeLabels: Record<WalletLedgerType, string> = { all: '全部', income: '收入', expense: '支出' }
export const walletSourceLabels: Record<string, string> = {
  opening: '期初',
  starter_kit: '新手礼包',
  dismantle: '分解',
  card_max: '球员卡一键升级',
  friendly_extra: '友谊赛额外抽取',
  bench_expand: '替补席扩充',
  quest: '任务奖励',
  album: '球员收藏奖励',
  shop_draw: '商城抽卡',
  nation: '国家挑战赛',
  admin_grant: '管理员发放',
  admin_deduct: '管理员扣减',
}

export function walletSourceLabel(source: string): string {
  return walletSourceLabels[source] ?? source
}

export function walletOperatorLabel(operator?: string): string {
  if (!operator) return '—'
  if (operator === 'system') return '系统'
  if (operator === 'player') return '玩家操作'
  return operator
}

export function formatWalletDelta(delta: number): string {
  const sign = delta > 0 ? '+' : delta < 0 ? '-' : ''
  return `${sign}${Math.abs(delta)}`
}

export function formatWalletTime(timestamp: number): string {
  if (!Number.isFinite(timestamp)) return '—'
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function walletReasonLength(reason: string): number {
  return Array.from(reason.trim()).length
}

export function validateWalletAmount(raw: string): { amount: number | null; error: string } {
  const value = raw.trim()
  if (!value) return { amount: null, error: '请输入正整数数量' }
  if (!/^\d+$/.test(value)) return { amount: null, error: '数量必须是正整数' }
  const amount = Number(value)
  if (!Number.isSafeInteger(amount)) return { amount: null, error: '数量超出允许范围' }
  if (amount < 1) return { amount: null, error: '数量必须是正整数' }
  if (amount > WALLET_MAX_AMOUNT) return { amount: null, error: `单笔数量不能超过 ${WALLET_MAX_AMOUNT}` }
  return { amount, error: '' }
}

export function validateWalletReason(reason: string): string {
  const value = reason.trim()
  if (!value) return '请填写调账原因'
  if (/[\u0000-\u001f\u007f-\u009f]/.test(value)) return '原因不能包含控制字符'
  if (Array.from(value).length > 100) return '原因不能超过 100 个字符'
  return ''
}

export function validateWalletAdjustment(input: {
  currency: WalletCurrency
  direction: WalletDirection
  amount: string
  reason: string
  target: { coins: number; vouchers: number }
}): { error: string; amount: number | null; reason: string } {
  const parsed = validateWalletAmount(input.amount)
  if (parsed.error) return { error: parsed.error, amount: null, reason: '' }
  const reasonError = validateWalletReason(input.reason)
  if (reasonError) return { error: reasonError, amount: null, reason: '' }
  const amount = parsed.amount!
  const reason = input.reason.trim()
  const current = input.currency === 'coins' ? input.target.coins : input.target.vouchers
  const label = walletCurrencyLabels[input.currency]
  const next = input.direction === 'grant' ? current + amount : current - amount
  if (input.direction === 'deduct' && next < 0) return { error: `扣减数量超过当前${label}余额（${current}）`, amount: null, reason: '' }
  if (next > WALLET_MAX_BALANCE) return { error: `变动后${label}余额超过上限 ${WALLET_MAX_BALANCE}`, amount: null, reason: '' }
  return { error: '', amount, reason }
}

export function previewWalletBalance(current: number, direction: WalletDirection, amount: number | null): number | null {
  if (amount === null) return null
  return direction === 'grant' ? current + amount : current - amount
}

export function createIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const random = Math.random().toString(36).slice(2)
  const random2 = Math.random().toString(36).slice(2)
  return `wallet-${Date.now().toString(36)}-${random}-${random2}`.slice(0, 128)
}
