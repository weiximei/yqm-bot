<script setup lang="ts">
/** 设置页私有 AI 区。总览编辑默认工具，连接列表展开后编辑指定工具。 */
import { computed, ref, watch } from 'vue'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import FeedbackModelEditor from './FeedbackModelEditor.vue'
import { Button } from '@/components/ui/button'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import { SettingsConnection } from '@/services/conversation-settings'
import {
  AIDiagnostic,
  isConnectionProvider,
  type AICatalog,
  type AIConnections,
  type AIPreferences,
  type AISettings
} from '@/services/workbench-settings'
import { AIInspectionState, SettingsActionIcon, type AIInspectionStates } from '../../types'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import type { DirectoryUpdates } from '../../composables/useAgentDirectory'
import type { NamedAIProfilesState } from '../../composables/useNamedAIProfiles'
import type { AIReleaseTask, AIReleaseVersions } from '../../composables/useAIReleases'
import AiToolAuth from './AiToolAuth.vue'
import AiConnectionList from './AiConnectionList.vue'
import AiPreferenceFields from './AiPreferenceFields.vue'
import { aiConnectionIcon, aiConnectionModeLabels } from './connection-display'

/** 已确认的设置及目录查询状态。 */
const props = defineProps<{
  /** 当前管理的本机品牌。 */ provider: AiProvider
  /** 当前品牌的 Go 偏好。 */ settings?: AISettings
  /** 连接清单与已保存的默认工具。 */ connections?: AIConnections
  /** 当前品牌的真实 ACP 可选项。 */ catalog?: AICatalog
  /** 正在探测模型目录。 */ catalogBusy: boolean
  /** 目录探测失败的可见原因。 */ catalogError: string
  /** 各品牌的实际诊断结果及当前检查进度。 */ diagnostics: AIInspectionStates
  /** 正在诊断连接时阻止重复检查。 */ inspecting: boolean
  /** 正在保存或刷新普通设置。 */ busy: boolean
  /** 当前工作台的连接列表和编辑状态。 */ editor: NamedAIProfilesState
  /** 已查询的目录版本。 */ directoryUpdates: DirectoryUpdates
  /** 通过完整目录添加的命名连接。 */ directoryEntries: AgentDirectoryEntry[]
  /** Go 返回的稳定版本清单。 */ releases: AIReleaseVersions
  /** 当前有一个已获确认的安装任务。 */ installing: boolean
  /** 当前正在等待或发布的发行任务。 */ operation?: AIReleaseTask
  /** 清单无法加载时展示失败状态。 */ failed: boolean
}>()
/** 当前品牌的模型和等级草稿，由父级提交。 */
const draft = defineModel<AIPreferences>('draft')
/** 是否显示当前连接的附加说明。 */
const expanded = defineModel<boolean>('expanded', { default: false })
/** 点击行内登录或管理登录后显示账号操作。 */
const auth = defineModel<boolean>('auth', { default: false })
/** 启动设置按需展开，其中包括指定品牌的版本及 SDK 操作。 */
const launchOpen = ref(false)
watch(
  () => [props.provider, expanded.value],
  () => {
    launchOpen.value = false
  }
)
/** 通过父级执行校验、保存和诊断。 */
const emit = defineEmits<{
  /** 重新检查当前品牌的登录状态。 */ checkLogin: [provider: AiProvider]
  /** 忽略目录缓存重试。 */ catalog: []
  /** 在连接列表选择管理品牌。 */ provider: [provider: AiProvider]
  /** 改变新建 Bot 和 Agent 使用的默认工具。 */ default: [provider: AiProvider]
  /** 保存本机连接的启停。 */ enable: [provider: AiProvider, enabled: boolean]
  /** 确认目录发行版更新。 */ directoryInstall: [agent: AgentDirectoryEntry, update: boolean]
  /** 进入命名连接管理。 */ profile: [id: string]
  /** 保存前修改命名连接启停草稿。 */ enableProfile: [id: string, enabled: boolean]
  /** 打开指定品牌的安装确认。 */ install: [provider: AiProvider, update: boolean]
  /** 查看 Go 持有的安装或更新。 */ tracking: []
}>()

/** 已启用的实际工具用于默认选择。 */
const providerOptions = computed(() =>
  (props.connections?.connections ?? [])
    .filter((entry) => entry.enabled)
    .map(({ provider }) => ({ value: provider, label: aiProviderLabels[provider] }))
)
/** 当前编辑的工具名称。 */
const brandName = computed(() => aiProviderLabels[props.provider])
/** 总览仅在已加载的偏好属于当前默认连接时显示表单。 */
const showDefaultPreferences = computed(
  () => !!props.settings?.mode && props.provider === props.connections?.defaultProvider
)

/** 把已知默认工具选项交给 Go 保存。
 * @param value 用户选择的实际品牌。
 */
function chooseDefault(value: string): void {
  if (isConnectionProvider(value)) emit('default', value)
}

/** 当前品牌是否支持 Go 驱动的本机账号操作。 */
const nativeAuth = computed(
  () =>
    props.settings?.mode === SettingsConnection.ACP &&
    (props.provider === AiProvider.Codex || props.provider === AiProvider.Claude)
)
/** 展开区展示真实诊断时间（本机时区），检查未完成时不保留旧值。 */
const checkTime = computed(() => {
  const result = props.diagnostics[props.provider]
  const time = typeof result === 'object' ? Date.parse(result.checkedAt) : NaN
  return Number.isFinite(time) ? new Date(time).toLocaleString() : ''
})
/** 区分未取得 Go 响应和工具未确认登录状态。 */
const checkError = computed(() => {
  const result = props.diagnostics[props.provider]
  if (result === AIInspectionState.RequestFailed) return '未能从本地服务取得此连接的检查结果。'
  return typeof result === 'object' && result.status === AIDiagnostic.Failed
    ? '工具未能确认登录状态，请检查本机工具后重试。'
    : ''
})
/** 连接清单读取失败，或整轮本机诊断均未取得响应。 */
const unavailable = computed(() => {
  if (!props.connections) return props.failed
  const configured = props.connections.connections.filter(({ mode }) => !!mode)
  return (
    configured.length > 0 &&
    configured.every(
      ({ provider }) => props.diagnostics[provider] === AIInspectionState.RequestFailed
    )
  )
})

/** 展开指定连接，收起后恢复默认工具的总览。
 * @param provider 被管理的工具。
 * @param login 是否直接打开认证操作。
 */
function manage(provider: AiProvider, login: boolean): void {
  if (provider === props.provider && expanded.value && !login) {
    auth.value = false
    expanded.value = false
    if (props.connections?.defaultProvider) emit('provider', props.connections.defaultProvider)
    return
  }
  auth.value = login
  expanded.value = true
  emit('provider', provider)
}
</script>

<template>
  <div class="settings-stack ai-overview">
    <div v-if="unavailable" class="ai-offline grid gap-1 rounded-lg p-3" role="status">
      <h3>无法检查本地服务</h3>
      <p>检查未完成。请确认本机服务正在运行，然后重新检查。</p>
    </div>
    <section
      v-if="connections && !expanded && !unavailable"
      class="settings-card grid gap-3 p-4"
      aria-label="新会话默认设置"
    >
      <div class="grid gap-1">
        <h3>新会话默认设置</h3>
        <p class="settings-caption">Bot 与 Agent 共用，新建会话时可单独调整。</p>
      </div>
      <div v-if="providerOptions.length" class="ai-default-fields">
        <div class="ai-preference-field">
          <span>默认 AI</span>
          <SettingsSelect
            label="默认 AI"
            :icon="
              connections.defaultProvider
                ? aiConnectionIcon(connections.defaultProvider)
                : undefined
            "
            :model-value="connections.defaultProvider"
            :options="providerOptions"
            :disabled="busy"
            class="w-full"
            @update:model-value="chooseDefault"
          />
        </div>
        <AiPreferenceFields
          v-if="showDefaultPreferences && settings"
          v-model="draft"
          :settings="settings"
          :catalog="catalog"
          :catalog-busy="catalogBusy"
          :busy="busy"
          :icon="aiConnectionIcon(provider)"
        />
        <FeedbackModelEditor
          v-if="showDefaultPreferences && settings"
          :target="{ provider }"
          :version="settings.version"
          :catalog="catalog"
          :disabled="busy"
        />
      </div>
      <p v-else class="settings-caption">启用一个本机 AI 后可设置默认工具。</p>
      <p v-if="catalogBusy && showDefaultPreferences" role="status" class="settings-caption">
        正在读取模型目录…
      </p>
      <div
        v-else-if="catalogError && showDefaultPreferences"
        class="flex flex-wrap items-center justify-between gap-2"
      >
        <p role="alert" class="settings-caption text-danger">{{ catalogError }}</p>
        <Button variant="outline" @click="emit('catalog')">刷新模型目录</Button>
      </div>
    </section>
    <div v-if="!connections" class="flex items-center justify-between gap-2">
      <p role="status" class="settings-caption">
        {{ busy ? '正在读取 AI 设置…' : '连接清单尚未读取' }}
      </p>
    </div>
    <AiConnectionList
      v-else
      :releases="releases"
      :directory-entries="directoryEntries"
      :editor="editor"
      :directory-updates="directoryUpdates"
      :installing="installing"
      :operation="operation"
      :connections="connections"
      :provider="provider"
      :diagnostics="diagnostics"
      :inspecting="inspecting"
      :busy="busy"
      :expanded="expanded"
      @manage="manage"
      @enable="(brand, enabled) => emit('enable', brand, enabled)"
      @retry="emit('checkLogin', $event)"
      @profile="emit('profile', $event)"
      @enable-profile="(id, enabled) => emit('enableProfile', id, enabled)"
      @directory-install="(agent, update) => emit('directoryInstall', agent, update)"
      @install="(brand, update) => emit('install', brand, update)"
      @tracking="emit('tracking')"
    >
      <template #details>
        <div
          v-if="settings?.mode"
          class="ai-details grid gap-2"
          :aria-label="`${brandName} 连接设置`"
          role="region"
        >
          <div class="ai-account">
            <SettingsIcon name="shield" :size="20" />
            <div class="min-w-0 flex-1">
              <p>使用外部工具的登录状态</p>
              <p class="settings-caption">认证由 {{ brandName }} 管理。</p>
            </div>
            <Button
              variant="outline"
              :disabled="busy || (!nativeAuth && inspecting)"
              :aria-expanded="nativeAuth ? auth : undefined"
              @click="nativeAuth ? (auth = !auth) : emit('checkLogin', provider)"
            >
              <SettingsIcon :name="SettingsActionIcon.Login" :size="16" />{{
                nativeAuth ? '管理登录' : '检查登录'
              }}
            </Button>
          </div>
          <p v-if="checkError" class="settings-caption text-danger" role="note">
            {{ checkError }} <span v-if="checkTime">检查时间 {{ checkTime }}</span>
          </p>
          <AiToolAuth
            v-if="auth && nativeAuth"
            :key="provider"
            :provider="provider"
            @check="emit('checkLogin', provider)"
          />
          <Button
            v-if="auth && nativeAuth"
            variant="ghost"
            class="mr-auto"
            :disabled="inspecting"
            @click="emit('checkLogin', provider)"
            >检查登录</Button
          >
          <AiPreferenceFields
            v-model="draft"
            :settings="settings"
            :catalog="catalog"
            :catalog-busy="catalogBusy"
            :busy="busy"
            :icon="aiConnectionIcon(provider)"
            expanded
          />
          <FeedbackModelEditor
            v-if="connections?.connections.some((c) => c.provider === provider && c.enabled)"
            :target="{ provider }"
            :version="settings.version"
            :catalog="catalog"
            :disabled="busy"
          />
          <div class="ai-preference-row">
            <span>接入方式</span>
            <span class="ai-mode">{{ aiConnectionModeLabels[settings.mode] }}</span>
          </div>
          <details
            class="ai-launch"
            :open="launchOpen"
            @toggle="launchOpen = ($event.currentTarget as HTMLDetailsElement).open"
          >
            <summary>启动设置<SettingsIcon name="chevron" :size="16" /></summary>
            <div v-if="launchOpen" class="grid gap-2">
              <p v-if="checkTime" class="settings-caption">检查时间 {{ checkTime }}</p>
              <Button
                class="mr-auto"
                variant="outline"
                :disabled="installing"
                @click="emit('install', provider, true)"
                >安装与更新</Button
              >
            </div>
          </details>
          <p v-if="catalogBusy" role="status" class="settings-caption">正在读取模型目录…</p>
          <div
            v-else-if="settings.mode === SettingsConnection.ACP"
            class="flex flex-wrap items-center justify-between gap-2"
          >
            <p v-if="catalogError" role="alert" class="settings-caption text-danger">
              {{ catalogError }}
            </p>
            <p v-else-if="catalog && !catalog.models.length" class="settings-caption">
              适配器未公开模型目录，沿用工具默认。
            </p>
            <Button variant="ghost" class="ml-auto" @click="emit('catalog')">
              <SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />刷新模型目录
            </Button>
          </div>
        </div>
        <p v-else-if="busy" role="status" class="settings-caption p-3">正在读取连接设置…</p>
      </template>
    </AiConnectionList>
  </div>
</template>

<style scoped>
.ai-default-fields {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
:deep(.ai-preference-field) {
  display: grid;
  gap: 8px;
  min-width: 0;
  color: var(--muted-foreground);
}
:deep(.ai-preference-field [data-slot='select-trigger']) {
  min-width: 0;
  border-color: var(--border);
  border-radius: 8px;
  color: var(--foreground);
}
:deep(.ai-preference-field [data-slot='select-value']) {
  min-width: 0;
  display: block;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.ai-offline {
  background: var(--warningBg);
}
.ai-offline h3 {
  color: var(--warning);
}
.ai-details {
  padding: 12px 12px 12px 24px;
}
.ai-account {
  display: flex;
  align-items: center;
  gap: 12px;
  border-bottom: 1px solid var(--border);
  padding-bottom: 8px;
  font-size: 13px;
  line-height: 20px;
}
.ai-preference-row,
:deep(.ai-preference-row) {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 176px);
  align-items: center;
  gap: 16px;
  min-height: 36px;
  color: var(--foreground);
  font-size: 13px;
  line-height: 20px;
}
.ai-mode {
  display: flex;
  align-items: center;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--muted);
  font-size: 12px;
}
.ai-launch summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 36px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
}
.ai-launch[open] summary .settings-icon {
  transform: rotate(180deg);
}
@media (max-width: 620px) {
  .ai-default-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (max-width: 420px) {
  .ai-details {
    padding-inline: 12px;
  }
  .ai-preference-row,
  :deep(.ai-preference-row) {
    grid-template-columns: minmax(0, 1fr) minmax(0, 60%);
    gap: 8px;
  }
  .ai-account {
    gap: 6px;
  }
}
</style>
