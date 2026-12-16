<script setup lang="ts">
/**
 * Bot 和 Agent 共用的「需求与测试」侧栏。使用真实会话 ID 关联共同任务。
 * 挂载时读取，卸载时取消订阅；收集开关由 Go 按窗口持久化，终端无结构化来源时支持补录。
 * @example
 * <ConversationTestingPanel :kind="TestSource.Agent" :session-id="currentId"
 *   @close="testingOpen = false" @task="openTestingTask" />
 */
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import GroupAcceptance from './GroupAcceptance.vue'
import { Textarea } from '@/components/ui/textarea'
import { testing } from '@/services/testing'
import {
  TestSource,
  TestCoverage,
  type TestConversationLink,
  type TestDevelopmentTask,
  type TestRequirement,
  type TestConversationView
} from '@/services/testing-types'

/** 共享组件的定位上下文，切换时父组件用稳定会话 ID 作为 key。 */
const props = defineProps<{
  /** 群聊入口才提供群 ID。 */ groupId?: string
  /** 群内可指派成员。 */ members?: readonly {
    /** 成员身份。 */ id: string
    /** 公开名称。 */ name: string
  }[]
  /** 来源类型。 */ kind: TestSource
  /** 终端连接是否有可识别的结构化历史。 */ terminalStructured?: boolean
  /** 持久化后的会话身份。 */ sessionId: string
}>()
/** 所有跨工作台动作交回宿主。 */
const emit = defineEmits<{
  /** 收起侧栏。 */ close: []
  /** 打开指定测试项目任务。 */ task: [task: TestDevelopmentTask]
  /** 打开公共 AI 测试设置。 */ settings: []
  /** 打开工作台的项目接入界面。 */ projects: []
  /** 定位同窗口的已保存消息。 */ source: [value: TestRequirement]
}>()
/** 最近同步的服务索引。 */
const saved = shallowRef<TestConversationView>()
/** 当前会话关联和单窗口停收偏好。 */
const link = shallowRef<TestConversationLink>()
/** 表单所选测试项目。 */
const projectId = ref('')
/** 表单所选测试环境。 */
const environmentId = ref('')
/** 准备关联的已有任务，空表示新建。 */
const existingTaskId = ref('')
/** 新任务的名称。 */
const name = ref('')
/** 手工补录原文。 */
const source = ref('')
/** 手工核对的规则预期，空表示待确认。 */
const expected = ref('')
/** 是否展开补录表单。 */
const manual = ref(false)
/** 当前显式引用的需求转测试规则，未选时走原有人工补录。 */
const cited = shallowRef<TestRequirement>()
/** 是否正在发起变更。 */
const busy = ref(false)
/** 是否读取输入索引。 */
const loading = ref(true)
/** 接口或本地校验提示。 */
const error = ref('')
/** 只创建一次的写入生命周期。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 当前开发任务，各窗口使用同一 ID。 */
const task = computed(() => saved.value?.tasks.find((item) => item.id === link.value?.taskId))
/** 关联表单展示项目归属及候选环境。 */
const selectedProject = computed(() =>
  saved.value?.projects.find((item) => item.id === projectId.value)
)
/** 已关联任务的实际项目与环境。 */
const taskProject = computed(() =>
  saved.value?.projects.find((item) => item.id === task.value?.projectId)
)
/** 任务当前关联的部署配置。 */
const taskEnvironment = computed(() =>
  taskProject.value?.environments.find((item) => item.id === task.value?.environmentId)
)
/** 同项目可从其他窗口接续的任务。 */
const compatible = computed(
  () => saved.value?.tasks.filter((item) => item.projectId === projectId.value) ?? []
)
/** 自动收集需全局开启且窗口跟随。没有结构化消息的终端不启用。 */
const collecting = computed(
  () =>
    saved.value?.autoCollect &&
    !link.value?.disabled &&
    (props.kind !== TestSource.Terminal || props.terminalStructured)
)

/** 刷新项目和当前窗口关联。
 * @param signal 当前监听周期信号。
 * @param foreground 是否刷新错误与首次加载。
 */
async function refresh(signal = life.signal, foreground = false): Promise<void> {
  try {
    const next = await testing.conversation(props.kind, props.sessionId, signal)
    if (signal.aborted) return
    if (!busy.value || foreground) {
      saved.value = next
      link.value = next.link
    }
    if (!projectId.value) {
      projectId.value = next.projects[0]?.id ?? ''
      environmentId.value = next.projects[0]?.environments[0]?.id ?? ''
    }
    if (foreground) error.value = ''
  } catch (reason) {
    if (!signal.aborted && foreground)
      error.value = reason instanceof Error ? reason.message : '读取需求任务失败。'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

watch(
  () => props.sessionId,
  (_id, _previous, cleanup) => {
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    /** 连续读取需求版本，始终只安排一次后续刷新。 */
    async function tick(first: boolean): Promise<void> {
      if (!busy.value) await refresh(controller.signal, first)
      if (!controller.signal.aborted) timer = setTimeout(() => tick(false), 2500)
    }
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    return tick(true)
  },
  { immediate: true }
)

/** 当前项目改变时清除其他项目的表单关联。 */
function changeProject(): void {
  existingTaskId.value = ''
  environmentId.value = selectedProject.value?.environments[0]?.id ?? ''
}

/** 串行执行变更并刷新 Go 结果。
 * @param work 需要持有操作状态的异步回调。
 */
async function mutate(work: () => Promise<void>): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await work()
    await refresh(life.signal, true)
  } catch (reason) {
    if (!life.signal.aborted) error.value = reason instanceof Error ? reason.message : '操作失败。'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 创建或选择已登记任务后关联当前窗口。 */
function connect(): Promise<void> {
  return mutate(async () => {
    if (!link.value) return
    if (!existingTaskId.value) {
      const item = await testing.saveTask(
        {
          id: '',
          projectId: projectId.value,
          environmentId: environmentId.value,
          name: name.value,
          revision: 0,
          requirements: []
        },
        life.signal
      )
      existingTaskId.value = item.id
    }
    link.value = await testing.saveLink(
      { ...link.value, taskId: existingTaskId.value },
      life.signal
    )
  })
}

/** 更改当前窗口跟随状态，不修改全局设置。
 * @param follow 是否跟随全局。
 */
function toggle(follow: boolean): Promise<void> {
  return mutate(async () => {
    if (link.value)
      link.value = await testing.saveLink({ ...link.value, disabled: !follow }, life.signal)
  })
}

/** 解绑当前窗口，保留共享任务和所有规则。 */
function disconnect(): Promise<void> {
  return mutate(async () => {
    if (link.value) link.value = await testing.saveLink({ ...link.value, taskId: '' }, life.signal)
    manual.value = false
    cited.value = undefined
  })
}

/** 引用共享需求中的一条规则，保留人员看到的业务预期和版本。
 * @param rule 当前共享任务的规则。
 */
function cite(rule: TestRequirement): void {
  cited.value = rule
  source.value = ''
  expected.value = ''
  manual.value = true
}

/** 打开或收起通用来源补录。 */
function toggleManual(): void {
  const wasManual = manual.value && !cited.value
  cited.value = undefined
  source.value = ''
  expected.value = ''
  manual.value = !wasManual
}

/** 保存本次确认或人工补录，不改变自动收集设置。 */
function submit(): Promise<void> {
  return mutate(async () => {
    if (!task.value) return
    const value = {
      kind: props.kind,
      sessionId: props.sessionId,
      source: source.value,
      expected: expected.value
    }
    if (cited.value) {
      await testing.correctRequirement(
        { ...value, ruleId: cited.value.id, revision: cited.value.coverageRevision },
        life.signal
      )
    } else await testing.addRequirement(task.value.id, value, life.signal)
    source.value = ''
    expected.value = ''
    manual.value = false
    cited.value = undefined
  })
}
</script>

<template>
  <aside class="conversation-testing scrollbar-visible" aria-label="需求与测试侧栏">
    <header class="mb-3 flex items-center justify-between">
      <h2 class="text-lg font-medium">需求与测试</h2>
      <Button size="icon-sm" variant="ghost" aria-label="关闭需求与测试" @click="emit('close')"
        ><X
      /></Button>
    </header>
    <p v-if="loading" class="text-xs text-muted-foreground" role="status">正在读取测试任务…</p>
    <p v-if="error" class="rounded-lg border p-2 text-xs text-danger" role="alert">
      {{ error }}
      <Button size="xs" variant="outline" @click="refresh(undefined, true)">重试</Button>
    </p>
    <template v-if="task">
      <GroupAcceptance
        v-if="groupId && members"
        :key="task.id"
        :group-id="groupId"
        :session-id="sessionId"
        :task="task"
        :members="members"
        @open="emit('task', task)"
      />
      <article class="panel-card">
        <h3>{{ task.name }}</h3>
        <p class="caption">{{ taskProject?.name }} · {{ taskEnvironment?.name }}</p>
        <p class="mt-1 text-xs text-primary">
          开发中 · {{ taskEnvironment?.version ? '已登记部署版本' : '待代码就绪' }}
        </p>
      </article>
      <article class="panel-card">
        <label class="flex items-start justify-between gap-2"
          ><span>当前对话自动收集</span
          ><Switch
            :model-value="!link?.disabled"
            :disabled="busy || (kind === TestSource.Terminal && !terminalStructured)"
            @update:model-value="toggle"
        /></label>
        <p class="caption mt-1" :class="collecting ? 'text-success' : 'text-warning'">
          {{
            kind === TestSource.Terminal && !terminalStructured
              ? '当前连接没有结构化消息，请使用补充来源。'
              : link?.disabled
                ? '仅此窗口关闭'
                : collecting
                  ? '跟随全局 · 已开启'
                  : '跟随全局 · 已停收'
          }}
        </p>
        <Button v-if="!saved?.autoCollect" size="xs" variant="ghost" @click="emit('settings')"
          >打开 AI 测试设置</Button
        >
        <p v-if="collecting" class="caption mt-1">
          直接在会话中确认验收预期；仍有歧义的讨论会汇入待确认项。
        </p>
      </article>
      <article class="panel-card">
        <h3>需求版本 R{{ task.revision }}</h3>
        <p v-if="!task.requirements.length" class="caption mt-2">暂无已收集的规则。</p>
        <details
          v-for="item in task.requirements.filter((entry) => !entry.superseded)"
          :key="item.kind + item.sessionId + item.id"
          class="mt-2 border-t pt-2"
        >
          <summary class="cursor-pointer break-words">
            {{ item.expected || '待确认 · ' + (item.candidate || item.source) }}
          </summary>
          <p class="caption mt-2 whitespace-pre-wrap">{{ item.source }}</p>
          <Button
            v-if="item.kind === kind && item.sessionId === sessionId"
            size="xs"
            variant="ghost"
            @click="emit('source', item)"
            >定位来源消息</Button
          >
          <Button
            v-if="item.chatPointId && item.expected"
            size="xs"
            variant="outline"
            class="mt-2"
            @click="cite(item)"
            >引用规则</Button
          >
        </details>
      </article>
      <article class="panel-card">
        <h3>用例收集</h3>
        <p class="caption mt-1">已确认规则正在后台与项目用例核对。</p>
        <ul class="mt-2 grid gap-1">
          <li
            v-for="item in task.requirements.filter((entry) => entry.expected && !entry.superseded)"
            :key="item.id"
            class="flex items-start justify-between gap-2"
          >
            <span>{{ item.expected }}</span
            ><span class="shrink-0 rounded bg-secondary px-1 text-xs text-muted-foreground">{{
              item.coverage === TestCoverage.Existing
                ? '已有关联'
                : item.coverage === TestCoverage.Draft
                  ? item.priorAssetId
                    ? '修改草稿'
                    : '新增草稿'
                  : item.coverage === TestCoverage.Failed
                    ? '可重试'
                    : item.coverage === TestCoverage.Uncovered
                      ? '待生成'
                      : '核对中'
            }}</span>
          </li>
        </ul>
        <Button size="xs" variant="outline" class="mt-2" @click="toggleManual">补充来源</Button>
      </article>
      <form v-if="manual" class="panel-card grid gap-2" @submit.prevent="submit">
        <template v-if="cited">
          <h3>确认规则变更</h3>
          <p class="caption break-words">当前预期 · {{ cited.expected }}</p>
        </template>
        <label class="grid gap-1">来源原话<Textarea v-model="source" rows="3" required /></label>
        <label class="grid gap-1"
          >确认的验收预期<Textarea v-model="expected" rows="2" placeholder="不确定时留空"
        /></label>
        <Button
          size="sm"
          type="submit"
          :disabled="busy || !source.trim() || (!!cited && !expected.trim())"
          >{{ cited ? '确认变更' : '提交补录' }}</Button
        >
      </form>
      <footer class="flex flex-wrap gap-2">
        <Button size="sm" @click="emit('task', task)">打开测试任务</Button
        ><Button size="sm" variant="ghost" :disabled="busy" @click="disconnect">取消关联</Button>
      </footer>
    </template>
    <template v-else-if="!loading && saved">
      <form
        v-if="saved.projects.length && link"
        class="panel-card grid gap-3"
        @submit.prevent="connect"
      >
        <h3>关联开发任务</h3>
        <label class="grid gap-1"
          >测试项目<select
            v-model="projectId"
            class="panel-select"
            aria-label="测试项目"
            @change="changeProject"
          >
            <option v-for="project in saved.projects" :key="project.id" :value="project.id">
              {{ project.name }}
            </option>
          </select></label
        >
        <label class="grid gap-1"
          >开发任务<select v-model="existingTaskId" class="panel-select" aria-label="开发任务">
            <option value="">新建开发任务</option>
            <option v-for="item in compatible" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </select></label
        >
        <template v-if="!existingTaskId">
          <label class="grid gap-1"
            >测试环境<select v-model="environmentId" class="panel-select" required>
              <option value="" disabled>请选择环境</option>
              <option
                v-for="environment in selectedProject?.environments"
                :key="environment.id"
                :value="environment.id"
              >
                {{ environment.name }}
              </option>
            </select></label
          >
          <label class="grid gap-1"
            >任务名称<Input v-model="name" required placeholder="例如验证订单取消规则"
          /></label>
        </template>
        <label
          v-if="kind !== TestSource.Terminal || terminalStructured"
          class="flex items-center justify-between gap-2"
          >跟随全局自动收集<Switch
            :model-value="!link.disabled"
            :disabled="busy"
            @update:model-value="toggle"
        /></label>
        <Button
          size="sm"
          type="submit"
          :disabled="busy || (!existingTaskId && (!environmentId || !name.trim()))"
          >确认关联</Button
        >
      </form>
      <article v-else class="panel-card">
        <h3>尚未关联测试任务</h3>
        <p class="caption my-2">请先创建测试项目及环境。</p>
        <Button size="sm" @click="emit('projects')">打开项目与环境</Button>
      </article>
    </template>
  </aside>
</template>

<style scoped>
.conversation-testing {
  width: min(436px, 44%);
  flex-shrink: 0;
  min-height: 0;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border: 1px solid var(--border);
  background: var(--material-sidebar);
  padding: 18px;
  font-size: 12px;
}
.panel-card {
  padding: 13px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--card);
}
.panel-card h3 {
  font-size: 14px;
  font-weight: 500;
}
.caption {
  color: var(--muted-foreground);
  font-size: 11px;
}
.caption.text-warning {
  color: var(--warning);
}
.caption.text-success {
  color: var(--success);
}
.panel-select {
  min-width: 0;
  height: var(--control-height);
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--secondary);
  padding-inline: 8px;
}
.panel-select:focus-visible {
  outline: 2px solid var(--ring);
}
@media (max-width: 760px) {
  .conversation-testing {
    position: absolute;
    inset: 44px 0 0 auto;
    width: min(400px, 100%);
    z-index: 25;
  }
}
</style>
