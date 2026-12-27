<script setup lang="ts">
import { can } from '../access'
import { ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { request } from '../api'
import { gears } from '../exchange'
import { matchesStats, validAttributes, type Attributes } from '../attributes'
import AttributeInputs from './AttributeInputs.vue'

const kind = ref<keyof typeof gears>('boots')
const draft = ref<Attributes>()
const busy = ref(false)
const error = ref('')
async function load() {
  busy.value = true
  draft.value = undefined
  error.value = ''
  try {
    const row = await request<{ base_attributes: Attributes; bonus?: number[] }>(`/equipment/${kind.value}`)
    if (!validAttributes(row.base_attributes) || (row.bonus && !matchesStats(row.base_attributes, row.bonus))) throw new Error('装备属性不完整或不一致，请重新加载')
    draft.value = { ...row.base_attributes }
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
watch(kind, load, { immediate: true })
async function save() {
  if (!can('items.edit')) return
  if (busy.value || !validAttributes(draft.value)) return
  busy.value = true
  error.value = ''
  try {
    await ElMessageBox.confirm(`更新全服${gears[kind.value]}的 +0 加成？将影响已有装备和当前商城报价。`, '确认保存', { type: 'warning' })
    if (!can('items.edit')) return
    await request(`/equipment/${kind.value}`, 'PUT', { base_attributes: { ...draft.value } })
    ElMessage.success('装备属性已保存')
  } catch (e) { if (e instanceof Error) error.value = e.message }
  finally { busy.value = false }
}
</script>
<template>
  <el-form label-position="top" :disabled="busy" @submit.prevent>
    <el-radio-group v-model="kind" aria-label="装备类型">
      <el-radio-button v-for="(name,key) in gears" :key="key" :value="key">{{ name }}</el-radio-button>
    </el-radio-group>
    <p class="field-hint">全服 +0 基础加成，每项 0～9999 整数。切换类型会丢弃未保存修改。</p>
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <AttributeInputs v-if="draft" :inert="!can('items.edit')" :key="kind" v-model="draft" prefix="gear" />
    <el-button @click="load">重新加载</el-button>
    <el-button type="primary" v-if="can('items.edit')" data-test="save-gear" :disabled="!validAttributes(draft)" @click="save">保存装备属性</el-button>
  </el-form>
</template>
