import { playerTypeByQuality } from './types'

export interface AuditRow {
  id: number; player_id: number; code: string; name: string; country: string
  quality: number; rating: number; suggested: number; fixed: number
  editable: boolean; issues: string[]
}

export const ranges: Record<number, [number, number]> = {
  1: [1, 59], 7: [60, 69], 2: [70, 80], 3: [80, 99], 4: [85, 99],
}

export function auditDrafts(rows: AuditRow[], mode: 'manual' | 'quality' | 'rating') {
  return rows.filter(r => r.editable && ranges[r.quality]).map(row => ({
    row,
    quality: mode === 'quality' && row.fixed !== row.rating && row.suggested && playerTypeByQuality[row.quality] === 'active'
      ? row.suggested : row.quality,
    rating: mode === 'rating' ? row.fixed : row.rating,
  }))
}

export type Draft = ReturnType<typeof auditDrafts>[number]

export function validDraft({ row, quality, rating }: Draft) {
  const range = ranges[quality]
  return !!range && playerTypeByQuality[row.quality] === playerTypeByQuality[quality] &&
    Number.isInteger(rating) && rating >= range[0] && rating <= range[1]
}

export function auditChanges(drafts: Draft[]) {
  return drafts.filter(d => d.quality !== d.row.quality || d.rating !== d.row.rating)
    .map(({ row, quality, rating }) => ({
      id: row.id, player_id: row.player_id, code: row.code,
      old_quality: row.quality, old_rating: row.rating, quality, rating,
    }))
}
