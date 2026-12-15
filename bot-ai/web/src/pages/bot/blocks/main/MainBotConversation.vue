<script setup lang="ts">
/** Bot 首页私有主对话区块。管理发送草稿、下游目标和停止操作，消息及页游标由首页提供。 */
import { nextTick, onScopeDispose, ref, watch } from 'vue'
import { Message, MessageAvatar, MessageContent } from '@/components/ui/message'
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerViewport,
  provideMessageScroller
} from '@/components/ui/message-scroller'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import logo from '@/assets/brand/yqmtoat.png'
import { Button } from '@/components/ui/button'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import ChatReplyBody from '@/components/business/conversation/ChatReplyBody.vue'
import BotComposerFooter from '../content/BotComposerFooter.vue'
import BotReplyProgress from '../content/BotReplyProgress.vue'
import BotUserMessageBubble from '../content/BotUserMessageBubble.vue'
import { formatActivity } from '../../data'
import { listBotConversations } from '@/services/bots'
import {
  MainBotPhase,
  sendMainBot,
  stopMainBot,
  type MainBotStep,
  type MainBotTurn
} from '@/services/main-bot'
import type { BotEntry, BotHistoryConversation } from '../../types'
import MainBotTask from './MainBotTask.vue'

/** 显示状态和标识由页面提供。 */
const props = defineProps<{
  /** 主对话标题。 */ name: string
  /** 可见时才跟随滚动。 */ visible: boolean
  /** 已加载的持久消息。 */ turns: readonly MainBotTurn[]
  /** 独立执行 Bot 候选。 */ targets: readonly BotEntry[]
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
/** 未指定助手时由主 Bot 分配。 */
const automaticTarget = 'automatic-target'
/** 用户显式选择的目标 Bot，默认自动分配。 */
const targetId = ref(automaticTarget)
/** 选择新会话时使用的客户端选项值。 */
const newThread = 'new-conversation'
/** 使用目标当前会话的界面选项。 */
const currentThread = 'current-conversation'
/** 目标下的已选会话，默认使用当前会话。 */
const threadId = ref(currentThread)
/** 目标的现有会话。 */
const threads = ref<BotHistoryConversation[]>([])
/** 本次客户端动作的错误。 */
const actionError = ref('')
/** 请求尚未确认受理时禁止重复点击。 */
const sending = ref(false)
/** 停止已请求但未确认终态的轮次。 */
const stopping = ref(new Set<string>())
/** 复用 Bot 消息视口的阅读位置和自动跟随。 */
const { context: messageScrolling } = provideMessageScroller({
  get autoScroll() {
    return props.visible
  }
})
/** 组件卸载后取消网络读取。 */
const lifetime = new AbortController()
/** 网络受理未知时，一致的正文和目标继续使用首次请求 ID。 */
let requestIdentity: { fingerprint: string; id: string } | undefined

/** 当前轮次仍未结算时显示停止入口。
 * @param phase 服务确认的整体阶段。
 * @returns 是否处于可停止阶段。
 */
function isLive(phase: MainBotPhase): boolean {
  return [MainBotPhase.Queued, MainBotPhase.Running, MainBotPhase.Waiting].includes(phase)
}

/** 提交同一草稿一次，并在 Go 确认受理后清空。 */
async function send(): Promise<void> {
  const text = draft.value.trim()
  if (!text || sending.value) return
  sending.value = true
  actionError.value = ''
  const fingerprint = JSON.stringify([text, targetId.value, threadId.value])
  if (requestIdentity?.fingerprint !== fingerprint)
    requestIdentity = { fingerprint, id: crypto.randomUUID() }
  try {
    await sendMainBot(
      {
        requestId: requestIdentity.id,
        text,
        targetId: targetId.value === automaticTarget ? '' : targetId.value,
        conversationId:
          threadId.value === newThread || threadId.value === currentThread ? '' : threadId.value,
        newConversation: threadId.value === newThread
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
    if (!lifetime.signal.aborted)
      actionError.value = failure instanceof Error ? failure.message : '未确认主 Bot 已受理'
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

watch(targetId, async (id, _previous, cleanup) => {
  threadId.value = currentThread
  threads.value = []
  if (id === automaticTarget) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const items = await listBotConversations(id, controller.signal)
    if (!controller.signal.aborted) threads.value = items
  } catch (failure) {
    if (!controller.signal.aborted)
      actionError.value = failure instanceof Error ? failure.message : '无法读取目标会话'
  }
})
onScopeDispose(() => lifetime.abort())
</script>

<template>
  <main class="bot-main" aria-label="主 Bot 对话">
    <section class="bot-history">
      <header class="bot-history-toolbar flex-wrap gap-y-2 py-2">
        <h1 class="mr-auto min-w-0 truncate text-sm font-medium">{{ name }}</h1>
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <Select v-model="targetId">
            <SelectTrigger size="sm" class="w-auto max-w-40" aria-label="派发目标"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent class="bot-portal">
              <SelectItem :value="automaticTarget">主 Bot 决定</SelectItem>
              <SelectItem v-for="target in targets" :key="target.id" :value="target.id">{{
                target.name
              }}</SelectItem>
            </SelectContent>
          </Select>
          <Select v-if="targetId !== automaticTarget" v-model="threadId">
            <SelectTrigger size="sm" class="w-auto" aria-label="目标会话"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent class="bot-portal">
              <SelectItem :value="currentThread">当前会话</SelectItem>
              <SelectItem :value="newThread">新建会话</SelectItem>
              <SelectItem v-for="thread in threads" :key="thread.id" :value="thread.id"
                >对话 {{ thread.ordinal + 1 }}</SelectItem
              >
            </SelectContent>
          </Select>
        </div>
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
                  canCreateBot ? '新建 Bot 后即可派发任务。' : '发送消息，或选择一个 Bot 派发任务。'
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
                v-if="turn.reply || turn.steps?.length || isLive(turn.phase)"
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
          <BotComposerFooter
            :can-send="!!draft.trim() && !sending"
            :send-label="targetId === automaticTarget ? '发送消息' : '派发'"
          >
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
