<script setup lang="ts">
import { computed } from 'vue'
import { groups, summary, type Attributes } from '../attributes'
import { stats } from '../formations/types'
defineProps<{ prefix: string }>()
const values = defineModel<Attributes>({ required: true })
const totals = computed(() => summary(values.value))
</script>

<template>
  <div class="stats-grid">
    <div v-for="(group,i) in groups" :key="i">
      <strong>{{ stats[i].label }} <output>{{ group.every(([k]) => Number.isInteger(values[k])) ? totals[i] : '待填写' }}</output></strong>
      <el-form-item v-for="[key,label] in group" :key="key" :label="label" :for="`${prefix}-${key}`" required>
        <el-input-number :id="`${prefix}-${key}`" v-model="values[key]" :controls="false" />
      </el-form-item>
    </div>
  </div>
</template>

<style scoped>
strong { display:block; margin:10px 0; color:var(--el-color-primary) }
.stats-grid > div { min-width:0 }
@media(max-width:540px) { .stats-grid { grid-template-columns:repeat(2,minmax(0,1fr)) } }
</style>
