<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { actionDetails, describeSkill, effectName, scopeNames, statNames, triggerNames, type SkillConfig } from '../skills'

const props = defineProps<{ name: string; config: SkillConfig; description?: string }>()
const emit = defineEmits<{ close: [] }>()
const replayKey = ref(0)
const trigger = computed(() => props.config.trigger)
const triggerLabel = computed(() => triggerNames[trigger.value] ?? trigger.value)
const mode = computed(() => ['shot', 'save', 'pass', 'intercept', 'dribble', 'mark'].includes(trigger.value) ? trigger.value : 'shot')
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

function replay() { replayKey.value++ }
function close() { emit('close') }
function onKey(event: KeyboardEvent) { if (event.key === 'Escape') close() }
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="showcase-backdrop" data-showcase-dialog role="dialog" aria-modal="true" :aria-label="`技能展示动画：${name}`" @click.self="close">
    <section class="showcase" :class="`mode-${mode}`">
      <header>
        <div><small>技能展示动画</small><h3>{{ name }}</h3></div>
        <button type="button" data-showcase-close @click="close">关闭</button>
      </header>
      <div :key="replayKey">
      <div class="stage">
        <div class="pitch-line"></div>
        <div class="goal"></div>
        <div class="player actor" :class="{shield:mode==='dribble' && config.protection,catch:mode==='save' && config.direct_save}"><span>{{ triggerLabel }}</span></div>
        <div class="player mate"><span>队友</span></div>
        <div class="player rival" :class="mode==='dribble' && config.control?.chance ? [config.control.kind,config.control.timing] : []"><span>对手</span></div>
        <div v-if="mode!=='save'" class="keeper"><span>门将</span></div>
        <div class="ball"></div>
        <div class="banner">{{ name }}</div>
      </div>
      <div class="chips">
        <div v-for="(item, i) in chips" :key="i" class="chip" :class="item.tone" :style="{ '--i': i }">{{ item.text }}</div>
        <div v-if="!chips.length" class="chip neutral">技能发动</div>
      </div>
      </div>
      <p class="summary" data-showcase-description>{{ summary }}</p>
      <footer>
        <button type="button" data-showcase-replay @click="replay">重播动画</button>
        <span>{{ triggerLabel }} · 冷却 {{ config.cooldown / 60 }} 分钟</span>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.showcase-backdrop{position:fixed;inset:0;z-index:1000;display:grid;place-items:center;padding:20px;background:rgba(5,18,15,.72);backdrop-filter:blur(3px)}
.showcase{width:min(760px,100%);max-height:92vh;overflow:auto;background:#f8fbfa;border:1px solid #b7d2c7;border-radius:16px;padding:18px;box-shadow:0 24px 80px rgba(0,0,0,.35);font-size:16px}
header{display:flex;align-items:center;justify-content:space-between;gap:12px}
header small{color:#5c756b;font-size:13px;letter-spacing:.08em}
header h3{margin:2px 0 0;font-size:24px;color:#123d30}
button{font:inherit;min-height:40px;padding:6px 14px;background:white;border:1px solid #bdd0c9;border-radius:8px;cursor:pointer}
button:hover{background:#e6f6ef}
.stage{position:relative;height:310px;margin:14px 0;border-radius:12px;overflow:hidden;background:
  radial-gradient(circle at 50% 50%,rgba(255,255,255,.16) 0 2px,transparent 3px),
  repeating-linear-gradient(90deg,#1d7a52 0 48px,#1a704b 48px 96px);border:2px solid #d7efe3}
.pitch-line{position:absolute;left:50%;top:0;bottom:0;width:2px;background:rgba(255,255,255,.35)}
.goal{position:absolute;right:10px;top:50%;width:30px;height:110px;transform:translateY(-50%);border:4px solid #f5f5f5;border-left:0;border-radius:0 5px 5px 0;box-sizing:border-box;opacity:.85}
.mode-save .goal{left:10px;right:auto;border:4px solid #f5f5f5;border-right:0;border-radius:5px 0 0 5px}
.player,.keeper{position:absolute;width:44px;height:44px;border-radius:50%;display:grid;place-items:center;font-size:11px;font-weight:700;color:#082217;border:3px solid rgba(255,255,255,.85);box-shadow:0 6px 16px rgba(0,0,0,.28);transition:opacity .2s}
.player span,.keeper span{pointer-events:none}
.actor{left:42%;top:56%;background:#65e08f}
.mate{left:28%;top:34%;background:#65e08f;opacity:.72}
.rival{left:60%;top:44%;background:#ff957a;opacity:.92}
.keeper{left:8%;top:52%;background:#7cc8ff}
.mode-save .actor{left:14%;top:52%;background:#7cc8ff}
.mode-save .rival{left:58%;top:52%}
.mode-shot .actor{left:48%;top:57%}
.mode-intercepted .actor,.mode-intercept .actor{left:36%;top:52%;background:#7cc8ff}
.mode-pass .actor{left:42%;top:52%}
.mode-dribble .actor{left:40%;top:52%;animation:actor-dribble 1.8s ease-in-out infinite}
.mode-mark .actor{left:38%;top:52%;animation:actor-mark 1.6s ease-in-out infinite}
.mode-mark .rival{left:48%;top:52%;animation:actor-mark 1.6s ease-in-out infinite reverse}
.ball{position:absolute;left:46%;top:62%;width:18px;height:18px;border-radius:50%;background:radial-gradient(circle at 35% 30%,#fff 0 35%,#d9d9d9 36% 60%,#333 61%);box-shadow:0 4px 10px rgba(0,0,0,.35)}
.mode-shot .ball{animation:ball-shot 1.7s cubic-bezier(.2,.7,.3,1) infinite}
.mode-save .ball{animation:ball-save 1.6s cubic-bezier(.2,.7,.3,1) infinite}
.mode-save .actor{animation:keeper-save 1.6s ease-in-out infinite}
.catch::after,.shield::after,.rival.freeze::after,.rival.confuse::after{content:'';position:absolute;inset:-8px;border-radius:50%;border:3px solid #ffdf75;animation:pulse 1.8s ease-out infinite}
.catch::after{animation:catch-ball 1.6s ease-out infinite}
@keyframes catch-ball{0%,60%,100%{opacity:0}70%{opacity:1;transform:scale(1.3)}}
.mode-dribble .rival{top:32%;left:63%}
.rival.freeze::after{border-color:#acf3ff;border-radius:20%;background:#94ecff55}
.rival.confuse::after{border:4px dashed #f4bcff}
.rival.after::after{animation-delay:.9s;animation-fill-mode:backwards}
@keyframes pulse{0%,85%,100%{opacity:0;transform:scale(.8)}15%,65%{opacity:1;transform:scale(1.05) rotate(90deg)}}
.mode-pass .ball{animation:ball-pass 1.5s ease-in-out infinite}
.mode-intercept .ball{animation:ball-intercept 1.6s ease-in-out infinite}
.mode-dribble .ball{animation:ball-dribble 1.8s ease-in-out infinite}
.mode-mark .ball{opacity:.25;animation:none}
.banner{position:absolute;left:50%;top:14%;transform:translateX(-50%);padding:7px 18px;border-radius:999px;background:rgba(4,20,16,.72);color:#ffe9a8;font-weight:700;letter-spacing:.06em;border:1px solid rgba(255,233,168,.45);animation:banner-in .7s ease-out both;white-space:nowrap;max-width:86%;overflow:hidden;text-overflow:ellipsis}
.showcase-backdrop{grid-template-columns:minmax(0,1fr)}
.showcase{box-sizing:border-box;overflow-wrap:anywhere}
.chips{display:flex;flex-wrap:wrap;gap:8px;margin-bottom:14px}
.chip{padding:6px 11px;border-radius:9px;background:rgba(7,26,21,.82);color:#eafff6;font-size:13px;font-weight:600;border:1px solid rgba(255,255,255,.18);animation:chip-in .5s ease-out both;animation-delay:calc(.45s + var(--i,0)*.12s)}
.chip.green{color:#b5ffd2;border-color:#58c98a}
.chip.red{color:#ffb3aa;border-color:#e87063}
.chip.blue{color:#b8e4ff;border-color:#6ab7ee}
.chip.orange{color:#ffd29d;border-color:#e89b4d}
.chip.purple{color:#e6c2ff;border-color:#b787e6}
.chip.gold{color:#ffe7a3;border-color:#d9b45b}
.chip.neutral{color:#d7e8e1}
.summary{margin:0 0 14px;padding:12px 14px;border-radius:10px;background:#e9f5f0;border:1px solid #c7e0d5;color:#173f33;line-height:1.7}
footer{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;color:#4e665d}
[data-showcase-replay]{background:#146748;color:white;border-color:#146748}
@keyframes banner-in{from{opacity:0;transform:translate(-50%,-12px) scale(.9)}to{opacity:1;transform:translate(-50%,0) scale(1)}}
@keyframes chip-in{from{opacity:0;transform:translateX(24px) scale(.94)}to{opacity:1;transform:translateX(0) scale(1)}}
@keyframes ball-shot{0%{left:50%;top:64%;opacity:0}15%{opacity:1}70%{left:94%;top:48%;opacity:1}100%{left:94%;top:48%;opacity:0}}
@keyframes ball-save{0%{left:52%;top:58%;opacity:1}70%{left:calc(4% + 22px);top:calc(42% + 14px);opacity:1}100%{left:22%;top:28%;opacity:0}}
@keyframes keeper-save{0%,35%{left:8%;top:52%}70%,100%{left:4%;top:42%}}
@keyframes ball-pass{0%{left:46%;top:64%;opacity:1}70%{left:29%;top:44%;opacity:1}100%{left:28%;top:42%;opacity:0}}
@keyframes ball-intercept{0%{left:62%;top:52%;opacity:1}65%{left:39%;top:58%;opacity:1}100%{left:32%;top:62%;opacity:0}}
@keyframes ball-dribble{0%,100%{left:41%;top:62%}50%{left:57%;top:58%}}
@keyframes actor-dribble{0%,100%{left:40%;top:52%}50%{left:56%;top:48%}}
@keyframes actor-mark{0%,100%{transform:translateX(0)}50%{transform:translateX(12px)}}
@media(max-width:620px){.stage{height:250px}.chip{font-size:12px}.banner{font-size:14px;top:6%}.player,.keeper{width:34px;height:34px}.mode-mark .rival{left:65%}}
</style>
