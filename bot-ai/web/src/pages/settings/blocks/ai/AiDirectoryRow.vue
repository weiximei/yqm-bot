<script setup lang="ts">
/** 设置私有目录行。展示 Go 检测到的独立安装与连接状态，操作由父级发起。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import SettingsIcon, {
  type SettingsIconName
} from '@/components/business/settings/SettingsIcon.vue'
import { DirectoryAgent, type AgentDirectoryEntry } from '@/services/ai-agent-directory'
import {
  AIDiagnostic,
  type AIDiagnosticView,
  type AIReleaseView
} from '@/services/workbench-settings'
import { directoryAgentIcons } from './connection-display'
import { SettingsActionIcon } from '../../types'

/** 当前目录项及操作可用性。 */
const props = defineProps<{
  /** 已经通过 Go 校验的目录投影。 */ agent: AgentDirectoryEntry
  /** 已添加连接的 Go 诊断，等待或未添加时为空。 */ diagnostic?: AIDiagnosticView
  /** Go 查询到的发行信息，未知时为空。 */ release?: AIReleaseView
  /** 正在添加或安装其他工具。 */ busy: boolean
}>()
/** 导航、Go 保存与安装确认入口。 */
const emit = defineEmits<{
  /** 打开该工具的已保存连接。 */ manage: []
  /** 添加 Go 确认的本机程序。 */ add: []
  /** 打开安装或更新确认。 */ install: [update: boolean]
}>()

/** 已配置连接，即使目前程序不可用仍可管理。 */
const added = computed(() => !!props.agent.profileId || props.agent.builtIn)
/** 已有 CLI 本体时仍可为 Codex 或 Claude 补装工作台所需适配器。 */
const needsAdapter = computed(
  () =>
    props.agent.installed &&
    !added.value &&
    (props.agent.id === DirectoryAgent.Codex || props.agent.id === DirectoryAgent.Claude)
)
/** 确认安装的版本没有更新到最新官方稳定版。 */
const updateAvailable = computed(
  () => !!props.release?.updateAvailable && props.release.managed !== props.release.latest
)
/** 已添加工具的 Go 检查结果，不把配置存在当成登录成功。 */
const checkedStatus = computed(() => {
  switch (props.diagnostic?.status) {
    case AIDiagnostic.Authenticated:
      return '已登录'
    case AIDiagnostic.SignedOut:
      return '未登录'
    case AIDiagnostic.Missing:
      return '本机程序未确认'
    case AIDiagnostic.Failed:
      return '检查失败'
    default:
      return ''
  }
})
/** 将本机已安装和是否已添加明确显示为两个状态。 */
const description = computed(() => {
  const agent = props.agent
  if (updateAvailable.value && props.release)
    return `${props.release.installed} → ${props.release.latest} · 有可用更新`
  const status = added.value
    ? agent.installed
      ? '已添加到工作台'
      : '已添加 · 本机程序未确认'
    : agent.installed
      ? agent.canAdd
        ? '本机已安装 · 尚未添加到工作台'
        : '已发现本机程序 · 待补齐连接组件'
      : agent.description
  return [agent.version, status, checkedStatus.value].filter(Boolean).join(' · ')
})
</script>

<template>
  <div class="ai-directory-row">
    <span class="ai-directory-brand"
      ><SettingsIcon :name="directoryAgentIcons[agent.id]" :size="20"
    /></span>
    <div class="min-w-0 flex-1">
      <h3 class="truncate">{{ agent.name }}</h3>
      <p
        class="settings-caption truncate"
        :class="{ 'ai-update-caption text-warning': updateAvailable }"
        :title="description"
      >
        {{ description }}
      </p>
    </div>
    <Button
      v-if="added"
      :variant="updateAvailable ? 'ghost' : 'outline'"
      :aria-label="'管理 ' + agent.name"
      :disabled="busy"
      @click="emit('manage')"
    >
      <SettingsIcon :name="SettingsActionIcon.Settings" :size="16" />管理
    </Button>
    <Button
      v-if="added && updateAvailable"
      variant="outline"
      :aria-label="'更新 ' + agent.name"
      :disabled="busy"
      @click="emit('install', true)"
    >
      <SettingsIcon :name="SettingsActionIcon.Update" :size="16" />更新
    </Button>
    <Button
      v-else-if="!added && agent.canAdd"
      variant="outline"
      :aria-label="'添加 ' + agent.name"
      :disabled="busy"
      @click="emit('add')"
    >
      <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />添加
    </Button>
    <Button
      v-else-if="!added && (!agent.installed || agent.package || needsAdapter)"
      variant="outline"
      :aria-label="
        (needsAdapter ? '安装适配器 ' : agent.installed ? '补齐组件 ' : '安装并添加 ') + agent.name
      "
      :disabled="busy"
      @click="emit('install', false)"
    >
      <SettingsIcon :name="SettingsActionIcon.Install" :size="16" />{{
        needsAdapter ? '安装适配器' : agent.installed ? '补齐组件' : '安装并添加'
      }}
    </Button>
    <Button
      v-else-if="!added"
      as="a"
      variant="outline"
      :href="agent.guide"
      target="_blank"
      rel="noopener noreferrer"
    >
      配置方式
    </Button>
  </div>
</template>

<style scoped>
.ai-directory-row {
  display: flex;
  min-height: 56px;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
}
.ai-directory-brand {
  display: grid;
  flex: 0 0 28px;
  height: 28px;
  place-items: center;
  border-radius: 6px;
  background: var(--muted);
}
</style>
