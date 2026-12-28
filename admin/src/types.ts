export interface PositionOption { group: string; name: string; code: string }
export interface PortraitPair { id: string; original: string; card: string }
export interface SkillChoice {source:'new'|'library'|'player';id:number;revision:number;binding:string}
export interface PlayerFields {
  skill_choice?: SkillChoice
  name: string
  quality: number
  positions: string[]
  rating: number
  level: number | null
  country: string
  club: string
  base_attributes: import('./attributes').Attributes
  skill: string
  skill_level: number | null
  birthday: string
  birthday_note: string
  bio: string
  portrait_file: string
  portrait_default: boolean
  portrait_change?: { pair_id: string; previous: string; previous_pair_id: string; previous_default?: boolean }
  skill_description: string
}
export interface PlayerCreate extends PlayerFields { id: number; player_id: number; code: string }
export interface PlayerRecord extends PlayerCreate {
  readonly portrait_pair?: PortraitPair
  readonly base_stats: number[]
  readonly attribute_source: 'estimated' | 'edited'
  readonly source_id: string
  readonly skill_status: 'none' | 'described' | 'implemented'
  readonly preview_key: string
  legacy_position: string
  position_names: string[]
  position_abbreviation: string
  deletable: boolean
  delete_reason: string
}
export interface PlayerPage { items: PlayerRecord[]; total: number; page: number; page_size: number }
export const playerTypes = { active: '现役', retired: '退役', custom: '定制' }
type PlayerType = keyof typeof playerTypes
export const playerTypeByQuality: Record<number, PlayerType> = {
  1: 'active', 7: 'active', 2: 'active', 3: 'active', 4: 'retired', 5: 'custom', 6: 'custom', 8: 'custom',
}
export interface PlayerQuery { keyword?: string; quality?: number; position?: string; country?: string; player_type?: PlayerType; missing_portrait?: 1; page: number; page_size: number }
export const qualities = [
  { value: 8, label: '至尊', color: '#a04879' }, { value: 5, label: '传奇', color: '#4b72ab' },
  { value: 6, label: '时刻', color: '#c05656' }, { value: 4, label: '元老', color: '#9d8143' },
  { value: 3, label: '球星', color: '#bd7628' }, { value: 2, label: '优秀', color: '#8b5bb5' },
  { value: 7, label: '不错', color: '#247999' }, { value: 1, label: '绿色', color: '#268367' },
]
export const skillLabels: Record<PlayerRecord['skill_status'], string> = { none: '无技能', described: '未实现', implemented: '已实现' }

export type WalletCurrency = 'coins' | 'vouchers'
export type WalletDirection = 'grant' | 'deduct'
export type WalletLedgerType = 'all' | 'income' | 'expense'
export type WalletSource = 'opening' | 'dismantle' | 'card_max' | 'admin_grant' | 'admin_deduct' | 'nation'

export interface WalletBalances { coins: number; vouchers: number }
export interface WalletAccount {
  id: number
  username: string
  manager: string
  club: string
  coins: number
  vouchers: number
}
export interface WalletAccountPage {
  items: WalletAccount[]
  total: number
  page: number
  page_size: number
}
export interface WalletListQuery {
  keyword?: string
  page: number
  page_size: number
}
export interface WalletEntry {
  id: number
  currency: WalletCurrency
  direction: 'income' | 'expense'
  delta: number
  balance_after: number
  source: WalletSource | (string & {})
  reason: string
  created_at: number
  operator?: string
}
export interface WalletLedgerAccount {
  id: number
  username: string
  manager: string
  club: string
}
export interface WalletLedgerPage {
  account: WalletLedgerAccount
  balances: WalletBalances
  currency: WalletCurrency
  type: WalletLedgerType
  items: WalletEntry[]
  total: number
  page: number
  page_size: number
}
export interface WalletLedgerQuery {
  currency: WalletCurrency
  type: WalletLedgerType
  page: number
  page_size: number
}
export interface WalletAdjustInput {
  currency: WalletCurrency
  direction: WalletDirection
  amount: number
  reason: string
}
export interface WalletAdjustResult {
  entry: WalletEntry
  balances: WalletBalances
  replayed: boolean
}
