<script setup lang="ts">
/** AI 设置私有确认弹窗，显示 Go 确认的程序和参数或会丢弃的编辑。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { ProfileConfirmation, type ProfileDecision } from '../../composables/useNamedAIProfiles'

/** 工作台保留的待确认操作，空值关闭。 */
const decision = defineModel<ProfileDecision>()
/** 用户明确确认，父级才执行已经展示的操作。 */
const emit = defineEmits<{ /** 提交操作。 */ confirm: [] }>()
/** 当前确认对应的标题。 */
const title = computed(() => {
  if (decision.value?.action === ProfileConfirmation.Trust)
    return decision.value.challenge.launches.some(({ external }) => external)
      ? '信任并保存外部 CLI'
      : '确认连接环境变量'
  if (decision.value?.action === ProfileConfirmation.Remove) return '移除 AI 连接'
  return '重新读取 AI 设置'
})
/** 关闭时丢弃待确认请求，保留表单。
 * @param open Reka 更新后的弹窗状态。
 */
function updateOpen(open: boolean): void {
  if (!open) decision.value = undefined
}
</script>

<template>
  <Dialog :open="!!decision" @update:open="updateOpen">
    <DialogContent>
      <DialogTitle>{{ title }}</DialogTitle>
      <DialogDescription>
        {{
          decision?.action === ProfileConfirmation.Trust
            ? '请核对程序、启动参数和自定义变量。保存后，本机工具会在运行时读取这些设置。'
            : decision?.action === ProfileConfirmation.Remove
              ? `将从草稿移除「${decision.name}」。保存后，使用该连接的会话需要重新选择。`
              : '重新读取会丢弃本次未保存的连接配置和环境变量输入。'
        }}
      </DialogDescription>
      <ul
        v-if="decision?.action === ProfileConfirmation.Trust"
        class="grid max-h-52 gap-2 overflow-auto"
      >
        <li
          v-for="(launch, index) in decision.challenge.launches"
          :key="index"
          class="rounded-md bg-muted p-2"
        >
          <p>{{ launch.name }}</p>
          <code v-if="launch.command" class="text-xs break-all">{{ launch.command }}</code>
          <p v-for="(arg, position) in launch.args" :key="position" class="text-xs break-all">
            {{ position + 1 }}. {{ arg }}
          </p>
          <p v-if="launch.variables.length" class="text-xs break-all">
            环境变量 {{ launch.variables.join('、') }}
          </p>
        </li>
      </ul>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="updateOpen(false)">取消</Button>
        <Button @click="emit('confirm')">
          {{ decision?.action === ProfileConfirmation.Trust ? '信任并保存' : '确认' }}
        </Button>
      </div>
    </DialogContent>
  </Dialog>
</template>
