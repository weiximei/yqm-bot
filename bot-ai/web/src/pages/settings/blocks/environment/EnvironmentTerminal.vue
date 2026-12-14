<script setup lang="ts">
/** 环境检测的终端依赖区块。读取原生终端按需触发的同一笔任务，也可以手动发起准备。 */
import { Button } from '@/components/ui/button'
import {
  prepareTerminal,
  readTerminalPreparation,
  TerminalPreparationPhase
} from '@/services/terminal-preparation'
import { useEnvironmentTask } from './useEnvironmentTask'

/** 原生终端和设置页共用的准备状态与操作。 */
const { task, active, busy, error, start } = useEnvironmentTask(
  readTerminalPreparation,
  (snapshot) => snapshot.phase === TerminalPreparationPhase.Preparing
)
/** 展示执行端实际回传的阶段。 */
const labels: Record<TerminalPreparationPhase, string> = {
  [TerminalPreparationPhase.Preparing]: '正在检测并准备所需组件…',
  [TerminalPreparationPhase.Ready]: '终端运行依赖已就绪',
  [TerminalPreparationPhase.Failed]: '终端运行依赖未就绪'
}
</script>

<template>
  <section class="settings-card grid gap-2 p-4" aria-label="终端运行依赖">
    <h2 class="text-sm font-medium">终端运行依赖</h2>
    <p class="text-xs text-muted-foreground" role="status">
      {{
        task ? labels[task.phase] : busy ? '正在读取终端环境状态…' : 'Node PTY 会在使用时按需准备。'
      }}
    </p>
    <p v-if="error || task?.message" class="text-xs text-danger" role="alert">
      {{ error || task?.message }}
    </p>
    <div>
      <Button
        size="sm"
        variant="outline"
        :disabled="busy || active"
        @click="start(prepareTerminal)"
      >
        {{
          task?.phase === TerminalPreparationPhase.Failed
            ? '重试准备终端依赖'
            : '检查并准备终端依赖'
        }}
      </Button>
    </div>
  </section>
</template>
