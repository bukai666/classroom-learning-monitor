<template>
  <div class="page">
    <van-tabs v-model:active="tab" sticky offset-top="58">
      <van-tab title="共享笔记" name="shared" />
      <van-tab title="我的笔记" name="mine" />
    </van-tabs>

    <!-- 共享笔记 -->
    <template v-if="tab === 'shared'">
      <van-search v-model="keyword" placeholder="按标题搜索共享笔记" @search="loadShared" />
      <div class="list">
        <article v-for="n in shared" :key="n.id" class="paper note" :class="{ pinned: n.pinned }">
          <header>
            <span v-if="n.pinned" class="ptag">精选</span>
            <b>{{ n.title }}</b>
            <small>{{ n.course_name }}</small>
          </header>
          <img v-if="thumbs[n.id]" class="thumb" :src="thumbs[n.id]" alt="" />
          <button v-else-if="n.file_id" type="button" class="file-row" @click="download(n)">{{ fileLabel(n) }}</button>
          <p v-else class="excerpt">{{ excerpt(n) }}</p>
          <footer>
            <span class="who">{{ n.author_name }} · {{ shortDate(n.updated_at) }}</span>
            <button type="button" class="act" :class="{ on: n.liked }" @click="like(n)">
              <i>{{ n.liked ? '♥' : '♡' }}</i>{{ n.like_count || '' }}
            </button>
            <button type="button" class="act" @click="open(n)">查看</button>
          </footer>
        </article>
        <p v-if="!shared.length" class="hint">本学期课程还没有共享笔记。写一份共享给大家，攒一波 ♥。</p>
      </div>
    </template>

    <!-- 我的笔记 -->
    <template v-else>
      <div class="list">
        <article v-for="n in mine" :key="n.id" class="paper note" :class="{ pinned: n.pinned }">
          <header>
            <span v-if="n.pinned" class="ptag">精选</span>
            <span class="vtag" :class="{ cls: n.visibility === 'class' }">{{ n.visibility === 'class' ? '已共享' : '私有' }}</span>
            <b>{{ n.title }}</b>
            <small>{{ n.course_name }}</small>
          </header>
          <img v-if="thumbs[n.id]" class="thumb" :src="thumbs[n.id]" alt="" />
          <button v-else-if="n.file_id" type="button" class="file-row" @click="download(n)">{{ fileLabel(n) }}</button>
          <p v-else class="excerpt">{{ excerpt(n) }}</p>
          <footer>
            <span class="who">{{ shortDate(n.updated_at) }} · ♥ {{ n.like_count || 0 }}</span>
            <button type="button" class="act" @click="edit(n)">编辑</button>
            <button type="button" class="act" @click="toggleShare(n)">{{ n.visibility === 'class' ? '转私有' : '共享' }}</button>
            <button type="button" class="act del" @click="del(n)">删除</button>
          </footer>
        </article>
        <p v-if="!mine.length" class="hint">还没有笔记。点右下角，上传图片或文件。</p>
      </div>
    </template>

    <van-button type="primary" round class="fab" icon="photograph" @click="edit(null)">发笔记</van-button>

    <van-popup v-model:show="editing" position="bottom" round :teleport="false" style="max-height: 86vh">
      <div class="editor">
        <h3>{{ form.id ? '更换附件' : '发共享笔记' }}</h3>
        <van-field v-model="form.title" label="标题" placeholder="例如：课堂板书" maxlength="128" />
        <label class="course">
          <span>课程</span>
          <select v-model="form.course_name">
            <option value="">选择课程</option>
            <option v-for="c in courses" :key="c" :value="c">{{ c }}</option>
          </select>
        </label>
        <label class="file-pick">
          <input type="file" accept="image/*,.pdf,.doc,.docx,.ppt,.pptx,.txt" @change="onFile" />
          <span>{{ fileName || '选择图片或文件' }}</span>
        </label>
        <van-field name="visibility" label="共享">
          <template #input>
            <van-switch :model-value="form.visibility === 'class'" size="20" @update:model-value="form.visibility = $event ? 'class' : 'private'" />
          </template>
        </van-field>
        <div class="editor-foot">
          <van-button block type="primary" :loading="saving" @click="save">保存</van-button>
        </div>
      </div>
    </van-popup>

    <van-popup v-model:show="reading" round class="reader-pop" :style="{ width: '70vw', height: '70vh' }">
      <div class="reader" v-if="current">
        <h3>{{ current.title }}</h3>
        <p class="meta">{{ current.course_name }} · {{ current.author_name }} · {{ shortDate(current.updated_at) }}</p>
        <pre v-if="current.content" class="body">{{ current.content }}</pre>
        <img v-if="previewKind === 'image'" class="shot" :src="preview" alt="" />
        <iframe v-else-if="previewKind === 'pdf'" class="doc" :src="preview" title="附件" />
        <button v-if="current.file_id" type="button" class="file-row" @click="download(current)">{{ fileLabel(current) }}</button>
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { showFailToast, showSuccessToast } from 'vant'
import http from '../../api/http'

const tab = ref('shared')
const keyword = ref('')
const shared = ref([])
const mine = ref([])
const editing = ref(false)
const reading = ref(false)
const current = ref(null)
const saving = ref(false)
const form = ref({ id: 0, title: '', course_name: '', visibility: 'class', file_id: 0 })
const courses = ref([])
const fileName = ref('')
const picked = ref(null)
const preview = ref('')
const previewKind = ref('')
const thumbs = ref({})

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
  return s.length > 80 ? s.slice(0, 80) + '…' : s
}
function shortDate(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return `${d.getMonth() + 1}-${String(d.getDate()).padStart(2, '0')}`
}

async function loadShared() {
  try {
    shared.value = (await http.get('/notes', { params: { keyword: keyword.value.trim() } })).items || []
    fillThumbs(shared.value)
  } catch (e) {
    showFailToast(e.message)
  }
}
async function loadMine() {
  try {
    mine.value = (await http.get('/student/notes/mine')).items || []
    fillThumbs(mine.value)
  } catch (e) {
    showFailToast(e.message)
  }
}
async function fillThumbs(list) {
  for (const n of list) {
    if (!n.file_id || !isImage(n) || thumbs.value[n.id]) continue
    try {
      thumbs.value = { ...thumbs.value, [n.id]: await blobURL(n.file_id) }
    } catch {
      /* 列表仍显示文件名 */
    }
  }
}
async function open(n) {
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
    showFailToast(e.message || '附件打不开')
  }
}
function edit(n) {
  picked.value = null
  fileName.value = ''
  form.value = n
    ? { id: n.id, title: n.title, course_name: n.course_name || '', visibility: n.visibility, file_id: n.file_id || 0 }
    : { id: 0, title: '', course_name: courses.value[0] || '', visibility: 'class', file_id: 0 }
  editing.value = true
}
function onFile(e) {
  const file = e.target.files?.[0]
  picked.value = file || null
  fileName.value = file ? file.name : ''
  if (file && !form.value.title.trim()) form.value.title = file.name.replace(/\.[^.]+$/, '')
}
async function blobURL(id) {
  const res = await http.get(`/files/${id}`, { responseType: 'blob' })
  const blob = res.data instanceof Blob ? res.data : new Blob([res.data])
  return URL.createObjectURL(blob)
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
    showFailToast(e.message)
  }
}
async function save() {
  if (!form.value.title.trim()) {
    showFailToast('请填写标题')
    return
  }
  if (!form.value.course_name) {
    showFailToast('请选择课程')
    return
  }
  if (!form.value.id && !picked.value) {
    showFailToast('请选择图片或文件')
    return
  }
  saving.value = true
  try {
    let fileID = form.value.file_id || 0
    if (picked.value) {
      const body = new FormData()
      body.append('file', picked.value)
      const uploaded = await http.post('/files', body)
      fileID = uploaded.id
    }
    const payload = {
      title: form.value.title.trim(),
      course_name: form.value.course_name,
      visibility: form.value.visibility,
      file_id: fileID || undefined,
    }
    if (form.value.id) {
      await http.put(`/student/notes/${form.value.id}`, payload)
    } else {
      await http.post('/student/notes', payload)
    }
    editing.value = false
    showSuccessToast('已保存')
    loadMine()
    loadShared()
  } catch (e) {
    showFailToast(e.message)
  } finally {
    saving.value = false
  }
}
async function toggleShare(n) {
  const next = n.visibility === 'class' ? 'private' : 'class'
  try {
    await http.put(`/student/notes/${n.id}`, { visibility: next })
    showSuccessToast(next === 'class' ? '已共享给选课同学' : '已转为私有')
    loadMine()
    loadShared()
  } catch (e) {
    showFailToast(e.message)
  }
}
async function del(n) {
  if (!confirm(`删除笔记「${n.title}」？`)) return
  try {
    await http.delete(`/student/notes/${n.id}`)
    loadMine()
    loadShared()
  } catch (e) {
    showFailToast(e.message)
  }
}
async function like(n) {
  try {
    const dto = await http.post(`/notes/${n.id}/like`)
    Object.assign(n, dto)
  } catch (e) {
    showFailToast(e.message)
  }
}
async function loadCourses() {
  try {
    const data = await http.get('/student/timetable')
    const names = [...new Set((data.items || []).map((e) => e.course_name).filter(Boolean))]
    courses.value = names
  } catch {
    courses.value = []
  }
}
onMounted(() => {
  loadShared()
  loadMine()
  loadCourses()
})
</script>

<style scoped>
.page { padding: 8px 14px 110px; }
.list { display: grid; gap: 10px; }
.note { padding: 12px 14px; border-radius: 12px; }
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
.vtag {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
  background: var(--card-2);
  color: var(--mute);
}
.vtag.cls { background: rgba(43, 138, 62, 0.12); color: var(--ok); }
.excerpt { margin: 8px 0 0; color: var(--mute); font-size: 13px; line-height: 1.6; }
.note footer { display: flex; align-items: center; gap: 12px; margin-top: 8px; }
.who { color: var(--mute); font-size: 11px; margin-right: auto; }
.act {
  border: 0;
  background: transparent;
  color: var(--primary);
  font-size: 12px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.act.on { color: #e25563; }
.act.del { color: var(--danger); }
.act i { font-style: normal; }
.fab { position: fixed; right: 18px; bottom: 84px; z-index: 20; }
.course, .file-pick {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 8px 16px;
  font-size: 14px;
}
.course select, .file-pick {
  flex: 1;
  min-height: 36px;
}
.file-pick input { display: none; }
.file-pick span {
  flex: 1;
  padding: 8px 12px;
  border-radius: 8px;
  background: var(--card-2);
  color: var(--primary);
}
.thumb, .shot { width: 100%; max-height: 280px; object-fit: contain; border-radius: 10px; margin: 8px 0; background: var(--card-2); }
.doc { width: 100%; height: 420px; border: 0; border-radius: 10px; margin: 8px 0; background: #fff; }
.file-row {
  display: block;
  width: 100%;
  margin: 8px 0;
  padding: 8px 12px;
  border: 0;
  border-radius: 8px;
  background: var(--card-2);
  color: var(--primary);
  text-align: left;
  cursor: pointer;
}
.editor { padding: 18px 6px 14px; display: grid; gap: 4px; }
.editor h3 { margin: 0 0 8px 14px; }
.editor-foot { padding: 10px 14px; }
.reader { height: 100%; box-sizing: border-box; padding: 18px 18px 26px; overflow-y: auto; }
.reader h3 { margin: 0 0 4px; }
.reader .meta { color: var(--mute); font-size: 12px; margin: 0 0 10px; }
.reader .body {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  line-height: 1.8;
  font-size: 14px;
}
.hint { color: var(--mute); text-align: center; padding: 20px 0; }
</style>
