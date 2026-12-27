<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { findPortrait, type PortraitSource } from '../portraitSources'
import { cropPortrait, loadPortrait, uploadCroppedPortrait, uploadPortraitPair } from '../portraitCrop'
import { defaultMargin, renderCardPortrait } from '../portraitCard'
import PortraitRetouch from './PortraitRetouch.vue'
import { qualities, type PortraitPair } from '../types'

const props = defineProps<{
  name: string; country: string; originalName?: string; initial?: PortraitSource | null
  versionId?: number; file?: string; pair?: PortraitPair; rating?: number; position?: string; quality?: number
  confirmReplace?: () => boolean
  bind?: (file: string, pair?: PortraitPair) => Promise<void>
}>()
const emit = defineEmits<{ saved: [file: string, pair?: PortraitPair]; close: [] }>()
const query = ref(''), error = ref(''), preview = ref('')
const loading = ref(false), saving = ref(false), confirmed = ref(false)
const image = shallowRef<HTMLImageElement>()
const match = shallowRef<PortraitSource | null>(null)
const manual = ref({ source: '手动上传', author: '', license: '' })
const credits = computed(() => match.value ?? manual.value)
const zoom = ref(1), x = ref(50), y = ref(25)
const stored = shallowRef<PortraitPair>()
const existing = ref('')
const reusableFile = computed(() => props.pair?.original ?? props.file ?? '')
const canReuse = computed(() => paired.value && /^sync_[0-9a-f]{64}\.png$/.test(reusableFile.value))
let uploaded: {file: string; pair?: PortraitPair} | undefined
const card = ref(''), cutout = ref(true)
const margin = ref(defaultMargin)
const imported = ref(false)
let edits:Int8Array|undefined
const choice = ref<'original' | 'card'>('original')
const paired = computed(() => props.versionId !== undefined)
const originalSrc = computed(() => stored.value ? `/admin/media/portraits/${stored.value.original}` : preview.value)
const cardSrc = computed(() => stored.value ? `/admin/media/portraits/${stored.value.card}` : card.value)
const selectedSrc = computed(() => choice.value === 'card' ? cardSrc.value : originalSrc.value)
const qualityColor = computed(() => qualities.find(q => q.value === props.quality)?.color ?? '#268367')
const ready = computed(() => {
  if (saving.value || loading.value) return false
  if (stored.value) return stored.value[choice.value] !== props.file
  const { source, author, license } = credits.value
  return !!(preview.value && (!existing.value || card.value) && confirmed.value && source.trim() && author.trim() && license.trim())
})
let version = 0
onBeforeUnmount(() => { version++ })

function resetCrop() {
  zoom.value = 1
  x.value = 50
  y.value = 25
}

function invalidateCard() {
  imported.value = false
  edits = undefined
  uploaded = undefined
  card.value = ''
  choice.value = 'original'
  confirmed.value = false
}
watch(cutout, () => { if (image.value) invalidateCard() })
function setMargin(event:Event) {
  const slider=event.target as HTMLInputElement
  const previous=margin.value
  margin.value=slider.valueAsNumber
  if (!card.value || !cutout.value || saving.value || imported.value) return
  const selected = choice.value
  if(!retouch(edits)) {
    margin.value = previous
    slider.value=String(previous)
    return
  }
  if (card.value) choice.value = selected
}
watch(manual, () => { uploaded = undefined; confirmed.value = false }, {deep:true})
watch([image, zoom, x, y], () => {
  if (!image.value) return
  invalidateCard()
  try {
    preview.value = existing.value ? `/admin/media/portraits/${existing.value}` : cropPortrait(image.value, zoom.value, x.value, y.value)
    error.value = ''
  } catch {
    preview.value = ''
    error.value = '裁剪失败，请换用其他图片'
  }
})

function retouch(mask?:Int8Array) {
  if (!image.value || !preview.value || saving.value || loading.value) return false
  try {
    const args = [image.value, zoom.value, x.value, y.value, cutout.value, margin.value] as const
    card.value = mask ? renderCardPortrait(...args,mask) : renderCardPortrait(...args)
    edits = mask
    imported.value = false
    uploaded = undefined
    confirmed.value = false
    choice.value = 'card'
    error.value = ''
    return true
  } catch {
    error.value = mask ? '无法应用这一笔，请保留可见的人像。' : '卡绘生成失败，请调整裁剪或更换图片后重试'
    return false
  }
}

function makeCard() {
  if (!retouch(edits) && !imported.value) invalidateCard()
}

async function chooseArtwork(event:Event) {
  const input=event.target as HTMLInputElement
  const file=input.files?.[0]
  input.value=''
  if(!file||saving.value||loading.value||!preview.value)return
  if(file.type!=='image/png'||file.size>10*1024*1024){error.value='请选择不超过 10 MB 的 PNG 精修稿。';return}
  const current=++version
  loading.value=true
  const url=URL.createObjectURL(file)
  try {
    const art=await loadPortrait(url)
    if(current!==version)return
    if(art.naturalWidth!==art.naturalHeight)throw new Error('请选择正方形 PNG 精修稿，避免裁掉人物。')
    const png=cropPortrait(art)
    invalidateCard()
    imported.value=true
    card.value=png
    choice.value='card'
    error.value=''
  } catch(e) {
    if(current===version)error.value=e instanceof Error?e.message:'精修稿读取失败'
  } finally {
    URL.revokeObjectURL(url)
    if(current===version)loading.value=false
  }
}

async function select(input?: PortraitSource | null | File | 'existing') {
  if (saving.value) return
  const current = ++version
  loading.value = true
  stored.value = undefined
  existing.value = ''
  invalidateCard()
  cutout.value = true
  margin.value = defaultMargin
  preview.value = error.value = ''
  match.value = null
  image.value = undefined
  resetCrop()
  let localUrl: string | undefined
  try {
    if (input === 'existing' && canReuse.value) {
      const file = reusableFile.value
      const response = await fetch(`/admin/media/portrait-credits/${file}`)
      if (!response.ok) throw new Error('无法读取原图署名，请重试')
      const {source, author, license} = await response.json()
      if (current !== version) return
      if (![source, author, license].every(v => typeof v === 'string' && v.trim())) throw new Error('原图署名或许可不完整')
      existing.value = file
      match.value = {source, author, license, name:props.name, url:`/admin/media/portraits/${file}`}
    } else if (input === 'existing') return
    else if (input instanceof File) {
      if (!['image/png', 'image/jpeg'].includes(input.type)) throw new Error('请选择 PNG 或 JPEG 图片')
      manual.value = { source: '手动上传', author: '', license: '' }
      localUrl = URL.createObjectURL(input)
    } else {
      const text = query.value.trim()
      const qid = /^Q[1-9]\d*$/i.test(text) ? text.toUpperCase() : undefined
      const result = input !== undefined ? input : text && !qid
        ? await findPortrait(text, props.country)
        : await findPortrait(props.name, props.country, props.originalName, qid)
      if (current !== version) return
      if (!result) throw new Error('未找到可用头像，请换用姓名、Wikidata QID 或本地图片')
      match.value = result
      if (result.crop) [zoom.value, x.value, y.value] = result.crop
    }
    const loaded = await loadPortrait(localUrl ?? match.value!.url)
    if (current === version) image.value = loaded
  } catch (e) {
    if (current === version) error.value = e instanceof Error ? e.message : '头像加载失败，请重试'
  } finally {
    if (localUrl) URL.revokeObjectURL(localUrl)
    if (current === version) loading.value = false
  }
}

watch(() => [props.versionId, props.name, props.country, props.originalName, props.file, props.pair], () => {
  version++
  query.value = preview.value = error.value = ''
  existing.value = ''
  saving.value = loading.value = false
  image.value = undefined
  match.value = null
  invalidateCard()
  const pair = props.pair
  stored.value = pair && (props.file === pair.card || props.file === pair.original) ? pair : undefined
  if (stored.value) choice.value = props.file === stored.value.card ? 'card' : 'original'
  else if (props.initial) void select(props.initial)
}, { immediate: true })

function chooseFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) select(file)
}

async function save() {
  if (!ready.value) return
  if (props.confirmReplace && !props.confirmReplace()) return
  const current = version
  saving.value = true
  error.value = ''
  try {
    let pair = stored.value ?? uploaded?.pair
    let file = uploaded?.file
    if (!pair && !file) {
      if (props.versionId !== undefined && card.value) {
        pair = await uploadPortraitPair(props.versionId, existing.value || preview.value, card.value, credits.value)
        file = pair[choice.value]
      } else file = await uploadCroppedPortrait(preview.value, credits.value)
      if (current !== version) return
      uploaded = {file, pair}
    }
    if (pair) file = pair[choice.value]
    if (!file) throw new Error('头像文件无效')
    if (props.bind) await props.bind(file, pair)
    if (current !== version) return
    if (pair) emit('saved', file, pair)
    else emit('saved', file)
  } catch (e) {
    if (current === version) error.value = e instanceof Error ? e.message : '上传失败，请重试'
  } finally {
    if (current === version) saving.value = false
  }
}
</script>

<template>
  <el-dialog :model-value="true" append-to-body class="player-dialog" width="min(680px,95vw)" top="5vh"
    :title="`选择头像 · ${name || '新球员'}${country ? `（${country}）` : ''}`" :close-on-click-modal="false" :show-close="!saving"
    :close-on-press-escape="!saving" @close="!saving && emit('close')">
    <div class="picker">
      <label class="local">本地 PNG / JPEG <input type="file" accept="image/png,image/jpeg" :disabled="saving" @change="chooseFile"></label>
      <div class="search">
        <el-input v-model="query" :disabled="saving" placeholder="姓名或 Wikidata QID，留空使用当前姓名" aria-label="姓名或 Wikidata QID" />
        <el-button :disabled="saving" @click="select()">联网匹配</el-button>
      </div>
      <small>本地图片仅在浏览器处理，不发给第三方。点击联网匹配才向外部图库查询姓名或编号。</small>
      <div v-if="canReuse && !stored && !image && !loading" class="current-photo">
        <img :src="`/admin/media/portraits/${reusableFile}`" alt="当前已同步头像" width="96" height="96">
        <span>当前已同步头像</span>
      </div>
      <el-button v-if="canReuse" data-test="reuse" :disabled="saving || loading" @click="select('existing')">使用已同步原片制作 B 版</el-button>
      <div v-if="loading" role="status">正在加载头像…</div>
      <div v-if="match" class="credits">
        <strong>{{ match.name }}</strong> · 作者：{{ match.author }} · 许可：{{ match.license }}
        <a v-if="/^https?:\/\//i.test(match.source)" :href="match.source" target="_blank" rel="noopener noreferrer">查看来源与原图</a>
        <span v-else>来源：{{ match.source }}</span>
      </div>
      <div v-if="paired && (image || stored)" class="comparison">
        <button type="button" data-test="original-choice" :aria-pressed="choice === 'original'" :disabled="saving || !originalSrc" @click="choice = 'original'">
          <img v-if="originalSrc" :src="originalSrc" alt="裁剪原片">
          <strong>A 原片</strong><span v-if="choice === 'original'"> · 已选</span>
        </button>
        <button type="button" data-test="card-choice" :aria-pressed="choice === 'card'" :disabled="saving || !cardSrc" @click="choice = 'card'">
          <img v-if="cardSrc" :src="cardSrc" alt="卡通头像">
          <span v-else class="empty">等待生成</span>
          <strong>B 球星卡绘版</strong><span v-if="choice === 'card'"> · 已选</span>
        </button>
        <div v-if="selectedSrc" class="mini" data-test="card-preview" :style="{ '--quality': qualityColor }">
          <div class="game-card">
            <div><b>{{ rating }}</b><span>{{ position }}</span></div>
            <img :src="selectedSrc" width="56" height="56" alt="游戏卡片头像预览">
            <strong>{{ name || '新球员' }}</strong>
          </div>
          <small>游戏卡片预览</small>
        </div>
      </div>
      <small v-if="stored">已保存两版，点击上方图片切换。也可使用已同步原片重新制作 B 版。</small>
      <template v-if="image">
        <div class="editor">
          <img v-if="!paired && preview" :src="preview" alt="头像裁剪预览" width="192" height="192">
          <div v-if="!existing" class="controls">
            <label>缩放 <input v-model.number="zoom" type="range" min="1" max="5" step="0.05" :disabled="saving"></label>
            <label>水平 <input v-model.number="x" type="range" min="0" max="100" :disabled="saving || (zoom === 1 && image.naturalWidth <= image.naturalHeight)"></label>
            <label>垂直 <input v-model.number="y" type="range" min="0" max="100" :disabled="saving || (zoom === 1 && image.naturalHeight <= image.naturalWidth)"></label>
          </div>
          <div class="actions">
            <el-button v-if="!existing" :disabled="saving" @click="resetCrop">重置裁剪</el-button>
            <template v-if="paired">
              <label v-if="!imported"><input v-model="cutout" data-test="cutout" type="checkbox" :disabled="saving">抠除背景（仅 B 版）</label>
              <label v-if="cutout && !imported">边缘保留 {{ margin }} <input :value="margin" @input="setMargin" aria-label="边缘保留" type="range" min="0" max="24" :disabled="saving"></label>
              <small v-if="cutout && !imported">默认沿人物边缘识别。发顶缺失时向右调，局部残留可在下方精修。</small>
              <small v-if="imported">正在使用精修稿，重新生成会替换该稿。</small>
              <el-button plain data-test="render-card" :disabled="saving || !preview" @click="makeCard">{{ card ? '重新生成' : '生成' }} B 球星卡绘版</el-button>
            </template>
          </div>
        </div>
        <PortraitRetouch v-if="paired && card && cutout && !imported" :original="preview" :card="card" :disabled="saving||loading" :apply="retouch" />
        <template v-if="paired">
          <label>或导入 B 版精修稿 <input data-test="artwork" type="file" accept="image/png" :disabled="saving || loading || !preview" @change="chooseArtwork"></label>
          <small>请使用同一人物、相同署名及许可的正方形 PNG，保留透明背景，不再套用滤镜。</small>
        </template>
        <div v-if="!match" class="manual" @input="confirmed = false">
          <el-input v-model="manual.source" aria-label="来源" :disabled="saving" placeholder="图片来源" />
          <el-input v-model="manual.author" aria-label="作者" :disabled="saving" placeholder="作者 / 摄影者" />
          <el-input v-model="manual.license" aria-label="许可" :disabled="saving" placeholder="许可或授权说明" />
        </div>
        <small v-if="paired && !existing">不生成 B 时仅上传裁剪原片；生成后两版均会上传并公开发布。</small>
        <el-checkbox v-model="confirmed" :disabled="saving || (!!existing && !card)">
          <template v-if="card">我已核实球员身份及改绘、发布授权，确认公开两版及署名。</template>
          <template v-else>我已核实图中球员身份，并确认有权裁剪、使用和发布此图及署名</template>
        </el-checkbox>
      </template>
      <div v-if="error" role="alert">{{ error }}</div>
      <slot name="conflict" />
    </div>
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">取消</el-button>
      <el-button type="primary" :disabled="!ready" :loading="saving" @click="save">{{ stored ? '使用所选版本' : uploaded ? '重试绑定' : card ? '发布两版' : '确认上传' }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.picker, .controls, .manual, .actions { display: grid; gap: 12px; min-width: 0; }
.current-photo { display:flex; gap:12px; align-items:center }
.current-photo img { object-fit:contain; border-radius:8px; background:#eff4f1 }
.picker { grid-template-columns: minmax(0,1fr); }
.local { font-weight: 600; flex-wrap: wrap; }
small { color: var(--el-text-color-secondary); line-height: 1.5; }
.search, .editor, label { display: flex; align-items: center; gap: 10px; }
.editor { flex-wrap: wrap; justify-content: center; gap: 24px; }
.controls { flex: 1 1 180px; }
input { min-width: 0; accent-color: var(--el-color-primary); }
input:not([type=checkbox]) { flex: 1; }
.manual { grid-template-columns: repeat(3,minmax(0,1fr)); }
.comparison { display: grid; grid-template-columns: 1fr 1fr 112px; gap: 12px; align-items: center; }
.comparison button { min-width: 0; padding: 6px 6px 9px; font: inherit; font-size: 13px; color: inherit; background: white; border: 2px solid var(--el-border-color-lighter); border-radius: 10px; cursor: pointer; }
.comparison button[aria-pressed=true] { border-color: var(--el-color-primary); color: var(--el-color-primary); background: var(--el-color-primary-light-9); }
.comparison button:disabled { cursor: default; }
.comparison button img, .empty { display: grid; width: min(100%,192px); aspect-ratio: 1; margin: 0 auto 8px; place-items: center; }
.empty { background: var(--el-fill-color-light); color: var(--el-text-color-secondary); }
.mini { display: grid; justify-items: center; gap: 8px; }
.game-card { box-sizing: border-box; width: 82px; padding: 4px 6px 6px; font-size: 12px; text-align: center; color: white; background: linear-gradient(155deg, var(--quality), #142931); border: 2px solid var(--quality); border-radius: 7px; }
.game-card div { display: flex; justify-content: space-between; }
.game-card img { display: block; margin: auto; background: none; }
.game-card strong { display: block; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
@media (max-width: 560px) {
  .comparison { grid-template-columns: repeat(2,minmax(0,1fr)); gap: 6px; }
  .mini { grid-column: 1 / -1; display: flex; justify-content: center; align-items: center; }
  .manual { grid-template-columns: 1fr; }
  .editor { gap: 12px; }
}
img { background: repeating-conic-gradient(#eee 0 25%, white 0 50%) 0 0 / 16px 16px; border-radius: 6px; }
.credits { overflow-wrap: anywhere; line-height: 1.8; }
a { color: var(--el-color-primary); margin-left: 8px; }
[role=alert] { color: var(--el-color-danger); }
.picker :deep(.el-checkbox) { white-space: normal; height: auto; }
</style>
