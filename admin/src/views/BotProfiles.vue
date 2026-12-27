<script setup lang="ts">
import { can } from '../access'
import { computed, onMounted, ref } from 'vue'
import { request } from '../api'
import { botAvatar } from '../botAvatar'

interface Profile { id: number; manager: string; club: string; avatar_seed: number }
interface Change { before: Profile; after: Profile }
const props = defineProps<{ ids: number[]; batch: boolean }>()
const emit = defineEmits<{ close: []; saved: [updated: number] }>()
const items = ref<Change[]>([])
const draft = computed(() => props.batch ? undefined : items.value[0]?.after)
const candidate = ref(0)
const changed = computed(() => items.value.every(({ before, after }) =>
  before.manager !== after.manager || before.club !== after.club || before.avatar_seed !== after.avatar_seed))
const loading = ref(false), saving = ref(false), error = ref('')
const valid = computed(() => items.value.length > 0 && items.value.every(({ after }) =>
  [after.manager, after.club].every(s => s.trim() && [...s].length <= 64 && !/\p{Cc}/u.test(s)) &&
  Number.isInteger(after.avatar_seed) && after.avatar_seed >= 1 && after.avatar_seed <= 2147483647))

async function preview() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  items.value = []
  try {
    const { items: changes } = await request<{ items: Change[] }>('/teams/profiles/preview', 'POST', { ids: props.ids })
    const remaining = new Set(props.ids)
    if (changes.length !== props.ids.length || changes.some(({ before, after }) => before.id !== after.id || !remaining.delete(before.id))) {
      throw new Error('预览与所选玩家不一致，请刷新资料')
    }
    if (!props.batch) {
      const first = changes[0]!
      candidate.value = first.after.avatar_seed
      items.value = [{ before: first.before, after: { ...first.before } }]
    } else items.value = changes
  } catch (e) { error.value = (e as Error).message }
  finally { loading.value = false }
}
async function save() {
  if (!can('teams.edit')) return
  if (!valid.value || !changed.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    const result = await request<{ updated: number }>('/teams/profiles', 'PUT', { items: items.value })
    emit('saved', result.updated)
  } catch (e) { error.value = (e as Error).message }
  finally { saving.value = false }
}
onMounted(preview)
</script>

<template>
  <el-dialog :model-value="true" :title="batch ? `重新生成资料预览（${ids.length} 名）` : `${can('teams.edit') ? '编辑' : '查看'}电脑玩家资料 #${ids[0]}`"
    :width="batch ? 'min(760px, 94vw)' : 'min(440px, 94vw)'" :close-on-click-modal="false"
    :show-close="!saving" :close-on-press-escape="!saving" @close="emit('close')">
    <p v-if="loading" role="status">正在获取资料…</p>
    <div v-else-if="draft" class="editor">
      <div class="identity">
        <img :src="botAvatar(draft.avatar_seed)" alt="经理人头像" />
        <el-button v-if="can('teams.edit')" :disabled="saving" @click="draft.avatar_seed = draft.avatar_seed === candidate ? items[0]!.before.avatar_seed : candidate">
          {{ draft.avatar_seed === candidate ? '恢复原头像' : '更换头像' }}
        </el-button>
      </div>
      <label>经理人昵称<input v-model.trim="draft.manager" name="manager" :disabled="saving || !can('teams.edit')" /></label>
      <label>球队名称<input v-model.trim="draft.club" name="club" :disabled="saving || !can('teams.edit')" /></label>
      <span v-if="!valid">请填写 1 至 64 个字符的昵称和球队名，并选择有效头像。</span>
    </div>
    <template v-else-if="items.length">
      <p>确认后将替换经理人昵称、球队名和头像，保留原阵容和分数。</p>
      <div class="comparison">
        <article v-for="{ before, after } in items" :key="before.id">
          <strong>#{{ before.id }}</strong>
          <div v-for="(profile, index) in [before, after]" :key="index" class="identity">
            <img :src="botAvatar(profile.avatar_seed)" :alt="index ? '新头像' : '原头像'" />
            <div>{{ index ? '新资料' : '原资料' }} · {{ profile.manager }}<br />{{ profile.club }}</div>
          </div>
        </article>
      </div>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <template #footer>
      <div class="buttons">
        <el-button :disabled="saving" @click="emit('close')">取消</el-button>
        <el-button v-if="error || batch" :disabled="loading || saving" @click="preview">刷新资料</el-button>
        <el-button v-if="can('teams.edit')" type="primary" :disabled="!valid || !changed" :loading="saving" @click="save">{{ batch ? '确认重新生成资料' : '保存资料' }}</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.editor,label{display:grid;gap:10px}
input{min-width:0;padding:10px;border:1px solid #d5ded8;border-radius:6px;font:inherit}
.comparison{max-height:48vh;overflow:auto}
article{display:grid;grid-template-columns:70px 1fr 1fr;align-items:center;gap:12px;padding:12px 0;border-top:1px solid #d5ded8;overflow-wrap:anywhere}
.identity,.buttons{display:flex;align-items:center;gap:10px}
.buttons{justify-content:flex-end;flex-wrap:wrap}.buttons .el-button{margin:0}
img{width:52px;height:52px;border-radius:50%}
[role=alert],.editor span{color:#a73529}
@media(max-width:560px){article{grid-template-columns:1fr}}
</style>
