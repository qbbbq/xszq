<script setup lang="ts">
import { computed } from 'vue'
import type { PlayerRecord } from '../types'
const props = defineProps<{player: Pick<PlayerRecord, 'portrait_file'> & Partial<Pick<PlayerRecord, 'positions' | 'portrait_default'>>; position?:string; thumbnail?:boolean}>()
const files = import.meta.glob<string>('../../../client/assets/portraits/*.png', { eager:true, import:'default', query:'?url&no-inline' })
const portrait = computed(() => !props.player.portrait_default && props.player.portrait_file !== 'face_default.png'
  ? /^sync_[a-f0-9]{64}\.png$/.test(props.player.portrait_file)
    ? `/admin/media/portraits/${props.player.portrait_file}`
    : files[`../../../client/assets/portraits/${props.player.portrait_file}`] : '')
const fallback = files['../../../client/assets/portraits/face_default.png']
function useDefault(event:Event){
  const img=event.target as HTMLImageElement
  if(img.getAttribute('src')!==fallback) img.src=fallback
}
</script>
<template>
  <span class="face" :class="{thumbnail}" aria-hidden="true">
    <img v-if="thumbnail" :key="portrait" :src="portrait || fallback" alt="" draggable="false" @error="useDefault">
    <img v-else-if="portrait" :src="portrait" alt="" draggable="false" @error="useDefault">
    <span v-else class="shirt" :class="{keeper:player.positions?.includes('GK')}">{{ position || player.positions?.[0] }}</span>
  </span>
</template>
<style scoped>
.face{width:44px;height:40px;display:block;pointer-events:none;container-type:inline-size}
.face img{width:100%;height:100%;object-fit:contain}
.face.thumbnail{width:36px;height:36px;flex:none;border-radius:7px;background:#eff4f1;overflow:hidden}
.shirt{width:100%;height:100%;display:grid;place-items:center;clip-path:polygon(31% 0,42% 9%,58% 9%,69% 0,84% 7%,100% 27%,88% 43%,82% 39%,82% 100%,18% 100%,18% 39%,12% 43%,0 27%,16% 7%);font:bold clamp(10px,24cqw,16px) Arial;color:#134a38;background:repeating-linear-gradient(90deg,#fff 0 7px,#dbf3e9 7px 14px)}
.keeper{color:#583700;background:#ffda78}
</style>
