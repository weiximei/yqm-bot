<script setup lang="ts">
/** 工作台或项目概览。展示真实趋势、运行和项目，点击动作交给页面。 */
import { computed, shallowRef, watch } from 'vue'
import { testing } from '@/services/testing'
import type { EvidenceSummary, TestDevelopmentTask } from '@/services/testing-types'
import { ChevronRight, CirclePlay, Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import { TestOutcome, type TestProject, type TestRun } from '@/services/testing-types'
import { activeRun, testDate } from '../../presentation'
import RunState from '../runs/RunState.vue'
import TestingTrend from './TestingTrend.vue'

/** 项目和报告数据均由工作台入口提供。 */
const props = defineProps<{
  /** 全局概览提供空值。 */ project?: TestProject
  /** 项目内可继续验收的任务。 */ tasks: TestDevelopmentTask[]
  /** 可选择的项目。 */ projects: TestProject[]
  /** 当前项目或全局的运行。 */ runs: TestRun[]
  /** 全局项目统计筛选。 */ filter: string
}>()
/** 向页面发出导航、筛选和启动动作。 */
const emit = defineEmits<{
  /** 在当前项目开启需求对话。 */ requirements: []
  /** 打开上次验收或任务列表。 */ resume: [id?: string]
  /** 新建项目。 */ create: []
  /** 进入项目。 */ project: [id: string]
  /** 切换统计范围。 */ filter: [id: string]
  /** 打开运行报告。 */ run: [id: string]
  /** 跳转项目设置。 */ projects: []
  /** 打开运行设置。 */ start: []
  /** 打开当前项目用例或历史。 */ library: []
  /** 看运行历史。 */ history: []
}>()
/** 按来源区分显示的正在运行、待处理与最近结束项。 */
const running = computed(() => props.runs.filter((run) => activeRun(run.status)).slice(0, 4))
/** 仅失败或阻塞需要手动查看。 */
const pending = computed(() =>
  props.runs
    .filter((run) => run.status === TestOutcome.Failed || run.status === TestOutcome.Blocked)
    .slice(0, 4)
)
/** 最近真实报告，无活动运行结果。 */
const latest = computed(() => props.runs.filter((run) => !activeRun(run.status)).slice(0, 4))

/** 应用 Select 的项目筛选。
 * @param value 当前选中的项目 ID 或全局项。
 */
function changeFilter(value: unknown): void {
  if (typeof value === 'string') emit('filter', value)
}
/** 最近一份需要排查的失败或受阻报告。 */
const failure = computed(() =>
  props.runs.find((r) => r.status === TestOutcome.Failed || r.status === TestOutcome.Blocked)
)
/** 优先继续最近一次运行关联的有效任务，未跑过时使用首个项目任务。 */
const recentTask = computed(() => {
  if (!props.project) return undefined
  const id = props.runs.find((r) => r.taskId && props.tasks.some((t) => t.id === r.taskId))?.taskId
  return props.tasks.find((t) => t.id === id) ?? props.tasks[0]
})
/** 和任务详情共用实时统计，切换时取消读取，失败保留报告入口。 */
const summary = shallowRef<EvidenceSummary>()
watch(
  () =>
    JSON.stringify([
      recentTask.value,
      props.project?.revision,
      props.runs.map((r) => [r.id, r.status])
    ]),
  async (_v, _old, cleanup) => {
    const task = recentTask.value
    summary.value = undefined
    if (!task) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const result = await testing.taskAcceptance(task.id, controller.signal)
      if (!controller.signal.aborted) summary.value = result.summary
    } catch {
      if (!controller.signal.aborted) summary.value = undefined
    }
  },
  { immediate: true }
)
</script>
<template>
  <section class="testing-section">
    <div class="testing-heading">
      <div class="flex items-center gap-2">
        <span v-if="project" class="testing-monogram" aria-hidden="true">{{
          project.name.slice(0, 1)
        }}</span>
        <h2>{{ project?.name ?? 'AI 测试工作台' }}</h2>
        <span v-if="project" class="testing-muted">项目概览</span>
      </div>
      <div class="testing-actions">
        <Button v-if="project" size="sm" variant="outline" @click="emit('library')"
          >打开用例库</Button
        >
        <Select v-else :model-value="filter" @update:model-value="changeFilter">
          <SelectTrigger class="w-32" aria-label="统计范围"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部项目</SelectItem>
            <SelectItem v-for="item in projects" :key="item.id" :value="item.id">{{
              item.name
            }}</SelectItem>
          </SelectContent>
        </Select>
        <template v-if="project">
          <Button size="sm" variant="outline" @click="emit('requirements')">从需求开始</Button>
          <Button size="sm" variant="outline" @click="emit('resume', recentTask?.id)"
            >继续上次验收</Button
          >
          <Button v-if="failure" size="sm" variant="outline" @click="emit('run', failure.id)"
            >处理失败</Button
          ></template
        >
        <Button size="sm" @click="emit('start')"
          ><CirclePlay />{{ project ? '运行测试' : '发起测试' }}</Button
        >
      </div>
    </div>

    <article
      v-if="project"
      class="testing-panel testing-hero flex flex-wrap items-center justify-between gap-4"
    >
      <div>
        <p v-if="summary" class="testing-muted">
          {{ recentTask?.name }} · 已覆盖 {{ summary.covered }} · 可执行 {{ summary.ready }} ·
          有效通过 {{ summary.passed }} / {{ summary.total }} · 上轮未纳入 {{ summary.excluded }}
        </p>
        <p class="testing-muted">最近一次验证</p>
        <p class="my-2 text-xl font-medium">{{ latest[0]?.name ?? '尚未运行测试' }}</p>
        <Button v-if="latest[0]" variant="outline" size="sm" @click="emit('run', latest[0].id)"
          ><ChevronRight />查看报告</Button
        >
        <p v-else class="testing-muted">选择测试环境和用例，即可发起第一次验证。</p>
      </div>
      <div v-if="latest[0]" class="rounded-lg border bg-background px-4 py-3">
        <p class="testing-muted">实测环境 · 实测版本</p>
        <p>{{ latest[0].environment.name }} · {{ latest[0].environment.version || '—' }}</p>
      </div>
    </article>

    <div class="testing-grid overview-grid">
      <TestingTrend :runs="runs" :quality-only="!!project" />
      <div class="grid gap-2">
        <article
          v-for="group in [
            { name: '正在运行', items: running },
            { name: '待处理', items: pending }
          ]"
          :key="group.name"
          class="testing-panel"
        >
          <div class="testing-panel-heading">
            <h3>{{ group.name }}</h3>
            <span class="testing-muted">{{ group.items.length }} 项</span>
          </div>
          <p v-if="!group.items.length" class="testing-muted py-4">暂无{{ group.name }}的记录</p>
          <Button
            v-for="run in group.items"
            :key="run.id"
            type="button"
            variant="ghost"
            class="h-auto w-full justify-between py-2 text-left"
            @click="emit('run', run.id)"
          >
            <span class="min-w-0"
              ><span class="block truncate">{{ run.name }}</span
              ><span class="testing-muted"
                >{{ run.environment.name }} · {{ testDate(run.created) }}</span
              ></span
            >
            <ChevronRight class="text-muted-foreground" />
          </Button>
        </article>
      </div>
    </div>
    <TestingTrend v-if="!project" :runs="runs" quality-only />
    <section v-if="!project" class="grid gap-3">
      <div class="flex items-center justify-between">
        <h3 class="text-base font-medium">测试项目</h3>
        <Button variant="ghost" size="sm" @click="emit('projects')">管理项目</Button>
      </div>
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Button
          v-for="item in projects"
          :key="item.id"
          variant="outline"
          class="h-20 justify-between bg-card px-3"
          @click="emit('project', item.id)"
        >
          <span class="min-w-0 text-left"
            ><span class="flex items-center gap-2"
              ><span class="testing-monogram">{{ item.name.slice(0, 1) }}</span
              >{{ item.name }}</span
            ><small class="testing-muted">{{ item.environments.length }} 个测试环境</small></span
          ><ChevronRight />
        </Button>
        <Button variant="outline" class="h-20 border-dashed bg-transparent" @click="emit('create')"
          ><Plus />新建测试项目</Button
        >
      </div>
    </section>
    <article v-else class="testing-panel">
      <div class="testing-panel-heading">
        <h3>测试环境</h3>
        <Button size="sm" variant="ghost" @click="emit('projects')">管理环境</Button>
      </div>
      <p v-if="!project.environments.length" class="testing-empty">尚未配置测试环境</p>
      <div
        v-for="environment in project.environments"
        :key="environment.id"
        class="testing-panel-row"
      >
        <span>{{ environment.name }}</span
        ><span class="testing-muted">预设版本 {{ environment.version || '—' }}</span>
      </div>
    </article>
    <article class="testing-panel">
      <div class="testing-panel-heading">
        <h3>最近运行</h3>
        <Button size="sm" variant="ghost" @click="emit('history')">查看运行历史</Button>
      </div>
      <p v-if="!latest.length" class="testing-empty">暂无可查看的测试报告</p>
      <div v-for="run in latest" :key="run.id" class="testing-panel-row">
        <div>
          <span class="font-medium">{{ run.name }}</span>
          <p class="testing-muted">{{ run.environment.name }} · {{ testDate(run.created) }}</p>
        </div>
        <div class="testing-actions">
          <RunState :status="run.status" /><Button
            size="sm"
            variant="outline"
            @click="emit('run', run.id)"
            >查看报告</Button
          >
        </div>
      </div>
    </article>
  </section>
</template>
<style scoped>
.overview-grid {
  grid-template-columns: minmax(0, 2fr) minmax(270px, 1fr);
}
@media (max-width: 1000px) {
  .overview-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
