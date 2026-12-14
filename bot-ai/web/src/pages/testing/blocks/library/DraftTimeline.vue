<script setup lang="ts">
/** 生成面板私有阶段列表。阶段及时间来自 Go，离开时不持有订阅。 */
import { Check, Circle, CircleAlert, Clock } from '@lucide/vue'
import { TestDraftJobStatus, TestDraftStage, type TestDraftJob } from '@/services/testing-types'

defineProps<{
  /** 本轮已观察到的服务时间线。 */ job: TestDraftJob
}>()

/** 服务阶段的工作台文案。 */
const labels: Record<TestDraftStage, string> = {
  [TestDraftStage.Accepted]: '请求已受理',
  [TestDraftStage.References]: '准备参考',
  [TestDraftStage.WaitingModel]: '等待模型连接',
  [TestDraftStage.Generating]: 'AI 生成',
  [TestDraftStage.Validating]: '校验草稿',
  [TestDraftStage.Saving]: '保存草稿'
}
</script>

<template>
  <ol class="grid gap-2 text-xs" aria-label="服务端生成阶段">
    <li v-for="({ stage, at }, index) in job.stages" :key="stage" class="flex items-center gap-2">
      <Check
        v-if="index < job.stages.length - 1 || job.status === TestDraftJobStatus.Saved"
        class="size-4 text-success"
        aria-hidden="true"
      />
      <CircleAlert
        v-else-if="job.status === TestDraftJobStatus.Failed"
        class="size-4 text-danger"
        aria-hidden="true"
      />
      <Clock
        v-else-if="job.status === TestDraftJobStatus.Running"
        class="size-4 text-info"
        aria-hidden="true"
      />
      <Circle v-else class="size-4 text-muted-foreground" aria-hidden="true" />
      <span>{{ labels[stage] }}</span>
      <span
        v-if="index === job.stages.length - 1 && job.status === TestDraftJobStatus.Running"
        class="text-info"
        >进行中</span
      >
      <span
        v-if="index === job.stages.length - 1 && job.status === TestDraftJobStatus.Failed"
        class="text-danger"
        >失败</span
      >
      <time :datetime="at" class="ml-auto text-muted-foreground">{{
        new Date(at).toLocaleTimeString()
      }}</time>
    </li>
  </ol>
</template>
