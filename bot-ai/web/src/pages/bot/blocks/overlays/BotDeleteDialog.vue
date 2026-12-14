<script setup lang="ts">
/** Bot 私有二次确认：识别点击目标和删除范围；不修改记录。父级复核后才关闭，失败保留原因。无插槽／公开方法。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { BotKind, type BotEntry } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'

/** 受控模态开关，取消／Esc 不提交。 */
const open = defineModel<boolean>('open', { required: true })
/** 目标与状态由页面控制，确认期间仍会更新。 */
const props = defineProps<{
  /** main 正在提交，禁止重复确认和关闭。 */ busy?: boolean
  /** 失效目标为空，仍展示错误和取消入口。 */ target?: BotEntry
  /** 群头像所需现有成员，单体为空。 */ members: readonly BotEntry[]
  /** 实时限制原因；空串表示本地示例允许确认。 */ reason: string
  /** 提交失败原因；不会乐观移除条目。 */ error: string
}>()
/** 群聊与助手对应不同删除范围。 */
const group = computed(() => props.target?.kind === BotKind.Group)
/** 最终确认交给页面，组件不执行 I/O。 */
const emit = defineEmits<{
  /** 请求复核并移除当前目标的列表入口。 */ confirm: []
}>()
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      overlay-class="bot-dialog-overlay"
      class="bot-portal bot-delete-dialog"
      :show-close-button="!busy"
    >
      <DialogTitle class="pr-8 text-sm font-medium leading-6">{{
        group ? '删除群聊' : '删除 Bot'
      }}</DialogTitle>
      <div v-if="target" class="flex min-w-0 items-center gap-3">
        <BotAvatar
          :kind="target.avatar"
          :size="32"
          :group="group ? members.map((member) => member.avatar) : []"
        />
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <p class="truncate text-[13px] font-medium leading-5">{{ target.name }}</p>
          <p class="text-[11px] leading-4 text-muted-foreground">
            {{ group ? '群聊' : '独立助手' }}
          </p>
        </div>
      </div>
      <DialogDescription class="text-xs leading-5">{{
        group
          ? '仅移除这个群聊入口，不删除成员 Bot。对话历史和本地文件会保留。'
          : '删除后，该 Bot 将从列表移除，无法再发起新任务。对话历史和本地文件会保留。'
      }}</DialogDescription>
      <p v-if="error || reason" role="alert" class="text-[12px] leading-5 text-danger">
        {{ error || reason }}
      </p>
      <div class="flex justify-end gap-2">
        <Button
          :disabled="busy"
          variant="outline"
          class="bot-delete-action gap-1 bg-muted"
          @click="open = false"
          ><BotIcon name="action-cancel" :size="16" />取消</Button
        >
        <Button
          class="bot-delete-action gap-1 bg-danger-bg text-danger hover:bg-danger-bg focus-visible:ring-danger"
          :disabled="busy || !!reason || !target"
          @click="emit('confirm')"
          ><BotIcon name="action-trash" :size="16" />{{ group ? '删除群聊' : '删除 Bot' }}</Button
        >
      </div>
    </DialogContent>
  </Dialog>
</template>

<style>
.bot-delete-dialog {
  width: min(400px, calc(100vw - 24px));
  max-width: none;
  max-height: calc(100dvh - 48px);
  overflow-y: auto;
  padding: 16px;
  gap: 12px;
  border-radius: 12px;
  background: var(--surface);
  box-shadow: var(--navigation-shadow);
}
.bot-delete-dialog [data-slot='dialog-close'] {
  top: 16px;
  right: 16px;
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
}
.bot-delete-action {
  height: 28px;
  font-size: 12px;
  padding: 0 var(--control-padding-x);
  font-weight: 500;
  line-height: 20px;
}
</style>
