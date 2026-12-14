<script setup lang="ts">
/** AI 设置私有连接行，在总览和目录展示同一份真实诊断与发行版状态。 */
import { computed } from 'vue'
import { Clock, LoaderCircle } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import {
  AIDiagnostic,
  type AIConnection,
  type AIDiagnosticView,
  type AIReleaseView
} from '@/services/workbench-settings'
import { AIInspectionState, AIReleasePhase, SettingsActionIcon } from '../../types'
import type { AIReleaseTask } from '../../composables/useAIReleases'
import { aiConnectionIcon, aiConnectionModeLabels } from './connection-display'
import AiCheckActions from './AiCheckActions.vue'

/** 当前行的活动和操作能力。 */
const props = defineProps<{
  /** 由 Go 确认的品牌、连接方式和启停。 */ connection: AIConnection
  /** Go 诊断快照或浏览器检查阶段。 */ diagnostic?: AIDiagnosticView | AIInspectionState
  /** 已查询的当前平台稳定发行版。 */ release?: AIReleaseView
  /** 目录含未配置项目，且不展示启停。 */ directory?: boolean
  /** 是否打开了本行管理区。 */ expanded?: boolean
  /** 当前保存操作占用连接配置。 */ busy: boolean
  /** 当前已有一项后台安装，不允许重复启动。 */ installing: boolean
  /** 有品牌诊断批次正在等待，避免提交重复重试。 */ inspecting?: boolean
  /** 当前行对应的 Go 安装任务。 */ operation?: AIReleaseTask
}>()
/** 列表负责导航，父级负责授权、校验和保存。 */
const emit = defineEmits<{
  /** 在总览展开此品牌，可以直接打开认证区。 */ manage: [login: boolean]
  /** 保存明确的启停状态。 */ enable: [enabled: boolean]
  /** 进入安装或更新确认，等待用户点击执行。 */ install: [update: boolean]
  /** 只重查该品牌。 */ retry: []
  /** 查看等待或进度详情。 */ tracking: []
}>()
/** 固定品牌及外部工具官方安装来源的显示名。 */
const name = computed(() =>
  props.directory && !props.connection.mode && props.connection.provider === AiProvider.External
    ? 'OpenCode'
    : aiProviderLabels[props.connection.provider]
)
/** 诊断的公开文字，分开处理未安装、未登录与检查失败。 */
const statusLabels: Record<AIDiagnostic | AIInspectionState, string> = {
  [AIDiagnostic.Pending]: '待检查',
  [AIDiagnostic.Authenticated]: '已登录',
  [AIDiagnostic.Failed]: '检查失败',
  [AIDiagnostic.Missing]: '未安装',
  [AIDiagnostic.SignedOut]: '未登录',
  [AIDiagnostic.Configured]: '请求时验证连接',
  [AIDiagnostic.Unavailable]: '连接不可用',
  [AIInspectionState.Checking]: '正在检查本机安装信息…',
  [AIInspectionState.RequestFailed]: '检查失败'
}
/** 本轮诊断，空值代表暂未检查。 */
const status = computed(() =>
  typeof props.diagnostic === 'object'
    ? props.diagnostic.status
    : (props.diagnostic ?? AIDiagnostic.Pending)
)
/** 单条连接检查失败，保留连接配置并提供行内恢复操作。 */
const checkFailed = computed(
  () => status.value === AIInspectionState.RequestFailed || status.value === AIDiagnostic.Failed
)
/** Go 实际探测到的工具版本。 */
const version = computed(() =>
  typeof props.diagnostic === 'object' ? props.diagnostic.version : ''
)
/** Go 返回的检查时间，供悬停及管理区核对。 */
const checkedAt = computed(() =>
  typeof props.diagnostic === 'object' ? new Date(props.diagnostic.checkedAt).toLocaleString() : ''
)
/** 已经装到工作台目录的目标版本保持可见，避免继续提示相同的更新。 */
const updateAvailable = computed(
  () =>
    !checkFailed.value &&
    !!props.release?.updateAvailable &&
    props.release.managed !== props.release.latest
)
/** 仅已注册原生账号管理能力的行提供登录操作。 */
const canLogin = computed(
  () =>
    status.value === AIDiagnostic.SignedOut &&
    (props.connection.provider === AiProvider.Codex ||
      props.connection.provider === AiProvider.Claude)
)
/** 配置存在但 Go 已确认缺少运行工具时，目录提供安装入口。 */
const needsInstall = computed(
  () => !props.connection.mode || (props.directory && status.value === AIDiagnostic.Missing)
)
/** 更新摘要优先，常态同时保留版本和真实状态。 */
const description = computed(() => {
  if (props.operation?.phase === AIReleasePhase.Waiting)
    return props.operation.update
      ? '有会话运行中 · 更新将在空闲后开始'
      : '有会话运行中 · 安装将在空闲后开始'
  if (props.operation?.phase === AIReleasePhase.Running)
    return props.operation.update ? '正在更新 · 完成后重新检查' : '正在安装 · 完成后重新检查'
  if (!props.connection.mode) return '尚未连接到工作台'
  if (updateAvailable.value && props.release)
    return `${props.release.installed} → ${props.release.latest} · 有可用更新`
  const release = props.release
  const latest =
    version.value && release && !release.component && release.latest === release.installed
      ? '已是最新版本'
      : ''
  return [
    version.value || aiConnectionModeLabels[props.connection.mode],
    props.connection.enabled ? '' : '已停用',
    statusLabels[status.value],
    latest
  ]
    .filter(Boolean)
    .join(' · ')
})
</script>

<template>
  <div class="ai-provider-row" :class="{ 'ai-provider-expanded': expanded }">
    <span class="ai-brand">
      <SettingsIcon
        :name="name === 'OpenCode' ? 'opencode' : aiConnectionIcon(connection.provider)"
        :size="20"
      />
    </span>
    <div class="min-w-0 flex-1">
      <h3 class="truncate">{{ name }}</h3>
      <p
        class="settings-caption truncate"
        :class="{
          'ai-update-caption': updateAvailable && !operation,
          'text-danger': checkFailed && !operation
        }"
        :role="connection.mode ? 'status' : undefined"
        :title="checkedAt ? description + ' · 检查时间 ' + checkedAt : description"
      >
        {{ description }}
      </p>
    </div>
    <Button
      v-if="updateAvailable && !expanded && !operation"
      variant="ghost"
      :aria-label="'管理 ' + name"
      :disabled="busy"
      class="ai-secondary-manage"
      @click="emit('manage', false)"
    >
      <SettingsIcon :name="SettingsActionIcon.Settings" :size="16" />管理
    </Button>
    <Switch
      v-if="
        !operation &&
        !directory &&
        (expanded || !checkFailed) &&
        status !== AIInspectionState.Checking
      "
      :model-value="connection.enabled"
      :aria-label="name + '启用状态'"
      :disabled="busy"
      @update:model-value="emit('enable', $event)"
    />
    <Button v-if="operation" variant="outline" @click="emit('tracking')">
      <Clock v-if="operation.phase === AIReleasePhase.Waiting" :size="16" aria-hidden="true" />
      <LoaderCircle v-else :size="16" class="ai-check-spinner" aria-hidden="true" />
      {{ operation.phase === AIReleasePhase.Waiting ? '等待空闲' : '查看进度' }}
    </Button>
    <AiCheckActions
      v-else-if="checkFailed && !directory"
      :name="name"
      :expanded="!!expanded"
      :retry-disabled="busy || !!inspecting"
      @details="emit('manage', false)"
      @retry="emit('retry')"
    />
    <Button v-else-if="status === AIInspectionState.Checking" variant="outline" disabled>
      <LoaderCircle class="ai-check-spinner" :size="16" aria-hidden="true" />检查中
    </Button>
    <Button
      v-else-if="needsInstall"
      variant="outline"
      :disabled="installing"
      @click="emit('install', false)"
    >
      <SettingsIcon :name="SettingsActionIcon.Install" :size="16" />安装并添加
    </Button>
    <Button
      v-else-if="updateAvailable && !expanded"
      variant="outline"
      :disabled="installing"
      :aria-label="'更新 ' + name"
      @click="emit('install', true)"
    >
      <SettingsIcon :name="SettingsActionIcon.Update" :size="16" />更新
    </Button>
    <Button
      v-else-if="canLogin && !expanded"
      variant="outline"
      :disabled="busy"
      :aria-label="'登录 ' + name"
      @click="emit('manage', true)"
    >
      <SettingsIcon :name="SettingsActionIcon.Login" :size="16" />登录
    </Button>
    <Button
      v-else
      variant="outline"
      :aria-label="'管理 ' + name"
      :aria-expanded="directory ? undefined : expanded"
      :disabled="busy"
      @click="emit('manage', false)"
    >
      <SettingsIcon :name="SettingsActionIcon.Settings" :size="16" />管理
    </Button>
  </div>
</template>

<style scoped>
.ai-provider-row {
  display: flex;
  min-height: 56px;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
}
.ai-provider-expanded {
  background: var(--background);
}
.ai-brand {
  display: grid;
  flex: 0 0 28px;
  height: 28px;
  place-items: center;
  border-radius: 8px;
  background: var(--muted);
}
.ai-provider-row .ai-update-caption {
  color: var(--warning);
}
.ai-provider-row :deep([data-slot='switch']) {
  --control-switch-width: 36px;
  --control-switch-height: 20px;
  --control-switch-thumb: 16px;
}
.ai-provider-row :deep([data-slot='button']) {
  border-radius: 6px;
}
.ai-check-spinner {
  animation: spin 1s linear infinite;
}
@media (prefers-reduced-motion: reduce) {
  .ai-check-spinner {
    animation: none;
  }
}
@media (max-width: 420px) {
  .ai-provider-row {
    gap: 6px;
  }
  .ai-secondary-manage :deep(.settings-icon) {
    display: none;
  }
}
</style>
