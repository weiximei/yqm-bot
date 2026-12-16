<script setup lang="ts">
/** 记忆设置与项目待核对共用的候选行。编辑只修改本地草稿，审核交由父级，Skill 仅经明确确认发布。 */
import { ref, onScopeDispose } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Kind,
  ReviewSchema,
  ReviewState,
  LearningAction,
  type Review,
  type LearningCommand
} from '@/services/learning'
import { memoryRead } from '@/services/memory'
import { publishSkill, SkillSource, skillMainFile } from '@/services/skills'

/** 仅展示父级已核验的同范围证据。 */
const props = defineProps<{
  /** 候选快照。 */ entry: Review
  /** 所属范围。 */ scope: string
  /** 父级正在写入。 */ busy: boolean
}>()
/** 父级统一幂等提交。 */
const emit = defineEmits<{ submit: [/** 已选择的审核动作。 */ command: LearningCommand] }>()
/** 审核时命名，流程要求输入真实适用条件。 */
const title = ref(props.entry.condition)
/** 可修改的结论或流程步骤。 */
const statement = ref(props.entry.steps || props.entry.statement)
/** 草案保存目录，不默认发布。 */
const slug = ref('')
/** 离开时取消发布前复查，已经受理的写入由 Skill 库完成。 */
const check = new AbortController()
onScopeDispose(() => check.abort())
/** 已开始的库写入互斥。 */
const publishing = ref(false)
/** 文件持久化成功后禁止重复发布。 */
const published = ref(false)
/** 失败提示保留输入。 */
const message = ref('')
/** 候选类型的展示文案。 */
const kinds: Record<Kind, string> = {
  [Kind.Preference]: '偏好',
  [Kind.Correction]: '纠正',
  [Kind.Fact]: '事实',
  [Kind.Decision]: '决策',
  [Kind.Experience]: '经验',
  [Kind.Episode]: '任务复盘',
  [Kind.Procedure]: '候选 Skill'
}
/** 候选处置状态。 */
const states: Record<ReviewState, string> = {
  [ReviewState.Adopted]: '已自动采纳',
  [ReviewState.Suspended]: '自动记忆已暂停',
  [ReviewState.Pending]: '待确认',
  [ReviewState.Accepted]: '已保存',
  [ReviewState.Verified]: '已验证',
  [ReviewState.Disputed]: '反例待核对',
  [ReviewState.Rejected]: '已驳回',
  [ReviewState.Archived]: '已归档'
}
/** 提交当前证据版本，过期时由服务端拒绝。
 * @param action 用户选择的动作。
 */
function decide(action: LearningAction) {
  emit('submit', {
    scope: props.scope,
    id: props.entry.id,
    version: props.entry.version,
    action,
    title: title.value,
    statement: statement.value
  })
}
/** 通过既有 Skill 库写入新目录，冲突不覆盖，不自动绑定。
 * @returns 确认落盘后申请归档，失败显示原因。
 */
async function publish() {
  if (publishing.value || published.value) return
  publishing.value = true
  try {
    const fresh = await memoryRead(
      'memory/reviews/' + props.entry.id + '?' + new URLSearchParams({ scope: props.scope }),
      ReviewSchema,
      check.signal
    )
    if (check.signal.aborted) return
    if (
      fresh.version !== props.entry.version ||
      fresh.state !== ReviewState.Pending ||
      fresh.statement !== props.entry.statement
    )
      throw new Error('草案已变化，请刷新复盘')
    const data = btoa(String.fromCharCode(...new TextEncoder().encode(props.entry.statement)))
    await publishSkill(
      { id: slug.value, source: SkillSource.Agent, files: [{ path: skillMainFile, data }] },
      new AbortController().signal
    )
    if (check.signal.aborted) return
    published.value = true
    message.value = '已保存到 Skill 中心，尚未绑定。'
    decide(LearningAction.ArchiveDraft)
  } catch (error) {
    if (!check.signal.aborted) message.value = error instanceof Error ? error.message : '保存失败'
  } finally {
    if (!check.signal.aborted) publishing.value = false
  }
}
</script>
<template>
  <article class="memory-box border-t pt-3">
    <div class="memory-row">
      <strong>{{ kinds[entry.kind] }} · {{ states[entry.state] }}</strong
      ><span class="settings-caption"
        >{{ entry.check ? '工具回执' : entry.semantic ? '模型提议' : '本地规则' }} ·
        {{ new Date(entry.at).toLocaleDateString() }}</span
      >
    </div>
    <p class="memory-body">{{ entry.statement }}</p>
    <details>
      <summary>查看证据 · {{ entry.origins.length }} 条</summary>
      <div v-for="item in entry.evidence" :key="item.origin" class="my-2 rounded-md bg-muted p-2">
        <p>{{ new Date(item.at).toLocaleString() }} · {{ item.input }}</p>
        <p v-if="item.outcome">结果摘录 · {{ item.outcome }}</p>
        <p class="settings-caption">
          {{
            entry.check
              ? entry.failed
                ? '检查失败'
                : '工具报告退出码为零'
              : item.failed
                ? '原任务失败，原因未核实'
                : '任务完成不代表流程验证通过'
          }}
          ·
          {{ item.origin }}
        </p>
      </div>
    </details>
    <template v-if="entry.state === ReviewState.Pending">
      <form v-if="entry.kind === Kind.Procedure" class="memory-grid" @submit.prevent="publish">
        <Input
          v-model="slug"
          required
          pattern="[a-z0-9-]+"
          maxlength="64"
          aria-label="Skill 目录名"
          placeholder="小写英文、数字和连字符"
        />
        <Button size="sm" :disabled="busy || publishing || published" type="submit"
          >确认保存到 Skill 中心</Button
        >
        <p v-if="message" role="status">{{ message }}</p>
      </form>
      <template v-else>
        <Input v-model="title" aria-label="候选名称" placeholder="记忆名称或流程适用条件" />
        <textarea
          v-model="statement"
          aria-label="候选内容"
          rows="3"
          maxlength="3072"
          class="w-full rounded-md border bg-background p-2 focus-visible:outline-ring"
        />
        <Button
          size="sm"
          :disabled="busy || !title.trim() || !statement.trim()"
          @click="decide(LearningAction.Accept)"
          >确认保存记忆</Button
        >
        <template v-if="scope.startsWith('workspace:') && entry.origins.length === 1">
          <p class="settings-caption">
            记录流程时，在名称中填写适用条件，在内容中按“步骤一 →
            步骤二”填写验证过的顺序。三个独立任务验证通过且没有反例时生成草案。
          </p>
          <div class="memory-row">
            <Button
              v-if="!entry.failed"
              variant="outline"
              size="sm"
              :disabled="busy || !title || !statement.includes('→')"
              @click="decide(LearningAction.Verify)"
              >已验证此流程</Button
            >
            <Button
              variant="outline"
              size="sm"
              :disabled="busy || !title || !statement.includes('→')"
              @click="decide(LearningAction.Counter)"
              >登记反例</Button
            >
          </div></template
        >
      </template>
      <Button
        variant="ghost"
        size="sm"
        :disabled="busy || publishing || published"
        @click="decide(LearningAction.Reject)"
        >驳回候选</Button
      >
    </template>
    <template
      v-else-if="entry.state === ReviewState.Verified || entry.state === ReviewState.Disputed"
    >
      <p>{{ entry.condition }} · {{ entry.steps }}</p>
      <Button
        variant="outline"
        size="sm"
        :disabled="busy"
        @click="
          decide(
            entry.state === ReviewState.Verified
              ? LearningAction.Counter
              : LearningAction.ResolveCounter
          )
        "
        >{{
          entry.state === ReviewState.Verified
            ? '登记反例'
            : entry.check
              ? '已核对反例'
              : '已核对，重新审核'
        }}</Button
      >
    </template>
  </article>
</template>
