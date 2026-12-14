<script setup lang="ts">
/** 需求会话的私有分析进度行，显示实际章节计数并打开对应提交的章节详情。 */
import { BookOpen } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { RequirementProgress, RequirementResult } from '@/services/requirement-chat'

/** 单次提交的章节累计计数。默认由服务快照计算，已读和失败项互斥。 */
defineProps<{
  /** 已分析完成的章节数。 */ ready: number
  /** 当前需要重试的章节数。 */ failed: number
  /** 已登记的章节总数，大于零时显示。 */ total: number
}>()

/** 由消息区把章节详情请求路由到对应的提交。 */
const emit = defineEmits<{
  /** 用户请求查看本次提交的章节。 */ chapters: []
}>()
</script>

<template>
  <div class="flex flex-wrap items-center gap-2">
    <span
      class="requirement-tag"
      :data-result="failed ? RequirementResult.Failed : undefined"
      :data-progress="ready === total ? RequirementProgress.Ready : undefined"
    >
      已分析 {{ ready }} / {{ total }} 章
    </span>
    <Button size="xs" variant="ghost" @click="emit('chapters')"> <BookOpen />查看章节 </Button>
  </div>
  <p v-if="failed" class="text-xs text-warning">{{ failed }} 章读取失败，可查看章节后单独重试。</p>
  <p v-else-if="ready < total" class="text-xs text-muted-foreground">
    正在分析剩余章节，已读章节会保留在会话中。
  </p>
</template>
