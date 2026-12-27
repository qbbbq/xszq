<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { qualityName } from '../exchange'
import { formationPlaces } from '../formations/api'
import { zoneLabel, type Formation, type Place, type Slot } from '../formations/types'
import { engineSlots, nationSkillLabel, playerError, sameCountry, type Season } from '../nations'
import { placePlayer, remap } from '../nationPitch'
import type { PlayerRecord } from '../types'
import NationFace from './NationFace.vue'
import NationPool from './NationPool.vue'

const props = defineProps<{season:Season; formations:Formation[]; players:Map<number,PlayerRecord>; slots:Slot[]; busy:boolean}>()
const emit = defineEmits<{change:[formation:string, ids:number[], player?:PlayerRecord]}>()
const locked = computed(() => !can('nations.edit') || props.season.status !== 'draft')
const selected = ref(0), hint = ref(''), places = ref<Place[]>([])
const drag = shallowRef<number|PlayerRecord>(), moving = ref<number>()
const source = computed(() => drag.value ?? moving.value)
const team = computed(() => props.season.players.map(id => props.players.get(id)))
const current = computed(() => team.value[selected.value])
const slot = computed(() => props.slots[selected.value])
const used = computed(() => team.value.map(p=>p?.player_id ?? 0))
const eligible = (ids:number[]) => ids.map(id => sameCountry(props.players.get(id),props.season.country) ? id : 0)
watch(() => props.season.country, () => {
  cancel()
  if (!locked.value && props.season.players.includes(0)) hint.value='国家已变更，请补齐符合国籍的球员'
})
const qualityColors = ['', '', '#7435a0','#984500','#345697','#795500','#006b77','','#a32a3a']
let original: Pick<Season,'players'|'formation'>
watch(() => props.season, s => {
  original = {formation:s.formation,players:s.players.slice()}
  selected.value = 0
  cancel()
}, {immediate:true})
onMounted(async () => {
  try { places.value = await formationPlaces() } catch { hint.value = '站位坐标加载失败，暂按分线排列' }
})

// 只压缩空行，卡片索引始终对应提交给比赛引擎的顺序。
const layout = computed(() => {
  const coords = props.slots.map(s => {
    const place = places.value.find(p=>p.code===s.place)
    const line = ['front','midfield','back','goalkeeper'].indexOf(s.zone)
    const group = props.slots.filter(x=>x.zone===s.zone)
    return {row:line*3+(place?.row??0),col:place?.column??Math.round(6*(group.indexOf(s)+1)/(group.length+1))-1}
  })
  const rows = [...new Set(coords.map(c=>c.row))].sort((a,b)=>a-b)
  return {rows:rows.length, cells:coords.map(c=>({gridRow:rows.indexOf(c.row)+1,gridColumn:c.col+1}))}
})
function cancel(){drag.value=undefined;moving.value=undefined;hint.value=''}
function change(name:string){
  if(locked.value || props.busy || name===props.season.formation)return
  const f=props.formations.find(f=>f.name===name)
  if(!f)return
  const ids=remap(eligible(props.season.players),props.slots,engineSlots(f.slots),props.players)
  cancel()
  selected.value=Math.max(0,ids.indexOf(0))
  emit('change',name,ids)
  hint.value=ids.includes(0)?'已保留适配球员，请补齐空位':'已保留全部球员'
}
function cycle(step:number){
  const n=props.formations.length, i=props.formations.findIndex(f=>f.name===props.season.formation)
  if(n) change(props.formations[i<0?0:(i+step+n)%n].name)
}
function reset(){
  cancel();selected.value=0
  const ids=eligible(original.players)
  if(ids.some((id,i)=>id!==original.players[i])) hint.value='国籍不符或资料缺失的球员未还原'
  emit('change',original.formation,ids)
}
function off(){
  cancel()
  emit('change',props.season.formation,props.season.players.map((id,i)=>i===selected.value?0:id))
}
function next(from:number|PlayerRecord,to:number){
  const player=typeof from==='number'?team.value[from]:from
  if(!sameCountry(player,props.season.country)) return null
  if(typeof from==='number' && team.value[to] && !sameCountry(team.value[to],props.season.country)) return null
  return placePlayer(props.season.players,props.slots,props.players,from,to)
}
function place(from:number|PlayerRecord|undefined,to:number){
  if(locked.value || props.busy || from===undefined)return
  cancel()
  if(from===to)return
  const ids=next(from,to)
  if(!ids){hint.value='无法放置：请检查国籍、双方位置和球员身份';return}
  emit('change',props.season.formation,ids,typeof from==='number'?undefined:from)
  selected.value=to
  hint.value='阵容已调整，点击「保存草稿」后生效'
}
function select(i:number){
  if(moving.value!==undefined)place(moving.value,i)
  else {cancel();selected.value=i}
}
function start(e:DragEvent,i:number){
  if(locked.value||props.busy||!team.value[i])return e.preventDefault()
  cancel();drag.value=i
  e.dataTransfer?.setData('text/plain',String(props.season.players[i]))
}
</script>

<template>
  <section class="board" aria-label="国家队阵容" @keydown.esc="cancel">
    <div class="stadium panel">
      <div class="toolbar">
        <strong>国家队阵容</strong><span class="count">{{ season.players.filter(Boolean).length }} / 7</span>
        <div v-if="!locked" class="switcher">
          <el-button aria-label="上一阵型" :disabled="busy" @click="cycle(-1)">‹</el-button>
          <el-select aria-label="阵型" placeholder="选择阵型" :model-value="season.formation" :disabled="busy" @change="change">
            <el-option v-if="season.formation && !slots.length" disabled :value="season.formation" :label="`${season.formation}（不可用）`" />
            <el-option v-for="f in formations" :key="f.id" :value="f.name" />
          </el-select>
          <el-button aria-label="下一阵型" :disabled="busy" @click="cycle(1)">›</el-button>
        </div>
        <span v-else>{{season.formation}} · 已锁定</span>
        <el-button v-if="!locked" type="primary" plain :disabled="busy" @click="reset">还原阵容</el-button>
      </div>
      <div class="stadium-bg">
        <div class="grass">
          <svg viewBox="0 0 600 500" preserveAspectRatio="none" aria-hidden="true">
            <path d="M0 250H600M157 0V90H443V0M235 0V36H365V0M157 500V410H443V500M235 500V464H365V500M259 90Q300 130 341 90M259 410Q300 370 341 410"/><circle cx="300" cy="250" r="58"/>
          </svg>
        </div>
        <div v-if="slots.length" class="lineup" :style="{gridTemplateRows:`repeat(${layout.rows}, minmax(100px,1fr))`}">
          <button v-for="(s,i) in slots" :key="i" type="button" class="tile" :data-pitch-slot="i" :aria-pressed="selected===i"
            :style="{...layout.cells[i], '--quality':qualityColors[team[i]?.quality??0]}"
            :class="{legal:source!==undefined && next(source,i),dim:source!==undefined && !next(source,i),empty:!team[i]}"
            :title="`${team[i]?.name??'空位'} · ${s.allowed_positions.join('/')}`" :draggable="!locked && !busy && !!team[i]"
            @click="select(i)" @dragstart="start($event,i)" @dragend="drag=undefined" @dragover.prevent @drop.prevent="place(drag,i)">
            <template v-if="team[i]">
              <NationFace :player="team[i]!" :position="s.allowed_positions[0]" class="large" />
              <span v-if="!team[i]!.portrait_default && team[i]!.portrait_file" class="position">{{ s.allowed_positions[0] }}</span>
              <span class="name">{{ team[i]!.name }}</span>
            </template>
            <template v-else><strong>{{ season.players[i] ? '#'+season.players[i] : '＋' }}</strong>{{ zoneLabel(s.zone) }}<span>{{ s.allowed_positions[0] }}</span></template>
          </button>
        </div>
        <div v-else class="blank">{{season.formation?'阵型不可用':'请选择阵型开始布阵'}}</div>
      </div>
      <div class="hint" role="status">{{ source!==undefined ? '选择金框位置换人 · Esc 取消' : hint || (locked?'阵容已锁定，可点选查看资料':'拖动球员到金框换位，或点击位置后从球员库上阵') }}</div>
    </div>
    <aside class="panel">
      <div class="toolbar"><strong>球员资料</strong><span>满级 30 级</span></div>
      <div class="detail">
        <template v-if="current && slot">
          <strong :style="{color:qualityColors[current.quality]}">{{current.name}}</strong> #{{current.id}} · {{qualityName(current.quality)}}
          <div :class="{warning:!sameCountry(current,season.country)}">国籍：{{current.country || '未填写'}}{{sameCountry(current,season.country)?'':'（不符合活动国家）'}}</div>
          <div>{{current.positions.join('/')}} · {{nationSkillLabel(current)}} <span v-if="current.portrait_default || !current.portrait_file">· 默认头像</span></div>
          <div v-if="playerError(current,slot)" class="warning">{{playerError(current,slot)}}</div>
        </template>
        <template v-else-if="slot">{{season.players[selected]?'资料不可用':'空位'}} · {{zoneLabel(slot.zone)}}</template>
        <template v-else>请先选择有效阵型</template>
        <div v-if="slot">可上阵：{{slot.allowed_positions.join(' / ')}}</div>
        <div v-if="!locked && season.players[selected]" class="buttons">
          <el-button v-if="current" type="primary" :disabled="busy" @click="moving!==undefined ? cancel() : moving=selected">{{moving!==undefined?'取消换位':'换位'}}</el-button>
          <el-button type="danger" plain :disabled="busy" @click="off">下场</el-button>
        </div>
      </div>
      <NationPool v-if="!locked && slot" :country="season.country" :slots="slots" :selected="selected" :used="used" :disabled="busy"
        @choose="place($event,selected)" @drag="drag=$event" @end="drag=undefined" />
    </aside>
  </section>
</template>

<style scoped>
.board{display:grid;grid-template-columns:minmax(0,1fr) min(356px,50%);gap:16px;margin-bottom:16px;container-type:inline-size;font-size:15px}
.board .panel{min-width:0;padding:16px}
.stadium{display:flex;flex-direction:column;container-type:inline-size}
.toolbar,.buttons{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.toolbar{padding-bottom:14px;justify-content:space-between;color:#52665c;overflow-wrap:anywhere}
.toolbar strong{font-size:17px;color:#245c48}
.count{color:var(--el-color-primary-dark-2);background:var(--el-color-primary-light-9);padding:3px 9px;border-radius:6px;margin-right:auto}
.switcher{display:grid;grid-template-columns:40px minmax(0,1fr) 40px;gap:6px;width:232px;max-width:100%}
.switcher button{font:24px/1 Arial;color:var(--el-color-primary-dark-2)}
.stadium-bg{border-radius:8px;overflow:hidden}
.stadium-bg{display:grid;position:relative;isolation:isolate;background:linear-gradient(#101c33aa,#101c3366),url('../../../client/assets/pitch.png') center/cover;flex:1;min-height:490px;container-type:inline-size}
.grass{position:absolute;inset:5% 8%;transform:perspective(1500px) rotateX(19deg);background:repeating-linear-gradient(#28714b 0 8.33%,#2e8054 8.33% 16.66%);border:2px solid #c6edcda8;box-shadow:0 0 0 8px #184e37,0 0 0 10px #abbca1,0 15px 25px #0008;z-index:-1}
.grass svg{width:100%;height:100%;stroke:#e0ffe097;stroke-width:2;fill:none}
.lineup{display:grid;grid-template-columns:repeat(5,minmax(0,1fr));place-items:center;padding:5% 6%;gap:4px}
.tile{position:relative;display:grid;grid-template-columns:minmax(0,1fr);justify-items:center;width:min(100%,108px);border:0;border-radius:6px;padding:0;background:none;filter:drop-shadow(0 3px 4px #00352380);user-select:none}
.tile[draggable=true]{cursor:grab}.tile .large{width:min(100%,76px);height:64px}.tile>*{pointer-events:none}
.name{width:100%;line-height:25px;color:var(--quality,#245c48);background:white;border-radius:5px;font-weight:bold;white-space:nowrap;text-overflow:ellipsis;overflow:hidden}
.position{position:absolute;left:0;bottom:26px;border-radius:4px;background:#143e30;color:white;padding:3px;font:bold 12px Arial}
.empty{color:white;background:#104430de;border:1px dashed white;padding:7px 0;overflow-wrap:anywhere}.empty strong{font-size:18px}
.tile.legal,.tile[aria-pressed=true]:not(.dim),.tile:hover:not(.dim){filter:drop-shadow(0 0 5px #ffcf64)}
.tile.legal,.tile[aria-pressed=true]:not(.dim) .name{outline:2px solid #ffcf64}.dim{opacity:.45}
.hint{color:#465f53;padding-top:12px;line-height:1.6}.blank{place-self:center;background:white;color:#245c48;border-radius:8px;padding:12px}
.detail{background:var(--el-color-primary-light-9);padding:12px;line-height:1.7;border-radius:8px;margin-bottom:18px;overflow-wrap:anywhere}
.buttons{margin-top:10px}.warning{color:#ac3929}
@container (max-width:880px){.stadium,aside{grid-column:1/-1}}
@container (max-width:510px){.switcher{order:1;width:100%}}
@container (max-width:450px){
  .board .panel{padding:10px}.lineup{padding:6% 2%;gap:6px}.tile .large{height:46px}
  .name,.empty{font-size:12px}.name{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;white-space:normal;line-height:16px;height:38px;padding:3px 0;overflow-wrap:anywhere}
  .position{bottom:38px}.stadium-bg{min-height:430px}
}
</style>
