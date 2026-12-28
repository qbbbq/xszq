import { uniform, validAttributes } from './attributes'
import { qualities, type PlayerCreate, type PlayerFields, type PositionOption } from './types'

export function emptyPlayerForm(): PlayerCreate {
  return {
    id: 0, player_id: 0, code: '', name: '', quality: 1, positions: [], rating: 1, level: null,
    country: '', club: '', base_attributes: uniform(0), skill: '', skill_level: null,
    birthday: '', birthday_note: '', bio: '', portrait_file: '', portrait_default: true, skill_description: '',
  }
}

export const positionAbbreviation = (values: string[]) => values.join(' / ')
const integer = (n: number, min: number, max: number) => Number.isSafeInteger(n) && n >= min && n <= max

export function validatePlayer(p: PlayerCreate, options: PositionOption[], creating: boolean): string {
  if (creating && (!integer(p.id, 1, Number.MAX_SAFE_INTEGER) || !integer(p.player_id, 1, Number.MAX_SAFE_INTEGER))) return '请输入有效的版本编号和球员编号（正整数）'
  if (creating && !/^[a-z0-9_-]{1,32}$/.test(p.code)) return '版本代码限 1～32 位小写字母、数字、连字符或下划线'
  for (const [label, value] of [['姓名', p.name], ['国籍', p.country]]) {
    const length = Array.from(value.trim()).length
    if (length < 1 || length > 64) return `${label}必填，且不能超过 64 个字符`
  }
  if (Array.from(p.club.trim()).length > 64 || p.club.includes('\0')) return '俱乐部不能含空字符或超过 64 个字符'
  if (!qualities.some(q => q.value === p.quality)) return '请选择有效品质'
  if (p.positions.length < 1 || p.positions.length > 3 || new Set(p.positions).size !== p.positions.length || p.positions.some(code => !options.some(option => option.code === code))) return '请选择 1～3 个不重复的有效位置'
  if (!integer(p.rating, 1, 999)) return '评分必须为 1～999 的整数'
  if (p.level !== null && !integer(p.level, 1, 999)) return '等级可留空，填写时须为 1～999 的整数'
  if ([p.birthday, p.birthday_note, p.bio, p.portrait_file, p.skill_description].some(text => text.includes('\0'))) return '个人资料和技能描述不能包含空字符'
  if (new TextEncoder().encode(p.birthday).length > 32) return '生日不能超过 32 字节，补充信息请填写在生日备注中'
  if (p.portrait_file && !/^[A-Za-z0-9_][A-Za-z0-9_.-]*\.png$/.test(p.portrait_file)) return '头像文件名须以字母、数字或下划线开头，以 .png 结尾，不能包含路径'
  if (!validAttributes(p.base_attributes)) return '十五项基础属性必须为 0～9999 的整数'
  if ('base_stats' in p && (!Array.isArray(p.base_stats) || p.base_stats.length !== 5 || p.base_stats.some(value => !integer(value, 0, 9999)))) return '五项基础属性必须为 0～9999 的整数'
  const skill = p.skill.trim()
  if (Array.from(skill).length > 64 || skill.includes('\0')) return '技能名称不能含空字符或超过 64 个字符'
  if (!skill && p.skill_level !== null) return '无技能时强化门槛必须为空'
  if (skill && (p.skill_level === null || !integer(p.skill_level, 1, 9))) return '技能激活强化等级必须为 1～9 的整数'
  return ''
}

export function toUpdatePayload(p: PlayerFields): PlayerFields {
  const skill = p.skill.trim()
  return {
    name: p.name.trim(), quality: p.quality, positions: [...p.positions], rating: p.rating, level: p.level,
    country: p.country.trim(), club: p.club.trim(), base_attributes: { ...p.base_attributes }, skill, skill_level: skill ? p.skill_level : null,
    birthday: p.birthday, birthday_note: p.birthday_note, bio: p.bio, portrait_file: p.portrait_file,
    portrait_default: p.portrait_default, skill_description: p.skill_description,
    ...(skill && p.skill_choice ? {skill_choice:{...p.skill_choice}} : {}),
    ...(p.portrait_change ? { portrait_change: { ...p.portrait_change } } : {}),
  }
}
export function toCreatePayload(p: PlayerCreate): PlayerCreate {
  return { id: p.id, player_id: p.player_id, code: p.code, ...toUpdatePayload(p) }
}
export function groupPositions(options: PositionOption[]) {
  const groups: { name: string; items: PositionOption[] }[] = []
  for (const option of options) {
    let group = groups.find(g => g.name === option.group)
    if (!group) { group = { name: option.group, items: [] }; groups.push(group) }
    group.items.push(option)
  }
  return groups
}
