<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ExternalLink, ImagePlus, MapPin, X } from 'lucide-vue-next'
import { documentFile, embeddedFile, inlinePicture, type DocumentScope } from './documentAssets'
import DocumentPicture from './DocumentPicture.vue'
import { ids, uid, useExpress, type Upload } from './expressData'
import { safeUrl } from './expressMarkdown'
import ExpressInput from './ExpressInput.vue'

const props = defineProps<DocumentScope & { upload?: Upload }>()
const { data, kind, editable, change } = useExpress()
const address = computed(() => data.value.url ?? '')
const embedded = computed(() => !!documentFile(address.value) || inlinePicture.test(address.value))
const image = computed(() => kind.value === 'image' || embedded.value)
const url = computed(() => safeUrl(address.value))
const host = computed(() => url.value ? new URL(url.value).hostname : '')
const page = computed(() => safeUrl(data.value.page, true))
const src = computed(() => {
  if (embedded.value) return address.value
  if (!url.value || image.value) return url.value
  const target = new URL(url.value)
  if (/^(www\.)?figma\.com$/.test(target.hostname) && /^\/(proto|design|board)\//.test(target.pathname)) {
    target.hostname = 'embed.figma.com'
    target.searchParams.set('embed-host', 'devhub')
  }
  return target.href
})
const pins = computed(() => ids(data.value, 'pin').map(id => {
  const [x, y] = (data.value[`pos:${id}`] || '').split(',').map(n => Math.max(0, Math.min(100, Number(n) || 0)))
  return { id, x, y }
}))
const loaded = ref('')
const picked = ref('')
const moving = ref('')
const error = ref('')
const busy = ref(false)
const file = ref<HTMLInputElement>()
const list = ref<HTMLDivElement>()
watch(address, () => { loaded.value = ''; error.value = ''; moving.value = '' })
function pickFile() {
  const input = file.value, chosen = input?.files?.[0]
  if (!input || !chosen) return
  input.value = ''
  void uploadPicture(chosen)
}
function pastePicture(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text/plain').trim() || ''
  const chosen = event.clipboardData?.files[0]
  if (!chosen && !/^(?:blob|data):/i.test(text)) return
  event.preventDefault()
  try {
    void uploadPicture(chosen || embeddedFile(text))
  } catch (e) {
    error.value = e instanceof Error ? e.message : '请使用图片文件上传'
  }
}
async function uploadPicture(chosen: File) {
  if (!props.upload || !editable.value || busy.value) return
  busy.value = true
  const previous = address.value
  try {
    const { url } = await props.upload(chosen)
    change({ url }, { url: previous })
  } catch (e) {
    error.value = e instanceof Error ? e.message : '图片读取失败'
  } finally { busy.value = false }
}
function select(id: string) {
  picked.value = id
  nextTick(() => list.value?.querySelector<HTMLInputElement>(`[data-pin="${id}"]`)?.focus())
}
function mark(e: MouseEvent) {
  if (!editable.value) return
  const box = (e.currentTarget as HTMLImageElement).getBoundingClientRect()
  const x = (100 * (e.clientX - box.left) / box.width).toFixed(2)
  const y = (100 * (e.clientY - box.top) / box.height).toFixed(2)
  const id = moving.value || uid()
  change(moving.value ? { [`pos:${id}`]: `${x},${y}` } : { [`pin:${id}`]: '', [`pos:${id}`]: `${x},${y}` })
  moving.value = ''
  select(id)
}
</script>

<template>
  <div v-if="editable || url" class="ex-row">
    <template v-if="editable">
      <ExpressInput v-if="!embedded" class="fill" field="url" :placeholder="image ? 'HTTPS 图片地址' : 'HTTPS 原型地址（支持公开 Figma 原型）'" @paste="pastePicture" />
      <button v-else type="button" @click="change({url: ''})">改用链接</button>
      <template v-if="upload">
        <input ref="file" type="file" hidden accept="image/png,image/jpeg,image/webp,image/gif" @change="pickFile" />
        <button type="button" :disabled="busy" @click="file?.click()"><ImagePlus :size="15" />{{ embedded ? '更换图片' : '本地图片' }}</button>
      </template>
    </template>
    <a v-if="url" :href="url" target="_blank" rel="noopener noreferrer"><ExternalLink :size="14" />{{ image ? '查看原图' : '打开原型' }}</a>
  </div>
  <div v-if="address && !src" class="ex-error">请使用无凭据的 HTTPS 公网域名链接。</div>
  <div v-if="editable || page" class="ex-row">
    <ExpressInput v-if="editable" class="fill" field="page" placeholder="关联页面（/docs/文档ID 或 HTTPS 地址）" />
    <a v-if="page" :href="page" target="_blank" rel="noopener noreferrer"><ExternalLink :size="14" />关联页面</a>
    <span v-else-if="data.page" class="ex-error">无效页面地址</span>
  </div>
  <div v-if="url && loaded !== src" class="consent ex-hint">
    <div>加载将连接 {{ host }}，请确认信任此网站。</div>
    <button type="button" @click="loaded = src">加载{{ image ? '图片' : '嵌入原型' }}</button>
  </div>
  <template v-if="src && (embedded || loaded === src)">
    <template v-if="image">
      <div v-if="editable" class="ex-hint tips">{{ moving ? '点击图片上的新位置' : '点击图片添加标注；更换图片会保留标注的相对位置。' }}</div>
      <div class="picture" :class="{ marking: editable }">
        <DocumentPicture :src="src" :doc-id="docId" :file-sources="fileSources" :alt="data.title || '标注底图'" draggable="false" @click="mark" @error="error = '图片加载失败，请检查图片格式或链接。'" @load="error = ''" />
        <button v-for="(pin, i) in pins" :key="pin.id" type="button" class="pin" :class="{ picked: picked === pin.id }" :style="{ left: `${pin.x}%`, top: `${pin.y}%` }" :title="data[`pin:${pin.id}`]" @click="select(pin.id)">{{ i + 1 }}</button>
      </div>
    </template>
    <template v-else>
      <iframe :src="src" title="嵌入原型" sandbox="allow-scripts" referrerpolicy="no-referrer" />
      <div class="ex-hint">嵌入区与文档隔离。若网站限制预览或要求登录，请使用「打开原型」。</div>
    </template>
  </template>
  <div v-if="error" class="ex-error">{{ error }}</div>
  <div v-if="image" ref="list">
    <div v-for="(pin, i) in pins" :key="pin.id" class="ex-row annotation">
      <span>{{ i + 1 }}.</span>
      <ExpressInput :data-pin="pin.id" class="fill" :field="`pin:${pin.id}`" placeholder="标注内容" @focus="picked = pin.id" />
      <template v-if="editable">
        <button type="button" :class="{ on: moving === pin.id }" title="移动标注" @click="moving = moving === pin.id ? '' : pin.id"><MapPin :size="14" /></button>
        <button type="button" title="移除标注" @click="moving = ''; change({ [`deleted:pin:${pin.id}`]: '1' })"><X :size="14" /></button>
      </template>
    </div>
  </div>
</template>

<style scoped>
a { display: inline-flex; align-items: center; gap: 4px; color: var(--accent-hover); }
.consent, iframe { width: 100%; border: 1px solid var(--rule); background: var(--surface-1); border-radius: var(--radius); margin-top: 8px; }
.consent { padding: 18px; text-align: center; }
.consent button { margin-top: 7px; }
iframe { height: min(58vh, 480px); resize: vertical; }
.picture { position: relative; margin: 12px; }
.picture img { display: block; width: 100%; margin: 0; border: 0; border-radius: 0; }
.marking img { cursor: crosshair; }
.picture button.pin { position: absolute; transform: translate(-50%, -50%); min-width: 24px; height: 24px; padding: 0 4px; font-size: 12px; color: white; background: #dc2626; border: 2px solid white; border-radius: 50%; box-shadow: 0 1px 4px #0004; }
.picture button.pin.picked { background: #4f46e5; }
.tips, .annotation { margin-top: 8px; }
</style>
