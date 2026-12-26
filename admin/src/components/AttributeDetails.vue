<script setup lang="ts">
import { computed } from 'vue'
import { groups, summary, validAttributes, type Attributes } from '../attributes'
import { stats } from '../formations/types'
const props = defineProps<{ title: string; values?: Attributes; totals?: number[]; before?: Attributes }>()
const details = computed(() => {
  const a = props.values
  if (!validAttributes(a, Number.MAX_SAFE_INTEGER)) return
  if (props.totals?.some(Boolean) && !Object.values(a).some(Boolean)) return
  return a
})
const totals = computed(() => props.totals?.length === 5 ? props.totals : details.value && summary(details.value))
</script>
<template>
  <details v-if="totals">
    <summary>{{ title }}</summary>
    <div v-for="(group,i) in groups" :key="i">
      <strong>{{ stats[i].label }} {{ totals[i] }}</strong>
      <template v-if="details"><span v-for="[key,label] in group" :key="key">{{ label }} {{ before ? `${before[key]} → ` : '' }}{{ details[key] }}</span></template>
    </div>
  </details>
</template>
<style scoped>
summary { cursor:pointer; color:var(--el-color-primary) }
strong, span { display:inline-block; margin-right:12px; font-size:14px; line-height:1.8 }
</style>
