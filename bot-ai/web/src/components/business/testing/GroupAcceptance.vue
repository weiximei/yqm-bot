<script setup lang="ts">
/** 需求侧栏的群验收区块。会话和任务由父层冻结，open 只返回已关联任务。
 * @example <GroupAcceptance :group-id="groupId" :session-id="sessionId" :task="task" :members="members" @open="openTask" />
 */
import { computed, ref, onScopeDispose, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { testing } from '@/services/testing'
import {
  HandoffAction as Action,
  HandoffPhase as Phase,
  type TestDevelopmentTask,
  type HandoffRecord,
  type TestTaskAcceptance
} from '@/services/testing-types'
/** 群聊及已关联的本地任务。 */
const props = defineProps<{
  /** 群身份。 */ groupId: string
  /** 持久会话身份。 */ sessionId: string
  /** 当前验收目标。 */ task: TestDevelopmentTask
  /** 可见的成员列表。 */ members: readonly {
    /** 真实身份。 */ id: string
    /** 展示名。 */ name: string
  }[]
}>()
/** 跳转由工作台统一协调。 */
const emit = defineEmits<{ /** 打开任务查看证据或补齐范围。 */ open: [] }>()
/** 最新持久化阶段。 */
const state = shallowRef<HandoffRecord>()
/** 仅在准备完成时加载用户确认范围。 */
const preview = shallowRef<TestTaskAcceptance>()
/** 本轮输入，切换预览后丢弃。 */
const parameters = ref<Record<string, string>>(Object.create(null))
/** 本轮可填写的普通输入。 */
const fields = computed(() => [...new Set(preview.value?.items.flatMap((i) => i.parameters) ?? [])])
/** 用户明确选定的开发成员。 */
const developer = ref('')
/** 用户明确选定的测试成员。 */
const tester = ref('')
/** 用户逐字确认的群内分享内容，默认空。 */
const brief = ref('')
/** 允许自动分享的最大次数，默认一次。 */
const limit = ref(1)
/** 仅授权自动交接失败坐标。 */
const auto = ref(false)
/** 协作时间预算，分钟。 */
const minutes = ref(30)
/** 变更期间禁用重复提交。 */
const busy = ref(false)
/** 本机拒绝或网络问题。 */
const error = ref('')
/** 只有明确终态才允许重新派发。 */
const canStart = computed(
  () =>
    state.value &&
    !state.value.receiptPending &&
    [Phase.Idle, Phase.Blocked, Phase.Passed, Phase.Stopped].includes(state.value.phase)
)
/** 请求和定时器跟随本组件，轮询不产生写入。 */
const lifetime = new AbortController()
/** 下一次查询的定时器。 */
let timer: number | undefined
/** 新指令使旧查询失效。 */
let sequence = 0
/** 折叠面板与后台标签页停止轮询，重新可见时恢复读取。 */
const expanded = ref(false)
/** 面板可见性改变只影响查询，不取消后台协作，也不重放写入。 */
function refreshVisible(): void {
  window.clearTimeout(timer)
  if (expanded.value && !document.hidden && !lifetime.signal.aborted)
    update().catch(() => {
      if (!lifetime.signal.aborted) error.value = '刷新协作失败'
    })
}
/** 保存原生折叠控件的展开状态。
 * @param event 浏览器的 toggle 事件。
 */
function toggle(event: Event): void {
  expanded.value = event.currentTarget instanceof HTMLDetailsElement && event.currentTarget.open
  refreshVisible()
}
document.addEventListener('visibilitychange', refreshVisible)
onScopeDispose(() => {
  document.removeEventListener('visibilitychange', refreshVisible)
  lifetime.abort()
  window.clearTimeout(timer)
})
/** 只轮询进度，所有副作用必须由对应按钮发起。
 * @param action 当前手动动作，定时查询只读。
 * @returns 请求完成或失败后保留已有内容，不重发写入。
 */
async function update(action = Action.Read): Promise<void> {
  if (busy.value) return
  const current = ++sequence
  window.clearTimeout(timer)
  const signal = lifetime.signal
  busy.value = action !== Action.Read
  try {
    const result = await testing.handoff(
      {
        action,
        groupId: props.groupId,
        conversationId: props.sessionId,
        testTaskId: props.task.id,
        revision: state.value?.revision ?? 0,
        ...(action === Action.Begin
          ? {
              developerId: developer.value,
              testerId: tester.value,
              brief: brief.value,
              auto: auto.value,
              limit: limit.value,
              minutes: minutes.value
            }
          : {}),
        ...(action === Action.Confirm
          ? { token: preview.value?.token, parameters: parameters.value }
          : {})
      },
      signal
    )
    if (signal.aborted || sequence !== current) return
    state.value = result
    if (action !== Action.Read) error.value = ''
    if (action === Action.Begin) {
      brief.value = ''
      auto.value = false
    }
    if (result.phase === Phase.Ready) {
      const next = await testing.taskAcceptance(props.task.id, signal)
      if (signal.aborted || sequence !== current) return
      if (next.token !== preview.value?.token) parameters.value = Object.create(null)
      preview.value = next
    } else {
      preview.value = undefined
      parameters.value = Object.create(null)
    }
  } catch (e) {
    if (!signal.aborted && current === sequence)
      error.value = e instanceof Error ? e.message : '读取协作状态失败'
  } finally {
    if (!signal.aborted && current === sequence) {
      busy.value = false
      if (
        expanded.value &&
        !document.hidden &&
        (!canStart.value || (action !== Action.Read && error.value))
      )
        timer = window.setTimeout(refreshVisible, 2200)
    }
  }
}
</script>
<template>
  <details class="panel-card text-sm" @toggle="toggle">
    <summary class="cursor-pointer font-medium">主 Bot 协作验收</summary>
    <div class="mt-3 grid gap-3">
      <p v-if="!state && !error" role="status">正在读取协作…</p>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <p v-if="state?.note" role="status">{{ state.note }}</p>
      <details v-if="state?.detail">
        <summary>本机缺陷摘要（不发送到群）</summary>
        <p class="whitespace-pre-wrap break-all">{{ state.detail }}</p>
      </details>
      <p v-if="state?.receiptPending">正在同步主对话回执…</p>
      <template v-else-if="canStart">
        <p class="caption">
          派发内容对群内可见，终态摘要和报告号保存在主对话。测试成员需要本群的项目读取和运行预览权限。
        </p>
        <label
          >开发成员<select
            aria-label="开发成员"
            v-model="developer"
            class="w-full rounded-md border bg-background p-2"
          >
            <option value="">选择成员</option>
            <option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }}</option>
          </select></label
        >
        <label
          >测试成员<select
            aria-label="测试成员"
            v-model="tester"
            class="w-full rounded-md border bg-background p-2"
          >
            <option value="">选择成员</option>
            <option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }}</option>
          </select></label
        >
        <Textarea
          v-model="brief"
          aria-label="批准分享到群的需求"
          placeholder="仅填写可分享到群的需求，不要填写账号或密钥"
        />
        <div class="grid grid-cols-2 gap-2">
          <label
            >修复上限（次）<Input v-model.number="limit" type="number" min="1" max="2"
          /></label>
          <label
            >总时限（分钟）<Input v-model.number="minutes" type="number" min="1" max="30"
          /></label>
        </div>
        <label
          ><input type="checkbox" v-model="auto" />
          允许自动分享报告号和失败位置给开发成员。每次验收仍需确认。</label
        >
        <Button
          :disabled="busy || !brief.trim() || !tester || !developer || developer === tester"
          @click="update(Action.Begin)"
          >确认分享并派发</Button
        >
      </template>
      <template v-else-if="state">
        <p class="caption">
          截止 {{ new Date(state.deadline).toLocaleString() }} · 已派发修复
          {{ Math.max(0, state.jobs.length - 2) }}/{{ state.limit }} 次 ·
          {{ state.auto ? '已授权自动分享失败位置' : '分享前逐次确认' }}
        </p>
        <ul>
          <li v-for="(job, index) in state.jobs" :key="job.taskId" class="caption break-all">
            {{ index === 0 ? '开发' : index === 1 ? '测试准备' : '修复' }} ·
            {{ members.find((m) => m.id === job.memberId)?.name ?? '原成员' }} · {{ job.taskId }}
          </li>
        </ul>
        <template v-if="state.phase === Phase.Ready && preview">
          <p>
            {{ preview.environment.name }} · {{ preview.environment.version || '未登记版本' }} ·
            桌面浏览器
          </p>
          <p v-for="item in preview.items" :key="item.requirement.id">
            {{ item.requirement.expected }} · {{ item.reason || item.name }}
          </p>
          <label v-for="field in fields" :key="field"
            >{{ field }}<Input v-model="parameters[field]"
          /></label>
          <p class="caption">
            将运行以上完整验收范围，包括用例声明的写入和清理。请在任务中核对步骤。
          </p>
          <Button
            :disabled="
              busy ||
              !preview.items.length ||
              preview.items.some((i) => !i.included) ||
              fields.some((k) => parameters[k] === undefined)
            "
            @click="update(Action.Confirm)"
            >核对部署并确认验收</Button
          >
        </template>
        <template v-if="state.phase === Phase.Defect"
          ><p class="break-all">{{ state.share }}</p>
          <Button :disabled="busy" @click="update(Action.Repair)"
            >确认分享到群并交给开发</Button
          ></template
        >
        <Button
          variant="outline"
          :disabled="busy || state.phase === Phase.Stopping"
          @click="update(Action.Stop)"
          >{{ state.phase === Phase.Defect ? '拒绝分享并停止' : '停止协作' }}</Button
        >
      </template>
      <a
        v-if="state?.testRunId"
        class="text-primary underline"
        :href="
          '/?workspace=testing&section=report&project=' +
          encodeURIComponent(task.projectId) +
          '&detail=' +
          encodeURIComponent(state.testRunId)
        "
        >查看本轮报告 · {{ state.deploymentVersion }}</a
      >
      <div class="flex flex-wrap gap-2">
        <Button variant="outline" size="sm" @click="emit('open')">查看验收任务</Button>
        <Button
          variant="ghost"
          size="sm"
          :disabled="busy"
          @click="
            error = '';
            update()
          "
          >刷新协作</Button
        >
      </div>
    </div>
  </details>
</template>
