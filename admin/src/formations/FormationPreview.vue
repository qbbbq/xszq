<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { previewFormations } from './api'
import { uniform, validAttributes } from '../attributes'
import AttributeInputs from '../components/AttributeInputs.vue'
import AttributeDetails from '../components/AttributeDetails.vue'
import type { FormationOption, FormationPreviewResult } from './types'
import { scopeLabel, statLabel, stats, zoneLabel } from './types'
const props = defineProps<{ modelValue: boolean; options: FormationOption[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()
const left = ref<number>()
const right = ref<number>()
const base = ref(uniform(100))
const result = ref<FormationPreviewResult | null>(null)
const loading = ref(false)
const error = ref('')
let epoch = 0
watch(() => props.modelValue, opened => {
  epoch++; result.value = null; loading.value = false; error.value = ''
  if (opened) { left.value = props.options[0]?.id; right.value = props.options[1]?.id ?? props.options[0]?.id; base.value = uniform(100) }
}, { immediate: true })
watch([left, right, () => JSON.stringify(base.value)], () => { epoch++; result.value = null; loading.value = false; error.value = '' })
onBeforeUnmount(() => { epoch++ })
async function run() {
  if (!left.value || !right.value || !validAttributes(base.value)) { error.value = '请选择两个模板，示例十五项须为 0～9999 的整数'; return }
  const current = ++epoch; loading.value = true; error.value = ''; result.value = null
  try { const r = await previewFormations(left.value, right.value, { ...base.value }); if (current === epoch) result.value = r }
  catch (failure) { if (current === epoch) error.value = failure instanceof Error ? failure.message : '预览失败' }
  finally { if (current === epoch) loading.value = false }
}
</script>

<template>
  <el-dialog :model-value="modelValue" title="双阵型属性对照" width="1240px" class="formation-editor" :close-on-click-modal="false" @update:model-value="emit('update:modelValue', false)">
    <el-alert title="仅使用示例属性，不读取真实球队，也不写入战报。停用模板也可在此模拟。" type="info" :closable="false" show-icon class="form-error" />
    <el-form label-position="top">
      <div class="formation-preview-pickers"><el-form-item label="左方模板" for="preview-left"><el-select id="preview-left" v-model="left"><el-option v-for="o in options" :key="o.id" :label="`${o.name}${o.enabled ? '' : '（停用）'}`" :value="o.id" /></el-select></el-form-item><el-form-item label="右方模板" for="preview-right"><el-select id="preview-right" v-model="right"><el-option v-for="o in options" :key="o.id" :label="`${o.name}${o.enabled ? '' : '（停用）'}`" :value="o.id" /></el-select></el-form-item></div>
      <AttributeInputs v-model="base" prefix="preview" />
    </el-form>
    <p class="preview-formula">计算：基础值 ×（1 ＋ 本方适用增益）×（1 − 对方适用削减），最后向下取整一次。削减最高 100%。示例：100 × 120% × 90% = 108。</p>
    <el-alert v-if="error" :title="error" type="error" :closable="false" class="form-error" />
    <el-button type="primary" :loading="loading" :disabled="!left || !right" data-test="run-preview" @click="run">计算对照</el-button>
    <div v-if="result" data-test="preview-results">
      <section v-for="(side, i) in [result.left, result.right]" :key="i" class="preview-side">
        <h3>{{ i === 0 ? '左方' : '右方' }} · {{ side.formation.name }} <el-tag :type="side.formation.enabled ? 'success' : 'info'">{{ side.formation.enabled ? '启用' : '停用预览' }}</el-tag></h3>
        <p class="field-hint">受到的克制：{{ side.matched_rules.length ? side.matched_rules.map(r => `${scopeLabel(r.scope)}${statLabel(r.stat)} −${r.percent}%`).join('；') : '未命中' }}</p>
        <el-table :data="side.slots" row-key="slot_id">
          <el-table-column label="站位" min-width="250"><template #default="{ row }">{{ row.slot_id }} · {{ row.label }}<div class="field-hint">{{ zoneLabel(row.zone) }}</div>
            <AttributeDetails v-if="row.final_attributes" title="子项加成前 → 后" :before="row.base_attributes" :values="row.final_attributes" :totals="row.final_stats" />
          </template></el-table-column>
          <el-table-column v-for="(s, index) in stats" :key="s.value" :label="s.label" min-width="150"><template #default="{ row }"><strong class="preview-stat">{{ row.final_stats[index] }}<small>{{ row.base_stats[index] }} · +{{ row.bonus_percent[index] }}% · −{{ row.reduction_percent[index] }}%</small></strong></template></el-table-column>
        </el-table>
      </section>
    </div>
    <template #footer><el-button @click="emit('update:modelValue', false)">关闭对照</el-button></template>
  </el-dialog>
</template>
