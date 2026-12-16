<script setup lang="ts">
/** 会话和设置共用的按需流水。只在展开时读取，翻页按调用 ID 去重。 */
import { useMcpActors } from './useMcpActors'
import { ref, shallowRef, watch } from 'vue'
import { McpPhase, calls, mcpRead } from '@/services/mcp-center'
/** 父组件提供记录范围。 */
const props = defineProps<{
  /** 单轮 ID。 */ turn?: string
  /** 服务器 ID。 */ server?: string
}>()
/** 折叠时取消读取。 */
const open = ref(false)
/** 当前读取的游标，空值从头读取。 */
const cursor = ref('')
/** 请求状态。 */
const loading = ref(false)
/** 更早一页是否可能存在。 */
const more = ref(false)
/** 失败提示。 */
const error = ref(false)
/** 已读记录。 */
const rows = shallowRef<ReturnType<typeof calls.parse>>([])
/** 记录状态不代表报告正确性。 */
const labels: Record<McpPhase, string> = {
  [McpPhase.Selected]: '已选择',
  [McpPhase.Offered]: '已提供',
  [McpPhase.Pending]: '等待确认',
  [McpPhase.Denied]: '已拒绝',
  [McpPhase.Running]: '执行中',
  [McpPhase.Succeeded]: '调用成功',
  [McpPhase.Failed]: '调用失败',
  [McpPhase.Cancelled]: '已取消',
  [McpPhase.Unknown]: '结果待核对'
}
watch(
  () => [props.turn, props.server],
  () => {
    cursor.value = ''
    rows.value = []
  }
)
watch(
  () => [open.value, props.turn, props.server, cursor.value],
  async (_, __, cleanup) => {
    if (!open.value) return
    const ctl = new AbortController()
    cleanup(() => ctl.abort())
    loading.value = true
    error.value = false
    try {
      const params = new URLSearchParams({
        turn: props.turn ?? '',
        server: props.server ?? '',
        cursor: cursor.value
      })
      const page = await mcpRead('/calls?' + params, calls, ctl.signal)
      if (ctl.signal.aborted) return
      rows.value = cursor.value
        ? [...rows.value, ...page.filter((x) => !rows.value.some((v) => v.id === x.id))]
        : page
      more.value = page.length === 50
    } catch {
      if (!ctl.signal.aborted) error.value = true
    } finally {
      if (!ctl.signal.aborted) loading.value = false
    }
  }
)
/** 展开才读取，折叠时清理翻页位置。
 * @param event 原生详情切换事件。
 */
function toggle(event: Event) {
  if (event.target instanceof HTMLDetailsElement) {
    open.value = event.target.open
    if (!open.value) cursor.value = ''
  }
}
/** 当前执行者名称仅供核对，不作为授权目标。 */
const actorLabel = useMcpActors(() => open.value)
</script>
<template>
  <details class="my-1 min-w-0 text-xs text-muted-foreground" @toggle="toggle">
    <summary class="cursor-pointer">MCP 使用记录</summary>
    <p v-if="error" role="alert">读取失败，请重新展开</p>
    <p v-else-if="loading">读取中…</p>
    <p v-else-if="!rows.length">无记录</p>
    <ol class="max-h-64 space-y-2 overflow-auto py-2">
      <li v-for="row in rows" :key="row.id" class="break-all border-t pt-2">
        <strong class="text-foreground"
          >{{ row.name || row.serverId }} · {{ row.tools.join('、') }}</strong
        >
        · {{ labels[row.phase] }}
        <span v-if="row.revoked">（原许可已失效）</span>
        <span
          v-if="
            row.phase === McpPhase.Offered &&
            !more &&
            !rows.some(
              (x) =>
                x.attempt === row.attempt &&
                x.serverId === row.serverId &&
                x.phase !== McpPhase.Offered
            )
          "
          >，未调用</span
        >
        <div>
          {{ actorLabel(row.target) }} · {{ new Date(row.created).toLocaleString() }} ·
          {{ row.updated - row.created }} ms
        </div>
      </li>
    </ol>
    <button v-if="more" :disabled="loading" @click="cursor = rows.at(-1)?.id ?? ''">
      加载更早记录
    </button>
  </details>
</template>
