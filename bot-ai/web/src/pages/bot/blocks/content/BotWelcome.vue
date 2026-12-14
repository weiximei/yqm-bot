<script setup lang="ts">
import type { TestDevelopmentTask } from '@/services/testing-types'
/** Bot 首页的私有内容区，展示选中对话并在后台保留仍有工作的实例。空目录时提供新建入口。 */
import { Button } from '@/components/ui/button'
import type { BotEntry } from '../../types'
import type { HistoryLocation } from '@/services/conversation-history'
import { resolveGroupMembers } from '../../data'
import BotHistory from './BotHistory.vue'

/** 当前会话入口数据和加载结果均由首页提供。 */
defineProps<{
  /** 当前实际选中项的 ID，空时显示新建入口。 */ selectedId: string
  /** 选中或仍有在途工作的 Bot，空闲且未选中的 Bot 随即卸载。 */ bots: readonly BotEntry[]
  /** 服务目录，用于按群聊查找成员。 */ catalog: readonly BotEntry[]
  /** 工作台可见且窄屏侧栏未遮挡对话区。 */ visible: boolean
  /** 正在读取首屏或重试列表。 */ loading: boolean
  /** 加载错误，空串表示没有错误。 */ error: string
  /** 写入进行中。 */ busy: boolean
  /** Go 已定位的原 Bot 与会话，由对话区恢复。 */ historyLocation?: HistoryLocation
  /** 历史抽屉或公共设置是否打开。 */ overlayOpen: boolean
}>()
/** 欢迎区的可操作入口交给页面。 */
const emit = defineEmits<{
  /** 打开关联的共同测试任务。 */ testingTask: [value: TestDevelopmentTask]
  /** 打开测试项目接入。 */ testingProjects: []
  /** 打开全局测试设置。 */ testingSettings: []
  /** 新建助手。 */ create: []
  /** 重读列表。 */ retry: []
  /** 任一对话受理或结算后，请求刷新侧栏投影。 */ historyChanged: []
  /** 打开当前助手的配置。 */ configure: [botId: string]
  /** 打开公共 AI 设置。 */ openSettings: []
  /** 当前会话设置侧栏是否打开。 */ conversationPanel: [open: boolean]
}>()
</script>

<template>
  <main
    v-for="bot in bots"
    v-show="visible && bot.id === selectedId"
    :key="bot.id"
    :inert="!visible || bot.id !== selectedId"
    class="bot-main"
    aria-label="当前 Bot 会话"
  >
    <BotHistory
      :bot="bot"
      :members="resolveGroupMembers(bot, catalog)"
      :switching="busy"
      :visible="visible && bot.id === selectedId"
      :history-location="historyLocation?.botId === bot.id ? historyLocation : undefined"
      :overlay-open="overlayOpen"
      @changed="emit('historyChanged')"
      @configure="emit('configure', $event)"
      @open-settings="emit('openSettings')"
      @testing-task="emit('testingTask', $event)"
      @testing-projects="emit('testingProjects')"
      @testing-settings="emit('testingSettings')"
      @conversation-panel="bot.id === selectedId && emit('conversationPanel', $event)"
    />
  </main>
  <main
    v-if="!selectedId"
    class="bot-main items-center justify-center gap-4 px-4"
    aria-label="Bot 空列表"
  >
    <p class="text-[16px] font-medium">
      {{ loading ? '正在加载 Bot…' : error ? '无法加载 Bot' : '还没有 Bot' }}
    </p>
    <p v-if="error" role="alert" class="text-center text-[13px] text-danger">{{ error }}</p>
    <Button v-if="error" :disabled="loading" @click="emit('retry')">重新加载</Button>
    <Button v-else :disabled="loading || busy" @click="emit('create')">新建 Bot</Button>
  </main>
</template>
