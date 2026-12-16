<script setup lang="ts">
/** 数据与存储私有维护区。策略、清理分开确认，清理结束后通知上级重新统计。 */
import { onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { maintenanceWrite, MaintenanceSchema, type Maintenance } from '@/services/learning'
import { memoryRead } from '@/services/memory'
/** 清理事务结束后请求刷新占用。 */
const emit = defineEmits<{ changed: [] }>()
/** 当前已复核的百项以内清理批次。 */
const view = shallowRef<Maintenance>()
/** 修改后的独立清理授权。 */
const automatic = ref(false)
/** 修改后的自动备份授权。 */
const backup = ref(false)
/** 禁止同时修改与清除。 */
const busy = ref(false)
/** 本次操作反馈。 */
const notice = ref('')
/** 当前预览或手动清理请求。 */
let current: AbortController | undefined
/** 离开后不再更新视图。 */
let disposed = false
/** 重新读取实际状态，过期计划必须重新确认。
 * @returns 读取结束或显示失败。
 */
async function refresh() {
  current = new AbortController()
  const { signal } = current
  busy.value = true
  try {
    const v = await memoryRead('memory/maintenance', MaintenanceSchema, signal)
    if (signal.aborted) return
    view.value = v
    automatic.value = v.automatic
    backup.value = v.backup
  } catch {
    if (!disposed) {
      view.value = undefined
      notice.value = '读取维护计划失败'
    }
  } finally {
    if (!disposed) busy.value = false
  }
}
/** 明确提交页面中的计划或清理授权，取消等待后再次确认数据库实际状态。
 * @param clean 真表示执行当前预览，假表示保存策略。
 * @returns 请求结束后刷新，错误不报成功。
 */
async function apply(clean: boolean) {
  const v = view.value
  if (!v || busy.value) return
  busy.value = true
  notice.value = ''
  current = clean ? new AbortController() : undefined
  try {
    await maintenanceWrite(
      v.version,
      automatic.value,
      backup.value,
      clean ? v.token : '',
      current?.signal ?? new AbortController().signal
    )
    if (!disposed) notice.value = clean ? '本批清理已提交' : '维护设置已保存'
  } catch (e) {
    if (!disposed)
      notice.value = current?.signal.aborted
        ? '已请求取消，请核对最近清理结果'
        : e instanceof Error
          ? e.message
          : '操作失败'
  }
  if (disposed) return
  await refresh()
  if (clean && !disposed) emit('changed')
}
onMounted(refresh)
onScopeDispose(() => {
  disposed = true
  current?.abort()
})
</script>
<template>
  <section class="memory-grid" aria-label="定期维护">
    <h3>定期维护</h3>
    <p v-if="notice" role="status">{{ notice }}</p>
    <template v-if="view">
      <div class="memory-row">
        <label for="auto-clean">空闲时清理到期上传</label
        ><Switch id="auto-clean" v-model="automatic" :disabled="busy" />
      </div>
      <div class="memory-row">
        <label for="auto-backup">每日自动备份</label
        ><Switch id="auto-backup" v-model="backup" :disabled="busy" />
      </div>
      <p class="settings-caption">
        清理每日最多 100 项。有数据变更时备份到本机，保留最近 7 份和 4
        个周备份。升级回退点不轮换。备份含聊天和记忆，遗忘不会修改旧副本。
      </p>
      <Button
        variant="outline"
        size="sm"
        :disabled="busy || (automatic === view.automatic && backup === view.backup)"
        @click="apply(false)"
        >保存维护设置</Button
      >
      <p>
        最近备份 {{ view.saved || '暂无' }} · 最近清理 {{ view.cleaned || '暂无' }} · 清理
        {{ view.removed }} 项
      </p>
      <p v-if="view.failed" role="alert">备份未完成，已有副本保留。</p>
      <p>本批可清理 {{ view.count }} 项，库内约 {{ view.bytes }} 字节。</p>
      <Button v-if="view.count" variant="outline" size="sm" :disabled="busy" @click="apply(true)"
        >确认清理本批过期上传</Button
      >
      <Button v-if="busy && current" variant="ghost" size="sm" @click="current?.abort()"
        >取消本次请求</Button
      >
    </template>
    <Button variant="ghost" size="sm" :disabled="busy" @click="refresh">刷新维护预览</Button>
  </section>
</template>
