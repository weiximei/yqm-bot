<script setup lang="ts">
/** 设置页私有 Agent 目录。搜索和筛选仅作用于本机 Go 支持的品牌。
 * 新增连接入口使用下方共用编辑器，安装与官方品牌管理由父级处理。
 */
import { computed, ref, useTemplateRef } from 'vue'
import { Search } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import type { AiProvider } from '@/pages/bot/types'
import { AIDiagnostic, type AIConnection } from '@/services/workbench-settings'
import { SettingsActionIcon, type AIInspectionStates } from '../../types'
import type { DirectoryChecks, DirectoryUpdates } from '../../composables/useAgentDirectory'
import type { AIReleaseVersions } from '../../composables/useAIReleases'
import AiLifecycleRow from './AiLifecycleRow.vue'
import type { NamedAIProfilesState } from '../../composables/useNamedAIProfiles'
import NamedAIProfiles from './NamedAIProfiles.vue'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import AiDirectoryRow from './AiDirectoryRow.vue'

/** 各平台支持的清单来自 Go，未加载时先展示空目录。 */
const props = defineProps<{
  /** 本机服务返回的完整目录。 */ entries: AgentDirectoryEntry[]
  /** 与既有固定品牌共用的连接。 */ connections: AIConnection[]
  /** Go 目录错误，可通过重试恢复。 */ error: string
  /** 由工作台统一持有的编辑状态。 */ editor: NamedAIProfilesState
  /** 已添加目录连接的诊断。 */ checks: DirectoryChecks
  /** 已添加目录 Agent 的稳定发行版。 */ updates: DirectoryUpdates
  /** 诊断状态及已确认的版本。 */ diagnostics: AIInspectionStates
  /** 已获取的发行版摘要。 */ releases: AIReleaseVersions
  /** 正在修改连接配置。 */ busy: boolean
  /** 已经有一项操作在安装。 */ installing: boolean
}>()
/** 将导航和会产生本机副作用的动作交给上层。 */
const emit = defineEmits<{
  /** 查看指定连接，也可直达登录管理。 */ manage: [provider: AiProvider, login: boolean]
  /** 打开安装或更新确认页。 */ install: [agent: AgentDirectoryEntry, update: boolean]
  /** 保存一条已经安装的连接。 */ add: [agent: AgentDirectoryEntry]
  /** 手动重新检查本机目录。 */ refresh: []
  /** 打开目录关联的命名连接。 */ profile: [id: string]
  /** 已有关联 Antigravity 的安装入口。 */ antigravity: []
}>()

/** 互斥的安装状态筛选项。 */
enum AgentFilter {
  /** 全部支持的 Agent。 */ All = 'all',
  /** Go 已配置或工作台已安装。 */ Installed = 'installed',
  /** 尚未安装。 */ Missing = 'missing'
}

/** 根据品牌显示名和接入说明搜索，空字符串展示当前分类全部。 */
const query = ref('')
/** 默认展示全部品牌。 */
const filter = ref(AgentFilter.All)
/** 目录下方的共用命名连接编辑器。 */
const namedEditor = useTemplateRef<InstanceType<typeof NamedAIProfiles>>('namedEditor')
/** 按当前搜索词过滤的 Go 目录。 */
const matching = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return props.entries.filter(({ name, description, id }) =>
    `${name} ${description} ${id}`.toLocaleLowerCase().includes(needle)
  )
})

/** 获取现有固定品牌设置，外部目录 Agent 各自通过命名连接管理。
 * @param item 目录工具。
 * @returns 已配置且能进入品牌管理区的连接。
 */
function builtin(item: AgentDirectoryEntry): AIConnection | undefined {
  return item.builtIn
    ? props.connections.find(({ provider, mode }) => provider === item.provider && !!mode)
    : undefined
}

/** 已发现程序和固定品牌诊断决定安装筛选。
 * @param item 欲判断的目录工具。
 * @returns Go 已确认本机安装时为真。
 */
function isInstalled(item: AgentDirectoryEntry): boolean {
  if (!item.builtIn) return item.installed
  const diagnostic = props.diagnostics[item.provider]
  if (typeof diagnostic !== 'object') return item.installed
  return diagnostic.status !== AIDiagnostic.Missing && (item.installed || !!diagnostic.version)
}

/** 统计值由当前搜索结果得出。 */
const installedCount = computed(() => matching.value.filter(isInstalled).length)
/** 可筛选的目录列表。 */
const filtered = computed(() =>
  matching.value
    .filter(
      (item) =>
        filter.value === AgentFilter.All ||
        isInstalled(item) === (filter.value === AgentFilter.Installed)
    )
    .map((item) => ({ item, connection: builtin(item) }))
)
/** 响应页头的新增连接按钮，委托共用编辑器打开并移动焦点。
 * @returns 编辑器已显示或编辑器未挂载时跳过。
 */
async function openNamedEditor(): Promise<void> {
  await namedEditor.value?.openEditor()
}
defineExpose({ openNamedEditor })
</script>

<template>
  <section class="settings-stack ai-directory" aria-label="本机接入方式">
    <div class="grid gap-1.5">
      <label for="settings-agent-search" class="settings-caption">搜索</label>
      <div class="relative min-w-0">
        <Search
          :size="16"
          :stroke-width="1.5"
          aria-hidden="true"
          class="pointer-events-none absolute top-1.5 left-2 text-muted-foreground"
        />
        <Input
          id="settings-agent-search"
          v-model="query"
          type="search"
          aria-label="搜索 Agent 名称"
          placeholder="搜索 Agent 名称…"
          class="pl-8"
        />
      </div>
    </div>
    <div class="flex flex-wrap gap-1" aria-label="按安装状态筛选">
      <Button
        :variant="filter === AgentFilter.All ? 'outline' : 'ghost'"
        :aria-pressed="filter === AgentFilter.All"
        @click="filter = AgentFilter.All"
      >
        <SettingsIcon :name="SettingsActionIcon.Layers" :size="16" />全部 {{ matching.length }}
      </Button>
      <Button
        :variant="filter === AgentFilter.Installed ? 'outline' : 'ghost'"
        :aria-pressed="filter === AgentFilter.Installed"
        @click="filter = AgentFilter.Installed"
      >
        <SettingsIcon :name="SettingsActionIcon.Check" :size="16" />本机已安装 {{ installedCount }}
      </Button>
      <Button
        :variant="filter === AgentFilter.Missing ? 'outline' : 'ghost'"
        :aria-pressed="filter === AgentFilter.Missing"
        @click="filter = AgentFilter.Missing"
      >
        <SettingsIcon :name="SettingsActionIcon.Install" :size="16" />未安装
        {{ matching.length - installedCount }}
      </Button>
    </div>
    <div v-if="error" class="flex items-center justify-between gap-2" role="alert">
      <p class="settings-caption text-danger">{{ error }}</p>
      <Button variant="outline" @click="emit('refresh')">重新检查</Button>
    </div>
    <div
      v-if="filtered.length"
      class="ai-lifecycle-list settings-card divide-y divide-border overflow-hidden"
    >
      <template v-for="{ item, connection } in filtered" :key="item.id">
        <AiLifecycleRow
          v-if="connection"
          :connection="connection"
          :diagnostic="diagnostics[item.provider]"
          :release="releases[item.provider]"
          :busy="busy"
          :installing="installing"
          directory
          @manage="emit('manage', item.provider, $event)"
          @install="emit('install', item, $event)"
        />
        <AiDirectoryRow
          v-else
          :agent="item"
          :diagnostic="checks[item.id]"
          :release="updates[item.id]"
          :busy="busy || installing"
          @manage="emit('profile', item.profileId)"
          @add="emit('add', item)"
          @install="emit('install', item, $event)"
        />
      </template>
    </div>
    <p v-else-if="busy" class="settings-caption px-2 py-3" role="status">正在读取本机 Agent…</p>
    <p v-else-if="!error" class="settings-caption px-2 py-3">没有匹配的 Agent。</p>
    <p class="settings-caption">安装、版本及登录状态由本地服务检查；添加后两个工作台共用。</p>
    <NamedAIProfiles ref="namedEditor" :editor="editor" :directory-entries="entries" />
    <Button variant="ghost" class="mr-auto" @click="emit('antigravity')"
      >Google Antigravity 安装与更新</Button
    >
  </section>
</template>
