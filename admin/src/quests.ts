export const categories = { daily: '日常', weekly: '每周', limited: '限时', beginner: '新手', achievement: '成就', daily_chest: '日活跃宝箱', weekly_chest: '周活跃宝箱' }
export const metrics = { login: '登录天数', lineup: '保存阵容', match: '比赛', friendly: '友谊赛', win: '胜场', goal: '进球', recruit: '招募', enhance: '强化', dismantle: '分解', train: '训练', trade: '交易', activity: '活跃积分' }
export const kinds = { vouchers: '点券', item: '道具', card: '球员卡' }
const rewardLabels = { coins: '金币', ...kinds }
export const modes = { independent: '独立保底', tail: '末次补足', fixed: '指定位置', none: '无保底' }
export type Reward = { kind: keyof typeof rewardLabels; id: number; level: number; amount: number }
export type QuestTask = {
  id: string; category: keyof typeof categories; name: string; description: string; metric: keyof typeof metrics
  target: number; activity: number; sort: number; enabled: boolean; resend: boolean
  start: number; end: number; chain: string; stage: number; rewards: Reward[]
}
export type QuestConfig = {
  revision: number; tasks: QuestTask[]
  draw: { enabled: boolean; count: number; rounds: number; level: number; mode: keyof typeof modes; quality: number;
    guarantees: number; positions: number[]; repeat: boolean; weights: number[]; pool: number[] }
}

export const chest = (c: QuestTask['category']) => c === 'daily_chest' || c === 'weekly_chest'
export const periodic = (c: QuestTask['category']) => c === 'daily' || c === 'weekly'
export function newTask(category: QuestTask['category']): QuestTask {
  return { id: '', category, name: '', description: '', metric: chest(category) ? 'activity' : 'login', target: 1,
    activity: 0, sort: 0, enabled: false, resend: periodic(category) || chest(category) || category === 'limited',
    start: 0, end: 0, chain: '', stage: 1, rewards: [{ kind: 'vouchers', id: 0, level: 0, amount: 1 }] }
}

export function rewardText(rewards: Reward[]) {
  return rewards?.map(r => `${rewardLabels[r.kind]}${r.id ? ` #${r.id}` : ''}${r.level ? ` +${r.level}` : ''} × ${r.amount}`).join('、') || '暂无奖励'
}

const integer = (n: number, min: number, max = Number.MAX_SAFE_INTEGER) => Number.isSafeInteger(n) && n >= min && n <= max
export function configError({ tasks, draw: d }: QuestConfig) {
  const ids = new Set<string>()
  for (const [i, t] of tasks.entries()) {
    const prefix = `${t.name || `第 ${i + 1} 项`}：`
    if (!/^[a-z0-9_]{1,40}$/.test(t.id) || ids.has(t.id)) return prefix + 'ID 须为 1 至 40 位小写字母、数字或下划线，且不能重复'
    ids.add(t.id)
    if (!t.name.trim()) return prefix + '请输入名称'
    if (chest(t.category) !== (t.metric === 'activity')) return prefix + '仅宝箱使用活跃积分作为目标'
    if (!integer(t.target, 1, 1000000)) return prefix + '目标须为 1 至 1000000 的整数'
    if (!integer(t.activity, 0, periodic(t.category) ? 1000 : 0)) return prefix + '仅日周任务可设置积分，范围为 0 至 1000 的整数'
    if (!integer(t.sort, 0, 100000) || !integer(t.stage, 1)) return prefix + '排序须为 0 至 100000 的整数，阶段从 1 开始'
    if (t.category === 'limited' && (!integer(t.start, 1) || !integer(t.end, t.start + 1))) return prefix + '请选择有效的限时起止时间'
    if (!t.rewards.length) return prefix + '请先配置非金币奖励'
    if (t.rewards.some(r => !Object.hasOwn(kinds, r.kind))) return prefix + '任务仅支持点券、道具或球员卡'
    if (t.rewards.some(r => !integer(r.amount, 1, r.kind === 'card' ? 100 : 1_000_000_000) ||
      (r.kind === 'card' || r.kind === 'item' ? !integer(r.id, 1) : r.id !== 0) ||
      (r.kind === 'card' ? !integer(r.level, 1, 9) : r.level !== 0))) return prefix + '请检查奖励数量、编号及球员卡等级（1 至 9）'
  }
  if (!integer(d.count, 1, 20) || !integer(d.rounds, 1, 10) || !integer(d.level, 1, 9)) return '每轮 1 至 20 抽，参与 1 至 10 轮，等级 1 至 9，均为整数'
  if (d.weights.length !== 8 || d.weights.some(w => !integer(w, 0, 100)) || d.weights.reduce((a,b) => a+b, 0) !== 100) return '八档品质权重须为非负整数，合计 100'
  if (d.mode !== 'none' && (!integer(d.quality, 1, 8) || !integer(d.guarantees, 1, d.count))) return '保底品质为 1 至 8，保底数量为 1 至每轮抽数'
  if (d.mode === 'fixed' && (d.positions.length !== d.guarantees || new Set(d.positions).size !== d.positions.length || d.positions.some(n => !integer(n, 1, d.count)))) return '保底位置从 1 开始，不可重复或超出抽数，数量须与保底数量一致'
  if (d.pool.some(n => !integer(n, 1)) || new Set(d.pool).size !== d.pool.length) return '卡池须填写不重复的正整数版本 ID'
  return ''
}
