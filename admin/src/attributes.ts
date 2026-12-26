export const groups = [
  [['speed','速度'], ['shooting','射门'], ['free_kick','任意球']],
  [['aggression','侵略性'], ['interference','干扰'], ['tackling','抢断']],
  [['ball_control','控球'], ['passing','传球'], ['awareness','意识']],
  [['control','控制'], ['stamina','体能'], ['strength','力量']],
  [['reaction','反应'], ['positioning','位置感'], ['handling','手控球']],
] as const
const keys = groups.flat().map(([key]) => key)
export type Attributes = Record<typeof keys[number], number>
export const uniform = (n: number) => Object.fromEntries(keys.map(k => [k,n])) as Attributes
export const sourceLabel = (source?: string) => source === 'estimated' ? '推算' : source === 'edited' ? '人工录入' : '来源未知'

export function validAttributes(a?: Attributes, max = 9999): a is Attributes {
  return !!a && Object.keys(a).length === keys.length && keys.every(k => Number.isSafeInteger(a[k]) && a[k] >= 0 && a[k] <= max)
}
export function summary(a: Attributes) {
  return groups.map(group => Math.round(group.reduce((sum, [key]) => sum + a[key], 0) / 3))
}
export function matchesStats(a: Attributes, values: number[]) {
  return validAttributes(a) && Array.isArray(values) && values.length === 5 && summary(a).every((n,i) => n === values[i])
}
