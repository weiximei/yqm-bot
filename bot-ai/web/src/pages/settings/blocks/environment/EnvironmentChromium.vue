<script setup lang="ts">
/** 环境检测私有 Chromium 卡片。首次没有快照时检测空白页，安装由用户点击发起。 */
import { Button } from '@/components/ui/button'
import { testing } from '@/services/testing'
import {
  TestBrowserRecoveryAction,
  TestBrowserRecoveryPhase
} from '@/services/testing-browser-recovery'
import { useEnvironmentTask } from './useEnvironmentTask'

/** 环境检测和测试报告的 Chromium 状态来自同一个 Go 安装任务。 */
const { task, active, busy, error, start } = useEnvironmentTask(
  async (signal, initial) => {
    const result = await testing.browserEnvironment(signal)
    if (!result && initial)
      return testing.startBrowserEnvironment(TestBrowserRecoveryAction.Check, signal)
    return result ?? undefined
  },
  (snapshot) =>
    snapshot.phase === TestBrowserRecoveryPhase.Waiting ||
    snapshot.phase === TestBrowserRecoveryPhase.Installing ||
    snapshot.phase === TestBrowserRecoveryPhase.Checking
)

/** 各阶段的用户文案，进度由实际任务驱动。 */
const labels: Record<TestBrowserRecoveryPhase, string> = {
  [TestBrowserRecoveryPhase.Waiting]: '等待浏览器维护资源…',
  [TestBrowserRecoveryPhase.Installing]: '正在下载并安装 Chromium…',
  [TestBrowserRecoveryPhase.Checking]: '正在检测 Chromium…',
  [TestBrowserRecoveryPhase.Ready]: 'Chromium 已就绪',
  [TestBrowserRecoveryPhase.Failed]: 'Chromium 检测或修复未完成'
}

/** 在当前环境区块提交用户选择的动作。
 * @param action 检测或安装。
 * @returns 本机任务已受理或错误已经显示。
 */
async function run(action: TestBrowserRecoveryAction): Promise<void> {
  await start((signal) => testing.startBrowserEnvironment(action, signal))
}
</script>
<template>
  <section class="settings-card grid gap-2 p-4" aria-label="测试浏览器 Chromium">
    <h2 class="text-sm font-medium">测试浏览器 Chromium</h2>
    <p class="text-xs text-muted-foreground" role="status">
      {{ task ? labels[task.phase] : busy ? '正在读取浏览器状态…' : '尚未检测' }}
      <span v-if="task?.browser?.version"> · {{ task.browser.version }}</span>
    </p>
    <p v-if="error || task?.failure" class="text-xs text-danger" role="alert">
      {{ error || task?.failure?.message }}
    </p>
    <div class="flex flex-wrap gap-2">
      <Button
        size="sm"
        variant="outline"
        :disabled="busy || active"
        @click="run(TestBrowserRecoveryAction.Check)"
      >
        重新检测 Chromium
      </Button>
      <Button size="sm" :disabled="busy || active" @click="run(TestBrowserRecoveryAction.Install)">
        {{
          task?.phase === TestBrowserRecoveryPhase.Failed &&
          task.action === TestBrowserRecoveryAction.Install
            ? '重试安装 Chromium'
            : '安装或修复 Chromium'
        }}
      </Button>
    </div>
  </section>
</template>
