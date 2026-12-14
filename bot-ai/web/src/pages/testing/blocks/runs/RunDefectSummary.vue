<script setup lang="ts">
/** 运行报告私有的摘要预览。以受控 open 管理读取及释放，在用户点击时写入系统剪贴板。 */
import { onScopeDispose, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { testing } from '@/services/testing'
import type { TestResult } from '@/services/testing-types'

const props = defineProps<{
  /** 对应的冻结运行。 */ runId: string
  /** 用户明确选择的失败坐标，省略时使用报告默认项。 */ step?: Pick<TestResult, 'batch' | 'index'>
}>()
/** 父级控制共享摘要预览的打开状态。 */
const open = defineModel<boolean>('open', { required: true })
/** 原样展示将写入剪贴板的摘要。 */
const summary = ref('')
/** 当前请求或复制失败的可见原因。 */
const error = ref('')
/** 剪贴板操作反馈，关闭时清空。 */
const copied = ref(false)
/** 粘贴权限受限时选择文本。 */
const field = ref<HTMLTextAreaElement>()
/** 每次切换报告或关闭时作废旧的剪贴板反馈。 */
let generation = 0
onScopeDispose(() => {
  generation++
})

watch(
  [open, () => props.runId, () => props.step],
  async ([visible, id, step], _previous, cleanup) => {
    generation++
    copied.value = false
    summary.value = ''
    error.value = ''
    if (!visible) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const result = await testing.defectSummary(id, controller.signal, step)
      if (!controller.signal.aborted) {
        const report = new URL(result.reportPath, window.location.origin)
        summary.value =
          report.origin === window.location.origin
            ? result.text + '\n本机报告与复测入口 ' + report.href
            : result.text
      }
    } catch (reason) {
      if (!controller.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取缺陷摘要。'
    }
  },
  { immediate: true }
)

/** 将预览写入剪贴板。浏览器拒绝时选中原文本。
 * @returns 已复制或显示手工复制的反馈。
 */
async function copy(): Promise<void> {
  const ticket = generation
  if (!summary.value) return
  try {
    await navigator.clipboard.writeText(summary.value)
    if (open.value && ticket === generation) {
      error.value = ''
      copied.value = true
    }
  } catch {
    if (open.value && ticket === generation) {
      error.value = '剪贴板不可用，已选中摘要，请手动复制。'
      field.value?.select()
    }
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="testing-dialog" :show-close-button="false">
      <DialogTitle>复制缺陷摘要</DialogTitle>
      <DialogDescription>确认下面的摘要后，可以复制给研发。</DialogDescription>
      <textarea
        v-if="summary"
        ref="field"
        :value="summary"
        readonly
        aria-label="缺陷摘要"
        class="min-h-52 w-full resize-y rounded-md border bg-background p-3 text-sm text-foreground"
      />
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <p v-else-if="copied" role="status" class="text-success">已复制缺陷摘要。</p>
      <p v-else-if="!summary" role="status" class="testing-muted">正在读取缺陷摘要…</p>
      <footer class="testing-dialog-actions">
        <Button variant="outline" @click="open = false">关闭</Button>
        <Button :disabled="!summary" @click="copy">复制摘要</Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>
