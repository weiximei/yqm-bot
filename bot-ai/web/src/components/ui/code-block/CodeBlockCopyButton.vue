<script setup lang="ts">
/** 公共 Code Block 复制按钮。仅响应用户点击，并以可访问状态报告浏览器剪贴板结果。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { onScopeDispose, ref } from 'vue'
import { CheckIcon, CopyIcon } from '@lucide/vue'
import { useTimeoutFn } from '@vueuse/core'
import { Button, type ButtonVariants } from '@/components/ui/button'

defineOptions({ inheritAttrs: false })

/** 调用方提供要原样复制的文本及可选按钮样式。 */
const props = withDefaults(
  defineProps<
    PrimitiveProps & {
      /** 剪贴板中的原始文本，独立于高亮和行号。 */ value: string
      /** 项目按钮样式，默认 ghost。 */ variant?: ButtonVariants['variant']
      /** 项目按钮尺寸，默认 icon-xs。 */ size?: ButtonVariants['size']
      /** 附加类名，转发至按钮。 */ class?: HTMLAttributes['class']
    }
  >(),
  { as: 'button', variant: 'ghost', size: 'icon-xs' }
)

/** 复制成功时切换为确认图标。 */
const copied = ref(false)
/** 同一按钮的复制请求在完成前不可重复提交。 */
const pending = ref(false)
/** 最新复制结果，供可见提示和辅助技术读取。 */
const feedback = ref('')
/** 当前组件可否接收浏览器写入的异步结果。 */
let active = true
/** 两秒后清除反馈，由 VueUse 随作用域回收计时器。 */
const { start, stop } = useTimeoutFn(
  () => {
    copied.value = false
    feedback.value = ''
  },
  2000,
  { immediate: false }
)
onScopeDispose(() => {
  active = false
})

/** 写入点击时的代码快照，失败时保留正文并提示手动复制。
 * @returns 浏览器确认写入或失败提示已处理。
 */
async function copy(): Promise<void> {
  if (pending.value) return
  stop()
  copied.value = false
  feedback.value = ''
  pending.value = true
  try {
    await navigator.clipboard.writeText(props.value)
    if (!active) return
    copied.value = true
    feedback.value = '已复制代码'
  } catch {
    if (active) feedback.value = '无法访问剪贴板，可选中代码后手动复制'
  } finally {
    if (active) {
      pending.value = false
      start()
    }
  }
}
</script>

<template>
  <Button
    v-bind="$attrs"
    data-slot="code-block-copy-button"
    :data-copied="copied || undefined"
    :as="as"
    :as-child="asChild"
    type="button"
    :variant="variant"
    :size="size"
    :class="props.class"
    :aria-disabled="pending || undefined"
    :aria-label="copied ? '已复制代码' : '复制代码'"
    @click="copy"
  >
    <CheckIcon v-if="copied" aria-hidden="true" />
    <CopyIcon v-else aria-hidden="true" />
  </Button>
  <span :class="copied || !feedback ? 'sr-only' : 'text-xs text-muted-foreground'" role="status">
    {{ feedback }}
  </span>
</template>
