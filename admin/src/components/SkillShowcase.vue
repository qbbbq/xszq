<script setup lang="ts">
import SkillStudio from './SkillStudio.vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { actionDetails, describeSkill, effectName, scopeNames, statNames, triggerNames, type SkillConfig } from '../skills'

const props = defineProps<{ skillId:number; name: string; config: SkillConfig; description?: string }>()
const emit = defineEmits<{ close: [] }>()

const trigger = computed(() => props.config.trigger)
const triggerLabel = computed(() => triggerNames[trigger.value] ?? trigger.value)
const summary = computed(() => props.description || describeSkill(props.config))

const chips = computed(() => {
  const c = props.config
  const r = c.contact ?? ({} as SkillConfig['contact'])
  const list: {text: string; tone: string}[] = []
  for(const text of actionDetails(c)) list.push({text,tone:'blue'})
  if (c.direct) list.push({ text: `直接断球 ${c.direct}%`, tone: 'blue' })
  if (c.aim) list.push({ text: `射正 +${c.aim} 个百分点`, tone: 'green' })
  if (c.goal) list.push({ text: `进球 +${c.goal} 个百分点`, tone: 'green' })
  if (c.save) list.push({ text: `扑救成功率 ${c.save > 0 ? '+' : ''}${c.save} 个百分点`, tone: c.save < 0 ? 'red' : 'green' })
  if (c.transfer && c.transfer.seconds > 0) {
    list.push({ text: `属性掠夺 ${statNames[c.transfer.stat] ?? ''} ${c.transfer.percent}%`, tone: 'purple' })
  }
  for (const e of c.effects ?? []) {
    const kind = effectName(e)
    const value = e.percent ? ` ${e.percent > 0 ? '+' : ''}${e.percent}%` : ''
    list.push({ text: `${scopeNames[e.scope] ?? e.scope}${kind}${value}`, tone: e.percent < 0 ? 'red' : 'green' })
  }
  if (c.trigger !== 'mark' && (r.injury || r.exit || r.down)) {
    const targets: Record<string, string> = { keeper: '对方门将', opponent: '对位球员', random: `随机${r.count}名对手` }
    const target = targets[r.target] ?? r.target ?? ''
    if (r.allow_miss) list.push({text:`持球人无伤 ${(10000-r.injury-r.down)/100}%`,tone:'blue'})
    else if (r.exclusive) list.push({text:'结果三选一',tone:'blue'})
    if (r.injury) list.push({ text: `${target}受伤 ${r.injury / 100}%`, tone: 'red' })
    if (r.injury > 0 && (r.injury_roll_seconds ?? 0) > 0) list.push({ text: `受伤翻滚 ${r.injury_roll_seconds} 秒`, tone: 'orange' })
    if (r.exit) list.push({ text: `${target}伤退 ${r.exit / 100}%`, tone: 'red' })
    if (r.down) list.push({ text: `${target}倒地 ${r.down / 100}%`, tone: 'orange' })
    if (c.yellow) list.push({ text: `黄牌 ${c.yellow / 100}%`, tone: 'orange' })
    if (c.red) list.push({ text: `直红 ${c.red / 100}%`, tone: 'red' })
  }
  if (c.rebound && c.rebound.cooldown > 0) list.push({ text: `补射 ${c.rebound.chance / 100}%`, tone: 'gold' })
  return list
})

const studio=ref<InstanceType<typeof SkillStudio>>()
function close() { if(studio.value?.canLeave()!==false) emit('close') }
function onKey(event: KeyboardEvent) { if (event.key === 'Escape') close() }
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="showcase-backdrop" data-showcase-dialog role="dialog" aria-modal="true" :aria-label="`技能展示动画：${name}`" @click.self="close">
    <section class="showcase">
      <header>
        <div><small>{{studio?.preview?'独立样片':'技能展示动画'}}</small><h3>{{studio?.preview?'横扫':name}}</h3></div>
        <button type="button" data-showcase-close @click="close">关闭</button>
      </header>
      <SkillStudio ref="studio" :id="skillId" :name="name" :trigger="trigger" />
      <template v-if="!studio?.preview">
      <div class="chips">
        <div v-for="(item, i) in chips" :key="i" class="chip" :class="item.tone" :style="{ '--i': i }">{{ item.text }}</div>
        <div v-if="!chips.length" class="chip neutral">技能发动</div>
      </div>
      <p class="summary" data-showcase-description>{{ summary }}</p>
      <small>{{triggerLabel}} · 冷却 {{config.cooldown / 60}} 分钟 · 动画不改变比赛结算</small>
      </template>
    </section>
  </div>
</template>

<style scoped>
.showcase-backdrop{position:fixed;inset:0;z-index:1000;display:grid;place-items:center;padding:20px;background:rgba(5,18,15,.72);backdrop-filter:blur(3px)}
.showcase{width:min(1240px,100%);max-height:92vh;overflow:auto;background:#0e241f;color:#eafff5;border:1px solid #b7d2c7;border-radius:16px;padding:18px;box-shadow:0 24px 80px rgba(0,0,0,.35);font-size:16px}
header{display:flex;align-items:center;justify-content:space-between;gap:12px}
header small{color:#a1cdc0;font-size:13px;letter-spacing:.08em}
header h3{margin:2px 0 0;font-size:24px;color:#eafff5}
button{font:inherit;min-height:40px;padding:6px 14px;background:white;border:1px solid #bdd0c9;border-radius:8px;cursor:pointer}
button:hover{background:#e6f6ef}
.chips{display:flex;flex-wrap:wrap;gap:8px;margin-bottom:14px}
.chip{padding:6px 11px;border-radius:9px;background:rgba(7,26,21,.82);color:#eafff6;font-size:13px;font-weight:600;border:1px solid rgba(255,255,255,.18)}
.chip.green{color:#b5ffd2;border-color:#58c98a}
.chip.red{color:#ffb3aa;border-color:#e87063}
.chip.blue{color:#b8e4ff;border-color:#6ab7ee}
.chip.orange{color:#ffd29d;border-color:#e89b4d}
.chip.purple{color:#e6c2ff;border-color:#b787e6}
.chip.gold{color:#ffe7a3;border-color:#d9b45b}
.chip.neutral{color:#d7e8e1}
.summary{margin:0 0 14px;padding:12px 14px;border-radius:10px;background:#e9f5f0;border:1px solid #c7e0d5;color:#173f33;line-height:1.7}
</style>
