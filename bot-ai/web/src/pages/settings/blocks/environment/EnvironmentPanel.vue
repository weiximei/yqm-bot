<script setup lang="ts">
/** 环境检测的私有区块。汇总依赖检测与操作，AI 发行版确认沿用父设置页持有的任务。 */
import type { AiProvider } from '@/pages/bot/types'
import GitStatusPanel from '@/components/business/workspace/GitStatusPanel.vue'
import { desktopApplication } from '@/services/desktop-updates'
import DesktopUpdatesPanel from '../updates/DesktopUpdatesPanel.vue'
import EnvironmentAI from './EnvironmentAI.vue'
import EnvironmentChromium from './EnvironmentChromium.vue'
import EnvironmentTerminal from './EnvironmentTerminal.vue'
import type { AIReleaseTask } from '../../composables/useAIReleases'

/** 当前 AI 工具后台操作来自父设置页。 */
const props = defineProps<{
  /** 最近的 AI 发行版任务，首次进入时可空。 */ task?: AIReleaseTask
  /** 当前 AI 任务是否正在运行。 */ installing: boolean
}>()
/** 发行版详细确认继续由设置页导航和页脚管理。 */
const emit = defineEmits<{
  /** 核对选中的品牌与安装方式。 */ review: [provider: AiProvider, update: boolean]
  /** 打开正在运行或已完成的任务详情。 */ details: []
}>()

/** 可独立检测的本机依赖身份，用于保持区块实例及各自读取周期。 */
enum EnvironmentCheck {
  /** 工作空间使用的 Git。 */ Git = 'git',
  /** AI 测试执行器使用的 Chromium。 */ Chromium = 'chromium',
  /** Node PTY 按需准备的运行时。 */ Terminal = 'terminal'
}

/** 独立依赖在此登记视图。业务操作由各组件调用现有 Go 服务。 */
const checks = [
  { id: EnvironmentCheck.Git, view: GitStatusPanel, props: { monitor: true } },
  { id: EnvironmentCheck.Chromium, view: EnvironmentChromium, props: {} },
  { id: EnvironmentCheck.Terminal, view: EnvironmentTerminal, props: {} }
]

/** 已注入更新桥接的桌面环境才显示软件更新。 */
const desktop = desktopApplication()
</script>

<template>
  <div class="grid gap-3">
    <component v-for="check in checks" :is="check.view" :key="check.id" v-bind="check.props" />
    <EnvironmentAI
      :task="props.task"
      :installing="props.installing"
      @review="(provider, update) => emit('review', provider, update)"
      @details="emit('details')"
    />
    <section v-if="desktop" class="grid gap-2" aria-label="桌面软件更新">
      <h2 class="text-sm font-medium">桌面软件更新</h2>
      <DesktopUpdatesPanel monitor />
    </section>
  </div>
</template>
