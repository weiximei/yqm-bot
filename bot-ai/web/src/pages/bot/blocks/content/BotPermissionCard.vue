<script setup lang="ts">
/** Bot 私有授权卡。只提交当前原生回复发来的选项，取消与停止由 Go 回收。 */
import { computed, onScopeDispose, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle
} from '@/components/ui/item'
import {
  NativeInputKind,
  NativePermissionChoice,
  sendNativeInput,
  type NativeQuestion,
  type NativeTarget
} from '@/services/native-conversation'
import BotIcon from '../shared/BotIcon.vue'

/** 按当前 Go 请求及归属回复展示，原工具命令不来自 DOM。 */
const props = defineProps<{
  /** Go 已编号的单次确认。 */ question: NativeQuestion
  /** 受理时确认的所属 Bot 会话与回复 ID。 */ target: NativeTarget
  /** 当前原任务的公开正文。 */ task: string
}>()
/** 当前卡片内的在途提交。 */
let pending: AbortController | undefined
/** 同一请求只能有一次待返回动作。 */
const busy = ref(false)
/** 网络或过期请求的反馈。 */
const error = ref('')
/** 持久决定仅当 CLI 提供相应选项时出现。 */
const hasRememberedChoice = computed(() =>
  props.question.options.some(
    ({ permission }) =>
      permission === NativePermissionChoice.AllowAlways ||
      permission === NativePermissionChoice.RejectAlways
  )
)
onScopeDispose(() => pending?.abort())
watch(
  () => props.question.id,
  () => {
    pending?.abort()
    pending = undefined
    busy.value = false
    error.value = ''
  }
)

/** 交付本次明确的允许或拒绝，等待原流关闭授权。
 * @param index 当前授权快照中的选项索引。
 * @returns 请求结算或失败后返回。
 */
async function decide(index: number): Promise<void> {
  if (busy.value || !props.question.options[index]) return
  const controller = new AbortController()
  pending = controller
  busy.value = true
  error.value = ''
  try {
    await sendNativeInput(
      props.target,
      {
        kind: NativeInputKind.Answer,
        questionId: props.question.id,
        answer: { selected: [index] }
      },
      controller.signal
    )
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '授权操作未确认'
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
</script>

<template>
  <section
    class="bot-permission-card grid gap-3"
    :aria-label="hasRememberedChoice ? '工具授权' : '一次性授权'"
  >
    <Item variant="outline" class="items-start" :aria-busy="busy">
      <ItemMedia variant="icon" class="text-warning">
        <BotIcon name="shield" :size="16" aria-hidden="true" />
      </ItemMedia>
      <ItemContent class="min-w-0">
        <ItemTitle class="max-w-full flex-wrap">
          需要你确认
          <span class="rounded-sm bg-warning/15 px-2 text-[11px] text-warning">待授权</span>
        </ItemTitle>
        <ItemDescription class="truncate text-xs" :title="task"
          >原任务 · {{ task }}</ItemDescription
        >
        <p class="mt-1 wrap-anywhere">{{ question.prompt }}</p>
        <p
          v-if="question.detail"
          class="text-xs break-all whitespace-pre-line text-muted-foreground"
        >
          {{ question.detail }}
        </p>
        <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      </ItemContent>
      <ItemActions class="basis-full flex-wrap sm:basis-auto">
        <Button
          v-for="(option, index) in question.options"
          :key="index"
          type="button"
          size="sm"
          :variant="
            option.permission === NativePermissionChoice.AllowOnce ||
            (!option.permission && index === 0)
              ? 'default'
              : 'outline'
          "
          :disabled="busy"
          class="bot-action h-auto min-h-8 whitespace-normal text-left"
          @click="decide(index)"
        >
          <BotIcon
            :name="
              option.permission === NativePermissionChoice.AllowOnce ||
              option.permission === NativePermissionChoice.AllowAlways ||
              (!option.permission && index === 0)
                ? 'action-check'
                : 'action-cancel'
            "
            :size="16"
          />
          <span>
            {{ option.label }}
            <small v-if="option.description" class="block text-muted-foreground">{{
              option.description
            }}</small>
          </span>
        </Button>
      </ItemActions>
    </Item>
    <p class="flex items-center gap-2 text-xs text-muted-foreground">
      <BotIcon name="shield" :size="16" />{{
        hasRememberedChoice ? '持久授权的范围以 CLI 提供的说明为准。' : '此决定仅适用于当前操作。'
      }}
    </p>
  </section>
</template>
