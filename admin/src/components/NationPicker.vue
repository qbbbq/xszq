<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { listPlayers } from '../api'
import type { PlayerPage, PlayerRecord } from '../types'
import { qualityName } from '../exchange'
import NationFace from './NationFace.vue'

defineProps<{ title?: string }>()
defineEmits<{ choose: [player: PlayerRecord]; close: [] }>()
const keyword = ref('')
const result = ref<PlayerPage>(), busy = ref(false), error = ref('')
async function search(page = 1) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { result.value = await listPlayers({page, page_size: 20, keyword: keyword.value.trim()}) }
  catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(() => search())
</script>

<template>
  <el-dialog :model-value="true" :title="title || '选择奖励球员卡'" width="min(760px,95vw)" @close="$emit('close')">
    <form class="row" @submit.prevent="search()">
      <input v-model="keyword" aria-label="搜索球员" placeholder="球员名称或版本代码">
      <el-button native-type="submit" :loading="busy">搜索</el-button>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-else-if="result">
      <div class="results">
        <p v-if="!result.items.length">未找到球员</p>
        <div class="row" v-for="p in result.items" :key="p.id">
          <el-button :disabled="busy" @click="$emit('choose',p)">选用</el-button>
          <NationFace :player="p" thumbnail />
          <strong>{{ p.name }} #{{ p.id }}</strong>{{ qualityName(p.quality) }} · {{ p.positions.join('/') }} · {{ p.skill || '无技能' }}
          <small v-if="p.portrait_default || !p.portrait_file">默认头像</small>
        </div>
      </div>
      <el-pagination :disabled="busy" :current-page="result.page" :page-size="20" :total="result.total" layout="total, prev, pager, next" @current-change="search" />
    </template>
  </el-dialog>
</template>

<style scoped>
.results { max-height: 46vh; overflow: auto; margin-bottom: 12px }
.results .row { padding: 8px 0; border-bottom: 1px solid #edf1ee }
</style>
