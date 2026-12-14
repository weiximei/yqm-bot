<script setup lang="ts">
/** Bot 群聊私有头像栏。保持成员顺序，悬浮和键盘聚焦查询本机连接详情。 */
import { computed, ref, shallowRef, watch } from 'vue'
import { HoverCardContent, HoverCardRoot, HoverCardTrigger } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { readConversationSettings, SettingsConnection } from '@/services/conversation-settings'
import { readAIConnections } from '@/services/workbench-settings'
import { readAIProfiles } from '@/services/ai-profiles'
import { GroupQueueCause } from '@/services/group-dispatch'
import { aiProviderLabels, botProviderIcon } from '../../data'
import { BotActivityState, type BotActivity, type BotEntry } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'

/** 成员与正在处理的公开任务由 Bot 首页传入。 */
const props = defineProps<{
  /** 保持群成员配置中的顺序。 */ members: readonly BotEntry[]
  /** 当前窗口观察到的在途状态。 */ activity?: BotActivity
}>()
/** 连接修复通过公共设置完成。 */
const emit = defineEmits<{
  /** 请打开共享 AI 设置。 */ check: []
}>()
/** 当前打开详情的成员，空串代表没有打开。 */
const opened = ref('')
/** 已读到的连接快照，只有确认不可用才改变状态点。 */
const connections = shallowRef<ReadonlyMap<string, { model: string; available: boolean }>>(
  new Map()
)
/** 共享与命名连接的配置状态，失去连接时回退为待具体检查。 */
const availability = shallowRef<ReadonlyMap<string, boolean>>(new Map())
/** 详情中的读取状态与提示。 */
const loading = ref(false)
const failed = ref(false)
/** 只在工作成员详情打开时刷新秒级时长。 */
const clock = ref(Date.now())
watch(
  () => props.members.map((member) => member.id + ':' + member.version).join(','),
  async (_members, _previous, cleanup) => {
    connections.value = new Map()
    availability.value = new Map()
    if (!props.members.length) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    const [shared, named] = await Promise.allSettled([
      readAIConnections(controller.signal),
      readAIProfiles(controller.signal)
    ])
    if (controller.signal.aborted) return
    const snapshot = new Map<string, boolean>()
    for (const member of props.members) {
      if (member.connectionId && named.status === 'fulfilled')
        snapshot.set(
          member.id,
          !!named.value.profiles.find((item) => item.id === member.connectionId)?.enabled
        )
      else if (!member.connectionId && shared.status === 'fulfilled')
        snapshot.set(
          member.id,
          !!shared.value.connections.find((item) => item.provider === member.provider)?.enabled
        )
    }
    availability.value = snapshot
  },
  { immediate: true }
)

/** 取得当前成员的观察状态。
 * @param id 成员稳定身份。
 * @returns 在途任务优先于上次连接检查的状态。
 */
function state(id: string): BotActivityState {
  return (
    props.activity?.members.get(id)?.state ??
    ((connections.value.get(id)?.available ?? availability.value.get(id)) === false
      ? BotActivityState.Unavailable
      : BotActivityState.Idle)
  )
}

/** 群任务排队时，成员仍可能正在别处执行，应保留实际忙碌指示。
 * @param id 群成员稳定身份。
 * @returns 状态点要表达的实际活动。
 */
function indicator(id: string): BotActivityState {
  const current = props.activity?.members.get(id)
  return current?.queueCause === GroupQueueCause.Member ? BotActivityState.Running : state(id)
}

/** 群内排队与其他任务忙碌可以同时发生。
 * @param id 群成员稳定身份。
 * @returns 对头像和详情共用的状态说明。
 */
function statusLabel(id: string): string {
  return props.activity?.members.get(id)?.queueCause === GroupQueueCause.Member
    ? '忙碌，接力已排队'
    : labels[state(id)]
}

/** 只有当前活动详情展示计时。 */
const startedAt = computed(() => props.activity?.members.get(opened.value)?.startedAt)
watch(
  startedAt,
  (started, _previous, cleanup) => {
    if (!started) return
    clock.value = Date.now()
    const timer = setInterval(() => {
      clock.value = Date.now()
    }, 1000)
    cleanup(() => clearInterval(timer))
  },
  { immediate: true }
)

watch([opened, () => props.members], async ([id], _previous, cleanup) => {
  failed.value = false
  if (!id || !props.members.some((member) => member.id === id)) {
    loading.value = false
    return
  }
  const controller = new AbortController()
  cleanup(() => controller.abort())
  loading.value = true
  try {
    const view = await readConversationSettings(id, '', controller.signal)
    if (!controller.signal.aborted) {
      connections.value = new Map(connections.value).set(id, {
        model: view.model || (view.mode !== SettingsConnection.Unavailable ? '工具默认' : ''),
        available: view.mode !== SettingsConnection.Unavailable
      })
    }
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})

/** 更新指定头像详情的开关，旧浮层关闭时不会清掉刚打开的成员。
 * @param id 此头像对应的助手身份。
 * @param visible 是否打开详情。
 */
function toggle(id: string, visible: boolean): void {
  if (visible || opened.value === id) opened.value = visible ? id : ''
}

/** 键盘激活已确认不可用的头像时打开共享设置。
 * @param id 当前聚焦的成员身份。
 */
function activate(id: string): void {
  if (opened.value === id && (failed.value || state(id) === BotActivityState.Unavailable)) {
    toggle(id, false)
    emit('check')
  } else {
    toggle(id, true)
  }
}

/** 成员徽标使用稳定状态及中文描述。 */
const labels: Record<BotActivityState, string> = {
  [BotActivityState.Idle]: '空闲',
  [BotActivityState.Queued]: '排队中',
  [BotActivityState.Running]: '工作中',
  [BotActivityState.Waiting]: '等待确认',
  [BotActivityState.Unavailable]: '不可用'
}
</script>

<template>
  <div class="bot-group-members flex min-w-0 items-center gap-1" role="group" aria-label="群聊成员">
    <HoverCardRoot
      v-for="member in members"
      :key="member.id"
      :open="opened === member.id"
      :open-delay="200"
      :close-delay="140"
      @update:open="toggle(member.id, $event)"
    >
      <HoverCardTrigger as-child>
        <Button
          type="button"
          variant="ghost"
          class="bot-member-avatar relative size-12 shrink-0 rounded-xl p-1"
          :class="{ 'opacity-55': state(member.id) === BotActivityState.Unavailable }"
          :aria-label="member.name + '，' + statusLabel(member.id)"
          :aria-expanded="opened === member.id"
          @click="toggle(member.id, true)"
          @keydown.enter.prevent="activate(member.id)"
          @keydown.space.prevent="activate(member.id)"
          @focus="toggle(member.id, true)"
          @keydown.esc="toggle(member.id, false)"
        >
          <BotAvatar :kind="member.avatar" :size="40" />
          <span class="bot-member-dot" :data-activity="indicator(member.id)" aria-hidden="true" />
        </Button>
      </HoverCardTrigger>
      <HoverCardContent
        align="start"
        :side-offset="12"
        :collision-padding="8"
        class="bot-portal z-40 grid w-[300px] max-w-[calc(100vw-16px)] gap-3 rounded-xl border bg-muted p-4 shadow-lg"
        @keydown.esc="toggle(member.id, false)"
      >
        <div class="flex justify-between gap-2">
          <p class="truncate text-[16px] leading-[26px] font-medium">{{ member.name }}</p>
          <p class="shrink-0 text-[12px] text-muted-foreground">{{ statusLabel(member.id) }}</p>
        </div>
        <p class="flex items-center gap-2 text-[12px]">
          <BotIcon :name="botProviderIcon(member.provider)" :size="16" />{{
            aiProviderLabels[member.provider]
          }}
          <span class="min-w-0 truncate text-muted-foreground">{{
            connections.get(member.id)?.model
          }}</span>
        </p>
        <div v-if="activity?.members.has(member.id)" class="grid gap-1 border-t pt-3">
          <p class="text-xs text-muted-foreground">
            {{ state(member.id) === BotActivityState.Queued ? '排队任务' : '当前任务' }}
          </p>
          <p class="break-words text-[14px] leading-6">
            {{ activity.members.get(member.id)?.task }}
          </p>
          <p v-if="startedAt" class="text-xs text-muted-foreground">
            已工作 {{ Math.max(0, Math.floor((clock - startedAt) / 1000)) }} 秒
          </p>
        </div>
        <p v-if="loading" role="status" class="text-xs text-muted-foreground">正在检查连接…</p>
        <p v-if="failed" role="alert" class="text-xs text-danger">无法读取连接状态</p>
        <Button
          v-if="failed || state(member.id) === BotActivityState.Unavailable"
          variant="outline"
          size="sm"
          @click="
            toggle(member.id, false);
            emit('check')
          "
          >检查连接</Button
        >
      </HoverCardContent>
    </HoverCardRoot>
  </div>
</template>

<style scoped>
.bot-member-avatar[aria-expanded='true'] {
  background: var(--muted);
}
.bot-member-dot {
  position: absolute;
  right: 3px;
  bottom: 4px;
  width: 13px;
  height: 13px;
  border: 2px solid var(--background);
  border-radius: 50%;
  background: var(--success);
}
.bot-member-dot[data-activity='running'],
.bot-member-dot[data-activity='queued'] {
  background: var(--primary);
}
.bot-member-dot[data-activity='running']::before {
  position: absolute;
  inset: -4px;
  border-radius: inherit;
  background: var(--primary);
  animation: bot-member-pulse 8.4s ease-in-out infinite;
  content: '';
}
.bot-member-dot[data-activity='waiting'] {
  background: var(--warning);
}
.bot-member-dot[data-activity='unavailable'] {
  background: var(--dim);
}
@keyframes bot-member-pulse {
  0%,
  19.05% {
    opacity: 0.08;
  }
  9.52% {
    opacity: 0.3;
  }
  28.57%,
  100% {
    opacity: 0.19;
  }
}
@media (prefers-reduced-motion: reduce) {
  .bot-member-dot[data-activity='running']::before {
    animation: none;
    opacity: 0.19;
  }
}
</style>
