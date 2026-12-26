<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { matchesStats, sourceLabel, validAttributes, type Attributes } from '../attributes'
import AttributeDetails from './AttributeDetails.vue'

type Row = { version_id: number; attributes: Attributes; source: string }
type Change = Row & { before: number[]; after: number[]; delta: number[]; insert: boolean; replace: boolean; rating: number; fallback?: string }
type Report = { changes: Change[]; delete_if_unchanged: Row[] | null; restore_previous: Row[] | null }
const text = ref('')
const error = ref('')
const page = ref(1)
const report = shallowRef<Report>()
function preview() {
  error.value = ''
  page.value = 1
  try {
    const data: Report = JSON.parse(text.value)
    for (const rows of [data.changes, data.delete_if_unchanged ?? [], data.restore_previous ?? []]) {
      if (!Array.isArray(rows) || !rows.every(r => Number.isSafeInteger(r.version_id) && r.version_id > 0 && validAttributes(r.attributes))) throw new Error()
    }
    for (const r of data.changes) {
      if (!matchesStats(r.attributes, r.after) || !Array.isArray(r.before) || !Array.isArray(r.delta) || r.before.length !== 5 || r.delta.length !== 5 ||
        r.before.some((n,i) => !Number.isSafeInteger(n) || r.after[i] - n !== r.delta[i])) throw new Error()
    }
    report.value = data
  } catch { report.value = undefined; error.value = '报告格式或属性差异无效，请核对 JSON' }
}
</script>
<template>
  <p>粘贴 attributes-report.json，仅在本地预览，不上传、不写入、不执行回退。</p>
  <el-input v-model="text" type="textarea" aria-label="属性报告 JSON" :rows="3" @input="report = undefined" />
  <el-button type="primary" @click="preview">预览报告</el-button>
  <el-alert v-if="error" :title="error" type="error" />
  <template v-if="report">
    <h3>回退清单 · 必须先核对当前值与导入结果一致</h3>
    <details><summary>未变更时删除（{{ report.delete_if_unchanged?.length ?? 0 }}）</summary>{{ report.delete_if_unchanged?.map(r => `#${r.version_id}`).join('、') }}</details>
    <details><summary>恢复原值（{{ report.restore_previous?.length ?? 0 }}）</summary>
      <AttributeDetails v-for="r in report.restore_previous ?? []" :key="r.version_id" :title="`#${r.version_id} ${sourceLabel(r.source)}`" :values="r.attributes" />
    </details>
    <h3>逐版差异 · 进攻 / 防守 / 组织 / 身体 / 守门</h3>
    <el-pagination v-model:current-page="page" layout="total, prev, pager, next" :total="report.changes.length" :page-size="20" />
    <section v-for="r in report.changes.slice((page-1)*20,page*20)" :key="r.version_id">
      <strong>#{{ r.version_id }} · {{ sourceLabel(r.source) }} · {{ r.insert ? '新增' : r.replace ? '同步' : '保留' }} · 评分 {{ r.rating }} {{ r.fallback === 'uniform' ? '均分' : r.fallback === 'position' ? '位置模板' : '' }}</strong>
      <div>{{ r.before.join(' / ') }} → {{ r.after.join(' / ') }} · 差额 {{ r.delta.join(' / ') }}</div>
      <AttributeDetails title="十五项分配" :values="r.attributes" />
    </section>
  </template>
</template>
<style scoped>section, .el-button { margin-top:14px } summary { cursor:pointer }</style>
