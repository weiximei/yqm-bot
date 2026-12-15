<script setup lang="ts">
/** Bot 首页私有主对话区块。管理发送草稿、本轮模型和停止操作，消息及页游标由首页提供。 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Message, MessageAvatar, MessageContent } from '@/components/ui/message'
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerViewport,
  provideMessageScroller
} from '@/components/ui/message-scroller'
import logo from '@/assets/brand/yqmtoat.png'
import { Button } from '@/components/ui/button'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import ChatReplyBody from '@/components/business/conversation/ChatReplyBody.vue'
import BotComposerFooter from '../content/BotComposerFooter.vue'
import BotReplyProgress from '../content/BotReplyProgress.vue'
import BotThinkingIndicator from '../content/BotThinkingIndicator.vue'
import BotUserMessageBubble from '../content/BotUserMessageBubble.vue'
import { formatActivity } from '../../data'
import {
  MainBotPhase,
  sendMainBot,
  stopMainBot,
  type MainBotStep,
  type MainBotTurn
} from '@/services/main-bot'
import type { BotModelChoice } from '../../types'
import MainBotModelMenu from './MainBotModelMenu.vue'
import MainBotTask from './MainBotTask.vue'

/** 显示状态和标识由页面提供。 */
const props = defineProps<{
  /** 主对话标题。 */ name: string
  /** 可见时才跟随滚动。 */ visible: boolean
  /** 已加载的持久消息。 */ turns: readonly MainBotTurn[]
  /** 普通 Bot 目录为空且可操作时，提供新建入口。 */ canCreateBot: boolean
  /** 读取历史失败说明。 */ error: string
  /** 可用的向前分页游标，0 表示没有旧记录。 */ before: number
  /** 是否正在加载更早的记录。 */ paging: boolean
  /** 发送或停止后读取一次服务快照。 */ refresh: () => Promise<void>
}>()
/** 页面协调历史加载、原始 Bot 会话定位及新建普通 Bot。 */
const emit = defineEmits<{
  /** 打开目标 Bot 的原会话。 */ locate: [step: MainBotStep]
  /** 读取更早消息。 */ older: []
  /** 打开设置，检查默认 AI 连接。 */ settings: []
  /** 打开工作台的新建 Bot 对话框。 */ create: []
}>()
/** 尚未发出的消息正文。 */
const draft = ref('')
/** 当前窗口的模型和思考等级覆盖项，缺省使用工作台默认值。 */
const modelChoice = shallowRef<BotModelChoice>()
/** 本次客户端动作的错误。 */
const actionError = ref('')
/** 请求尚未确认受理时禁止重复点击。 */
const sending = ref(false)
/** 本窗口发起但尚未出现在服务快照中的请求 ID。 */
const unseenTurns = ref(new Set<string>())
/** 停止已请求但未确认终态的轮次。 */
const stopping = ref(new Set<string>())
/** 输入框上方等待行的轮次 ID，涵盖受理前和收到可读内容前。 */
const thinkingTurnIds = computed(() => [
  ...unseenTurns.value,
  ...props.turns.filter((turn) => isLive(turn.phase) && !hasOutput(turn)).map(({ id }) => id)
])
/** 没有正文或任务明细时，给服务确认的异常终态保留可见反馈。 */
const emptyTurnStatus: Partial<Record<MainBotPhase, string>> = {
  [MainBotPhase.Failed]: '回复失败',
  [MainBotPhase.Interrupted]: '回复已中断',
  [MainBotPhase.Unknown]: '回复状态待确认'
}
/** 复用 Bot 消息视口的阅读位置和自动跟随。 */
const { context: messageScrolling } = provideMessageScroller({
  get autoScroll() {
    return props.visible
  }
})
/** 组件卸载后取消网络读取。 */
const lifetime = new AbortController()
/** 网络受理未知时，一致的正文和模型继续使用首次请求 ID。 */
let requestIdentity: { fingerprint: string; id: string } | undefined

/** 当前轮次仍未结算时显示停止入口。
 * @param phase 服务确认的整体阶段。
 * @returns 是否处于可停止阶段。
 */
function isLive(phase: MainBotPhase): boolean {
  return [MainBotPhase.Queued, MainBotPhase.Running, MainBotPhase.Waiting].includes(phase)
}

/** 判断主 Bot 服务快照是否包含可展示内容。
 * @param turn 服务已确认的用户轮次。
 * @returns 有主回复或任务明细时为 true。
 */
function hasOutput(turn: MainBotTurn): boolean {
  return !!(turn.reply?.trim() || turn.steps?.length)
}

watch(
  () => props.turns,
  (turns) => {
    for (const turn of turns) unseenTurns.value.delete(turn.id)
  },
  { flush: 'sync' }
)

/** 提交同一草稿一次，并在 Go 确认受理后清空。
 * @returns 消息受理并读回快照后结束；请求失败时保留草稿并展示原因。
 */
async function send(): Promise<void> {
  const text = draft.value.trim()
  if (!text || sending.value) return
  sending.value = true
  actionError.value = ''
  const choice = modelChoice.value
  const modelSelection = choice && {
    id: choice.connectionId ?? '',
    provider: choice.provider,
    preferences: choice.preferences
  }
  const fingerprint = JSON.stringify([text, modelSelection])
  if (requestIdentity?.fingerprint !== fingerprint)
    requestIdentity = { fingerprint, id: crypto.randomUUID() }
  const requestId = requestIdentity.id
  if (!props.turns.some((turn) => turn.id === requestId)) unseenTurns.value.add(requestId)
  try {
    await sendMainBot(
      {
        requestId,
        text,
        modelSelection
      },
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    if (draft.value.trim() === text) draft.value = ''
    requestIdentity = undefined
    await props.refresh()
    await nextTick()
    if (props.visible) messageScrolling.scrollToEnd()
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      unseenTurns.value.delete(requestId)
      actionError.value = failure instanceof Error ? failure.message : '未确认主 Bot 已受理'
    }
  } finally {
    if (!lifetime.signal.aborted) sending.value = false
  }
}

/** 请求停止本条计划，保持真实状态直至读回结算。
 * @param id 活动计划 ID。
 */
async function stop(id: string): Promise<void> {
  if (stopping.value.has(id)) return
  stopping.value.add(id)
  try {
    await stopMainBot(id, lifetime.signal)
    await props.refresh()
  } catch (failure) {
    if (lifetime.signal.aborted) return
    stopping.value.delete(id)
    actionError.value = failure instanceof Error ? failure.message : '无法确认停止请求'
  }
}

onScopeDispose(() => lifetime.abort())
</script>

<template>
  <main class="bot-main" aria-label="主 Bot 对话">
    <section class="bot-history">
      <header class="bot-history-toolbar flex-wrap gap-y-2 py-2">
        <h1 class="mr-auto min-w-0 truncate text-sm font-medium">{{ name }}</h1>
        <MainBotModelMenu
          v-model="modelChoice"
          :preload="visible"
          :disabled="sending"
          @settings="emit('settings')"
        />
      </header>

      <MessageScroller class="h-auto flex-1">
        <MessageScrollerViewport class="bot-message-scroll" aria-label="消息正文">
          <MessageScrollerContent class="bot-reading-column bot-history-transcript gap-6">
            <div v-if="error" class="bot-notice" role="alert">
              <span>{{ error }}</span>
              <Button size="sm" variant="outline" @click="props.refresh">重试</Button>
            </div>
            <div v-else-if="!turns.length" class="flex flex-col items-center gap-3 text-center">
              <p class="text-sm text-muted-foreground">
                {{
                  canCreateBot ? '新建 Bot 后即可派发任务。' : '发送消息，或在消息里指名派发任务。'
                }}
              </p>
              <Button v-if="canCreateBot" size="sm" variant="outline" @click="emit('create')">
                新建 Bot
              </Button>
            </div>
            <Button
              v-if="before"
              class="self-center"
              variant="outline"
              size="sm"
              :disabled="paging"
              @click="emit('older')"
            >
              {{ paging ? '正在加载…' : '更早的消息' }}
            </Button>
            <p v-if="turns[0]?.at" class="text-center text-[11px] leading-[18px] text-dim">
              {{ formatActivity(turns[0].at, true) }}
            </p>
            <template v-for="turn in turns" :key="turn.id">
              <MessageScrollerItem as-child :message-id="turn.id + ':user'">
                <Message
                  as="article"
                  align="end"
                  class="bot-history-message bot-history-user"
                  aria-label="你"
                >
                  <MessageContent class="bot-message-content gap-0">
                    <BotUserMessageBubble :body="turn.text" />
                  </MessageContent>
                </Message>
              </MessageScrollerItem>
              <MessageScrollerItem
                v-if="hasOutput(turn) || emptyTurnStatus[turn.phase]"
                as-child
                :message-id="turn.id + ':assistant'"
              >
                <Message as="article" class="bot-history-message" :aria-label="name">
                  <MessageAvatar class="bot-history-avatar self-start bg-transparent">
                    <img :src="logo" alt="" width="40" height="40" class="size-10 object-contain" />
                  </MessageAvatar>
                  <MessageContent class="bot-message-content gap-0">
                    <h3 class="mb-2 text-base leading-[26px] font-medium text-foreground">
                      {{ name }}
                    </h3>
                    <BotReplyProgress
                      v-if="isLive(turn.phase)"
                      can-stop
                      :stopping="stopping.has(turn.id)"
                      :waiting="
                        turn.steps?.some(
                          (step) =>
                            step.phase === MainBotPhase.Waiting && step.note?.includes('原对话')
                        )
                      "
                      stop-label="停止任务"
                      @stop="stop(turn.id)"
                    />
                    <ChatReplyBody v-if="turn.reply" :text="turn.reply" />
                    <p v-if="!hasOutput(turn)" role="status" class="text-sm text-muted-foreground">
                      {{ emptyTurnStatus[turn.phase] }}
                    </p>
                    <MainBotTask
                      v-for="step in turn.steps"
                      :key="step.id"
                      :step="step"
                      :show-instruction="step.text.trim() !== turn.text.trim()"
                      @locate="emit('locate', $event)"
                    />
                  </MessageContent>
                </Message>
              </MessageScrollerItem>
            </template>
          </MessageScrollerContent>
        </MessageScrollerViewport>
        <MessageScrollerButton />
      </MessageScroller>

      <p v-if="actionError" role="alert" class="bot-reading-column text-xs text-danger">
        {{ actionError }}
      </p>
      <div v-if="visible && thinkingTurnIds.length" class="bot-reading-column">
        <BotThinkingIndicator v-for="id in thinkingTurnIds" :key="id">
          <template #avatar>
            <img :src="logo" alt="" width="16" height="16" class="size-4 object-contain" />
          </template>
        </BotThinkingIndicator>
      </div>
      <form
        class="bot-reading-column bot-chat-composer"
        aria-label="主 Bot 输入"
        @submit.prevent="send"
      >
        <ConversationComposer>
          <ConversationTextInput
            v-model="draft"
            class="min-h-6 px-0 text-[13px] leading-5"
            aria-label="给主 Bot 发消息"
            placeholder="在这里输入消息…"
            rows="1"
            :maxlength="16000"
            @send="send"
          />
          <BotComposerFooter :can-send="!!draft.trim() && !sending">
            <Button
              v-if="turns.at(-1)?.reply?.includes('连接暂不可用')"
              type="button"
              size="sm"
              variant="ghost"
              @click="emit('settings')"
              >打开 AI 设置</Button
            >
          </BotComposerFooter>
        </ConversationComposer>
        <p class="flex justify-between gap-2 text-[11px] leading-[18px] text-dim">
          <span>Enter 发送 · Shift+Enter 换行</span>
          <span class="hidden sm:inline">草稿仅属于当前会话</span>
        </p>
      </form>
    </section>
  </main>
</template>
