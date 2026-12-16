<script setup lang="ts">
/** 设置页私有整理区。按范围重建，内部管理策略草稿及轮询，确认记忆后通知父级刷新。 */
import { computed, watch, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { memoryRead, type Option } from '@/services/memory'
import {
  JobState,
  ReviewState,
  Check,
  LearningAction,
  LearningViewSchema,
  learningWrite,
  type LearningCommand,
  type LearningPlan,
  type LearningView
} from '@/services/learning'
import LearningReview from '@/components/business/memory/LearningReview.vue'

/** 父级校验的当前授权范围与可选连接。 */
const props = defineProps<{
  /** 本地范围标识。 */ scope: string
  /** 父级手动管理记忆的刷新序号。 */ revision: number
  /** 带修订的连接列表。 */ connections: Option[]
}>()
/** 确认独立保存后刷新父级。 */
const emit = defineEmits<{ saved: [] }>()
/** 项目开发检查目录，与服务端允许的完整标题对应。 */
const checks = Object.values(Check)
/** 当前服务端快照。 */
const view = shallowRef<LearningView>()
/** 未保存的学习授权，独立于主模型设置。 */
const plan = ref<LearningPlan>()
/** 回填起点，空值表示只处理新增。 */
const date = ref('')
/** 原任务的日期或周，空串展示全部。 */
const period = ref('')
/** 表单写入期间禁止重复提交。 */
const saving = ref(false)
/** 请求未返回前禁止按旧预览启动。 */
const loading = ref(false)
/** 可读反馈，错误保留草稿。 */
const notice = ref('')
/** 查询控制器，切换日期时废弃旧响应。 */
let reader: AbortController | undefined
/** 离开后停止轮询和界面回写。 */
let disposed = false
/** 只有进行中的批次需要轮询。 */
let timer: ReturnType<typeof setTimeout> | undefined
/** 相同失败请求复用提交标识。 */
let pending: { /** 参数摘要。 */ text: string; /** 幂等键。 */ id: string } | undefined
/** 本地零点，日期留空不回填。 */
const since = computed(() => (date.value ? new Date(date.value + 'T00:00:00').getTime() : 0))
/** 授权草稿变化时先保存再执行。 */
const dirty = computed(() => JSON.stringify(plan.value) !== JSON.stringify(view.value?.plan))
/** 活跃任务需要轮询至服务端返回终态。 */
const active = [JobState.Queued, JobState.Running, JobState.RetryWait]
/** 稳定状态与本地展示文案。 */
const labels: Record<JobState, string> = {
  [JobState.Queued]: '排队中',
  [JobState.Running]: '整理中',
  [JobState.RetryWait]: '等待重试',
  [JobState.NeedsReview]: '需核对用量',
  [JobState.Succeeded]: '整理完成',
  [JobState.Failed]: '整理失败',
  [JobState.Cancelled]: '已停止'
}
/** 读取复盘及预览，只在初次加载和策略保存后同步草稿。
 * @param reset 是否重新读取表单。
 * @param after 本页游标，零表示首页。
 * @returns 读取结束，过期响应忽略，失败显示错误。
 */
async function refresh(reset = false, after = 0) {
  clearTimeout(timer)
  reader?.abort()
  reader = new AbortController()
  const { signal } = reader
  loading.value = true
  try {
    const query = new URLSearchParams({
      scope: props.scope,
      since: String(since.value),
      after: String(after),
      window: period.value
    })
    const data = await memoryRead('memory/reviews?' + query, LearningViewSchema, signal)
    if (signal.aborted) return
    // 提炼结算与审核可能自动增删召回项，需要同步父级当前版本。
    if (
      view.value &&
      (data.jobs[0]?.state !== view.value.jobs[0]?.state ||
        data.jobs[0]?.id !== view.value.jobs[0]?.id ||
        data.reviews.some(
          (r) =>
            r.check && r.version !== view.value?.reviews.find((old) => old.id === r.id)?.version
        ))
    )
      emit('saved')
    view.value = data
    if (reset || !plan.value) plan.value = { ...data.plan }
    if (data.jobs.some((j) => active.includes(j.state)))
      timer = setTimeout(() => refresh(false, after), 1200)
  } catch (e) {
    if (!signal.aborted) {
      view.value = undefined
      notice.value = e instanceof Error ? e.message : '复盘读取失败'
    }
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
/** 按当前版本提交操作，重复点击互斥。
 * @param command 本次策略、作业或候选动作。
 * @returns 受理后刷新，失败保留可重试信息。
 */
async function submit(command: LearningCommand) {
  if (saving.value || disposed) return
  saving.value = true
  notice.value = ''
  reader?.abort()
  clearTimeout(timer)
  loading.value = false
  try {
    const text = JSON.stringify(command)
    if (pending?.text !== text) pending = { text, id: crypto.randomUUID() }
    await learningWrite(command, pending.id)
    if (disposed) return
    pending = undefined
    notice.value =
      command.action === LearningAction.SetPlan
        ? '整理设置已保存'
        : command.action === LearningAction.Organize
          ? '整理已受理'
          : '操作已保存'
    if (command.action === LearningAction.Accept || command.action === LearningAction.SetPlan)
      emit('saved')
    await refresh(command.action === LearningAction.SetPlan)
  } catch (e) {
    if (!disposed) notice.value = e instanceof Error ? e.message : '操作失败'
  } finally {
    if (!disposed) saving.value = false
  }
}
/** 保存本范围策略，选择本地规则时清空已选型号。
 * @returns 提交完成或显示错误。
 */
async function savePlan() {
  if (!plan.value) return
  const value = { ...plan.value }
  if (!value.connection) value.model = ''
  await submit({
    scope: props.scope,
    action: LearningAction.SetPlan,
    version: value.version,
    plan: value
  })
}
watch([date, period, () => props.revision], () => refresh())
onMounted(() => refresh(true))
onScopeDispose(() => {
  disposed = true
  clearTimeout(timer)
  reader?.abort()
})
</script>
<template>
  <section class="settings-card memory-box" aria-label="知识提炼与复盘">
    <div class="memory-row">
      <h3>知识提炼与复盘</h3>
      <Button variant="ghost" size="sm" :disabled="saving || loading" @click="refresh()"
        >刷新复盘</Button
      >
    </div>
    <p v-if="notice" role="status">{{ notice }}</p>
    <template v-if="view && plan">
      <p class="settings-caption">
        仅整理当前范围内可核验的内容。个人通用仅收录主 Bot
        直接对话。普通候选经你确认后才成为长期记忆。
      </p>
      <form class="memory-grid" @submit.prevent="savePlan">
        <div class="memory-row">
          <label for="learning-auto">自动整理新内容</label
          ><Switch
            id="learning-auto"
            aria-label="自动整理新内容"
            v-model="plan.automatic"
            :disabled="saving"
          />
        </div>
        <p class="settings-caption">
          本机服务运行时每 15 分钟检查一次，前台空闲 2 分钟后处理。关闭后仍可手动整理。<span
            v-if="view.due"
            >下次检查 {{ new Date(view.due).toLocaleString() }}</span
          >
        </p>
        <template v-if="scope.startsWith('workspace:')">
          <hr />
          <div class="memory-row">
            <label for="learning-adopt">自动采纳低风险经验</label>
            <Switch
              id="learning-adopt"
              v-model="plan.autoAdopt"
              aria-label="自动采纳低风险经验"
              :disabled="saving"
            />
          </div>
          <p class="settings-caption">
            仅限本项目。开启后，两个独立任务的同一检查都有成功退出回执，整理时才会记住检查方法。遇到反例或关闭开关会暂停自动记忆。不会执行命令或发布
            Skill。
          </p>
          <details>
            <summary>可采纳的检查方法</summary>
            <p class="settings-caption">{{ checks.join('、') }}</p>
          </details>
          <p
            v-if="view.reviews.some((r) => r.state === ReviewState.Suspended)"
            role="status"
            class="settings-caption"
          >
            有自动记忆已暂停，请核对下方证据和反例后手动恢复。
          </p>
        </template>
        <label class="memory-grid"
          >提炼方式<select v-model="plan.connection" :disabled="saving">
            <option value="">仅本地规则</option>
            <option v-for="o in connections" :key="o.id" :value="o.id">
              使用指定模型 · {{ o.label }}
            </option>
          </select></label
        >
        <template v-if="plan.connection">
          <p class="settings-caption">
            保存即允许向此连接发送筛选后的用户原文，例如“以后使用中文”。不发送附件、工具日志或历史回复。仅支持可隔离工具的
            ACP 连接，可能产生费用。
          </p>
          <Input
            v-model="plan.model"
            required
            aria-label="提炼模型 ID"
            placeholder="提炼模型 ID"
            :disabled="saving"
          />
          <div class="memory-row">
            <label
              >每日调用上限<Input
                v-model.number="plan.limit"
                type="number"
                min="1"
                max="50"
                required /></label
            ><label
              >每日输入上限（字节）<Input
                v-model.number="plan.bytes"
                type="number"
                min="1024"
                max="1048576"
                required
            /></label>
          </div>
          <p class="settings-caption">
            本机今日已预留 {{ view.used }} 次 ·
            {{ view.bytes }} 字节。预算由各范围共享，不保证费用上限。
          </p>
        </template>
        <Button type="submit" variant="outline" size="sm" :disabled="saving || !dirty"
          >保存整理设置</Button
        >
      </form>
      <hr />
      <div class="memory-row">
        <label for="learning-since">回填起始日期（可选）</label
        ><Input
          id="learning-since"
          v-model="date"
          type="date"
          class="w-auto max-w-full"
          :disabled="saving"
        />
      </div>
      <p class="settings-caption">
        {{
          date
            ? '将分批处理该日期起登记的历史，排除临时聊天与升级前无法核验的记录。'
            : '仅处理开启自动整理后登记的新内容。'
        }}本批 {{ view.count }} 条，最多 20 条。{{ dirty ? '请先保存整理设置。' : '' }}
      </p>
      <Button
        size="sm"
        :disabled="
          saving ||
          loading ||
          dirty ||
          !view.count ||
          view.jobs.some((j) => active.includes(j.state) || j.state === JobState.NeedsReview)
        "
        @click="submit({ scope, action: LearningAction.Organize, version: plan.version, since })"
        >{{ date ? '确认回填并整理' : '立即整理' }}</Button
      >
      <details v-if="view.jobs.length" open>
        <summary>最近作业</summary>
        <div v-for="job in view.jobs" :key="job.id" class="memory-row py-1">
          <div>
            <strong>{{ labels[job.state] }}</strong> · {{ new Date(job.at).toLocaleString() }}
            <p class="settings-caption">
              候选新增 {{ job.added }} · 合并 {{ job.merged }} · 跳过 {{ job.skipped }} ·
              <template v-if="job.checks">工具回执 {{ job.checks }} · </template>输入预留
              {{ job.bytes }} 字节
            </p>
            <p v-if="job.model" class="settings-caption">{{ job.model }} · {{ job.connection }}</p>
            <p v-if="job.usage" class="settings-caption">
              输入 {{ job.usage.input_tokens }} / 输出 {{ job.usage.output_tokens }} tokens ·
              {{ job.usage.cost_usd === null ? '费用未知' : job.usage.cost_usd + ' USD' }}
            </p>
            <p v-if="job.note">{{ job.note }}</p>
          </div>
          <Button
            v-if="active.includes(job.state)"
            variant="outline"
            size="sm"
            :disabled="saving"
            @click="
              submit({ scope, action: LearningAction.StopJob, id: job.id, version: plan.version })
            "
            >取消整理</Button
          >
          <Button
            v-if="job.state === JobState.NeedsReview"
            variant="outline"
            size="sm"
            :disabled="saving"
            @click="
              submit({
                scope,
                action: LearningAction.Acknowledge,
                id: job.id,
                version: plan.version
              })
            "
            >已核对，允许再次整理</Button
          >
        </div>
      </details>
      <details v-if="view.reports.length">
        <summary>成长记录 · 近期日结与周报</summary>
        <p v-for="r in view.reports" :key="r.window" class="settings-caption">
          {{ r.window }} · 复盘 {{ r.total }} · 确认 {{ r.confirmed }} · 验证 {{ r.verified }} ·
          反例 {{ r.negative }} · 失败 {{ r.failures }} · 重复结论 {{ r.repeated }}
        </p>
      </details>
      <label v-if="view.reports.length || period" class="memory-row"
        >复盘周期
        <select v-model="period" :disabled="saving">
          <option value="">全部日期</option>
          <option v-for="r in view.reports" :key="r.window" :value="r.window">
            {{ r.window }} · {{ r.total }} 条
          </option>
        </select></label
      >
      <LearningReview
        v-for="item in view.reviews"
        :key="item.id + '-' + item.version"
        :entry="item"
        :scope="scope"
        :busy="saving"
        @submit="submit"
      />
      <Button
        v-if="view.next"
        variant="outline"
        size="sm"
        :disabled="saving || loading"
        @click="refresh(false, view.next)"
        >下一页复盘</Button
      >
    </template>
  </section>
</template>
