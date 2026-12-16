<script setup lang="ts">
/** 开发任务列表私有区块。按项目索引显示任务，导航与会话切换由工作台外壳完成。 */
import { testing } from '@/services/testing'
import type { EvidenceSummary } from '@/services/testing-types'
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  TestOutcome,
  type TestDevelopmentTask,
  type TestProject,
  type TestRun
} from '@/services/testing-types'
import { NavigationItem } from '@/stores/navigation'
import { activeRun } from '../../presentation'

/** 已选项目和其开发任务。 */
const props = defineProps<{
  /** 当前项目，尚未接入项目时为空。 */ project?: TestProject
  /** 当前项目的任务列表。 */ tasks: TestDevelopmentTask[]
  /** 当前项目的近期运行报告，按受理时间倒序。 */ runs: TestRun[]
}>()

/** 项目任务列表的内部分组。 */
enum TaskFilter {
  /** 查看所有当前项目的开发任务。 */ All = 'all',
  /** 无完整验收报告或有待覆盖规则。 */ Pending = 'pending',
  /** 最新完整结算的运行对应旧需求。 */ Stale = 'stale'
}
/** 当前可见的任务类别。 */
const filter = ref(TaskFilter.All)
/** 按真实结算归类的筛选文案。 */
const filters = [
  { key: TaskFilter.All, title: '全部任务' },
  { key: TaskFilter.Pending, title: '待验收' },
  { key: TaskFilter.Stale, title: '待复测' }
]
/** 最新已结算的运行快照。 */
const lastRuns = computed(() => {
  const result = new Map<string, TestRun>()
  for (const run of props.runs) {
    if (run.taskId && !activeRun(run.status) && !result.has(run.taskId)) result.set(run.taskId, run)
  }
  return result
})
/** 列表沿用详情汇总，串行读取，切换项目、任务或报告时废弃过期请求。 */
const summaries = ref<Record<string, EvidenceSummary>>({})
watch(
  () => JSON.stringify([props.project, props.tasks, props.runs.map((r) => [r.id, r.status])]),
  async (_key, _prev, cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    summaries.value = {}
    for (const task of props.tasks) {
      if (controller.signal.aborted) return
      try {
        const preview = await testing.taskAcceptance(task.id, controller.signal)
        if (preview.summary && !controller.signal.aborted)
          summaries.value[task.id] = preview.summary
      } catch {
        if (!controller.signal.aborted) delete summaries.value[task.id]
      }
    }
  },
  { immediate: true }
)
/** 当前筛选可见的任务。 */
const tasks = computed(() =>
  props.tasks.filter((task) => {
    if (filter.value === TaskFilter.All) return true
    const last = lastRuns.value.get(task.id)
    const summary = summaries.value[task.id]
    if (summary && filter.value === TaskFilter.Pending)
      return !summary.total || summary.passed < summary.total
    if (summary?.total && summary.total === summary.passed) return false
    if (filter.value === TaskFilter.Stale) return !!last && last.taskRevision < task.revision
    return (
      !last ||
      (last.taskRevision === task.revision &&
        (last.status !== TestOutcome.Passed ||
          !last.acceptance?.length ||
          last.acceptance.some(({ included }) => !included)))
    )
  })
)
/** 向父页面提交路由动作。 */
const emit = defineEmits<{
  /** 打开指定开发任务。 */ task: [id: string]
  /** 打开可关联任务的工作台。 */ workspace: [page: NavigationItem.Bot | NavigationItem.Agent]
}>()

/** 返回任务登记的环境及部署状态。
 * @param task 当前列表项。
 * @returns 有环境时返回实际显示名，否则给出待补状态。
 */
function environmentLabel(task: TestDevelopmentTask): string {
  const environment = props.project?.environments.find(({ id }) => id === task.environmentId)
  if (!environment) return '等待配置环境'
  return environment.version ? environment.name : environment.name + ' · 待登记被测版本'
}
</script>

<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>开发任务</h2>
        <p>跟踪需求澄清、用例收集和验收进度。</p>
      </div>
    </header>
    <div class="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
      <article class="testing-panel">
        <div class="testing-panel-heading"><h3>{{ project?.name || '测试项目' }}</h3></div>
        <div class="testing-actions mt-3" aria-label="验收状态筛选">
          <Button
            v-for="option in filters"
            :key="option.key"
            size="xs"
            :variant="filter === option.key ? 'secondary' : 'ghost'"
            :aria-pressed="filter === option.key"
            @click="filter = option.key"
            >{{ option.title }}</Button
          >
        </div>
        <p v-if="!tasks.length" class="testing-empty">
          {{ props.tasks.length ? '没有符合筛选条件的任务。' : '这个项目还没有关联开发任务。' }}
        </p>
        <div v-for="task in tasks" :key="task.id" class="testing-panel-row">
          <div class="min-w-0 break-words">
            <span class="font-medium">{{ task.name }}</span>
            <p class="testing-muted mt-1">
              {{ environmentLabel(task) }} · 需求版本 R{{ task.revision }}
              <span v-if="summaries[task.id]">
                · 有效通过 {{ summaries[task.id]?.passed }} / {{ summaries[task.id]?.total }}</span
              >
            </p>
          </div>
          <Button size="sm" variant="ghost" @click="emit('task', task.id)">打开任务</Button>
        </div>
      </article>
      <article class="testing-panel">
        <div class="testing-panel-heading"><h3>从开发会话关联任务</h3></div>
        <p class="testing-muted mt-2">
          在 Bot、Agent 聊天或 Agent 终端中打开「需求与测试」，选择此项目。
        </p>
        <div class="testing-actions mt-3">
          <Button size="xs" variant="outline" @click="emit('workspace', NavigationItem.Bot)"
            >Bot 入口</Button
          >
          <Button size="xs" variant="outline" @click="emit('workspace', NavigationItem.Agent)"
            >Agent 入口</Button
          >
        </div>
      </article>
    </div>
  </section>
</template>
