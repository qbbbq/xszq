<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { brushStroke, type Point } from '../portraitBrush'

const props=defineProps<{
  original:string; card:string; disabled:boolean
  apply:(mask?:Int8Array)=>boolean
}>()
const restore=ref(true), radius=ref(4), ghost=ref(true)
const history=shallowRef<Int8Array[]>([])
const cursor=ref<Point>(), points=ref<Point[]>([])
let pointer:number|undefined

function move(e:PointerEvent){
  if(props.disabled || (pointer!==undefined && pointer!==e.pointerId))return
  const rect=(e.currentTarget as SVGSVGElement).getBoundingClientRect()
  const point={x:(e.clientX-rect.left)*192/rect.width,y:(e.clientY-rect.top)*192/rect.height}
  cursor.value=point
  if(pointer===e.pointerId)points.value.push(point)
}
function start(e:PointerEvent){
  if(props.disabled||pointer!==undefined||e.button!==0)return
  const surface=e.currentTarget as SVGSVGElement
  surface.setPointerCapture(e.pointerId)
  pointer=e.pointerId
  move(e)
}
function cancel(){
  points.value=[]
  pointer=undefined
  cursor.value=undefined
}
function finish(e:PointerEvent){
  if(pointer!==e.pointerId)return
  move(e)
  const mask=brushStroke(history.value.at(-1),points.value,radius.value,restore.value)
  cancel()
  if(!props.disabled && props.apply(mask))history.value=[...history.value.slice(-39),mask]
}
function undo(clear:boolean){
  const next=clear?[]:history.value.slice(0,-1)
  if(props.apply(next.at(-1)))history.value=next
}
</script>

<template>
  <details class="retouch">
    <summary>放大精修轮廓 · 补回 / 擦除</summary>
    <div class="tools">
      <button type="button" :disabled="disabled" :aria-pressed="restore" @click="restore=true">补回人物</button>
      <button type="button" :disabled="disabled" :aria-pressed="!restore" @click="restore=false">擦除背景</button>
      <button type="button" :disabled="disabled||!history.length" @click="undo(false)">撤销</button>
      <button type="button" :disabled="disabled||!history.length" @click="undo(true)">清除笔迹</button>
      <label>笔刷半径 {{ radius }} px <input v-model.number="radius" type="range" min="1" max="18" :disabled="disabled"></label>
      <label><input type="checkbox" v-model="ghost">淡显原图</label>
    </div>
    <svg viewBox="0 0 192 192" aria-label="头像轮廓精修画布" @pointerdown.prevent="start" @pointermove="move"
      @pointerup="finish" @pointerleave="cursor=undefined" @lostpointercapture="cancel" @pointercancel="cancel">
      <image v-if="ghost" :href="original" width="192" height="192" opacity=".32"/>
      <image :href="card" width="192" height="192"/>
      <polyline v-if="points.length" :points="points.map(p=>`${p.x},${p.y}`).join(' ')" fill="none" stroke-linecap="round"
        stroke-linejoin="round" :stroke="restore?'#00daa1':'#ff5140'" :stroke-width="radius*2" opacity=".6"/>
      <circle v-if="cursor" :cx="cursor.x" :cy="cursor.y" :r="radius" fill="none" stroke="white" stroke-width=".8"/>
    </svg>
    <small>在图上拖动，松手后更新 B 版。淡显原图仅供对照，不会保存。重新裁剪或关闭抠图会清除笔迹。</small>
  </details>
</template>

<style scoped>
.retouch { border:1px solid var(--el-border-color); border-radius:8px; padding:12px; }
summary { cursor:pointer; font-weight:600; color:var(--el-color-primary); }
.tools, label { display:flex; align-items:center; flex-wrap:wrap; gap:8px; }
.tools { margin:12px 0; }
button { padding:6px 10px; border:1px solid var(--el-border-color); background:white; border-radius:6px; cursor:pointer; }
button[aria-pressed=true] { color:white; background:var(--el-color-primary); }
button:disabled { cursor:default; }
svg { display:block; width:min(100%,480px); margin:8px auto; touch-action:none; user-select:none; cursor:crosshair; background:repeating-conic-gradient(#a6b2bd 0 25%,#cdd6df 0 50%) 0 0/24px 24px; }
svg * { pointer-events:none; }
</style>
