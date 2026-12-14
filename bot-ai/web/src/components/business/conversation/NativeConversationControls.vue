<script setup lang="ts">
/** Bot 与 Agent 共用的原生卡片。显示 Go 确认的问题、网页授权和追加状态。
 * 组件卸载时取消普通请求，已经确认打开网页的动作等待本次短期服务端回执。
 * @example
 * <NativeConversationControls :state="reply.native" :target="replyTarget" :running="true" />
 */
import NativeInstructions from '@/components/business/conversation/NativeInstructions.vue'
import CliElicitationForm from '@/components/business/conversation/CliElicitationForm.vue'
import CliURLElicitation from '@/components/business/conversation/CliURLElicitation.vue'
import { computed, onUnmounted, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Check, ShieldCheck, X } from '@lucide/vue'
import { Input } from '@/components/ui/input'
import type { NativeFormAnswer } from '@/services/native-form'
import {
  NativeChannel,
  NativeInputKind,
  NativePermissionChoice,
  NativeQuestionPurpose,
  NativeSteering,
  NativeURLDecision,
  sendNativeInput,
  type NativeCardState,
  type NativeInput,
  type NativeTarget
} from '@/services/native-conversation'

/** 同一次回复的受控数据和真实动作地址。 */
const props = defineProps<{
  /** 当前有序事件的投影。 */ state: NativeCardState
  /** 服务端确认的 Bot／Agent 与回复身份。 */ target: NativeTarget
  /** 是否仍然可以尝试控制。 */ running: boolean
}>()
/** 组件内的短期请求归属。 */
const life = new AbortController()
/** 当前选择在题目数组中的索引。 */
const selected = ref<number[]>([])
/** 自定义回答，仅保存于当前表单内存。 */
const answer = ref('')
/** 下一次待提交的追加指令。 */
const instruction = ref('')
/** 工作台正在等待这次用户提交的回执。 */
const busy = ref(false)
/** 当前操作的公开失败原因。 */
const error = ref('')
/** 选项或自定义文本是否已准备。 */
const answerReady = computed(() => selected.value.length > 0 || !!answer.value.trim())

/** Agent 使用直接提交的许可卡，其他原生问题沿用可选答案表单。 */
const agentPermission = computed(
  () =>
    props.target.channel === NativeChannel.Agent &&
    props.state.question?.purpose === NativeQuestionPurpose.Permission
)

onUnmounted(() => life.abort())
watch(
  () => props.state.question?.id,
  () => {
    selected.value = []
    answer.value = ''
    error.value = ''
  }
)

watch(
  () => props.state.instructions?.at(-1),
  (confirmed) => {
    if (confirmed && confirmed === instruction.value.trim()) {
      instruction.value = ''
      error.value = ''
    }
  }
)

/** 切换指定序号的选择，单选时覆盖原选项。
 * @param index 当前选择的选项下标。
 */
function choose(index: number): void {
  if (!props.state.question?.multiple) {
    selected.value = [index]
    return
  }
  selected.value = selected.value.includes(index)
    ? selected.value.filter((item) => item !== index)
    : [...selected.value, index]
}

/** 发送一次用户明确的控制动作，失败保留草稿。
 * @param input 本次结构化操作。
 * @param signal 请求的取消信号，默认随卡片卸载取消。
 * @returns 操作获得确认时返回 true。
 */
async function submit(input: NativeInput, signal = life.signal): Promise<boolean> {
  if (busy.value || !props.running) return false
  busy.value = true
  error.value = ''
  try {
    await sendNativeInput(props.target, input, signal)
    return !signal.aborted
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '原生操作未确认'
    return false
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 处理当前 URL 问题。打开新标签必须由点击触发，实际导航等待 Go 验证本轮问题仍有效。
 * @param decision 用户明确选择打开、拒绝或取消。
 * @returns 本次答复和相应的浏览器动作处理完毕。
 */
async function decideURL(decision: NativeURLDecision): Promise<void> {
  const question = props.state.question
  if (!question?.url || busy.value || !props.running) return
  const input: NativeInput = {
    kind: NativeInputKind.Answer,
    questionId: question.id,
    answer: { urlDecision: decision }
  }
  if (decision !== NativeURLDecision.Accept) {
    await submit(input)
    return
  }

  const tab = window.open('', '_blank')
  if (!tab) {
    error.value = '浏览器拦截了新标签页，请允许弹出窗口后重试。'
    return
  }
  try {
    tab.opener = null
    // Go 可以先关闭问题再回 HTTP 确认。卡片卸载后仍等待这次用户主动发起的动作。
    if (await submit(input, AbortSignal.timeout(12_000))) {
      if (!tab.closed) {
        const link = tab.document.createElement('a')
        link.href = question.url.href
        link.rel = 'noopener noreferrer'
        tab.document.body.append(link)
        link.click()
      }
    } else {
      tab.close()
    }
  } catch {
    tab.close()
    if (!life.signal.aborted) error.value = '未能打开授权网页，请重试。'
  }
}

/** 回答或明确跳过当前问题。
 * @param cancel true 时不传递任何已输入选项或文字。
 * @returns Go 处理后完成。
 */
async function submitAnswer(cancel: boolean): Promise<void> {
  const current = props.state.question
  if (!current || (!cancel && !answerReady.value)) return
  if (
    await submit({
      kind: NativeInputKind.Answer,
      questionId: current.id,
      answer: cancel ? { cancel: true } : { selected: [...selected.value], text: answer.value }
    })
  ) {
    answer.value = ''
    selected.value = []
  }
}

/** 通过当前问题身份提交普通表单。失败时表单格保留原输入等待修改。
 * @param values 按 CLI 字段键组织的用户输入。
 * @returns 工作台确认本次提交后结束。
 */
async function submitForm(values: NativeFormAnswer): Promise<void> {
  const question = props.state.question
  if (!question?.form) return
  await submit({ kind: NativeInputKind.Answer, questionId: question.id, answer: { form: values } })
}

/** Agent 权限卡直接提交已核验的选项，持久决定由 CLI 按其说明执行。
 * @param index Go 提供的许可选项下标。
 * @returns 操作获得回执或显示错误时完成。
 */
async function decide(index: number): Promise<void> {
  const question = props.state.question
  if (!agentPermission.value || !question?.options[index]) return
  await submit({
    kind: NativeInputKind.Answer,
    questionId: question.id,
    answer: { selected: [index], text: '' }
  })
}

/** 提交一次追加，只有工具实际确认时清除内容。
 * @returns 当前追加动作处理完成。
 */
async function steer(): Promise<void> {
  const text = instruction.value.trim()
  if (!text || !props.state.steering) return
  if (await submit({ kind: NativeInputKind.Steer, text })) instruction.value = ''
}
</script>

<template>
  <section
    class="my-2 grid w-full min-w-0 gap-2 rounded-lg border bg-background p-3"
    aria-label="原生会话操作"
    :class="agentPermission && running ? 'border-warning/25 bg-surface p-5' : undefined"
  >
    <div v-if="state.question && running && agentPermission" class="grid gap-4">
      <div class="flex items-center gap-2 text-sm font-medium text-warning">
        <ShieldCheck class="size-5 text-muted-foreground" :stroke-width="1.5" />{{
          state.question.title || '需要你确认'
        }}
        <span class="rounded bg-warning/15 px-1.5 py-0.5 text-[11px]">待授权</span>
      </div>
      <p class="text-xs text-dim">持久授权的范围以 CLI 提供的说明为准</p>
      <div class="grid gap-2 rounded-md bg-background p-3">
        <p class="break-words text-sm">{{ state.question.prompt }}</p>
        <p
          v-if="state.question.detail"
          class="text-xs break-all whitespace-pre-wrap text-muted-foreground"
        >
          {{ state.question.detail }}
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button
          v-for="(option, index) in state.question.options"
          :key="index"
          type="button"
          :variant="
            option.permission === NativePermissionChoice.AllowOnce ||
            (!option.permission && index === 0)
              ? 'default'
              : 'outline'
          "
          :disabled="busy"
          class="h-auto min-h-8 whitespace-normal py-1 text-left"
          @click="decide(index)"
        >
          <component
            :is="
              option.permission === NativePermissionChoice.AllowOnce ||
              option.permission === NativePermissionChoice.AllowAlways ||
              (!option.permission && index === 0)
                ? Check
                : X
            "
            :stroke-width="1.5"
          />
          <span>
            {{ option.label }}
            <small v-if="option.description" class="block text-muted-foreground">{{
              option.description
            }}</small>
          </span>
        </Button>
      </div>
    </div>
    <CliURLElicitation
      v-else-if="state.question?.url && running"
      :target="state.question.url"
      :title="state.question.title"
      :prompt="state.question.prompt"
      :busy="busy"
      @decide="decideURL"
    />
    <div v-else-if="state.question?.form && running" class="grid gap-2">
      <p v-if="state.question.title" class="text-xs font-medium text-muted-foreground">
        {{ state.question.title }}
      </p>
      <p class="break-words text-sm">{{ state.question.prompt }}</p>
      <CliElicitationForm
        :key="state.question.id"
        :form="state.question.form"
        :busy="busy"
        @submit="submitForm"
        @skip="submitAnswer(true)"
      />
    </div>
    <div v-else-if="state.question && running" class="grid gap-2">
      <p v-if="state.question.title" class="text-xs font-medium text-muted-foreground">
        {{ state.question.title }}
      </p>
      <p class="break-words text-sm">{{ state.question.prompt }}</p>
      <div v-if="state.question.options.length" class="grid gap-2">
        <Button
          v-for="(option, index) in state.question.options"
          :key="index"
          type="button"
          variant="outline"
          :disabled="busy"
          :aria-pressed="selected.includes(index)"
          class="h-auto min-h-8 justify-start whitespace-normal py-1 text-left"
          @click="choose(index)"
        >
          <span class="min-w-0 break-words">
            {{ option.label }}
            <small v-if="option.description" class="block text-muted-foreground">{{
              option.description
            }}</small>
          </span>
        </Button>
      </div>
      <Input
        v-if="state.question.other || !state.question.options.length"
        v-model="answer"
        :type="state.question.sensitive ? 'password' : 'text'"
        :disabled="busy"
        maxlength="1024"
        autocomplete="off"
        aria-label="自定义回答"
      />
      <div class="flex flex-wrap gap-2">
        <Button type="button" :disabled="busy || !answerReady" @click="submitAnswer(false)"
          >提交回答</Button
        >
        <Button type="button" variant="ghost" :disabled="busy" @click="submitAnswer(true)"
          >跳过</Button
        >
      </div>
    </div>
    <NativeInstructions :items="state.instructions" />
    <form
      v-if="state.steering && !state.question && running"
      class="flex flex-wrap gap-2"
      @submit.prevent="steer"
    >
      <Input
        v-model="instruction"
        aria-label="追加指令"
        class="min-w-32 flex-1"
        maxlength="2000"
        :disabled="busy"
      />
      <Button type="submit" :disabled="busy || !instruction.trim()">
        {{ state.steering === NativeSteering.Next ? '排队到下一轮' : '追加指令' }}
      </Button>
    </form>
    <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
  </section>
</template>
