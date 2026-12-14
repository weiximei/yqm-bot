<script setup lang="ts">
/** AI 设置私有行内操作。失败时打开该连接详情，或只重新检查这一条。 */
import { ExternalLink, RefreshCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'

defineProps<{
  /** 连接名称，用来区分屏幕阅读器中的同名操作。 */
  name: string
  /** 详情是否已展开。 */
  expanded: boolean
  /** 等待当前批次结算时禁用重复检查。 */
  retryDisabled: boolean
}>()
const emit = defineEmits<{
  /** 展开或收起当前连接详情。 */
  details: []
  /** 重试当前连接的诊断。 */
  retry: []
}>()
</script>

<template>
  <Button
    variant="ghost"
    :aria-label="'查看详情 ' + name"
    :aria-expanded="expanded"
    @click="emit('details')"
  >
    <ExternalLink :size="16" :stroke-width="1.5" aria-hidden="true" />查看详情
  </Button>
  <Button
    variant="outline"
    :aria-label="'重试 ' + name"
    :disabled="retryDisabled"
    @click="emit('retry')"
  >
    <RefreshCw :size="16" :stroke-width="1.5" aria-hidden="true" />重试
  </Button>
</template>
