<script setup lang="ts">
/** 需求修订的差异核对。版本与建议稿来自服务端，明确采用才保存原用例的新版本。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { RequirementResult, type RequirementPoint } from '@/services/requirement-chat'
import { TestSource, type TestAsset } from '@/services/testing-types'

/** 等候或已读取的两份资产由需求页面持有。 */
const props = defineProps<{
  /** 正在查看的规则，空表示关闭。 */ point?: RequirementPoint
  /** 原用例。 */ original?: TestAsset
  /** 建议草稿。 */ draft?: TestAsset
  /** 当前请求或采用正在处理。 */ busy: boolean
  /** 结果读取或确认失败。 */ error: string
}>()
/** 预览与保存动作交还页面，弹窗不直接写入。 */
const emit = defineEmits<{
  /** 关闭并返回测试点。 */ close: []
  /** 打开完整资产编辑。 */ edit: [asset: TestAsset]
  /** 核对完成后保存原用例新版本。 */ apply: [draftRevision: number]
}>()
/** 原用例优先展示正式运行定义。 */
const previous = computed(
  () =>
    props.original?.current?.definition ??
    props.original?.versions.at(-1)?.definition ??
    props.original?.draft
)
/** 展示实际提交确认的工作台。 */
const correctionLabel = computed(() => {
  switch (props.point?.correctionKind) {
    case TestSource.Agent:
      return 'Agent'
    case TestSource.Bot:
      return 'Bot'
    default:
      return '开发会话'
  }
})
</script>

<template>
  <Dialog
    :open="!!point"
    @update:open="
      (value) => {
        if (!value) emit('close')
      }
    "
  >
    <DialogContent class="max-h-[84dvh] overflow-auto sm:max-w-[720px]">
      <DialogTitle>{{ original ? '查看用例差异' : '用例草稿' }}</DialogTitle>
      <DialogDescription>{{ point?.title }}</DialogDescription>
      <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <p v-else-if="!draft" role="status" class="text-xs text-muted-foreground">
        正在读取本机草稿…
      </p>
      <template v-else>
        <details
          v-if="point?.correctionSource"
          class="rounded-md border bg-secondary p-2 text-xs"
          open
        >
          <summary class="cursor-pointer font-medium">{{ correctionLabel }} 确认原话</summary>
          <p class="mt-1 whitespace-pre-wrap break-words">{{ point.correctionSource }}</p>
        </details>
        <div class="grid gap-3 text-sm" :class="{ 'sm:grid-cols-2': previous }">
          <section
            v-if="previous"
            class="space-y-2 rounded-md border bg-card p-3"
            aria-label="当前用例"
          >
            <h3 class="font-medium">当前用例</h3>
            <p class="text-xs text-muted-foreground">{{ point?.priorExpected || previous.goal }}</p>
            <ol class="list-inside list-decimal space-y-1 text-xs">
              <li v-for="(step, index) in previous.steps" :key="index">
                {{ step.name || step.target }}
              </li>
            </ol>
          </section>
          <section class="space-y-2 rounded-md border bg-card p-3" aria-label="修改草稿">
            <h3 class="font-medium">{{ draft.draft.name }}</h3>
            <p class="text-xs text-muted-foreground">{{ point?.expected || draft.draft.goal }}</p>
            <ol class="list-inside list-decimal space-y-1 text-xs">
              <li v-for="(step, index) in draft.draft.steps" :key="index">
                {{ step.name || step.target
                }}<span v-if="step.value" class="text-muted-foreground"> · {{ step.value }}</span>
              </li>
            </ol>
            <p v-if="point?.result === RequirementResult.Incomplete" class="text-xs text-warning">
              请在编辑器补齐草稿缺项。
            </p>
          </section>
        </div>
        <footer class="flex flex-wrap justify-end gap-2">
          <Button variant="outline" size="sm" @click="emit('edit', draft)">{{
            original ? '编辑修改草稿' : '打开编辑器'
          }}</Button>
          <Button
            v-if="original"
            size="sm"
            :disabled="busy || point?.result === RequirementResult.Incomplete"
            @click="emit('apply', draft.revision)"
            >保存为新版本</Button
          >
        </footer>
      </template>
    </DialogContent>
  </Dialog>
</template>
