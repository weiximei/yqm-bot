<script setup lang="ts">
/** 环境检测的 AI 工具区块。只读检测各品牌，将安装确认和已受理的任务交给设置页共用流程。 */
import { onMounted, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import { AIDiagnostic, checkAI, type AIDiagnosticView } from '@/services/workbench-settings'
import type { AIReleaseTask } from '../../composables/useAIReleases'
import { AIReleasePhase } from '../../types'

/** 内置工具各自使用后端固定的品牌安装策略。 */
const providers = [AiProvider.Codex, AiProvider.Claude, AiProvider.Google] as const
/** 诊断状态区分程序发现和登录状态。 */
const labels: Record<AIDiagnostic, string> = {
  [AIDiagnostic.Pending]: '尚未检测',
  [AIDiagnostic.Unavailable]: '未配置连接',
  [AIDiagnostic.Missing]: '未检测到可用程序',
  [AIDiagnostic.Configured]: '已配置',
  [AIDiagnostic.Authenticated]: '已就绪',
  [AIDiagnostic.SignedOut]: '已安装，待登录',
  [AIDiagnostic.Failed]: '检测失败'
}
/** 单个 AI 工具的公开检测反馈。 */
interface Inspection {
  /** 本机诊断结果，请求失败或未完成时为空。 */ result?: AIDiagnosticView
  /** 接口失败时可面向用户显示的提示。 */ error?: string
}

/** 父设置页持有的同一笔 AI 安装。 */
const props = defineProps<{
  /** 当前任务，尚未检测或没有任务时为空。 */ task?: AIReleaseTask
  /** 本机正在处理已受理的安装时，其他安装动作暂不可用。 */ installing: boolean
}>()
/** 选择动作交给统一的 AI 发行版确认界面。 */
const emit = defineEmits<{
  /** 需要核对的工具以及是否更新现有版本。 */ review: [provider: AiProvider, update: boolean]
  /** 展示当前后台任务的详情、错误或重试入口。 */ details: []
}>()

/** 每种品牌的本机探测独立结算。 */
const inspections = shallowRef<Partial<Record<AiProvider, Inspection>>>({})
/** 本轮固定三个品牌的探测是否仍在执行。 */
const busy = ref(false)
/** 当前区块的探测生命周期。 */
const life = new AbortController()

/** 并行读取三个已知品牌，独立保留部分失败时的成功结果。
 * @returns 本轮各项已结算，切出页面后不再修改视图。
 */
async function inspect(): Promise<void> {
  if (busy.value) return
  busy.value = true
  const outcomes = await Promise.allSettled(
    providers.map((provider) => checkAI(life.signal, provider))
  )
  if (life.signal.aborted) return
  outcomes.forEach((outcome, index) => {
    const provider = providers[index]!
    const result =
      outcome.status === 'fulfilled'
        ? { result: outcome.value }
        : { error: outcome.reason instanceof Error ? outcome.reason.message : '工具检测失败' }
    inspections.value = { ...inspections.value, [provider]: result }
  })
  busy.value = false
}

onMounted(inspect)
watch(
  () => props.task?.phase,
  (phase) => {
    if (phase === AIReleasePhase.Done) return inspect()
  }
)
onScopeDispose(() => life.abort())
</script>

<template>
  <section class="settings-card grid gap-3 p-4" aria-label="本机 AI 工具">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-sm font-medium">本机 AI 工具</h2>
      <Button size="sm" variant="outline" :disabled="busy" @click="inspect"
        >重新检测 AI 工具</Button
      >
    </div>
    <ul class="divide-y divide-border">
      <li
        v-for="provider in providers"
        :key="provider"
        class="flex flex-wrap items-center justify-between gap-2 py-2"
      >
        <div>
          <p class="text-sm font-medium">{{ aiProviderLabels[provider] }}</p>
          <p class="text-xs text-muted-foreground" role="status">
            {{
              inspections[provider]?.error ||
              (inspections[provider]?.result
                ? labels[inspections[provider].result.status]
                : busy
                  ? '检测中…'
                  : '尚未检测')
            }}
            <span v-if="inspections[provider]?.result?.version">
              · {{ inspections[provider]?.result?.version }}</span
            >
          </p>
        </div>
        <Button
          size="sm"
          variant="outline"
          :disabled="installing"
          @click="emit('review', provider, !!inspections[provider]?.result?.version)"
        >
          核对安装或更新
        </Button>
      </li>
    </ul>
    <div
      v-if="task?.operationId"
      class="flex flex-wrap items-center gap-2 border-t border-border pt-3"
    >
      <p class="text-xs text-muted-foreground" role="status">
        {{ task.name || aiProviderLabels[task.provider] }} ·
        {{
          task.error ||
          (task.phase === AIReleasePhase.Waiting
            ? '等待空闲'
            : installing
              ? '安装或更新中'
              : '安装或更新完成')
        }}
      </p>
      <Button size="sm" variant="outline" @click="emit('details')">查看 AI 安装任务</Button>
    </div>
  </section>
</template>
