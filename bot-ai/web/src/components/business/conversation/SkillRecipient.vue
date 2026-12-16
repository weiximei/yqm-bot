<script setup lang="ts">
/** 技能设置中配置绑定范围的接收者选择器，只在用户展开时枚举目标，关闭后释放未完成读取。
 * @example
 * <SkillRecipient v-model="target" />
 */
import { computed, ref, shallowRef, watch } from 'vue'
import { listBotConversations } from '@/services/bots'
import { TargetKind } from '@/services/main-bot'
import { Button } from '@/components/ui/button'
import { centerRead, targetList, type DispatchTarget } from '@/services/skill-center'
/** 选定的派发对象，空值不改变原有规划。 */
const target = defineModel<DispatchTarget>()
/** 当前展开状态。 */
const open = ref(false)
/** 可用接收者。 */
const choices = shallowRef<ReturnType<typeof targetList.parse>>([])
/** 读取失败时提供显式关闭入口。 */
const error = ref('')
/** 保持一级选择与具体会话独立，避免指定会话后选项失配。 */
const base = computed({
  get: () =>
    choices.value.find(
      (x) =>
        x.target.ownerId === target.value?.ownerId &&
        x.target.memberIds?.[0] === target.value.memberIds?.[0]
    )?.target,
  set: (value: DispatchTarget | undefined) => {
    target.value = value
  }
})
/** 仅为已选目标读取会话列表。 */
const threads = shallowRef<Awaited<ReturnType<typeof listBotConversations>>>([])
watch(base, async (value, _, cleanup) => {
  threads.value = []
  if (!value || value.kind === TargetKind.Agent) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const list = await listBotConversations(value.ownerId, controller.signal)
    if (!controller.signal.aborted) threads.value = list
  } catch {
    if (!controller.signal.aborted) error.value = '会话读取失败，请重新选择'
  }
})
/** 保留已选成员身份，只有服务端确认的会话才可指定。 */
const thread = computed({
  get: () => target.value?.conversationId ?? '',
  set: (id: string) => {
    if (base.value) target.value = { ...base.value, conversationId: id || undefined }
  }
})
watch(open, async (show, _, cleanup) => {
  if (!show) {
    target.value = undefined
    return
  }
  const controller = new AbortController()
  cleanup(() => controller.abort())
  error.value = ''
  choices.value = []
  try {
    const result = await centerRead('/targets', targetList, controller.signal)
    if (!controller.signal.aborted) choices.value = result
  } catch {
    if (!controller.signal.aborted) error.value = '请检查本机服务是否支持技能中心'
  }
})
</script>
<template>
  <div class="flex min-w-0 flex-wrap items-center gap-2 text-xs">
    <Button type="button" size="sm" variant="ghost" :aria-expanded="open" @click="open = !open">{{
      open ? '取消指定' : '指定技能接收者'
    }}</Button>
    <select
      v-if="open"
      v-model="base"
      aria-label="技能接收者"
      class="max-w-64 rounded-md border border-border bg-background px-2 py-1 text-foreground"
    >
      <option :value="undefined">选择 Bot、群成员或 Agent</option>
      <option
        v-for="item in choices"
        :key="item.target.ownerId + (item.target.memberIds?.[0] ?? '')"
        :value="item.target"
      >
        {{ item.target.kind }} · {{ item.label }}
      </option>
    </select>
    <select
      v-if="open && threads.length"
      v-model="thread"
      aria-label="技能接收会话"
      class="max-w-full rounded border border-border bg-background px-2 py-1"
    >
      <option value="">当前默认会话</option>
      <option v-for="row in threads" :key="row.id" :value="row.id">
        会话 {{ row.ordinal + 1 }} · {{ row.messageCount }} 条消息
      </option>
    </select>
    <span v-if="error" role="alert">{{ error }}</span>
  </div>
</template>
