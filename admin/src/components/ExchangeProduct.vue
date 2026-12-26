<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { getItemPermissions, listPlayers } from '../api'
import type { PlayerRecord } from '../types'
import AttributeDetails from './AttributeDetails.vue'
import type { Attributes } from '../attributes'
import { gears, integer, kinds, maxPrice, maxStock, qualityName, type ItemPermission, type Product } from '../exchange'

const props = defineProps<{ product: Product & { name?: string; attributes?: Attributes; stats?: number[] } }>()
const emit = defineEmits<{ close: []; save: [product: Product] }>()
const form = reactive<Product>({ level: 1, gear_kind: 'boots', ...props.product })
const catalog = ref<ItemPermission[]>([])
onMounted(async () => {
  if (form.id || form.kind !== 'item') return
  try {
    catalog.value = await getItemPermissions()
    form.item = catalog.value[0]?.item
  } catch (e) { error.value = (e as Error).message }
})
const copyLevel = !form.id && !!form.version_id
const keyword = ref('')
const versions = ref<PlayerRecord[]>([])
const total = ref(0)
const page = ref(0)
const loading = ref(false)
const error = ref('')
let searched = ''
async function search(next = 1) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  form.version_id = undefined
  versions.value = []
  total.value = 0
  page.value = 0
  if (next === 1) searched = keyword.value.trim()
  try {
    const result = await listPlayers({ keyword: searched, page: next, page_size: 20 })
    versions.value = result.items
    total.value = result.total
    page.value = next
  } catch (e) { error.value = (e as Error).message }
  finally { loading.value = false }
}
function save() {
  const { id, kind, item, gear_kind, version_id, level, stock, unit_price, enabled, quote_version, stock_version } = form
  if (id && (!integer(quote_version) || !integer(stock_version))) return error.value = '商品版本缺失，请重新加载'
  if (!integer(stock, 0, maxStock) || !integer(unit_price, 1, maxPrice)) return error.value = '请核对单价（1 至 9999999999）与库存（0 至 10 亿），仅限整数'
  if (kind === 'card' && (!version_id || !level || !integer(level, 1, 9))) return error.value = '请选择球员版本与等级'
  if (kind === 'item' && !id && !catalog.value.some(p => p.item === item)) return error.value = '请重新打开商品表单并选择道具'
  emit('save', { ...(id ? { id } : {}), kind, stock, unit_price, enabled, quote_version, stock_version,
    ...(kind === 'card' ? { version_id, level } : kind === 'item' ? { item } : { gear_kind }) })
}
</script>

<template>
  <section class="panel editor">
    <h2>{{ form.id ? `编辑常驻商品 #${form.id}` : '新增常驻商品' }} {{ product.name }}</h2>
    <p v-if="copyLevel" class="muted">调整等级将新建独立商品，原商品保持下架。请核对售价与库存后选择是否上架。</p>
    <p v-if="form.id" class="muted">库存为当前剩余数量，不是增量。更换种类、版本或等级，请先下架再新增。</p>
    <div class="fields">
      <label>商品类型<select v-model="form.kind" name="kind" :disabled="!!form.id || copyLevel"><option v-for="(text,k) in kinds" :key="k" :value="k">{{ text }}</option></select></label>
      <template v-if="form.kind === 'item'">
        <span v-if="form.id">道具 #{{ form.item }}</span>
        <label v-else>道具<select v-model="form.item" name="item"><option v-for="p in catalog" :key="p.item" :value="p.item">{{ p.name }}</option></select></label>
      </template>
      <label v-else-if="form.kind === 'gear'">装备<select v-model="form.gear_kind" name="gear_kind" :disabled="!!form.id"><option v-for="(text,k) in gears" :key="k" :value="k">{{ text }}</option></select></label>
      <template v-else>
        <template v-if="!form.id && !copyLevel">
          <label>球员关键词<input v-model="keyword" name="keyword" @keyup.enter="search()"></label>
          <el-button :loading="loading" @click="search()">搜索版本</el-button>
          <label>球员版本<select v-model="form.version_id" name="version_id"><option :value="undefined" disabled>{{ page && !total ? '未找到球员' : '请选择版本' }}</option><option v-for="v in versions" :key="v.id" :value="v.id">#{{ v.id }} {{ v.name }} · {{ v.code }} · {{ qualityName(v.quality) }}</option></select></label>
          <el-pagination v-if="total > 20" :current-page="page" :page-size="20" :total="total" layout="prev, pager, next" :disabled="loading" @current-change="search" />
        </template>
        <span v-else>版本 #{{ form.version_id }}</span>
        <label>等级<select v-model="form.level" name="level" :disabled="!!form.id"><option v-for="i in 9" :key="i" :value="i">+{{ i }}</option></select></label>
      </template>
      <label>点券单价<input v-model.number="form.unit_price" type="number" name="unit_price" min="1" :max="maxPrice"></label>
      <label>库存余量<input v-model.number="form.stock" type="number" name="stock" min="0" :max="maxStock"></label>
      <label><span><input v-model="form.enabled" type="checkbox" name="enabled"> 上架销售</span></label>
    </div>
    <AttributeDetails v-if="(form.id || copyLevel) && form.kind !== 'item'" :title="form.kind === 'card' ? '版本基础属性' : '装备加成'" :values="product.attributes" :totals="product.stats" />
    <template v-else-if="form.kind === 'card'"><template v-for="v in versions" :key="v.id"><AttributeDetails v-if="form.version_id === v.id" title="版本基础属性" :values="v.base_attributes" :totals="v.base_stats" /></template></template>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <el-button type="primary" :disabled="loading" @click="save">保存商品</el-button><el-button @click="emit('close')">取消</el-button>
  </section>
</template>
