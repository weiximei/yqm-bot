<script setup lang="ts">
/** 命名 AI 连接私有程序字段。通过本机 Go 打开系统选择器；手填与选择共用 v-model。
 * 宿主按连接重建字段，离开时取消未完成的窗口请求。
 */
import { onScopeDispose, ref, useId } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { AiProvider } from '@/pages/bot/types'
import { chooseAIProgram } from '@/services/ai-profiles'

/** 当前草稿的品牌供 Go 校验。 */
const props = defineProps<{
  /** CLI 所属工具。 */ provider: AiProvider
}>()
/** 与父级共用的程序路径，空值时由 Go 查找兼容工具。 */
const command = defineModel<string>({ required: true })
/** 输入框和提示的无障碍关联。 */
const fieldId = useId()
/** 等待系统窗口返回时可取消本次选择。 */
const choosing = ref(false)
/** 选择失败后留在字段附近的提示。 */
const error = ref('')
/** 中止已打开的系统窗口请求。 */
let active: AbortController | undefined

onScopeDispose(() => active?.abort())

/** 打开系统选择器或取消当前等待。仅在选到通过 Go 验证的程序时更新草稿。
 * @returns 本次点击的请求处理已完成。
 */
async function selectProgram(): Promise<void> {
  if (active) {
    active.abort()
    return
  }
  const controller = new AbortController()
  active = controller
  choosing.value = true
  error.value = ''
  try {
    const path = await chooseAIProgram(props.provider, controller.signal)
    if (!controller.signal.aborted && path) command.value = path
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法选择本机程序'
  } finally {
    active = undefined
    choosing.value = false
  }
}
</script>

<template>
  <div class="grid min-w-0 gap-1 text-sm">
    <label :for="fieldId">CLI 可执行文件</label>
    <div class="flex min-w-0 gap-2">
      <Input
        :id="fieldId"
        v-model.trim="command"
        :aria-describedby="error ? `${fieldId}-error` : undefined"
        :disabled="choosing"
        maxlength="4096"
        placeholder="自动查找或填写本机绝对路径"
      />
      <Button variant="outline" type="button" @click="selectProgram">
        {{ choosing ? '取消选择' : '选择程序' }}
      </Button>
    </div>
    <p v-if="choosing" class="settings-caption" role="status">正在等待本机文件选择窗口…</p>
    <p v-if="error" :id="`${fieldId}-error`" class="settings-caption text-danger" role="alert">
      {{ error }}
    </p>
  </div>
</template>
