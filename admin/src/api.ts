import { identity, type Identity } from './access'
import type {
  PlayerCreate, PlayerFields, PlayerPage, PlayerQuery, PlayerRecord, PositionOption,
  WalletAccountPage, WalletAdjustInput, WalletAdjustResult, WalletLedgerPage, WalletLedgerQuery, WalletListQuery,
} from './types'
import { toCreatePayload, toUpdatePayload } from './validation'
import { currentItem, type ItemPermission } from './exchange'

let token = ''
const listeners = new Set<(loggedIn: boolean) => void>()
export const isAuthenticated = () => token !== ''
export function onAuthChange(listener: (loggedIn: boolean) => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}
function setToken(value: string) {
  token = value
  if (!value) identity.value = null
  for (const listener of listeners) listener(value !== '')
}

export async function request<T>(path: string, method = 'GET', body?: unknown, options?: { headers?: Record<string, string>; signal?: AbortSignal }): Promise<T> {
  const currentToken = token
  const headers: Record<string, string> = { ...(options?.headers ?? {}) }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (currentToken) headers.Authorization = `Bearer ${currentToken}`
  let response: Response
  try {
    response = await fetch(`/admin/api${path}`, { method, headers, signal: options?.signal, body: body === undefined ? undefined : JSON.stringify(body), cache: 'no-store', credentials: 'omit' })
  } catch { throw new Error(options?.signal?.aborted ? '请求超时' : '无法连接服务，请检查服务是否启动后重试') }
  if (response.status === 401 && token === currentToken) setToken('')
  if (response.status === 204) return undefined as T
  let data: { error?: string } & T
  try { data = await response.json() } catch { throw new Error('服务响应异常，请稍后重试') }
  if (!response.ok) {
    if (response.status===409 && path.startsWith('/players') && body && typeof body==='object' && 'skill_choice' in body) throw Object.assign(new Error('技能同名、来源已更新或球员编号冲突。未保存，请重新打开并选择技能。'),{status:409})
    if (response.status === 409 && path === '/players' && method === 'POST') throw new Error('版本编号或同一球员的版本代码已被占用')
    throw Object.assign(new Error(data.error || '请求失败，请稍后重试'), { status: response.status })
  }
  return data
}

export async function login(username: string, password: string) {
  setToken('')
  const result = await request<{ token: string; identity?: Identity }>('/login', 'POST', { username, password })
  if (!result.token) throw new Error('服务未返回有效的管理员令牌')
  identity.value = result.identity ?? { username, root: false, permissions: [] } // no access until server supplies identity
  setToken(result.token)
}
export async function refreshIdentity() {
  const current = token
  if (!current) return
  const result = await request<Identity>('/me')
  if (token === current) identity.value = result
}
export async function logout() { try { if (token) await request('/logout', 'POST', {}) } finally { setToken('') } }
export const getPositions = async () => (await request<{ items: PositionOption[] }>('/positions')).items
export async function getItemPermissions() {
  const items = await request<ItemPermission[]>('/exchange/item-permissions')
  return items.filter(p => currentItem(p.item))
}
export const getPlayerCountries = () => request<{ items: string[]; clubs: string[]; next_id: number }>('/player-countries')
export function listPlayers(query: PlayerQuery) {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) if (value !== '' && value !== undefined && value !== null) params.set(key, String(value))
  return request<PlayerPage>(`/players?${params}`)
}
export const getPlayer = (id: number) => request<PlayerRecord>(`/players/${id}`)
export const createPlayer = (input: PlayerCreate) => request<PlayerRecord>('/players', 'POST', toCreatePayload(input))
export const updatePlayer = (id: number, input: PlayerFields) => request<PlayerRecord>(`/players/${id}`, 'PUT', toUpdatePayload(input))
export const deletePlayer = (id: number) => request<void>(`/players/${id}`, 'DELETE')

export function listWallets(query: WalletListQuery) {
  const params = new URLSearchParams()
  if (query.keyword) params.set('keyword', query.keyword)
  params.set('page', String(query.page))
  params.set('page_size', String(query.page_size))
  return request<WalletAccountPage>(`/wallets?${params}`)
}
export function getWalletLedger(id: number, query: WalletLedgerQuery) {
  const params = new URLSearchParams({
    currency: query.currency,
    type: query.type,
    page: String(query.page),
    page_size: String(query.page_size),
  })
  return request<WalletLedgerPage>(`/wallets/${id}/ledger?${params}`)
}
export function adjustWallet(id: number, input: WalletAdjustInput, idempotencyKey: string) {
  return request<WalletAdjustResult>(`/wallets/${id}/adjust`, 'POST', input, {
    headers: { 'Idempotency-Key': idempotencyKey },
  })
}
