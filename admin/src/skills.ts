import { groups } from './attributes'

export interface Effect {scope:string;kind:string;stat:number;percent:number;seconds:number;exclude_keeper:boolean}
export interface Contact {allow_miss?:boolean;exclusive?:boolean;chance:number;injury:number;injury_roll_seconds?:number;exit:number;down:number;duration:number;loss:number;count:number;target:string;exclude_keeper:boolean}
export interface Rebound {chance:number;cooldown:number;miss:boolean;save:boolean;block:boolean}
export interface Play {mode:string;radius:number;safe:boolean;unstoppable:boolean;control:string;order:string;count:number;keeper:boolean;seconds:number;loss:number;aim:number;goal:number}
export interface Transfer {
  stat:number; to_stat?:number; percent:number; seconds:number; ratio:number; from:string; to:string
  from_keeper:boolean; to_keeper:boolean; weighted:boolean; stack:boolean; resist:boolean
}
export interface DribbleControl {
  timing:'before'|'after'; kind:'freeze'|'confuse'; target:'opponent'|'area'
  chance:number; radius:number; count:number; seconds:number; stat:number; loss:number
}
export interface DribbleProtection {injury:number; down:number; exit:number; seconds:number}
export interface SkillConfig {
  control?:DribbleControl; protection?:DribbleProtection; direct_save?:number
  trigger:string; cooldown:number; direct:number; aim:number; goal:number; save:number
  yellow:number; red:number; contact:Contact; effects:Effect[]; rebound?:Rebound; play?:Play; transfer?:Transfer
}
export interface SkillEdit {
  revision:number; binding:string; reset:boolean; enabled:boolean; skill:string
  skill_level:number; skill_description:string; config:SkillConfig
}
export interface SkillRow {id:number; min_cooldown?:number; name:string; skill:string; source:string; builtin:boolean; locked?:boolean; enabled:boolean; custom:boolean; edit:SkillEdit}

export const triggerNames: Record<string,string> = {shot:'射门',intercept:'拦截',pass:'传球',dribble:'突破',save:'扑救',mark:'无球盯防'}
export const statNames = ['进攻','防守','组织','身体','守门','全属性']
export const skillAttributes = groups.flat()
export const scopeNames: Record<string,string> = {self:'自身',allies:'本队',enemies:'对方',opponent:'对位球员'}

export function customSkillError(c:SkillConfig, live:boolean):string {
  if(c.contact.target==='keeper'&&c.contact.exclude_keeper)return '伤害目标为对方门将时，不能同时选择排除门将。'
  const own=(scope:string)=>scope==='self'||scope==='allies'
  const keeperOnly=(scope:string)=>c.trigger==='save'&&scope==='self'||c.trigger==='shot'&&scope==='opponent'
  for(const [i,a] of c.effects.entries()){
    for(let j=0;j<i;j++){
      const b=c.effects[j]
      if(a.kind!==b.kind||own(a.scope)!==own(b.scope))continue
      if((a.exclude_keeper||b.exclude_keeper)&&(keeperOnly(a.scope)||keeperOnly(b.scope)))continue
      if(a.stat!==b.stat&&(a.kind==='attribute'||a.kind==='stat'&&a.stat!==5&&b.stat!==5))continue
      return `效果 ${j+1} 与 ${i+1} 的目标和效果重叠，请合并或更改范围。`
    }
  }
  if(!live)return ''
  const {contact:r,transfer:t,play:p,protection:d}=c
  if(!r.chance)return '试用或启用实战时，发动概率必须大于 0%。'
  if(c.direct||c.aim||c.goal||c.save||c.direct_save||p?.safe||p?.unstoppable||p?.control||p?.aim||p?.goal||
    c.control?.chance||d?.injury||d?.down||d?.exit)return ''
  if((r.down||r.injury||r.exit)&&!(r.exclude_keeper&&keeperOnly(r.target)))return ''
  if(t?.percent&&(t.to_keeper||!keeperOnly(t.to))&&(t.from_keeper||!keeperOnly(t.from)))return ''
  if(c.effects.some(e=>!(e.exclude_keeper&&keeperOnly(e.scope))&&(e.kind!=='stat'||e.percent!==0)))return ''
  return '试用或启用实战至少需要一项有效效果，请检查数值和排除门将设置。'
}

export function effectName(e:Effect) {
  if(e.kind==='attribute')return skillAttributes[e.stat]?.[1] ?? '未知属性'
  if(e.kind==='stat')return statNames[e.stat] ?? '全属性'
  const kinds:Record<string,string> = {stun:'眩晕',freeze:'静止',confuse:'困惑',shot_chance:'进攻机会'}
  return kinds[e.kind] ?? e.kind
}

function number(value:number | undefined, fallback=0) {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback
}
function g(value:number) {
  return String(Number(number(value).toFixed(4)))
}
function signed(value:number) {
  return `${value > 0 ? '+' : ''}${g(value)}`
}

export const reductions = {injury:'受伤',down:'倒地',exit:'离场'} as const
export function actionDetails(c:SkillConfig):string[] {
  if(c.trigger==='save' && c.direct_save!==undefined) return [`直接扑救 ${c.direct_save}%（未命中按原加成结算）`]
  if(c.trigger!=='dribble') return []
  const lines:string[]=[]
  const {control:d,protection:p}=c
  if(d){
    const target=d.target==='opponent'?'对位球员':`半径 ${g(d.radius/100)} 米内最近的最多 ${d.count} 名对手`
    lines.push(`${d.timing==='before'?'发动时':'突破成功后'}，${d.chance}% 概率使${target}${d.kind==='freeze'?'静止':'困惑'} ${d.seconds} 秒，原地停留且无法拦截`)
    if(d.loss>0) lines.push(`控制期间${statNames[d.stat]}降低 ${d.loss}%`)
  }
  if(p){
    lines.push(`发动时防护${p.seconds?` ${p.seconds} 秒`:'（仅本次对抗）'}`)
    for(const key of Object.keys(reductions) as (keyof typeof reductions)[]) lines.push(`${reductions[key]}减免 ${p[key]} 个百分点`)
  }
  return lines
}

export function describeSkill(c:SkillConfig):string {
  const r = c.contact ?? ({} as Contact)
  const p = c.play ?? ({} as Play)
  const chance = number(r.chance)
  const cooldown = number(c.cooldown)
  let text = `${triggerNames[c.trigger] ?? c.trigger}时发动率 ${g(chance/100)}%，冷却 ${g(cooldown/60)} 分钟`
  const b = c.transfer
  if (b && number(b.seconds) > 0) {
    const names:Record<string,string> = {team:'全队',opponent:'对位敌人',self:'发动者',GK:'门将',DF:'后卫',MF:'中场',FW:'前锋'}
    const stat = b.stat === 5 ? '全属性' : (statNames[b.stat] ?? '全属性')
    const target = (names[b.to] ?? b.to) + (b.to_stat ? statNames[b.to_stat] : '')
    text += `；掠夺对方${names[b.from] ?? b.from}${stat} ${number(b.percent)}%，向本方${target}分配实际扣减的 ${number(b.ratio)}%，持续 ${g(number(b.seconds)/60)} 分钟`
  }
  if (p.mode) {
    const modes:Record<string,string> = {holder:'持球人',lane:'传球线',duel:'防守者',offball:'无球对手'}
    text += `；${modes[p.mode] ?? p.mode} ${g(number(p.radius)/100)} 米内`
  }
  if (p.safe) text += '；免普通抢断'
  if (p.unstoppable) text += '；可免技能直接断球'
  if (p.control) {
    const orders:Record<string,string> = {random:'随机',nearest:'接球点附近',defense:'防守最高',lane:'传球线附近'}
    const controls:Record<string,string> = {freeze:'静止',confuse:'困惑'}
    text += `；${orders[p.order] ?? p.order}最多 ${number(p.count)} 人${controls[p.control] ?? p.control} ${number(p.seconds)} 秒`
    if (number(p.loss) > 0) text += `（防守、组织 −${number(p.loss)}%）`
  }
  if (number(p.aim)+number(p.goal) > 0) text += `；接球人本次控球下一脚射正 +${number(p.aim)}、进球 +${number(p.goal)} 个百分点`
  const direct = number(c.direct), save = number(c.save), aim = number(c.aim), goal = number(c.goal)
  if (direct > 0) text += `，直接断球 ${direct}%`
  if (save !== 0) text += `，扑救成功率 ${signed(save)} 个百分点`
  for(const detail of actionDetails(c)) text += `；${detail}`
  if (aim+goal > 0) text += `，射正 +${aim}、射正后进球 +${goal} 个百分点`
  for (const e of c.effects ?? []) {
    let name = scopeNames[e.scope] ?? e.scope
    if (e.exclude_keeper) name += '外场'
    text += `；${name}${effectName(e)}`
    if (number(e.percent) !== 0) text += `${signed(number(e.percent))}%`
    text += `（${g(number(e.seconds)/60)}分钟）`
  }
  const injury = number(r.injury), exit = number(r.exit), down = number(r.down)
  if (injury+down+exit > 0) {
    if(r.allow_miss)text += `；倒地与受伤互斥，无伤${g((10000-injury-down)/100)}%（抵抗、防护仍生效）`
    else if(r.exclusive)text += '；接触结果三选一（抵抗、防护仍生效）'
    const targets:Record<string,string> = {keeper:'对方门将',random:`随机${number(r.count)}名对手`,opponent:'对位球员'}
    text += `；${targets[r.target] ?? r.target}`
    if (down > 0) text += `倒地${g(down/100)}%（${g(number(r.duration)/60)}分钟）`
    if (injury+exit > 0) {
      const attr = r.target === 'keeper' ? '守门' : '全属性'
      const roll = number(r.injury_roll_seconds)
      text += `受伤${g(injury/100)}%（${attr}−${number(r.loss)}%至终场`
      if (injury > 0 && roll > 0) text += `，翻滚 ${roll} 秒，期间无法跑动`
      text += `），伤退${g(exit/100)}%`
    }
    text += `；造成伤害后黄牌${g(number(c.yellow)/100)}%、直红${g(number(c.red)/100)}%`
  }
  const rb = c.rebound
  if (rb && number(rb.cooldown) > 0) {
    const conditions:string[] = []
    if (rb.miss) conditions.push('射偏')
    if (rb.save) conditions.push('被扑出')
    if (rb.block) conditions.push('被后卫封堵')
    if (!conditions.length || number(rb.chance) === 0) return text + '；补射已关闭'
    text += `；本队${conditions.join('或')}时 ${g(number(rb.chance)/100)}% 补射一次，独立冷却 ${g(number(rb.cooldown)/60)} 分钟`
  }
  return text
}
