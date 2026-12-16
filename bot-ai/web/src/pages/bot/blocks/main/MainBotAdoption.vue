<script setup lang="ts">
/** 主对话私有接管入口。打开时重新加载可用轮次，接管后发出权威消息与任务。 */
import { onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { readAdoptions, adoptTurn, type Adoption, type ConversationData } from '@/services/main-bot'
/** 仅向父级提交服务端已经持久化的变更。 */
const emit = defineEmits<{ /** 任务及接管回执。 */ accepted: [result: ConversationData] }>()
/** 是否显示选择弹窗。 */
const open = ref(false)
/** 当前列表按真实轮次区分同名目标。 */
const choices = shallowRef<Adoption[]>([])
/** 读取和接管期间阻止重复提交。 */
const busy = ref(false)
/** 本次弹窗的错误提示。 */
const error = ref('')
/** 关闭和卸载取消界面等待，已经受理的命令仍通过订阅回送。 */
let pending: AbortController | undefined
/** 关闭时释放读取与写入等待，防止旧请求影响下次打开。
 * @param value 当前弹窗可见性。
 */
function change(value: boolean): void {
  open.value = value
  if (!value) {
    pending?.abort()
    busy.value = false
  }
}
/** 打开时刷新候选，明确选择后才提交。
 * @param choice 选定轮次，省略则只读取。
 * @returns 成功读取或接管后更新界面，失败保留候选和错误。
 */
async function manage(choice?: Adoption): Promise<void> {
  if (busy.value) return
  if (!choice) {
    choices.value = []
    open.value = true
  }
  error.value = ''
  busy.value = true
  const controller = new AbortController()
  pending = controller
  try {
    if (choice) {
      const result = await adoptTurn(choice, controller.signal)
      if (controller.signal.aborted) return
      emit('accepted', result)
      change(false)
    } else {
      const items = await readAdoptions(controller.signal)
      if (!controller.signal.aborted) choices.value = items
    }
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取对话'
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
onScopeDispose(() => pending?.abort())
</script>
<template>
  <Button variant="ghost" size="sm" @click="manage()">接管对话</Button>
  <Dialog :open="open" @update:open="change">
    <DialogContent class="sm:max-w-md">
      <DialogHeader
        ><DialogTitle>接管对话</DialogTitle>
        <DialogDescription
          >选择正在执行的轮次。主 Bot
          会跟进进度、按任务规则处理可自动批准的请求，并可停止原任务。</DialogDescription
        >
      </DialogHeader>
      <div class="grid max-h-[50vh] gap-2 overflow-auto">
        <Button
          v-for="choice in choices"
          :key="choice.turnId"
          variant="outline"
          class="min-w-0 justify-start"
          :disabled="busy"
          @click="manage(choice)"
          ><span class="truncate">{{ choice.label }}</span></Button
        >
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
        <p v-else-if="busy || !choices.length" role="status" class="text-sm text-muted-foreground">
          {{ busy ? '处理中…' : '当前没有可接管的对话。' }}
        </p>
        <Button v-if="error" variant="ghost" :disabled="busy" @click="manage()">刷新列表</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>
