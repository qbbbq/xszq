<script setup lang="ts">
import { computed } from 'vue'
import { zoneLabel, type Place, type Slot } from './types'

const props = defineProps<{ slots: Slot[]; places: Place[]; selected: number; disabled?: boolean }>()
const emit = defineEmits<{ select: [id: number] }>()
const rows = computed(() => {
  const groups = new Map<number, { slot: Slot; place: Place }[]>()
  for (const slot of props.slots) {
    const place = props.places.find(p => p.code === slot.place)
    if (!place) continue
    const key = slot.zone === 'goalkeeper' ? 10 : ['front', 'midfield', 'back'].indexOf(slot.zone) * 3 + place.row + 1
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push({ slot, place })
  }
  return [...groups].sort(([a], [b]) => a - b).map(([key, cards]) => ({
    key, cards: cards.sort((a, b) => a.place.column - b.place.column),
  }))
})
</script>

<template>
  <div class="formation-pitch-wrap">
    <div class="pitch-caption">↑ 进攻方向</div>
    <div class="formation-pitch" role="group" aria-label="阵型站位球场">
      <div v-for="row in rows" :key="row.key" class="pitch-row" :style="{ gridRow: row.key }">
        <button v-for="{ slot, place } in row.cards" :key="slot.slot_id" type="button" class="pitch-slot"
          :style="{ gridColumn: place.column + 1 }" :data-slot="slot.slot_id" :disabled="disabled"
          :aria-pressed="selected === slot.slot_id" :title="slot.allowed_positions.join(' / ')"
          @click="emit('select', slot.slot_id)">
          <slot name="card" :slot="slot">
          <strong>{{ slot.slot_id }} · {{ zoneLabel(slot.zone) }}</strong>
          <span v-if="slot.zone !== 'goalkeeper'">{{ place.label }}</span>
          <span>{{ slot.allowed_positions.slice(0, 2).join('/') || '未选择' }}{{ slot.allowed_positions.length > 2 ? ` +${slot.allowed_positions.length - 2}` : '' }}</span>
          </slot>
        </button>
      </div>
    </div>
  </div>
</template>
