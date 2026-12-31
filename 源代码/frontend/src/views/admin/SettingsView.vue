<template>
  <div>
    <PageHead kicker="管理员 · 参数" title="统计周期" note="只接受 5 到 10 分钟，改完只影响尚未切开的下一窗。" />
    <div class="kpi-row">
      <KpiCard label="当前周期" :value="`${hint} 分钟`" hint="正在生效" />
      <KpiCard label="允许范围" value="5–10" hint="超出无法保存" />
    </div>
    <section class="paper period">
      <p>调整后，进行中的当前窗口不会立刻切断，下一窗才按新周期切片。</p>
      <div class="row">
        <el-input-number v-model="minutes" :min="5" :max="10" />
        <el-button type="primary" @click="save">保存</el-button>
      </div>
    </section>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import KpiCard from '../../components/KpiCard.vue'

const minutes = ref(5)
const hint = ref(5)

async function load() {
  const data = await http.get('/admin/settings/stat-period')
  minutes.value = data.minutes
  hint.value = data.minutes
}
async function save() {
  if (minutes.value < 5 || minutes.value > 10) {
    ElMessage.error('周期必须在 5–10')
    return
  }
  const data = await http.put('/admin/settings/stat-period', { minutes: minutes.value })
  hint.value = data.minutes
  ElMessage.success('已保存')
}
onMounted(load)
</script>

<style scoped>
.kpi-row { grid-template-columns: repeat(2, minmax(0, 1fr)); margin-bottom: 16px; }
.period { padding: 28px; }
.period p { margin: 0 0 16px; color: var(--mute); line-height: 1.6; }
.row { display: flex; align-items: center; gap: 12px; }
</style>
