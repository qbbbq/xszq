import { groups, uniform, type Attributes } from './attributes'

export function recommendQuality(rating: number, retired = false): number {
  if (!Number.isInteger(rating) || rating < 1 || rating > 99) return 0
  if (retired) return rating >= 85 ? 4 : 0
  return rating >= 80 ? 3 : rating >= 70 ? 2 : rating >= 60 ? 7 : 1
}

// Five suggested group means (% of rating); within each group use the
// primary-position weights from server/internal/attributes.Split, without traits.
const profiles = [
  { codes: ['CF'], means: [100,42,76,86,15], weights: [[31,36,23],null,[35,25,30],[30,27,33]] },
  { codes: ['LW','RW','WM'], means: [95,52,87,81,15], weights: [[38,30,22],null,[36,30,24],[32,34,24]] },
  { codes: ['CM','CAM'], means: [80,68,100,83,15], weights: [[29,28,33],null,[28,34,28],[32,33,25]] },
  { codes: ['CDM','CWP'], means: [60,95,85,90,15], weights: [null,[27,32,31],[25,31,34],[25,33,32]] },
  { codes: ['CB'], means: [48,100,70,94,15], weights: [null,[29,26,35],[24,30,36],[24,30,36]] },
  { codes: ['LB','RB'], means: [68,92,78,90,15], weights: [[36,25,29],[25,34,31],null,[26,36,28]] },
  { codes: ['GK'], means: [30,55,60,78,100], weights: [null,null,null,[33,22,35],[34,29,27]] },
]

export function estimatePlayer(positions: string[], rating: number, attributes?: Partial<Attributes>): Attributes {
  const profile = profiles.find(p => p.codes.includes(positions[0]?.trim().toUpperCase()))
  const base = Number.isSafeInteger(rating) && rating > 0 ? Math.min(rating,9999) : 0
  const result = uniform(0)
  groups.forEach((group,i) => group.forEach(([key],j) => {
    const value = attributes?.[key]
    const weight = profile?.weights[i]?.[j] ?? 30
    result[key] = value != null && Number.isSafeInteger(value) && value >= 0 && value <= 9999
      ? value : Math.min(9999, Math.round(base * (profile?.means[i] ?? 100) * weight / 3000))
  }))
  return result
}
