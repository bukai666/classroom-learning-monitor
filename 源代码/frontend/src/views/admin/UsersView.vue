<template>
  <div>
    <PageHead kicker="管理员 · 账号" title="用户管理" note="学生九字段同在一张表单：编号、学号、姓名、年龄、性别、年级、班级、专业、联系方式。">
      <el-button type="primary" @click="open()">新增{{ roleLabel }}</el-button>
    </PageHead>

    <section class="paper filter-bar">
      <el-tabs v-model="role" @tab-change="load">
        <el-tab-pane label="学生" name="student" />
        <el-tab-pane label="教师" name="teacher" />
        <el-tab-pane label="管理员" name="admin" />
      </el-tabs>
      <el-input v-model="keyword" clearable placeholder="搜索编号或姓名" style="width: 220px" />
    </section>

    <div class="paper table-wrap">
      <div class="toolbar">
        <span>共 {{ shown.length }} 人</span>
      </div>
      <el-table :data="shown" style="width: 100%" stripe>
        <el-table-column prop="login_name" label="编号/学号" min-width="120" />
        <el-table-column prop="name" label="姓名" width="120" />
        <el-table-column prop="age" label="年龄" width="80" />
        <el-table-column prop="gender" label="性别" width="80" />
        <el-table-column prop="phone" label="联系方式" min-width="130" />
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="open(row)">编辑</el-button>
            <el-button size="small" type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
        <template #empty>没有匹配的用户。可切换角色或清空搜索。</template>
      </el-table>
    </div>

    <el-dialog v-model="show" :title="form.id ? '编辑用户' : '新增用户'" width="480px">
      <el-form label-width="96px">
        <el-form-item label="编号/学号"><el-input v-model="form.login_name" /></el-form-item>
        <el-form-item label="密码"><el-input v-model="form.password" type="password" :placeholder="form.id ? '不改请留空' : '新增必填'" /></el-form-item>
        <el-form-item label="姓名"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="年龄"><el-input-number v-model="form.age" :min="1" /></el-form-item>
        <el-form-item label="性别">
          <el-select v-model="form.gender" style="width: 160px">
            <el-option label="男" value="男" />
            <el-option label="女" value="女" />
          </el-select>
        </el-form-item>
        <el-form-item label="联系方式"><el-input v-model="form.phone" /></el-form-item>
        <template v-if="role === 'student'">
          <el-form-item label="年级"><el-input v-model="form.grade" /></el-form-item>
          <el-form-item label="班级">
            <el-select v-model="form.class_id" placeholder="选择班级" style="width: 100%">
              <el-option v-for="c in classes" :key="c.id" :label="`${c.grade} ${c.name}`" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="专业"><el-input v-model="form.major" /></el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="show = false">取消</el-button>
        <el-button type="primary" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'

const role = ref('student')
const items = ref([])
const classes = ref([])
const keyword = ref('')
const show = ref(false)
const form = reactive({
  id: null, login_name: '', password: '', name: '', age: 18, gender: '男',
  phone: '', grade: '2023级', class_id: 1, major: '软件工程',
})
const roleLabel = computed(() => ({ student: '学生', teacher: '教师', admin: '管理员' }[role.value]))
const shown = computed(() => {
  const q = keyword.value.trim()
  if (!q) return items.value
  return items.value.filter((u) => `${u.login_name}${u.name}`.includes(q))
})

async function load() {
  try {
    items.value = (await http.get('/admin/users', { params: { role: role.value } })).items || []
    classes.value = (await http.get('/admin/classes')).items || []
  } catch (e) {
    ElMessage.error(e.message || '加载用户失败')
  }
}
function open(row) {
  Object.assign(form, {
    id: row?.id || null, login_name: row?.login_name || '', password: '',
    name: row?.name || '', age: row?.age || 18, gender: row?.gender || '男',
    phone: row?.phone || '', grade: row?.grade || '2023级',
    class_id: row?.class_id || classes.value[0]?.id || 1,
    major: row?.major || '软件工程',
  })
  show.value = true
}
async function save() {
  try {
    const payload = { ...form, role: role.value }
    if (form.id) await http.put(`/admin/users/${form.id}`, payload)
    else await http.post('/admin/users', payload)
    show.value = false
    ElMessage.success('已保存')
    await load()
  } catch (e) {
    ElMessage.error(e.message || '保存失败')
  }
}
async function remove(row) {
  try {
    await ElMessageBox.confirm(`确认删除「${row.name}」？此操作不可恢复。`, '删除用户', {
      type: 'warning',
      confirmButtonText: '删除',
    })
    await http.delete(`/admin/users/${row.id}`)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    if (e === 'cancel' || e === 'close') return
    ElMessage.error(e.message || '删除失败')
  }
}
onMounted(load)
</script>

<style scoped>
.filter-bar { display: block; padding: 8px 16px 12px; }
.table-wrap { margin-top: 12px; padding: 0 0 8px; }
.toolbar span { color: var(--mute); font-size: 13px; }
</style>
