<script setup lang="ts">
/** 对话菜单与本轮工具面板共用的服务器状态。父级提供当前范围不可用的原因，省略表示检查通过且有授权。
 * 只展示最近一次检查结果，不发起连接，无事件、插槽或公开方法。
 * @example
 * import McpStatusDot from '@/components/business/conversation/McpStatusDot.vue'
 * // <McpStatusDot :reason="server.reason" />
 */
import { computed } from 'vue'

/** 已转换为用户可读文案的可用性。 */
const props = defineProps<{
  /** 不可用原因，与本轮勾选状态无关。 */ reason?: string
}>()
/** 悬停和读屏使用同一份状态说明。 */
const label = computed(() =>
  props.reason ? '不可用 · ' + props.reason : '最近连接检查通过，当前对话可用'
)
</script>

<template>
  <span
    role="img"
    :aria-label="label"
    :title="label"
    class="ml-auto size-2 shrink-0 rounded-full"
    :class="reason ? 'bg-dim' : 'bg-connected'"
  />
</template>
