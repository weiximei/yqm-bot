<script setup lang="ts">
/** 总览中以保存身份区分的命名连接行。目录来源只用于展示品牌及发行版。 */
import { computed, useTemplateRef, watch } from 'vue'
import { Clock, LoaderCircle, RefreshCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import type { AIProfile } from '@/services/ai-profiles'
import {
  AIDiagnostic,
  type AIDiagnosticView,
  type AIReleaseView
} from '@/services/workbench-settings'
import { AIReleasePhase, SettingsActionIcon } from '../../types'
import type { AIReleaseTask } from '../../composables/useAIReleases'
import { aiConnectionIcon, aiConnectionModeLabels, directoryAgentIcons } from './connection-display'
import { SettingsConnection } from '@/services/conversation-settings'

/** 连接的客观状态与编辑状态。 */
const props = defineProps<{
  /** 稳定身份和待保存的启停状态。 */ profile: AIProfile
  /** 对应目录项，仅目录添加的连接有值。 */ agent?: AgentDirectoryEntry
  /** 这条连接最近一次检查结果。 */ diagnostic?: AIDiagnosticView
  /** 官方版本关系，仅已关联发行版有值。 */ release?: AIReleaseView
  /** 检查当前连接。 */ checking: boolean
  /** 当前是否展示管理卡。 */ expanded: boolean
  /** 当前命名默认项需先切换后才能停用。 */ isDefault: boolean
  /** 保存或安装任务忙时禁用相应动作。 */ busy: boolean
  /** Go 正在为当前目录工具等待或发布版本。 */ operation?: AIReleaseTask
}>()
/** 启停和管理交给父级草稿。 */
const emit = defineEmits<{
  /** 选择展开或收起。 */ manage: []
  /** 用户调整启停。 */ enable: [enabled: boolean]
  /** 打开目录发行版确认。 */ update: [agent: AgentDirectoryEntry]
  /** 检查本条已保存连接。 */ retry: []
  /** 查看等待或进度详情。 */ tracking: []
}>()
/** 让刚打开的连接行保持在内容视口内。 */
const row = useTemplateRef('row')
watch(
  () => props.expanded,
  (expanded) => {
    if (expanded) row.value?.scrollIntoView({ block: 'nearest' })
  },
  { flush: 'post' }
)

/** 工具登陆诊断标签。 */
const statusLabels = {
  [AIDiagnostic.Pending]: '待检查',
  [AIDiagnostic.Unavailable]: '连接不可用',
  [AIDiagnostic.Missing]: '未安装',
  [AIDiagnostic.Configured]: '已配置',
  [AIDiagnostic.Authenticated]: '已登录',
  [AIDiagnostic.SignedOut]: '未登录',
  [AIDiagnostic.Failed]: '检查失败'
}
/** 展示版本及真实账号状态。 */
const status = computed(() => {
  if (props.profile.mode !== SettingsConnection.ACP) return '旧接入方式 · 已停用'
  if (props.operation?.phase === AIReleasePhase.Waiting)
    return props.operation.update
      ? '有会话运行中 · 更新将在空闲后开始'
      : '有会话运行中 · 安装将在空闲后开始'
  if (props.operation?.phase === AIReleasePhase.Running) return '正在发布 · 完成后重新检查'
  return [
    aiConnectionModeLabels[props.profile.mode],
    props.profile.enabled ? '' : '已停用',
    props.diagnostic?.version,
    props.checking ? '正在检查…' : statusLabels[props.diagnostic?.status ?? AIDiagnostic.Pending]
  ]
    .filter(Boolean)
    .join(' · ')
})
/** 仅以已确认的两个实际版本判断升级。 */
const updateAvailable = computed(
  () => !!props.release?.updateAvailable && props.release.latest !== props.release.managed
)
/** 失败只影响此条连接，切换到独立的详情与重试操作。 */
const checkFailed = computed(
  () => !props.checking && props.diagnostic?.status === AIDiagnostic.Failed
)
</script>

<template>
  <div ref="row" class="ai-named-row">
    <span class="ai-named-brand"
      ><SettingsIcon
        :name="agent ? directoryAgentIcons[agent.id] : aiConnectionIcon(profile.provider)"
        :size="20"
    /></span>
    <div class="min-w-0 flex-1">
      <h3 class="truncate">{{ profile.name || '未命名连接' }}</h3>
      <p
        class="settings-caption truncate"
        :class="{ 'text-danger': checkFailed && !operation }"
        :title="status"
        aria-live="polite"
      >
        {{ status }}
      </p>
    </div>
    <Button
      v-if="
        profile.mode === SettingsConnection.ACP &&
        agent &&
        updateAvailable &&
        !checkFailed &&
        !operation
      "
      variant="outline"
      :disabled="busy"
      :aria-label="'更新 ' + profile.name"
      @click="emit('update', agent)"
    >
      <SettingsIcon :name="SettingsActionIcon.Update" :size="16" />更新
    </Button>
    <Switch
      v-if="profile.mode === SettingsConnection.ACP && !operation && (expanded || !checkFailed)"
      :model-value="profile.enabled"
      :aria-label="profile.name + '启用状态'"
      :disabled="busy || isDefault"
      @update:model-value="emit('enable', $event)"
    />
    <Button v-if="operation" variant="outline" @click="emit('tracking')">
      <Clock v-if="operation.phase === AIReleasePhase.Waiting" :size="16" aria-hidden="true" />
      <LoaderCircle v-else :size="16" class="motion-safe:animate-spin" aria-hidden="true" />
      {{ operation.phase === AIReleasePhase.Waiting ? '等待空闲' : '查看进度' }}
    </Button>
    <template v-else>
      <Button
        v-if="checkFailed"
        variant="outline"
        :aria-label="'重试 ' + profile.name"
        :disabled="busy"
        @click="emit('retry')"
      >
        <RefreshCw :size="16" :stroke-width="1.5" aria-hidden="true" />重试
      </Button>
      <Button
        variant="outline"
        :aria-expanded="expanded"
        :aria-label="'管理 ' + profile.name"
        @click="emit('manage')"
      >
        <SettingsIcon :name="SettingsActionIcon.Settings" :size="16" />{{
          expanded ? '收起' : '管理'
        }}
      </Button>
    </template>
  </div>
</template>

<style scoped>
.ai-named-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 56px;
  padding: 8px 12px;
}
.ai-named-brand {
  display: grid;
  flex: 0 0 28px;
  height: 28px;
  place-items: center;
  border-radius: 6px;
  background: var(--muted);
}
.ai-named-row :deep([data-slot='switch']) {
  --control-switch-width: 36px;
  --control-switch-height: 20px;
  --control-switch-thumb: 16px;
}
</style>
