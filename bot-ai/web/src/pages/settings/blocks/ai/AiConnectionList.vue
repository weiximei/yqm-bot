<script setup lang="ts">
/** 设置页私有 AI 连接清单，按 Go 结果显示固定品牌与命名连接。通过 details 插槽渲染内置品牌的旧配置。 */
import { computed } from 'vue'
import type { AiProvider } from '@/pages/bot/types'
import { Button } from '@/components/ui/button'
import { SettingsConnection } from '@/services/conversation-settings'
import { AIDiagnostic, type AIConnections } from '@/services/workbench-settings'
import { AIInspectionState, AIReleasePhase, type AIInspectionStates } from '../../types'
import type { DirectoryUpdates } from '../../composables/useAgentDirectory'
import type { AIReleaseTask, AIReleaseVersions } from '../../composables/useAIReleases'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import type { NamedAIProfilesState } from '../../composables/useNamedAIProfiles'
import AiNamedConnectionRow from './AiNamedConnectionRow.vue'
import AiLifecycleRow from './AiLifecycleRow.vue'

/** 清单数据、所选品牌和检查反馈。 */
const props = defineProps<{
  /** 工作台的命名连接清单及草稿。 */ editor: NamedAIProfilesState
  /** Go 已确认的连接清单。 */ connections: AIConnections
  /** 当前管理的品牌。 */ provider: AiProvider
  /** 各品牌的检查进度和结果。 */ diagnostics: AIInspectionStates
  /** 已查询的目录版本。 */ directoryUpdates: DirectoryUpdates
  /** 目录中已添加的命名连接。 */ directoryEntries: AgentDirectoryEntry[]
  /** 已查询的官方发行版。 */ releases: AIReleaseVersions
  /** 是否仍有检查请求在进行。 */ inspecting: boolean
  /** 保存或者读取连接时禁用重复提交。 */ busy: boolean
  /** 当前连接管理区是否展开。 */ expanded: boolean
  /** 已经启动一项安装。 */ installing: boolean
  /** Go 正在等待空闲或发布的工具。 */ operation?: AIReleaseTask
}>()
/** 上层负责导航、校验、提交。 */
const emit = defineEmits<{
  /** 展开或收起品牌管理。 */ manage: [provider: AiProvider, login: boolean]
  /** 更新已配置工具的启停。 */ enable: [provider: AiProvider, enabled: boolean]
  /** 单独复查失败的品牌。 */ retry: [provider: AiProvider]
  /** 确认目录发行版更新。 */ directoryInstall: [agent: AgentDirectoryEntry, update: boolean]
  /** 进入该命名连接的管理页。 */ profile: [id: string]
  /** 编辑命名连接的启停草稿。 */ enableProfile: [id: string, enabled: boolean]
  /** 打开发行版确认。 */ install: [provider: AiProvider, update: boolean]
  /** 查看已获授权的安装或更新。 */ tracking: []
}>()
/** 当前品牌展开区由父组件渲染，并和品牌行使用同一边框。 */
defineSlots<{ details?: () => unknown }>()
/** 已由 Go 配置的连接，含已停用的工具。 */
const installed = computed(() => props.connections.connections.filter((entry) => !!entry.mode))
/** 每条命名连接由 SQLite 身份定位，目录仅补足工具图标和发行信息。 */
const named = computed(() =>
  props.editor.profiles.value.map((profile) => ({
    profile,
    agent: props.directoryEntries.find((entry) => entry.profileId === profile.id)
  }))
)
/** 仅 CLI 连接参与检查和更新统计，旧连接保留在列表待处理。 */
const cliNamed = computed(() =>
  named.value.filter(({ profile }) => profile.mode === SettingsConnection.ACP)
)
/** 只统计本机诊断确认后取得的实际可用更新。 */
const updates = computed(
  () =>
    installed.value.filter(({ provider }) => {
      const release = props.releases[provider]
      return release?.updateAvailable && release.managed !== release.latest
    }).length +
    cliNamed.value.filter(({ agent }) => {
      const release = agent && props.directoryUpdates[agent.id]
      return release?.updateAvailable && release.managed !== release.latest
    }).length
)
/** 检查进度基于实际已完成的品牌数量，保留失败的重查入口。 */
const checkSummary = computed(() => {
  const namedStates = cliNamed.value.map(({ profile }) =>
    props.editor.checking.value.includes(profile.id)
      ? AIInspectionState.Checking
      : props.editor.diagnostics.value[profile.id]
  )
  const states = [
    ...installed.value.map(({ provider }) => props.diagnostics[provider]),
    ...namedStates
  ]
  const pending = states.filter((state) => state === AIInspectionState.Checking).length
  if (props.operation?.phase === AIReleasePhase.Waiting)
    return props.operation.update ? '1 个更新等待空闲' : '1 个安装等待空闲'
  if (pending) {
    return `正在检查安装、版本与登录状态… ${states.length - pending}/${states.length}`
  }
  const checks = states.filter((state) => typeof state === 'object')
  const recent = checks.map((state) => Date.parse(state.checkedAt)).filter(Number.isFinite)
  const failed = states.filter(
    (state) =>
      state === AIInspectionState.RequestFailed ||
      (typeof state === 'object' && state.status === AIDiagnostic.Failed)
  ).length
  const time = recent.length
    ? Date.now() - Math.max(...recent) < 60_000
      ? '刚刚检查'
      : '上次检查 ' + new Date(Math.max(...recent)).toLocaleTimeString()
    : '尚未检查'
  return [
    time,
    failed ? `${failed} 项检查失败` : '',
    updates.value ? `${updates.value} 个可更新` : ''
  ]
    .filter(Boolean)
    .join(' · ')
})
</script>

<template>
  <section class="grid gap-2" aria-label="AI 连接">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3>
        已添加的 AI <span class="settings-caption">· {{ installed.length + named.length }}</span>
      </h3>
      <p class="settings-caption" aria-live="polite">{{ checkSummary }}</p>
    </div>
    <div
      v-if="installed.length || named.length"
      class="ai-lifecycle-list settings-card divide-y divide-border overflow-hidden"
    >
      <div v-for="item in installed" :key="item.provider">
        <AiLifecycleRow
          :connection="item"
          :diagnostic="diagnostics[item.provider]"
          :release="releases[item.provider]"
          :expanded="expanded && item.provider === provider"
          :busy="busy"
          :installing="installing"
          :inspecting="inspecting"
          :operation="
            operation?.provider === item.provider && !operation.agentId ? operation : undefined
          "
          @manage="emit('manage', item.provider, $event)"
          @enable="emit('enable', item.provider, $event)"
          @install="emit('install', item.provider, $event)"
          @retry="emit('retry', item.provider)"
          @tracking="emit('tracking')"
        />
        <slot v-if="expanded && item.provider === provider" name="details" />
      </div>
      <div v-for="{ profile, agent } in named" :key="profile.id">
        <AiNamedConnectionRow
          :profile="profile"
          :agent="agent"
          :diagnostic="editor.diagnostics.value[profile.id]"
          :release="agent && directoryUpdates[agent.id]"
          :checking="editor.checking.value.includes(profile.id)"
          :expanded="false"
          :is-default="profile.id === (editor.draft.value ?? editor.saved.value)?.defaultId"
          :busy="busy || installing || editor.busy.value"
          :operation="agent && operation?.agentId === agent.id ? operation : undefined"
          @manage="emit('profile', profile.id)"
          @enable="emit('enableProfile', profile.id, $event)"
          @update="emit('directoryInstall', $event, true)"
          @retry="editor.check(profile.id)"
          @tracking="emit('tracking')"
        />
      </div>
    </div>
    <p v-else class="settings-caption">还没有可用的 AI 连接。点击「添加 AI」查看可连接的工具。</p>
  </section>
</template>
