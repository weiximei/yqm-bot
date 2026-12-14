<script setup lang="ts">
/** testing-action 命名插槽容纳当前会话的需求与测试触发器。Agent 私有项目上下文和单轮模型入口。持久化仍由连接设置和会话服务管理。 */
import { computed } from 'vue'
import { Plus, Settings, Archive, Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import ModelSwitcher from '@/components/business/conversation/ModelSwitcher.vue'
import type { ModelChoice } from '@/components/business/conversation/model-choice'
import { Effort, type AIPreferences } from '@/services/workbench-settings'
import { AgentSessionKind, type AgentConnection, type AgentSession } from '@/services/agent'
import { aiProviderLabels } from '@/pages/bot/data'
import AgentIcon from '../shared/AgentIcon.vue'

/** 当前项目与对话绑定的连接。 */
const props = defineProps<{
  /** 项目显示名。 */ name: string
  /** Go 验证的本机目录，临时会话为空串。 */ root: string
  /** 当前聊天，选择项目但未开标签时省略。 */ session?: AgentSession
  /** 当前连接目录项。 */ connection?: AgentConnection
  /** 当前项目中可打开新聊天的连接。 */ connections: AgentConnection[]
  /** 当前聊天前台可见且连接数据已就绪。 */ preload: boolean
  /** 新会话创建期间维持选择保护。 */ creating: boolean
  /** 执行中限制变化和归档。 */ running: boolean
  /** 是否展示会话动作。 */ hasProject: boolean
  /** 恢复请求在途时防止重复打开。 */ resumingTerminal: boolean
}>()
/** 供下一轮使用的模型偏好，未设置时采用服务端保存值。 */
const choice = defineModel<AIPreferences | undefined>({ required: true })
/** 交回页面打开标签、设置或历史。 */
const emit = defineEmits<{
  /** 新建标签。 */ create: []
  /** 打开 AI 设置。 */ settings: []
  /** 用另一条连接创建具备所选模型和思考等级的新聊天。 */ switchConnection: [value: ModelChoice]
  /** 确认归档当前聊天。 */ archive: []
  /** 切回或恢复当前终端归档。 */ resumeTerminal: []
}>()
/** 可切换的连接采用当前项目可新建的聊天目录。 */
const available = computed(() => props.connections.map(connectionChoice))
/** 当前聊天使用会话绑定的连接和页面给出的本地覆盖。 */
const active = computed<ModelChoice | undefined>(() => {
  const session = props.session
  if (!session) return undefined
  const preferences = choice.value ??
    props.connection?.preferences ?? { model: '', effort: Effort.Default }
  return {
    provider: session.provider,
    connectionId: session.connectionId || undefined,
    label: props.connection?.name || aiProviderLabels[session.provider],
    modelLabel: preferences.model || '工具默认',
    preferences
  }
})

/** 将 Agent 连接目录投影成公共选择器的候选项。
 * @param connection 当前项目已确认可用的连接。
 * @returns 带有默认模型和等级的连接选项。
 */
function connectionChoice(connection: AgentConnection): ModelChoice {
  return {
    provider: connection.provider,
    connectionId: connection.id || undefined,
    label: connection.name || aiProviderLabels[connection.provider],
    modelLabel: connection.preferences.model || '工具默认',
    preferences: connection.preferences
  }
}

/** 同连接直接应用，下个 CLI 的选项交给页面新建聊天。
 * @param next 已选连接及模型选项。
 */
function selectModel(next: ModelChoice): void {
  if (next.provider === active.value?.provider && next.connectionId === active.value?.connectionId)
    choice.value = next.preferences
  else emit('switchConnection', next)
}
</script>

<template>
  <header class="agent-project-header">
    <AgentIcon name="folder" :size="20" class="text-muted-foreground" />
    <div class="min-w-0 flex-1">
      <h2 class="truncate text-base leading-[26px] font-medium">{{ name }}</h2>
      <p class="truncate text-xs leading-5 text-muted-foreground" :title="root">
        {{ root || (session ? '本机临时目录' : '本地项目') }}
      </p>
    </div>
    <slot name="testing-action" />
    <template v-if="session?.kind === AgentSessionKind.Terminal">
      <span class="text-xs text-muted-foreground">终端历史 · 只读</span>
      <Button
        type="button"
        size="sm"
        variant="outline"
        :disabled="resumingTerminal"
        @click="emit('resumeTerminal')"
      >
        <Terminal />{{ resumingTerminal ? '正在恢复…' : '在终端继续' }}
      </Button>
    </template>
    <ModelSwitcher
      v-else-if="session && active"
      :key="session.id"
      :active="active"
      :connections="available"
      :preload="preload"
      :disabled="running || creating"
      :reset-label="choice ? '恢复连接默认' : undefined"
      foreign-action="在新标签使用"
      @change="selectModel"
      @reset="choice = undefined"
    />
    <DropdownMenu v-if="hasProject || session">
      <DropdownMenuTrigger as-child
        ><Button variant="ghost" type="button" size="icon" aria-label="项目与会话操作"
          ><AgentIcon name="more" /></Button
      ></DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem @select="emit('create')"><Plus />新建标签</DropdownMenuItem>
        <DropdownMenuItem @select="emit('settings')"><Settings />AI 设置</DropdownMenuItem>
        <DropdownMenuItem v-if="session" :disabled="running" @select="emit('archive')"
          ><Archive />归档当前对话</DropdownMenuItem
        >
      </DropdownMenuContent>
    </DropdownMenu>
  </header>
</template>

<style scoped>
.agent-project-header {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 12px;
  min-height: 72px;
  padding: 0 48px;
}
@media (max-width: 760px) {
  .agent-project-header {
    padding-inline: 16px;
  }
}
</style>
