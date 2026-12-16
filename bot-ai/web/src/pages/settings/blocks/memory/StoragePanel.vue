<script setup lang="ts">
/** 设置私有数据与存储页。展示占用和保护规则，委托维护区独立确认操作，无对外事件。 */
import MaintenancePanel from './MaintenancePanel.vue'
import { onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { SpaceSchema, memoryRead, type Space } from '@/services/memory'
/** 最新完整响应。 */
const data = shallowRef<Space>()
/** 磁盘统计中避免重复扫描。 */
const loading = ref(false)
/** 当前查询失败提示。 */
const error = ref('')
/** 退出设置取消扫描。 */
const controller = new AbortController()
/** 按用户请求刷新统计。
 * @returns 完成后展示新统计或失败提示。
 */
async function refresh() {
  loading.value = true
  error.value = ''
  try {
    const value = await memoryRead('memory/storage', SpaceSchema, controller.signal)
    if (!controller.signal.aborted) data.value = value
  } catch {
    if (!controller.signal.aborted) error.value = '无法统计，请稍后重试'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
/** 格式化字节，未知不能显示为零。
 * @param n 文件大小或负一。
 * @returns 带单位的可读值。
 */
function size(n: number) {
  return n < 0
    ? '未知'
    : n < 1024
      ? n + ' B'
      : n < 1048576
        ? (n / 1024).toFixed(1) + ' KiB'
        : (n / 1048576).toFixed(2) + ' MiB'
}
onMounted(refresh)
onScopeDispose(() => controller.abort())
</script>
<template>
  <section class="settings-card grid min-w-0 gap-3 p-4 text-sm wrap-anywhere">
    <template v-if="data">
      <h3>数据目录</h3>
      <p>{{ data.root }}</p>
      <p class="settings-caption">
        {{ new Date(data.at).toLocaleString() }} · {{ data.partial ? '部分统计' : '统计完成' }}
      </p>
      <p v-if="data.low" role="alert">
        {{
          data.critical
            ? '可用空间不足 256 MiB，已暂停非必要记忆写入。'
            : '可用空间不足 1 GiB，请及时释放空间。'
        }}
      </p>
      <div
        v-for="[label, value] in [
          ['所在卷可用', size(data.available)],
          ['SQLite 数据库', size(data.database)],
          ['其中记忆正文和版本', size(data.memory)],
          ['其中聊天正文', size(data.chat)],
          ['其中附件', size(data.attachments)],
          ['其中记忆索引', size(data.index)],
          ['备份', size(data.backups)],
          ['日志', size(data.logs)],
          ['缓存', size(data.cache)],
          ['模型包', size(data.models)],
          ['其他文件', size(data.files)],
          ['库内可复用', size(data.reusable)]
        ]"
        :key="label"
        class="flex flex-wrap justify-between gap-2"
      >
        <span>{{ label }}</span><strong>{{ value }}</strong>
      </div>
      <h3>清理预览</h3>
      <p class="settings-caption">
        已过期且未绑定的上传共 {{ data.count }} 项，占库内约
        {{ size(data.expired) }}。清理前重新核对绑定状态。聊天、已绑定附件、Agent
        草稿、记忆和备份均受保护。库内分类为估算值，不重复计入文件大小。空闲页由 SQLite
        自动复用，无法直接释放为磁盘空间。
      </p>
    </template>
    <MaintenancePanel @changed="refresh" />
    <p v-if="error" role="alert">{{ error }}</p>
    <Button size="sm" variant="outline" :disabled="loading" @click="refresh">{{
      loading ? '统计中…' : '重新统计'
    }}</Button>
  </section>
</template>
