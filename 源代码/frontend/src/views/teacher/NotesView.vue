<template>
  <div>
    <PageHead kicker="教师端 · 共享" title="笔记共享" note="学生共享到班级的课堂笔记；可置顶为「精选笔记」，帮助学生复习。">
      <el-select v-model="course" placeholder="全部课程" clearable style="width: 200px" @change="load">
        <el-option v-for="c in courseNames" :key="c" :label="c" :value="c" />
      </el-select>
    </PageHead>

    <EmptyState
      v-if="loaded && !items.length"
      title="还没有共享笔记"
      note="学生在手机端「笔记」页把笔记共享到班级后，会出现在这里。"
      glyph="✦"
    />

    <div v-else class="notes-grid">
      <article v-for="n in items" :key="n.id" class="paper note" :class="{ pinned: n.pinned }">
        <header>
          <span v-if="n.pinned" class="ptag">精选</span>
          <b>{{ n.title }}</b>
          <small>{{ n.course_name }}</small>
        </header>
        <img v-if="thumbs[n.id]" class="thumb" :src="thumbs[n.id]" alt="" />
        <el-button v-else-if="n.file_id" link type="primary" @click="download(n)">{{ fileLabel(n) }}</el-button>
        <p v-else class="excerpt">{{ excerpt(n) }}</p>
        <footer>
          <span class="who">{{ n.author_name }}<template v-if="n.author_no"> · {{ n.author_no }}</template> · {{ fmtDate(n.updated_at) }} · ♥ {{ n.like_count || 0 }}</span>
          <div class="ops">
            <el-button size="small" @click="read(n)">阅读</el-button>
            <el-button size="small" :type="n.pinned ? 'warning' : 'primary'" plain @click="pin(n)">
              {{ n.pinned ? '取消精选' : '精选置顶' }}
            </el-button>
          </div>
        </footer>
      </article>
    </div>

    <el-dialog v-model="reading" :title="current?.title || '笔记'" width="70%" align-center class="note-read">
      <template v-if="current">
        <div class="reader">
          <p class="meta">{{ current.course_name }} · {{ current.author_name }} · {{ fmtDate(current.updated_at) }}</p>
          <pre v-if="current.content" class="body">{{ current.content }}</pre>
          <img v-if="previewKind === 'image'" class="shot" :src="preview" alt="" />
          <iframe v-else-if="previewKind === 'pdf'" class="doc" :src="preview" title="附件" />
          <el-button v-if="current.file_id" @click="download(current)">{{ fileLabel(current) }}</el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import EmptyState from '../../components/EmptyState.vue'

const items = ref([])
const loaded = ref(false)
const course = ref('')
const reading = ref(false)
const current = ref(null)
const preview = ref('')
const previewKind = ref('')
const thumbs = ref({})

const courseNames = computed(() => {
  const set = new Set(items.value.map((n) => n.course_name).filter(Boolean))
  return [...set].sort()
})

function isImage(n) {
  return String(n?.file_mime || '').startsWith('image/')
}
function isPdf(n) {
  return String(n?.file_mime || '').includes('pdf')
}
function fileLabel(n) {
  if (n?.file_name) return n.file_name
  if (isPdf(n)) return '附件.pdf'
  if (isImage(n)) return '图片'
  return '附件'
}
function excerpt(n) {
  if (n.file_id) return String(n.file_mime || '').startsWith('image/') ? '图片笔记' : '文件笔记'
  const s = n.content || ''
  return s.length > 120 ? s.slice(0, 120) + '…' : s
}
function fmtDate(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return `${d.getMonth() + 1}-${String(d.getDate()).padStart(2, '0')}`
}
async function load() {
  try {
    items.value = (await http.get('/notes', { params: course.value ? { course: course.value } : {} })).items || []
    loaded.value = true
    fillThumbs(items.value)
  } catch (e) {
    ElMessage.error(e.message || '加载笔记失败')
  }
}
async function blobURL(id) {
  const res = await http.get(`/files/${id}`, { responseType: 'blob' })
  const blob = res.data instanceof Blob ? res.data : new Blob([res.data])
  return URL.createObjectURL(blob)
}
async function fillThumbs(list) {
  for (const n of list) {
    if (!n.file_id || !isImage(n) || thumbs.value[n.id]) continue
    try {
      thumbs.value = { ...thumbs.value, [n.id]: await blobURL(n.file_id) }
    } catch {
      /* 卡片仍显示文件名 */
    }
  }
}
async function read(n) {
  current.value = n
  reading.value = true
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = ''
  previewKind.value = ''
  if (!n.file_id) return
  try {
    preview.value = await blobURL(n.file_id)
    previewKind.value = isImage(n) ? 'image' : isPdf(n) ? 'pdf' : ''
    if (!previewKind.value) URL.revokeObjectURL(preview.value)
  } catch (e) {
    ElMessage.error(e.message || '附件打不开')
  }
}
async function download(n) {
  try {
    const url = await blobURL(n.file_id)
    const a = document.createElement('a')
    a.href = url
    a.download = fileLabel(n)
    a.click()
    URL.revokeObjectURL(url)
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function pin(n) {
  try {
    const dto = await http.post(`/teacher/notes/${n.id}/pin`, { pinned: !n.pinned })
    Object.assign(n, dto)
    ElMessage.success(dto.pinned ? '已置顶为精选笔记' : '已取消精选')
  } catch (e) {
    ElMessage.error(e.message)
  }
}
onMounted(load)
</script>

<style scoped>
.notes-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 14px; }
.note { padding: 16px 18px; display: grid; gap: 8px; align-content: start; }
.note.pinned { border-color: #d9a968; }
.note header { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
.note header b { font-size: 15px; }
.note header small { color: var(--mute); font-size: 12px; }
.ptag {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(255, 213, 145, 0.25);
  color: #b3541e;
}
.excerpt { margin: 0; color: var(--mute); font-size: 13px; line-height: 1.7; white-space: pre-wrap; }
.note footer { display: flex; justify-content: space-between; align-items: center; gap: 10px; margin-top: 4px; }
.who { color: var(--mute); font-size: 12px; }
.reader { height: 100%; overflow-y: auto; }
.meta { color: var(--mute); font-size: 12px; margin: 0 0 12px; }
.thumb, .shot { width: 100%; max-height: 280px; object-fit: contain; border-radius: 8px; margin: 8px 0; background: var(--card-2); }
.doc { width: 100%; height: 480px; border: 0; border-radius: 8px; margin: 8px 0; background: #fff; }
.body {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  line-height: 1.9;
  font-size: 14px;
}
</style>

<style>
.note-read.el-dialog {
  height: 70vh;
  display: flex;
  flex-direction: column;
}
.note-read .el-dialog__body {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
</style>
