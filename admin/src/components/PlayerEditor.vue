<script setup lang="ts">
import { can } from '../access'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { createPlayer, getPlayer, updatePlayer } from '../api'
import type { PlayerCreate, PlayerRecord, PositionOption } from '../types'
import { playerTypeByQuality, qualities } from '../types'
import { estimatePlayer, recommendQuality } from '../playerEstimate'
import { matchesStats, sourceLabel } from '../attributes'
import AttributeInputs from './AttributeInputs.vue'
import PortraitPicker from './PortraitPicker.vue'
import NationFace from './NationFace.vue'
import type { PortraitPair } from '../types'
import { emptyPlayerForm, groupPositions, positionAbbreviation, toCreatePayload, toUpdatePayload, validatePlayer } from '../validation'

const props = defineProps<{ modelValue: boolean; playerId: number | null; positions: PositionOption[]; countries?: string[]; clubs?: string[]; nextId?: number }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; saved: [] }>()
const form = ref<PlayerCreate>(emptyPlayerForm())
const original = ref<PlayerRecord | null>(null)
const pickingPortrait = ref(false)
const pendingPair = ref<PortraitPair>()
const portraitPair = computed(() => form.value.portrait_change ? pendingPair.value : original.value?.portrait_pair)
const syncedPortrait = computed(() => !!form.value.portrait_change || /^sync_[0-9a-f]{64}\.png$/.test(original.value?.portrait_file ?? ''))
function portraitChange(previous: PlayerRecord | null, pair?: PortraitPair) {
  return { pair_id: pair?.id ?? '', previous: previous?.portrait_file ?? '', previous_pair_id: previous?.portrait_pair?.id ?? '', previous_default: previous?.portrait_default }
}
function choosePortrait(file: string, pair?: PortraitPair) {
  if (!pickingPortrait.value || !/^sync_[0-9a-f]{64}\.png$/.test(file) || (pair && file !== pair.original && file !== pair.card)) return
  const previous = original.value
  pendingPair.value = pair
  form.value.portrait_file = file
  form.value.portrait_default = false
  form.value.portrait_change = portraitChange(previous, pair)
  pickingPortrait.value = false
}
function resetPortrait() {
  pendingPair.value = undefined
  form.value.portrait_file = original.value?.portrait_file ?? ''
  form.value.portrait_default = original.value?.portrait_default ?? true
  delete form.value.portrait_change
}
import PlayerSkillPicker from './PlayerSkillPicker.vue'
import type {SkillChoice} from '../types'
const picker=ref<InstanceType<typeof PlayerSkillPicker>>()
function pickedSkill(value?:SkillChoice,level?:number,description?:string){
  delete form.value.skill_choice
  if(value)form.value.skill_choice=value
  if(!value&&level===undefined&&original.value?.skill&&form.value.skill.trim()===original.value.skill){
    form.value.skill_level=original.value.skill_level;form.value.skill_description=original.value.skill_description;return
  }
  if(level)form.value.skill_level=level
  else if(!form.value.skill.trim())form.value.skill_level=null
  else if(form.value.skill_level==null)form.value.skill_level=1
  if(description!==undefined)form.value.skill_description=description
}
const skillLocked = computed(() => original.value?.skill_status === 'implemented')
const hasSkill = computed(() => !!form.value.skill.trim())
const lockedHint = '技能已绑定实战规则。请在「技能管理」按版本调整，内置技能的强化门槛固定。'
watch(hasSkill, present => { if (!present) form.value.skill_level = null })
const loading = ref(false)
const saving = ref(false)
const loaded = ref(false)
const error = ref('')
const editing = computed(() => props.playerId !== null)
const groups = computed(() => groupPositions(props.positions))
let epoch = 0
const alternate = ref(false)
watch(alternate, reuse => {
  if (!editing.value) form.value.player_id = reuse ? 0 : form.value.id
})
let manualCode = false
let manualQuality = false
const playerType = computed(() => playerTypeByQuality[form.value.quality])
const suggested = computed(() => playerType.value === 'custom' ? 0 : recommendQuality(form.value.rating, playerType.value === 'retired'))
const suggestedLabel = computed(() => qualities.find(q => q.value === suggested.value)?.label)
const canEstimate = computed(() => form.value.positions.length > 0 && Number.isInteger(form.value.rating) && form.value.rating >= 1 && form.value.rating <= 99)
watch(() => form.value.id, id => {
  if (!editing.value && !alternate.value) form.value.player_id = id
  if (form.value.portrait_change && !editing.value) resetPortrait()
  if (!editing.value && !manualCode) form.value.code = id ? `player-${id}` : ''
})
watch(suggested, value => {
  if (value && !editing.value && !manualQuality) form.value.quality = value
})
function useRecommendation() {
  manualQuality = false
  if (suggested.value) form.value.quality = suggested.value
}
function estimate() {
  if (canEstimate.value) form.value.base_attributes = estimatePlayer(form.value.positions, form.value.rating)
}

watch(() => [props.modelValue, props.playerId] as const, async ([opened, id]) => {
  const current = ++epoch
  pickingPortrait.value = false
  pendingPair.value = undefined
  original.value = null
  form.value = emptyPlayerForm(); error.value = ''; loaded.value = false; saving.value = false; loading.value = false
  if (!opened) return
  if (id === null) {
    alternate.value = false
    manualCode = manualQuality = false
    form.value.id = props.nextId ?? 0
    form.value.player_id = form.value.id
    loaded.value = true
    return
  }
  loading.value = true
  try {
    const record = await getPlayer(id)
    if (current !== epoch) return
    if (record.id !== id || !matchesStats(record.base_attributes, record.base_stats)) throw new Error('版本或基础属性不完整、与五维不一致，请刷新核对后再编辑')
    original.value = record
    form.value = toCreatePayload(record)
    loaded.value = true
  } catch (failure) { if (current === epoch) error.value = failure instanceof Error ? failure.message : '详情加载失败' }
  finally { if (current === epoch) loading.value = false }
}, { immediate: true })
onBeforeUnmount(() => { epoch++ })

function close() { if (!saving.value) emit('update:modelValue', false) }
async function save() {
  if (!can(props.playerId === null ? 'players.create' : 'players.edit')) return
  if (!can('players.portrait')) resetPortrait()
  if (saving.value || pickingPortrait.value || !loaded.value || !props.modelValue) return
  const record = original.value
  if (!form.value.portrait_change && /^sync_/i.test(form.value.portrait_file) && form.value.portrait_file !== record?.portrait_file) {
    error.value = '请通过头像选择器上传同步头像，不要直接输入同步文件名'
    return
  }
  if (record && skillLocked.value && (form.value.skill.trim() !== record.skill || form.value.skill_level !== record.skill_level)) {
    error.value = lockedHint
    return
  }
  if (!editing.value && !alternate.value) form.value.player_id = form.value.id
  error.value = validatePlayer(form.value, props.positions, !editing.value)
  if (error.value) return
  const current = epoch
  const id = props.playerId
  const selection=picker.value?.selection()
  saving.value = true
  try {
    const choice=await selection
    // Do not reuse a selection from an editor that was closed while fetching options.
    if(current!==epoch)return
    if(choice)form.value.skill_choice=choice
    else delete form.value.skill_choice
    if (id === null) await createPlayer(form.value)
    else {
      const payload = toUpdatePayload(form.value)
      if (can('players.portrait') && !syncedPortrait.value) payload.portrait_change = portraitChange(record)
      await updatePlayer(id, payload)
    }
    if (current !== epoch) return
    emit('saved'); emit('update:modelValue', false)
  } catch (failure) {
    if (current !== epoch) return
    error.value = failure instanceof Error ? failure.message : '保存失败，请重试'
    if (record && (failure as {status?:number}).status === 409) {
      try {
        const fresh = await getPlayer(record.id)
        if (current !== epoch || fresh.id !== record.id) return
        if (fresh.portrait_file === record.portrait_file && fresh.portrait_default === record.portrait_default && fresh.portrait_pair?.id === record.portrait_pair?.id) return
        original.value = {...record, portrait_file:fresh.portrait_file, portrait_default:fresh.portrait_default, portrait_pair:fresh.portrait_pair}
        if (form.value.portrait_change) {
          form.value.portrait_change = portraitChange(fresh, pendingPair.value)
          error.value = '头像已变化。再次保存将替换最新头像，撤销选择可使用最新头像。'
        } else {
          resetPortrait()
          error.value = '头像已变化，已载入最新头像。请核对后重新保存。'
        }
      } catch { if (current === epoch) error.value = '读取最新资料失败，请重试保存' }
    }
  }
  finally { if (current === epoch) saving.value = false }
}
</script>

<template>
  <el-dialog :model-value="modelValue" :title="editing ? '编辑球员资料' : '新增球员'" width="780px" class="player-dialog" :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @update:model-value="close">
    <p class="dialog-intro">{{ editing ? '修改版本基础资料，保存后于游戏下次同步时生效。' : '创建一个新的球员版本，不会向玩家账号自动发放球员或卡片。' }}</p>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-error" />
    <div v-loading="loading">
      <el-form label-position="top" :disabled="saving || loading || !loaded" @submit.prevent="save">
        <h3 class="form-section-title">基本信息</h3>
        <p v-if="original?.source_id" class="field-hint">源 ID（只读）：{{ original.source_id }}</p>
        <div class="form-grid form-grid-three">
          <el-form-item label="版本编号" for="player-id" required><el-input-number id="player-id" v-model="form.id" :disabled="editing" :min="1" :max="Number.MAX_SAFE_INTEGER" :precision="0" :controls="false" data-test="version-id" /></el-form-item>
          <el-form-item label="球员编号" for="player-player-id" required>
            <el-input v-if="!editing && alternate" id="player-player-id" v-model.number="form.player_id" type="number" min="1" placeholder="同一球员的已有编号" />
            <el-input v-else id="player-player-id" :model-value="String(form.player_id || '')" readonly :disabled="editing" />
            <el-checkbox v-if="!editing" v-model="alternate" data-test="alternate">同一球员的其他版本</el-checkbox>
            <small v-if="!editing">{{ alternate ? '仅限同一人，多个版本不能同时首发' : '新球员自动使用版本编号，无需填写' }}</small>
          </el-form-item>
          <el-form-item label="版本代码" for="player-code" required><el-input id="player-code" v-model="form.code" :disabled="editing" :maxlength="32" placeholder="例如 player-9100" @input="manualCode = true" /></el-form-item>
        </div>
        <div class="form-grid">
          <el-form-item label="球员姓名" for="player-name" required><el-input id="player-name" v-model="form.name" :maxlength="64" placeholder="请输入姓名" data-test="name" /></el-form-item>
          <el-form-item label="品质" for="player-quality" required><el-select id="player-quality" v-model="form.quality" data-test="quality" @update:model-value="manualQuality = true"><el-option v-for="q in qualities" :key="q.value" :label="q.label" :value="q.value" /></el-select></el-form-item>
          <el-form-item label="国籍" for="player-country" required><el-select id="player-country" v-model="form.country" data-test="country" filterable allow-create default-first-option clearable :value-on-clear="''" placeholder="搜索或输入新国籍后回车"><el-option v-for="country in countries" :key="country" :value="country" /></el-select></el-form-item>
          <el-form-item label="俱乐部" for="player-club">
            <el-select id="player-club" v-model="form.club" data-test="club" filterable allow-create default-first-option clearable :value-on-clear="''" placeholder="选填，搜索或输入新俱乐部后回车">
              <el-option v-for="club in clubs" :key="club" :value="club" />
            </el-select>
          </el-form-item>
          <el-form-item label="评分" for="player-rating" required><el-input-number id="player-rating" v-model="form.rating" :min="1" :max="999" :precision="0" controls-position="right" /></el-form-item>
          <el-form-item label="球员等级" for="player-level"><el-input-number id="player-level" v-model="form.level" placeholder="未提供" :min="1" :max="999" :precision="0" controls-position="right" /></el-form-item>
        </div>
        <p class="field-hint">
          <template v-if="playerType === 'custom'">定制卡不自动推荐品质。</template>
          <template v-else-if="suggested">{{ playerType === 'retired' ? '退役' : '现役' }}推荐：{{ suggestedLabel }}{{ form.rating === 80 ? '（80 分也可手选优秀）' : '' }}
            <el-button v-if="suggested !== form.quality" link type="primary" data-test="adopt-quality" @click="useRecommendation">采用推荐</el-button>
          </template>
          <template v-else>{{ playerType === 'retired' ? '元老推荐评分为 85～99' : '现役推荐评分为 1～99' }}，当前评分无推荐。</template>
        </p>
        <h3 class="form-section-title">个人资料</h3>
        <div class="form-grid">
          <el-form-item label="生日" for="player-birthday">
            <el-input id="player-birthday" v-model="form.birthday" placeholder="未提供可留空" />
          </el-form-item>
          <el-form-item label="生日备注" for="player-birthday-note">
            <el-input id="player-birthday-note" v-model="form.birthday_note" placeholder="例如：仅提供出生年份" />
          </el-form-item>
          <el-form-item label="头像文件名" for="player-portrait-file">
            <el-input id="player-portrait-file" v-model="form.portrait_file" :readonly="syncedPortrait || !can('players.portrait')" placeholder="旧版内置头像文件名（可留空）" />
          </el-form-item>
          <el-form-item label="头像标记" for="player-portrait-default">
            <span v-if="syncedPortrait">{{ portraitPair ? (form.portrait_file === portraitPair.card ? 'B 球星卡绘版' : 'A 原片') : '已同步' }}{{ form.portrait_change ? ' · 待保存资料' : '' }}</span>
            <el-checkbox v-else :disabled="!can('players.portrait')" id="player-portrait-default" v-model="form.portrait_default">标记为默认头像</el-checkbox>
          </el-form-item>
        </div>
        <el-form-item>
          <el-space wrap>
            <NationFace :player="form" thumbnail />
            <template v-if="original && form.portrait_change">当前头像：<NationFace :player="original" thumbnail /></template>
            <el-button v-if="can('players.portrait')" data-test="pick-portrait" :disabled="!Number.isSafeInteger(form.id) || form.id < 1" @click="pickingPortrait = true">{{ portraitPair ? '切换或更换头像' : '上传 / 制作头像' }}</el-button>
            <el-button v-if="form.portrait_change && can('players.portrait')" link @click="resetPortrait">撤销选择</el-button>
            <span v-if="can('players.portrait')" class="field-hint">{{ !form.id ? '请先填写版本编号' : '保存资料后，所选头像随游戏同步生效。' }}</span>
          </el-space>
        </el-form-item>
        <el-form-item label="球员简介" for="player-bio">
          <el-input id="player-bio" v-model="form.bio" type="textarea" :rows="3" />
        </el-form-item>
        <h3 class="form-section-title">场上位置 <span>最多选择 3 个</span></h3>
        <div class="form-grid">
          <el-form-item label="球员位置" for="player-positions" required>
            <el-select id="player-positions" v-model="form.positions" multiple :multiple-limit="3" placeholder="请选择 1～3 个位置" data-test="positions">
              <el-option-group v-for="group in groups" :key="group.name" :label="group.name"><el-option v-for="item in group.items" :key="item.code" :label="`${item.name} ${item.code}`" :value="item.code" /></el-option-group>
            </el-select>
          </el-form-item>
          <el-form-item label="位置英文缩写 · 自动生成" for="player-abbreviation"><el-input id="player-abbreviation" :model-value="positionAbbreviation(form.positions)" readonly placeholder="随所选位置生成" data-test="position-abbreviation" /></el-form-item>
        </div>
        <p class="field-hint">按选择顺序展示。详细位置用于资料和筛选，不改变已有比赛分组。</p>
        <h3 class="form-section-title">基础属性 <span>{{ original ? sourceLabel(original.attribute_source) : '新增' }} · 不含装备和强化加成</span></h3>
        <p class="field-hint">每项填写 0～9999 的整数，五维按组内平均值四舍五入，只读，不改变评分。</p>
        <el-button type="primary" plain :disabled="!canEstimate" data-test="estimate-player" @click="estimate">按位置和评分推算</el-button>
        <p class="field-hint">选择位置并填写 1～99 分后可推算。将替换表单中的十五项属性，核对后保存才生效。</p>
        <AttributeInputs v-if="loaded" v-model="form.base_attributes" prefix="player" />
        <h3 class="form-section-title">技能资料</h3>
        <div class="form-grid">
          <el-form-item label="技能名称" for="player-skill"><PlayerSkillPicker v-if="loaded" ref="picker" v-model="form.skill" :original="original?.skill??''" :disabled="skillLocked||saving" :player-id="form.id" @choice="pickedSkill"/></el-form-item>
          <el-form-item label="技能激活强化等级" for="player-skill-level" :required="hasSkill"><el-input-number id="player-skill-level" v-model="form.skill_level" :disabled="skillLocked || !hasSkill" :placeholder="hasSkill ? '请输入 1～9' : '无门槛'" :min="1" :max="9" :precision="0" controls-position="right" /></el-form-item>
        </div>
        <p class="field-hint">{{ skillLocked ? lockedHint : hasSkill ? '保存后可在「技能管理」按版本配置、试用并启用实战。此处更换技能或门槛会清除原配置。' : '无技能时不设置强化门槛。' }}</p>
        <el-form-item label="技能描述" for="player-skill-description">
          <el-input id="player-skill-description" v-model="form.skill_description" type="textarea" :rows="3" placeholder="仅用于展示，不改变技能执行规则" />
        </el-form-item>
      </el-form>
    </div>
    <template #footer><el-button :disabled="saving" @click="close">取消</el-button><el-button type="primary" :loading="saving" :disabled="loading || !loaded || positions.length === 0" data-test="save-player" @click="save">保存资料</el-button></template>
  </el-dialog>
  <PortraitPicker v-if="pickingPortrait && can('players.portrait')" :version-id="form.id" :name="form.name" :country="form.country"
    :file="form.portrait_file" :pair="portraitPair" :rating="form.rating" :position="form.positions[0]" :quality="form.quality"
    @saved="choosePortrait" @close="pickingPortrait = false" />
</template>
