<script setup lang="ts">
/** AI 设置私有安装或更新步骤。由 Go 确认版本与结果，父级发起和保留安装任务。 */
import { computed } from 'vue'
import {
  ArrowLeft,
  Check,
  Circle,
  Clock,
  ExternalLink,
  FileText,
  LoaderCircle,
  TriangleAlert
} from '@lucide/vue'
import { Button } from '@/components/ui/button'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import { AIInstallComponent } from '@/services/workbench-settings'
import { AIReleasePhase } from '../../types'
import type { AIReleaseTask } from '../../composables/useAIReleases'
import { aiConnectionIcon, directoryAgentIcons } from './connection-display'

/** 页面展示选定的稳定发行版和已收到的任务状态。 */
const props = defineProps<{
  /** 安装确认、运行或响应状态。 */ task: AIReleaseTask
}>()
/** 返回不影响已经得到用户确认的本机安装。 */
const emit = defineEmits<{
  /** 回到发起操作的位置。 */ back: []
  /** 前往 Go 已保存的新连接。 */ profile: [id: string]
}>()
/** 用户选择的实际工具，外部安装固定走 OpenCode。 */
const name = computed(
  () =>
    props.task.name ??
    props.task.agent?.name ??
    (props.task.provider === AiProvider.External
      ? 'OpenCode'
      : aiProviderLabels[props.task.provider])
)
/** 已确认的安装范围，恢复后台任务时由 Go 的任务快照补足。 */
const component = computed(() => props.task.component ?? props.task.release?.component)
/** 适配器、运行时和完整工具分别显示已确认的安装范围。 */
const versionLabel = computed(() => {
  if (component.value === AIInstallComponent.Adapter) return '适配器版本'
  if (component.value === AIInstallComponent.Runtime) return '运行时版本'
  return '目标版本'
})
/** 处理中展示真实范围内的阶段，Go 接口在整个安装完成后返回。 */
const activity = computed(() =>
  props.task.phase === AIReleasePhase.Running
    ? component.value
      ? '正在准备所需组件…'
      : '正在下载并校验发行包…'
    : props.task.phase === AIReleasePhase.Loading
      ? '正在检查本机安装和可用版本…'
      : ''
)

/** 日志仅使用 Go 已实际记录的时间和公开失败原因。 */
const log = computed(() => {
  const times = props.task.times
  if (!times) return []
  return [
    { time: times.queuedAt, label: '本地服务收到操作确认' },
    { time: times.startedAt, label: '开始下载、校验并发布' },
    {
      time: times.finishedAt,
      label: props.task.error || '已校验并发布发行包'
    }
  ].filter(({ time }) => time > 0)
})
</script>

<template>
  <section
    class="settings-stack ai-release-panel"
    :aria-label="task.update ? '更新详情' : '安装详情'"
  >
    <div class="flex min-h-10 items-center gap-3">
      <SettingsIcon
        :name="
          task.agentId
            ? directoryAgentIcons[task.agentId]
            : task.provider === AiProvider.External
              ? 'opencode'
              : aiConnectionIcon(task.provider)
        "
        :size="28"
      />
      <div class="min-w-0">
        <h3>{{ name }}</h3>
        <p class="settings-caption">
          {{
            component
              ? '使用已安装的组件'
              : task.release?.installed
                ? '当前运行版本 ' + task.release.installed
                : '官方稳定版'
          }}
        </p>
      </div>
    </div>
    <div v-if="task.phase === AIReleasePhase.Waiting" class="ai-release-box" role="status">
      <h3 class="flex items-center gap-2">
        <Clock :size="16" :stroke-width="1.5" aria-hidden="true" />等待空闲
      </h3>
      <p>当前会话继续运行，结束后本机服务会自动开始{{ task.update ? '更新' : '安装' }}。</p>
    </div>
    <p v-if="task.trackingError" class="settings-caption" role="status">{{ task.trackingError }}</p>
    <p
      v-if="task.phase === AIReleasePhase.Confirm && component === AIInstallComponent.Existing"
      role="status"
    >
      已找到可用的本机工具，可以直接使用。
    </p>
    <dl v-else-if="task.phase === AIReleasePhase.Confirm && task.release" class="ai-release-box">
      <div v-if="!task.update">
        <dt>目标电脑</dt>
        <dd>这台电脑</dd>
      </div>
      <div v-if="!task.update && !component">
        <dt>版本通道</dt>
        <dd>稳定版</dd>
      </div>
      <div v-if="task.update">
        <dt>当前版本</dt>
        <dd>{{ task.release.installed || '未确认' }}</dd>
      </div>
      <div>
        <dt>{{ versionLabel }}</dt>
        <dd>{{ task.release.latest }}{{ component ? '' : ' · 稳定版' }}</dd>
      </div>
      <div>
        <dt>{{ task.update ? '更新来源' : '安装来源' }}</dt>
        <dd>{{ task.agent?.package || '官方发布渠道' }}</dd>
      </div>
      <div v-if="!task.update">
        <dt>完成后</dt>
        <dd>自动检查连接，按工具提示完成登录</dd>
      </div>
    </dl>
    <div
      v-if="task.phase === AIReleasePhase.Confirm && component !== AIInstallComponent.Existing"
      class="ai-release-box"
    >
      <p class="flex items-center gap-2">
        <Check :size="16" aria-hidden="true" />{{
          component ? '已找到可复用的组件' : '本机服务已确认稳定版'
        }}
      </p>
      <p class="flex items-center gap-2">
        <Circle :size="16" aria-hidden="true" />{{
          component ? '安装前重新检查本机组件' : '安装前检查版本是否适用于这台电脑'
        }}
      </p>
    </div>
    <p
      v-if="task.phase === AIReleasePhase.Confirm && component !== AIInstallComponent.Existing"
      class="settings-caption"
    >
      {{
        component
          ? '只补齐缺少的组件。'
          : task.update
            ? '有正在运行的会话时，更新会等到空闲后开始。发行包会发布到工作台目录。'
            : '确认后安装到工作台目录，按需准备适配器和 Node.js。'
      }}
    </p>
    <Button
      v-if="task.phase === AIReleasePhase.Confirm && task.guide"
      as-child
      variant="ghost"
      class="mr-auto"
    >
      <a :href="task.guide" target="_blank" rel="noopener noreferrer">
        <ExternalLink :size="16" :stroke-width="1.5" aria-hidden="true" />查看安装详情
      </a>
    </Button>
    <div v-if="activity" class="grid gap-2" role="status">
      <span class="settings-caption">{{ activity }}</span>
      <div class="ai-progress-track" role="progressbar" :aria-label="activity">
        <span aria-hidden="true" />
      </div>
    </div>
    <div v-if="task.phase === AIReleasePhase.Running" class="ai-release-box">
      <p class="flex items-center gap-2">
        <Check :size="16" aria-hidden="true" />{{ component ? '复用已安装组件' : '选择官方版本' }}
        <span class="ml-auto settings-caption">完成</span>
      </p>
      <p class="flex items-center gap-2">
        <LoaderCircle :size="16" aria-hidden="true" />下载、校验并发布<span
          class="ml-auto settings-caption"
          >进行中</span
        >
      </p>
      <p class="flex items-center gap-2">
        <Circle :size="16" aria-hidden="true" />重新检查连接<span class="ml-auto settings-caption"
          >等待</span
        >
      </p>
    </div>
    <div
      v-if="task.phase === AIReleasePhase.Failed"
      class="ai-release-message ai-release-error"
      role="alert"
    >
      <h3 class="flex items-center gap-2">
        <TriangleAlert :size="16" aria-hidden="true" />{{
          task.release || task.operationId ? '安装未完成' : '无法查询版本'
        }}
      </h3>
      <p>{{ task.error }}</p>
    </div>
    <details v-if="log.length" class="ai-release-log">
      <summary><FileText :size="16" :stroke-width="1.5" aria-hidden="true" />查看日志</summary>
      <ul class="ai-release-box">
        <li v-for="{ time, label } in log" :key="label">
          <time :datetime="new Date(time).toISOString()" class="settings-caption">
            {{ new Date(time).toLocaleTimeString() }}
          </time>
          {{ label }}
        </li>
      </ul>
    </details>
    <Button
      v-if="task.phase === AIReleasePhase.Done && task.guide"
      as-child
      variant="ghost"
      class="mr-auto"
    >
      <a :href="task.guide" target="_blank" rel="noopener noreferrer">
        <ExternalLink :size="16" :stroke-width="1.5" aria-hidden="true" />查看工具登录说明
      </a>
    </Button>
    <div
      v-if="task.phase === AIReleasePhase.Done"
      class="ai-release-message ai-release-success"
      role="status"
    >
      <h3>
        {{ component ? '所需组件已就绪' : task.update ? '更新包已安装' : '安装完成' }} ·
        {{ task.version ?? task.release?.latest }}
      </h3>
      <template v-if="task.result?.profileId">
        <p>已添加到工作台。打开连接管理后可以继续授权。</p>
        <Button variant="outline" @click="emit('profile', task.result.profileId)">管理连接</Button>
      </template>
      <p v-else-if="task.result?.notice">{{ task.result.notice }}</p>
      <p v-else-if="component">工作台已接入现有工具，可按提示登录。</p>
      <p v-else>已安装到工作台目录。重新检查连接后，可按工具提示登录。</p>
    </div>
    <Button variant="ghost" class="mr-auto" @click="emit('back')">
      <ArrowLeft :size="16" aria-hidden="true" />{{
        task.agentId ? '返回 Agent 目录' : '返回 AI 设置'
      }}
    </Button>
  </section>
</template>

<style scoped>
.ai-release-box,
.ai-release-message {
  display: grid;
  gap: 8px;
  padding: 12px;
  border-radius: 8px;
  background: var(--muted);
}
.ai-release-box > div {
  display: grid;
  grid-template-columns: minmax(72px, 104px) minmax(0, 1fr);
}
.ai-release-box dt {
  color: var(--muted-foreground);
}
.ai-release-error {
  background: color-mix(in srgb, var(--danger) 16%, var(--surface));
  color: var(--danger);
}
.ai-release-success {
  background: var(--successBg);
}
.ai-release-log summary {
  display: flex;
  width: fit-content;
  min-height: 28px;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  border-radius: 6px;
  cursor: pointer;
}
.ai-release-log summary:hover {
  background: var(--hover);
}
.ai-release-log time {
  margin-inline-end: 8px;
}
.ai-progress-track {
  height: 4px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--border);
}
.ai-progress-track span {
  display: block;
  width: 38%;
  height: 100%;
  border-radius: inherit;
  background: var(--primary);
  animation: ai-release-progress 1.5s ease-in-out infinite alternate;
}
@keyframes ai-release-progress {
  from {
    transform: translateX(0);
  }
  to {
    transform: translateX(163%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .ai-progress-track span {
    animation: none;
  }
}
</style>
