<script setup lang="ts">
/** Agent 私有项目标签组。管理可见标签、新建聊天和终端，溢出时使用工作台的横向细滚动条。
 * project-actions 插槽承载项目操作。
 */
import { computed, ref } from 'vue'
import { Bot, Settings, Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import AgentIcon from '../shared/AgentIcon.vue'
import AgentBrand from '@/components/business/conversation/AgentBrand.vue'
import SystemUsage from '@/components/business/workbench/SystemUsage.vue'
import { aiProviderLabels } from '@/pages/bot/data'
import { AgentSessionKind, type AgentConnection, type AgentSession } from '@/services/agent'
import { AgentTabKind } from '../../types'

/** 界面终端项，对应一个在本项目内启动的 PTY。 */
export interface AgentTerminalTab {
  /** 当前独立 PTY 进程的 UUID，恢复时由 Go 返回。 */ id: string
  /** 从历史继续时关联的归档 UUID，新终端与进程身份相同。 */ archiveId?: string
  /** 桌面重开时仅查找原进程，由服务确认存活或结束。 */ attachOnly?: boolean
  /** Go 已允许调用的工具连接标识和显示名。 */ connection: Pick<
    AgentConnection,
    'id' | 'provider' | 'name'
  >
  /** 已登记的项目 UUID 或空串。 */ workspaceId: string
  /** 已登记的本机路径，仅用于展示。 */ root: string
}

/** 可见项目标签与 Go 所报告的连接选项。 */
const props = defineProps<{
  /** 当前项目打开的聊天。 */ chats: AgentSession[]
  /** 当前项目打开的终端。 */ terminals: AgentTerminalTab[]
  /** 当前选中的聊天或终端。 */ selected: string
  /** 当前 UUID 指向终端屏幕，历史正文可与其共享同一 UUID。 */ terminalSelected: boolean
  /** 已配置的 CLI 连接。 */ connections: AgentConnection[]
  /** 页面可见时采集系统占用。 */ active: boolean
  /** 是否区分侧栏折叠。 */ collapsed: boolean
  /** 当前工作区是否为登记项目。 */ project: boolean
  /** 是否显示首次使用的精简工具栏。 */ empty: boolean
  /** 创建请求在途。 */ busy: boolean
}>()
/** 标签新增入口，页面可从侧栏发起打开。 */
const open = defineModel<boolean>('open', { required: true })
/** 页面负责项目和 Go 交互。 */
const emit = defineEmits<{
  /** 激活聊天。 */ chat: [id: string]
  /** 激活终端。 */ terminal: [id: string]
  /** 关闭聊天标签。 */ closeChat: [id: string]
  /** 确认结束终端。 */ closeTerminal: [id: string]
  /** 新建会话。 */ create: [connection: AgentConnection, kind: AgentTabKind]
  /** 打开公共 AI 设置。 */ settings: []
  /** 打开项目侧栏。 */ expand: []
}>()
/** 新建的标签类别。 */ const kind = ref(AgentTabKind.Chat)
/** 连接搜索词。 */ const query = ref('')
/** 当前类别与搜索词下可呈现的连接。 */
const result = computed(() =>
  props.connections.filter((item) =>
    (item.name || aiProviderLabels[item.provider])
      .toLocaleLowerCase()
      .includes(query.value.trim().toLocaleLowerCase())
  )
)

/** 该连接可以用于当前项目和类型。
 * @param item 连接能力快照。
 * @returns 用户可选择时为 true。
 */
function available(item: AgentConnection): boolean {
  if (kind.value === AgentTabKind.Terminal) return item.terminalAvailable
  return item.available && (!props.project || item.localWorkspace)
}

/** 当前会话所用连接的显示名。
 * @param item 会话摘要。
 * @returns 命名连接或品牌名。
 */
function label(item: AgentSession): string {
  const name =
    props.connections.find((value) => value.id && value.id === item.connectionId)?.name ||
    aiProviderLabels[item.provider]
  return item.kind === AgentSessionKind.Terminal ? name + ' · 终端历史' : name
}
</script>

<template>
  <div class="agent-titlebar" :class="{ 'agent-titlebar-collapsed': collapsed }">
    <Button
      v-if="collapsed"
      variant="ghost"
      size="icon"
      aria-label="展开项目侧栏"
      @click="emit('expand')"
      ><AgentIcon name="collapse"
    /></Button>
    <div class="agent-tabs scrollbar-visible scrollbar-slim" aria-label="Agent 会话标签">
      <div
        v-for="item in chats"
        :key="item.id"
        class="agent-tab"
        :data-selected="!terminalSelected && item.id === selected"
      >
        <Button
          variant="ghost"
          class="h-full min-w-0 flex-1 justify-start gap-2 pr-0 text-xs font-normal hover:bg-transparent"
          :aria-current="!terminalSelected && item.id === selected ? 'page' : undefined"
          :title="item.title"
          @click="emit('chat', item.id)"
        >
          <AgentBrand :provider="item.provider" :name="label(item)" :size="16" /><span
            class="truncate"
            >{{ label(item) }}</span
          >
        </Button>
        <Button
          variant="ghost"
          size="icon-xs"
          :aria-label="'关闭标签 ' + item.title"
          @click="emit('closeChat', item.id)"
          ><AgentIcon name="tabClose"
        /></Button>
      </div>
      <div
        v-for="item in terminals"
        :key="item.id"
        class="agent-tab"
        :data-selected="terminalSelected && item.id === selected"
      >
        <Button
          variant="ghost"
          class="h-full min-w-0 flex-1 justify-start gap-2 pr-0 text-xs font-normal hover:bg-transparent"
          :aria-current="terminalSelected && item.id === selected ? 'page' : undefined"
          @click="emit('terminal', item.id)"
        >
          <AgentBrand
            :provider="item.connection.provider"
            :name="item.connection.name"
            :size="16"
          /><span class="truncate"
            >{{ item.connection.name || aiProviderLabels[item.connection.provider] }} · 终端</span
          >
        </Button>
        <Button
          variant="ghost"
          size="icon-xs"
          aria-label="关闭终端标签"
          @click="emit('closeTerminal', item.id)"
          ><AgentIcon name="tabClose"
        /></Button>
      </div>
    </div>
    <Popover v-model:open="open" @update:open="!$event && (query = '')">
      <PopoverTrigger as-child>
        <Button v-show="!empty || open" variant="ghost" size="icon" aria-label="新建 Agent 标签"
          ><AgentIcon name="tabAdd"
        /></Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        :side-offset="8"
        class="grid w-80 max-w-[calc(100vw-24px)] gap-2 bg-surface p-3"
      >
        <p class="text-xs font-medium">新增标签</p>
        <div
          class="flex items-center gap-1 rounded-lg bg-background p-1"
          role="group"
          aria-label="新标签类型"
        >
          <Button
            size="xs"
            variant="ghost"
            class="aria-pressed:bg-hover"
            :aria-pressed="kind === AgentTabKind.Chat"
            @click="kind = AgentTabKind.Chat"
            ><Bot />聊天</Button
          >
          <Button
            size="xs"
            variant="ghost"
            class="aria-pressed:bg-hover"
            :aria-pressed="kind === AgentTabKind.Terminal"
            @click="kind = AgentTabKind.Terminal"
            ><Terminal />终端</Button
          >
        </div>
        <label
          class="flex items-center gap-2 rounded-lg border bg-muted px-2 text-muted-foreground"
        >
          <AgentIcon name="search" /><Input
            v-model="query"
            class="border-0 px-0 shadow-none focus-visible:ring-0"
            placeholder="搜索 Agent CLI…"
            aria-label="搜索 Agent CLI"
          />
        </label>
        <div class="grid max-h-56 gap-1 overflow-auto">
          <Button
            v-for="item in result"
            :key="item.id || item.provider"
            variant="ghost"
            class="h-9 w-full justify-start gap-2 px-2 text-xs font-normal"
            :disabled="busy || !available(item)"
            @click="emit('create', item, kind)"
          >
            <AgentBrand :provider="item.provider" :name="item.name" :size="16" /><span
              class="min-w-0 flex-1 truncate text-left"
              >{{ item.name || aiProviderLabels[item.provider] }}</span
            >
            <span :class="available(item) ? 'text-success' : 'text-warning'">{{
              available(item) ? '可用' : '需配置'
            }}</span
            ><AgentIcon name="expand" :size="14" />
          </Button>
          <p v-if="!result.length" class="p-2 text-xs text-muted-foreground">
            没有匹配的 Agent CLI
          </p>
        </div>
        <p
          v-if="kind === AgentTabKind.Terminal && result.length && !result.some(available)"
          class="px-2 text-xs text-muted-foreground"
        >
          暂无可用终端。可在 AI 设置检查 CLI 安装和启用状态。
        </p>
        <Button
          variant="ghost"
          size="sm"
          class="justify-start border-t"
          @click="
            open = false;
            emit('settings')
          "
          ><Settings />AI 设置</Button
        >
      </PopoverContent>
    </Popover>
    <slot name="project-actions" />
    <SystemUsage v-if="!empty" :active="active" class="agent-system-usage" />
  </div>
</template>

<style scoped>
.agent-titlebar {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 52px;
  flex-shrink: 0;
  padding: 0 24px 0 12px;
}
.agent-tabs {
  display: flex;
  min-width: 0;
  gap: 4px;
  overflow-x: auto;
}
.agent-tab {
  display: flex;
  align-items: center;
  flex: 0 0 224px;
  width: 224px;
  height: 28px;
  padding-right: 8px;
  border-radius: 8px;
  color: var(--muted-foreground);
}
.agent-tab:hover,
.agent-tab[data-selected='true'] {
  background: var(--hover);
  color: var(--foreground);
}
.agent-system-usage {
  margin-left: auto;
}
:where([data-inset-traffic-lights]) .agent-titlebar {
  --app-region: drag;
  height: 44px;
}
:where([data-inset-traffic-lights]) .agent-titlebar-collapsed {
  min-height: var(--workspace-window-controls-height);
  padding-left: calc(12px + var(--workspace-window-controls-width));
}
:where([data-inset-traffic-lights]) .agent-tabs {
  --app-region: no-drag;
}
@media (max-width: 960px) {
  .agent-tab {
    flex-basis: 148px;
    width: 148px;
  }
}
@media (max-width: 760px) {
  .agent-system-usage {
    display: none;
  }
}
@media (max-width: 640px) {
  .agent-titlebar {
    padding-inline: 8px;
  }
  /* 窄窗的工具栏已位于顶部导航下方，展开按钮可恢复到左侧。 */
  :where([data-inset-traffic-lights]) .agent-titlebar-collapsed {
    min-height: 0;
    padding-left: 8px;
  }
}
</style>
