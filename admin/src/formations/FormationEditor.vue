<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import type { PositionOption } from '../types'
import type { FormationInput, FormationOption, Place } from './types'
import { scopes, stats, zones, zoneLabel } from './types'
import { getFormation, saveFormation } from './api'
import { changeZone, defaultFormation, formationShape, toFormationInput, validateFormation } from './rules'
import FormationPitch from './FormationPitch.vue'

const props = defineProps<{ modelValue: boolean; formationId: number | null; places: Place[]; positions: PositionOption[]; options: FormationOption[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; saved: [] }>()
const form = ref<FormationInput>(defaultFormation())
const selected = ref(1)
const loading = ref(false)
const loaded = ref(false)
const saving = ref(false)
const error = ref('')
const originalName = ref('')
const originalShape = ref('')
const initial = ref('')
const slot = computed(() => form.value.slots.find(s => s.slot_id === selected.value)!)
const shape = computed(() => formationShape(form.value.slots))
const name = computed(() => originalName.value && shape.value === originalShape.value ? originalName.value : `${shape.value}待分配`)
const validity = computed(() => validateFormation(form.value, props.formationId))
const targets = computed(() => props.options.filter(o => o.id !== props.formationId))
const allowed = computed(() => props.positions.filter(p => (slot.value.zone === 'goalkeeper') === (p.code === 'GK')))
const dirty = computed(() => loaded.value && JSON.stringify(form.value) !== initial.value)
let epoch = 0

watch(() => [props.modelValue, props.formationId] as const, async ([opened, id]) => {
  const current = ++epoch
  form.value = defaultFormation(); selected.value = 1; originalName.value = ''; originalShape.value = ''; error.value = ''; loaded.value = false; loading.value = false; saving.value = false
  if (!opened) return
  if (id === null) { loaded.value = true; initial.value = JSON.stringify(form.value); return }
  loading.value = true
  try {
    const result = await getFormation(id)
    if (current !== epoch) return
    form.value = toFormationInput(result); originalName.value = result.name; originalShape.value = formationShape(result.slots)
    initial.value = JSON.stringify(form.value); loaded.value = true
  } catch (failure) { if (current === epoch) error.value = failure instanceof Error ? failure.message : '加载阵型失败' }
  finally { if (current === epoch) loading.value = false }
}, { immediate: true })
onBeforeUnmount(() => { epoch++ })

async function confirmLeave(): Promise<boolean> {
  if (!props.modelValue) return true
  if (saving.value) return false
  const current = epoch
  if (dirty.value) {
    try { await ElMessageBox.confirm('存在未保存的阵型修改，确定丢弃吗？', '离开编辑', { confirmButtonText: '丢弃修改', cancelButtonText: '继续编辑', type: 'warning' }) }
    catch { return false }
  }
  if (current !== epoch || saving.value) return false
  emit('update:modelValue', false)
  return true
}
async function beforeClose(done: () => void) {
  if (await confirmLeave()) done()
}
defineExpose({ confirmLeave })
function changePlace(code: string) {
  const current = slot.value
  if (current.zone === 'goalkeeper' || !props.places.some(p => p.code === code)) return
  const other = form.value.slots.find(s => s.zone === current.zone && s.place === code)
  if (other) other.place = current.place
  current.place = code
}
async function save() {
  if (!can(props.formationId === null ? 'formations.create' : 'formations.edit')) return
  if (saving.value || !loaded.value) return
  error.value = validity.value
  if (error.value) return
  const current = epoch
  saving.value = true
  try {
    await saveFormation(props.formationId, toFormationInput(form.value))
    if (current !== epoch) return
    initial.value = JSON.stringify(form.value); emit('saved'); emit('update:modelValue', false)
  } catch (failure) { if (current === epoch) error.value = failure instanceof Error ? failure.message : '保存失败，请重试' }
  finally { if (current === epoch) saving.value = false }
}
</script>

<template>
  <el-dialog :model-value="modelValue" :title="formationId === null ? '新增阵型模板' : '编辑阵型模板'" width="1240px" class="formation-editor" :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" :before-close="beforeClose">
    <p class="dialog-intro">修改站位可能导致使用该阵型的球队需要重新布阵。已结束的比赛不受影响。</p>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-error" />
    <div v-loading="loading">
      <div class="formation-editor-header"><div><div class="formation-auto-name" data-test="formation-name">{{ name }}</div><div class="field-hint">名称按站位分区自动生成，保存时由服务端分配字母。</div></div><el-switch v-model="form.enabled" :disabled="saving || !loaded" active-text="模板启用" inactive-text="停用" /></div>
      <el-alert v-if="originalName && shape !== originalShape" title="后卫／中场／前锋人数已变化，保存后将分配新的阵型名称，原有克制引用仍绑定同一模板。" type="warning" :closable="false" class="form-error" />
      <el-form label-position="top" :disabled="saving || !loaded">
        <el-form-item label="模板说明" for="formation-description"><el-input id="formation-description" v-model="form.description" type="textarea" :rows="2" :maxlength="500" placeholder="可填写阵型特点与适合的球员组合" /></el-form-item>
        <div class="formation-layout">
          <div class="pitch-panel">
            <FormationPitch :slots="form.slots" :places="places" :selected="selected" :disabled="saving || !loaded" @select="selected = $event" />
            <div class="slot-list"><el-button v-for="s in form.slots" :key="s.slot_id" :type="s.slot_id === selected ? 'primary' : 'default'" :data-test="`select-slot-${s.slot_id}`" @click="selected = s.slot_id">{{ s.slot_id }} · {{ zoneLabel(s.zone) }}</el-button></div>
            <p :class="['formation-validity', { invalid: validity }]">{{ validity || '七人站位有效：一个门将、至少一个后卫，固定位置和允许类型符合要求。' }}</p>
          </div>
          <section class="slot-config" :key="selected"><h3>站位 {{ slot.slot_id }} · {{ zoneLabel(slot.zone) }}</h3>
            <el-form-item label="站位分区（决定阵型人数）" for="slot-zone">
              <el-select id="slot-zone" :model-value="slot.zone" :disabled="slot.zone === 'goalkeeper'" @update:model-value="changeZone(form.slots, slot, $event)">
                <el-option v-for="z in zones" :key="z.value" :label="z.label" :value="z.value" :disabled="z.value === 'goalkeeper'" />
              </el-select>
            </el-form-item>
            <el-form-item label="固定位置" for="slot-place">
              <el-select id="slot-place" :model-value="slot.place" :disabled="slot.zone === 'goalkeeper'" @update:model-value="changePlace">
                <el-option v-for="p in places" :key="p.code" :label="p.label" :value="p.code" />
              </el-select>
              <span class="field-hint">{{ slot.zone === 'goalkeeper' ? '门将固定在底部中央。' : '选择同区已占用的位置会互换站位，允许类型不变。' }}</span>
            </el-form-item>
            <el-form-item label="允许上场的球员位置" for="slot-allowed"><el-select id="slot-allowed" v-model="slot.allowed_positions" multiple :disabled="slot.zone === 'goalkeeper'" placeholder="请选择至少一种球员位置"><el-option v-for="p in allowed" :key="p.code" :label="`${p.name} ${p.code}`" :value="p.code" /></el-select></el-form-item>
            <p class="field-hint">球员的任一位置匹配即可。外场允许类型不限三个，也不强制跟随站位分区；门将仅限 GK。</p>
          </section>
        </div>
        <div class="formation-rules-header"><h3>阵型增益</h3><el-button :disabled="form.bonuses.length >= 25" data-test="add-bonus" @click="form.bonuses.push({ scope: 'all', stat: 'attack', percent: 5 })">＋ 添加增益</el-button></div>
        <p class="field-hint">增强本方指定站位分区的属性，全队与分区增益相加。</p>
        <div v-for="(b, index) in form.bonuses" :key="index" class="formation-rule" :data-bonus="index">
          <div><label :for="`bonus-scope-${index}`">作用范围</label><el-select :id="`bonus-scope-${index}`" v-model="b.scope"><el-option v-for="s in scopes" :key="s.value" :label="s.label" :value="s.value" /></el-select></div>
          <div><label :for="`bonus-stat-${index}`">增益属性</label><el-select :id="`bonus-stat-${index}`" v-model="b.stat"><el-option v-for="s in stats" :key="s.value" :label="s.label" :value="s.value" /></el-select></div>
          <div><label :for="`bonus-percent-${index}`">提高百分比</label><el-input-number :id="`bonus-percent-${index}`" v-model="b.percent" :min="1" :max="100" :precision="0" :controls="false" /></div>
          <el-button text type="danger" :aria-label="`移除增益 ${index + 1}`" @click="form.bonuses.splice(index, 1)">移除</el-button>
        </div>
        <div v-if="!form.bonuses.length" class="rule-empty">暂未设置阵型增益，可按需添加。</div>
        <div class="formation-rules-header"><h3>阵型克制</h3><el-button :disabled="form.counters.length >= 100 || !targets.length" data-test="add-counter" @click="form.counters.push({ target_formation_id: targets[0].id, scope: 'all', stat: 'attack', percent: 5 })">＋ 添加克制</el-button></div>
        <p class="field-hint">面对指定模板时，降低对方的参战属性。单向生效，不更改球员原始资料。</p>
        <div v-for="(c, index) in form.counters" :key="index" class="formation-rule counter" :data-counter="index">
          <div><label :for="`counter-target-${index}`">被克制阵型</label><el-select :id="`counter-target-${index}`" v-model="c.target_formation_id"><el-option v-for="o in targets" :key="o.id" :label="`${o.name}${o.enabled ? '' : '（停用）'}`" :value="o.id" /></el-select></div>
          <div><label :for="`counter-scope-${index}`">对方范围</label><el-select :id="`counter-scope-${index}`" v-model="c.scope"><el-option v-for="s in scopes" :key="s.value" :label="s.label" :value="s.value" /></el-select></div>
          <div><label :for="`counter-stat-${index}`">削减属性</label><el-select :id="`counter-stat-${index}`" v-model="c.stat"><el-option v-for="s in stats" :key="s.value" :label="s.label" :value="s.value" /></el-select></div>
          <div><label :for="`counter-percent-${index}`">降低百分比</label><el-input-number :id="`counter-percent-${index}`" v-model="c.percent" :min="1" :max="100" :precision="0" :controls="false" /></div>
          <el-button text type="danger" :aria-label="`移除克制 ${index + 1}`" @click="form.counters.splice(index, 1)">移除</el-button>
        </div>
        <div v-if="!form.counters.length" class="rule-empty">{{ targets.length ? '暂未设置克制规则。' : '请先保存其他模板，再添加克制目标。' }}</div>
      </el-form>
    </div>
    <template #footer><el-button :disabled="saving" @click="confirmLeave">取消</el-button><el-button type="primary" :loading="saving" :disabled="!loaded || loading || positions.length === 0" data-test="save-formation" @click="save">保存模板</el-button></template>
  </el-dialog>
</template>
