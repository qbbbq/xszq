export type Zone = 'goalkeeper' | 'front' | 'midfield' | 'back'
export type Scope = 'all' | Zone
export type Stat = 'attack' | 'defense' | 'organization' | 'physical' | 'keeping'
export interface Place { code: string; label: string; row: number; column: number }
export interface Slot { slot_id: number; zone: Zone; place: string; allowed_positions: string[] }
export interface Bonus { scope: Scope; stat: Stat; percent: number }
export interface Counter extends Bonus { target_formation_id: number }
export interface FormationInput { enabled: boolean; description: string; slots: Slot[]; bonuses: Bonus[]; counters: Counter[] }
export interface FormationOption { id: number; name: string; enabled: boolean }
export interface Formation extends FormationInput, FormationOption { front_count: number; midfield_count: number; back_count: number; referenced_by: { id: number; name: string }[] }
export interface FormationPage { items: Formation[]; total: number; page: number; page_size: number }
export interface FormationQuery { keyword?: string; enabled?: boolean; page: number; page_size: number }
export interface SlotPreview { slot_id: number; label: string; zone: Zone; base_stats: number[]; bonus_percent: number[]; reduction_percent: number[]; final_stats: number[] }
export interface SidePreview { formation: Formation; slots: SlotPreview[]; matched_rules: Counter[] }
export interface FormationPreviewResult { left: SidePreview; right: SidePreview }
export const zones: { value: Zone; label: string }[] = [
  { value: 'goalkeeper', label: '门将' }, { value: 'front', label: '前锋' }, { value: 'midfield', label: '中场' }, { value: 'back', label: '后卫' },
]
export const scopes: { value: Scope; label: string }[] = [{ value: 'all', label: '全队（含门将）' }, ...zones]
export const stats: { value: Stat; label: string }[] = [
  { value: 'attack', label: '进攻' }, { value: 'defense', label: '防守' }, { value: 'organization', label: '组织' }, { value: 'physical', label: '身体' }, { value: 'keeping', label: '守门' },
]
export const zoneLabel = (value: string) => zones.find(z => z.value === value)?.label || value
export const scopeLabel = (value: string) => scopes.find(s => s.value === value)?.label || value
export const statLabel = (value: string) => stats.find(s => s.value === value)?.label || value
