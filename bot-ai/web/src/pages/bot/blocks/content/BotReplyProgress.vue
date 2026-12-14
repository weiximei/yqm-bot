<script setup lang="ts">
/** Bot 私有的单条活动回复状态栏。停止只针对这一执行，服务器终态由父级处理。 */
import { LoaderCircle } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import BotIcon from '../shared/BotIcon.vue'

/** 父级提供停机请求状态和可区分回复的无障碍标签。 */
defineProps<{
  /** 有有效的回复控制入口时可请求停止，默认隐藏按钮。 */ canStop?: boolean
  /** 已请求停止但尚未收到本条回复终态，默认未请求。 */ stopping?: boolean
  /** 正等待用户处理本次授权或问答，默认正在执行。 */ waiting?: boolean
  /** 停止按钮的可访问名称，群聊时包含回复者名称。 */ stopLabel: string
}>()

/** 用户操作只传出停止意图，不把发出请求当作已停止。 */
const emit = defineEmits<{
  /** 停止当前组件所属的回复。 */ stop: []
}>()
</script>

<template>
  <div class="mb-2 flex min-h-7 flex-wrap items-center justify-between gap-2">
    <p class="flex items-center gap-2 text-xs leading-[18px] text-muted-foreground" role="status">
      <LoaderCircle
        v-if="stopping || !waiting"
        :size="16"
        :stroke-width="1.5"
        aria-hidden="true"
        class="motion-safe:animate-spin"
      />
      <span>{{ stopping ? '正在停止…' : waiting ? '等待你确认' : '处理中' }}</span>
    </p>
    <Button
      v-if="canStop"
      type="button"
      size="sm"
      variant="ghost"
      class="h-7 bg-danger/15 text-xs text-danger hover:bg-danger/25 hover:text-danger"
      :disabled="stopping"
      :aria-label="stopLabel"
      :aria-busy="stopping"
      @click="emit('stop')"
    >
      <BotIcon name="action-stop" :size="16" />
      {{ stopping ? '正在停止…' : '停止' }}
    </Button>
  </div>
</template>
