<script setup lang="ts">
import { can } from '../access'
import { onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { request } from '../api'
import { createIdempotencyKey } from '../wallets'

const audience = '仅发送给发布时已有的真人账号，之后注册的账号不补发。'
const title = ref('')
const body = ref('')
const busy = ref(false)
const error = ref('')
const success = ref('')
let attempt: { title: string; body: string; key: string } | undefined
let active = true
let activation = 0

watch([title, body], () => { error.value = ''; success.value = '' }, { flush: 'sync' })
// Returning to a cached page must not revive a previous confirmation.
function deactivate() { active = false; activation++ }
onActivated(() => { active = true })
onDeactivated(deactivate)
onBeforeUnmount(deactivate)

// Go strings.TrimSpace uses Unicode White_Space, unlike JavaScript trim().
const trimSpace = (text: string) => text.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '')

async function publish() {
  if (!active || busy.value || !can('announcements.edit')) return
  const input = { title: trimSpace(title.value), body: trimSpace(body.value) }
  for (const [label, text, limit] of [['标题', input.title, 100], ['正文', input.body, 2000]] as const) {
    if (!text || [...text].length > limit || /\p{Surrogate}/u.test(text)) {
      error.value = `${label}去除首尾空白后须为 1 至 ${limit} 个有效字符`
      return
    }
  }
  busy.value = true
  try {
    const current = activation
    try {
      await ElMessageBox.confirm(`确认发布《${input.title}》？${audience}`, '发布公告', {
        type: 'warning', confirmButtonText: '确认发布', cancelButtonText: '继续编辑',
      })
    } catch { return }
    if (current !== activation || !can('announcements.edit')) return

    error.value = ''
    if (attempt?.title !== input.title || attempt.body !== input.body) {
      attempt = { ...input, key: createIdempotencyKey() }
    }
    const result = await request<{ sent?: unknown; replayed?: unknown } | null>('/announcements', 'POST', input, {
      headers: { 'Idempotency-Key': attempt.key },
    })
    if (typeof result?.sent !== 'number' || !Number.isSafeInteger(result.sent) || result.sent < 0 || typeof result.replayed !== 'boolean') {
      throw new Error('服务响应异常，无法确认公告是否已发送')
    }
    const message = `公告已发送给 ${result.sent} 人${result.replayed ? '，未重复发送' : ''}`
    attempt = undefined
    title.value = body.value = ''
    success.value = message
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : '公告发布失败，请重试'
  } finally { busy.value = false }
}
</script>

<template>
  <main class="page-content">
    <div class="page-heading"><div><h1>公告发布</h1><p>{{ audience }}</p></div></div>
    <p v-if="!can('announcements.edit')" class="page-notice">当前账号仅可查看发布范围，没有发布公告的权限。</p>
    <form v-else class="panel filter-panel" autocomplete="off" @submit.prevent="publish">
      <div class="filter-field">
        <label for="announcement-title">公告标题</label>
        <el-input id="announcement-title" v-model="title" :disabled="busy" placeholder="请输入标题，最多 100 个字符" />
      </div>
      <div class="filter-field">
        <label for="announcement-body">公告正文</label>
        <el-input id="announcement-body" v-model="body" type="textarea" :rows="8" :disabled="busy" placeholder="请输入正文，最多 2000 个字符" />
      </div>
      <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon class="form-error" />
      <el-alert v-else-if="success" type="success" :title="success" :closable="false" show-icon class="form-error" />
      <p class="page-notice">草稿和幂等键仅保留在当前页面会话中。发送结果不明时，请不要刷新页面或重新登录后再次群发。保持内容不变，再次点击“发布公告”将使用原幂等键重试。修改内容会作为新公告发送。</p>
      <div class="filter-field"><el-button type="primary" native-type="submit" :loading="busy" :disabled="busy">发布公告</el-button></div>
    </form>
  </main>
</template>

<style scoped>
.filter-field { width: 100%; }
</style>
