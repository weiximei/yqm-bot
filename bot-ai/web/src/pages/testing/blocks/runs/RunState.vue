<script setup lang="ts">
/** AI 测试私有状态表示。文本始终可读，不依赖色彩区分。 */
import { computed } from 'vue'
import { TestOutcome } from '@/services/testing-types'
import { outcomeLabel } from '../../presentation'
/** 使用 Go 返回状态；没有运行时为空。 */
const props = defineProps<{ /** 已确认的状态。 */ status?: TestOutcome }>()
/** 状态使用通用主题业务色。 */
const tone = computed(() => {
  switch (props.status) {
    case TestOutcome.Passed:
      return 'text-success'
    case TestOutcome.Failed:
      return 'text-danger'
    case TestOutcome.Blocked:
      return 'text-warning'
    case TestOutcome.Running:
    case TestOutcome.Queued:
    case TestOutcome.Stopping:
      return 'text-primary'
    default:
      return 'text-muted-foreground'
  }
})
</script>

<template>
  <span class="inline-flex items-center gap-1.5 text-xs whitespace-nowrap" :class="tone">
    <span v-if="status" class="size-1.5 rounded-full bg-current" aria-hidden="true" />{{
      status ? outcomeLabel[status] : '—'
    }}
  </span>
</template>
