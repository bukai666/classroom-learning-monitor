<template>
  <div>
    <PageHead kicker="管理员 · 组织" title="课程与班级" note="课程名会进入历史查询，学生必须归属一个班级。" />
    <div class="grid">
      <section class="paper">
        <div class="toolbar">
          <h3>班级 · {{ classes.length }}</h3>
        </div>
        <el-form class="pad" label-position="top">
          <el-form-item label="年级"><el-input v-model="cls.grade" placeholder="如 2023级" /></el-form-item>
          <el-form-item label="班级名"><el-input v-model="cls.name" placeholder="如 软件2301" /></el-form-item>
          <el-form-item label="专业"><el-input v-model="cls.major" placeholder="如 软件工程" /></el-form-item>
          <el-button type="primary" @click="saveClass">新增班级</el-button>
        </el-form>
        <el-table :data="classes" style="width: 100%">
          <el-table-column prop="grade" label="年级" width="100" />
          <el-table-column prop="name" label="名称" />
          <el-table-column prop="major" label="专业" />
          <template #empty>还没有班级。先新增一个，再建学生账号。</template>
        </el-table>
      </section>
      <section class="paper">
        <div class="toolbar">
          <h3>课程 · {{ courses.length }}</h3>
        </div>
        <el-form class="pad" label-position="top">
          <el-form-item label="课程名"><el-input v-model="course.name" placeholder="如 软件工程" /></el-form-item>
          <el-form-item label="简介"><el-input v-model="course.description" placeholder="可选" /></el-form-item>
          <el-button type="primary" @click="saveCourse">新增课程</el-button>
        </el-form>
        <el-table :data="courses" style="width: 100%">
          <el-table-column prop="name" label="名称" />
          <el-table-column prop="description" label="简介" />
          <template #empty>还没有课程。教师开课前需要至少一门课。</template>
        </el-table>
      </section>
    </div>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'

const classes = ref([])
const courses = ref([])
const cls = reactive({ grade: '2023级', name: '', major: '软件工程' })
const course = reactive({ name: '', description: '' })

async function load() {
  try {
    classes.value = (await http.get('/admin/classes')).items || []
    courses.value = (await http.get('/admin/courses')).items || []
  } catch (e) {
    ElMessage.error(e.message || '加载失败')
  }
}
async function saveClass() {
  if (!cls.name) {
    ElMessage.error('请填写班级名')
    return
  }
  try {
    await http.post('/admin/classes', cls)
    cls.name = ''
    ElMessage.success('已新增班级')
    await load()
  } catch (e) {
    ElMessage.error(e.message || '新增失败')
  }
}
async function saveCourse() {
  if (!course.name) {
    ElMessage.error('请填写课程名')
    return
  }
  try {
    await http.post('/admin/courses', course)
    course.name = ''
    course.description = ''
    ElMessage.success('已新增课程')
    await load()
  } catch (e) {
    ElMessage.error(e.message || '新增失败')
  }
}
onMounted(load)
</script>

<style scoped>
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
h3 { margin: 0; font-size: 15px; }
.pad { padding: 8px 16px 4px; }
@media (max-width: 900px) {
  .grid { grid-template-columns: 1fr; }
}
</style>
