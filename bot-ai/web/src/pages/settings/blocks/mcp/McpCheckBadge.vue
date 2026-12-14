<script setup lang="ts">
/** MCP 私有状态标记。读取最近检查及当前进度，没有操作回调或定时器。 */
import { computed } from 'vue'
import { McpCheckState, type McpCheck } from '@/services/mcp-servers'

/** 检查结果展示文案，与协议值分离。 */
const stateLabels: Record<McpCheckState, string> = {
  [McpCheckState.Available]: '可用',
  [McpCheckState.NeedsAuth]: '需认证',
  [McpCheckState.Unavailable]: '不可用'
}
/** 进度优先于上次完成的记录。 */
const props = defineProps<{
  /** 持久化的最新检查。 */ check?: McpCheck
  /** 当前正在等待检查返回。 */ checking?: boolean
}>()
/** 与实际检查相匹配的可见状态。 */
const label = computed(() =>
  props.checking ? '检查中' : props.check ? stateLabels[props.check.state] : '未检查'
)
</script>

<template>
  <span class="mcp-badge" :data-check="checking ? 'checking' : check?.state" role="status">{{
    label
  }}</span>
</template>
