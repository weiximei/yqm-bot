<script setup lang="ts">
/** Skills 私有创建窗口。消费独立任务和真实阶段进度；对话区滚动，输入和保存状态独立固定。 */
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { InputGroup, InputGroupAddon } from '@/components/ui/input-group'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import BotReplyMarkdown from '@/components/business/bot/BotReplyMarkdown.vue'
import AgentBrand from '@/components/business/conversation/AgentBrand.vue'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import { type SkillDetail } from '@/services/skills'
import SkillDialogFrame from './SkillDialogFrame.vue'
import SkillIcon from './SkillIcon.vue'
import { SkillStage, skillOpening, type useSkillAuthor } from './useSkillAuthor'

/** 设置入口持有创建任务生命周期，并保留跨弹窗状态。 */
const props = defineProps<{
  /** 当前设置工作台独立任务。 */ author: ReturnType<typeof useSkillAuthor>
  /** Agent 工作台最近选择的连接。 */ preferred: string
}>()
/** 受控浮层状态。隐藏与放弃是独立操作。 */ const open = defineModel<boolean>({ required: true })
/** 查看详情动作交给设置入口。 */
const emit = defineEmits<{ /** 刚落盘的技能。 */ view: [skill: SkillDetail] }>()
/** 复用任务中的响应式字段和操作。 */
const {
  stage,
  busy,
  connections,
  connectionKey,
  connection,
  draft,
  history,
  live,
  error,
  conflict,
  name,
  saved,
  label,
  load,
  run,
  send,
  discard
} = props.author

/** 从核对到保存的步骤与画板一致，真实阶段决定完成和活动样式。 */
const steps = [
  { id: SkillStage.Clarify, label: '核对想法' },
  { id: SkillStage.Generate, label: '生成 Skill' },
  { id: SkillStage.Validate, label: '校验文件' },
  { id: SkillStage.Save, label: '保存' }
] as const
/** 当前进度条所处序号，保存成功时全部完成。 */
const progress = computed(() => steps.findIndex((step) => step.id === stage.value))
/** 只有等待澄清时可以发送后续轮次。 */
const canSend = computed(
  () =>
    stage.value === SkillStage.Clarify &&
    !!connection.value &&
    !busy.value &&
    !!draft.value.trim() &&
    (!history.value.length || !!history.value.at(-1)?.reply)
)
/** 对话持续存在直至服务器确认落盘。 */
const subtitle = computed(() => {
  if (stage.value === SkillStage.Saved) return '已完成生成、校验和保存。'
  if (error.value && stage.value === SkillStage.Save) return '保存需要处理。'
  if (error.value && stage.value !== SkillStage.Clarify) return '生成需要处理，对话已保留。'
  if (stage.value === SkillStage.Generate) return label.value + ' 正在编写 Skill 文件。'
  if (stage.value === SkillStage.Validate) return '正在校验目录结构和 SKILL.md。'
  if (stage.value === SkillStage.Save) return '正在保存到本机 Skill 库。'
  return history.value.length
    ? label.value + ' 正在核对你的想法。'
    : '由选择的 Agent 帮你把想法整理成可复用的 Skill。'
})
/** 对话滚动容器，仅将靠近底部的阅读位置跟随流式更新。 */
const log = useTemplateRef('log')
/** 当前是否跟随随后收到的对话内容。 */ let follow = true
/** 用于关闭时回到当前创建工作流。 */
const composer = useTemplateRef('composer')

/** 记录聊天滚动是否仍位于尾部。 */
function rememberScroll(): void {
  const node = log.value
  if (node) follow = node.scrollHeight - node.scrollTop - node.clientHeight < 36
}

/** 当前输入已满足发送条件时开启后续 Agent 轮次。
 * @returns 当前轮及生成已尝试完成。
 */
async function submit(): Promise<void> {
  if (!canSend.value) return
  follow = true
  await send()
  if (open.value && stage.value === SkillStage.Clarify) composer.value?.focus()
}

/** 关闭并释放普通草稿。正在处理的任务可在列表重新打开。 */
function cancel(): void {
  if (!history.value.length || conflict.value) discard()
  open.value = false
}

/** 跳转至已保存 Skill 的文件详情。 */
function viewSaved(): void {
  if (!saved.value) return
  open.value = false
  emit('view', saved.value)
}

watch(
  [open, live, stage, () => history.value.length, () => history.value.at(-1)?.reply],
  async () => {
    await nextTick()
    if (open.value && follow && log.value) log.value.scrollTop = log.value.scrollHeight
  }
)
</script>

<template>
  <SkillDialogFrame
    v-model="open"
    title="创建 Skill"
    :description="subtitle"
    icon="title-book"
    :width="700"
    :height="470"
  >
    <template #header>
      <Select v-if="!history.length && connections.length" v-model="connectionKey" :disabled="busy">
        <SelectTrigger aria-label="选择 Agent" class="skill-agent-select h-7 min-w-[132px]">
          <SelectValue>
            <span v-if="connection" class="flex items-center gap-1.5">
              <SkillIcon v-if="connection.provider === AiProvider.Codex" name="select-codex" />
              <AgentBrand
                v-else
                :provider="connection.provider"
                :name="connection.name"
                :size="14"
              />
              {{ label }}
            </span>
          </SelectValue>
          <template #icon
            ><SkillIcon name="select-chevron" class="text-muted-foreground"
          /></template>
        </SelectTrigger>
        <SelectContent>
          <SelectItem
            v-for="item in connections"
            :key="item.id || item.provider"
            :value="item.id || item.provider"
          >
            <span class="flex items-center gap-1.5">
              <SkillIcon v-if="item.provider === AiProvider.Codex" name="select-codex" />
              <AgentBrand v-else :provider="item.provider" :name="item.name" :size="14" />
              {{ item.name || aiProviderLabels[item.provider] }}
            </span>
          </SelectItem>
        </SelectContent>
      </Select>
    </template>
    <div class="flex min-h-0 flex-col gap-3.5">
      <ol class="grid grid-cols-4 gap-2" aria-label="创建进度">
        <li
          v-for="(step, index) in steps"
          :key="step.id"
          class="skill-step"
          :data-complete="progress === -1 || index < progress"
          :aria-current="index === progress ? 'step' : undefined"
        >
          <SkillIcon v-if="progress === -1 || index < progress" name="step-done" />
          <span v-else class="skill-step-dot" aria-hidden="true" />
          {{ step.label }}
        </li>
      </ol>
      <div v-if="saved" class="skill-card grid gap-3 p-3.5">
        <div class="flex items-center gap-2.5">
          <span class="skill-tile"><SkillIcon name="row-book" /></span>
          <div class="min-w-0 flex-1">
            <p class="skill-section-title wrap-anywhere">{{ saved.name }}</p>
            <p class="skill-muted">已成功创建</p>
          </div>
          <span class="skill-badge skill-success">已保存</span>
        </div>
        <p class="skill-muted wrap-anywhere">{{ saved.files.join(' · ') }}</p>
      </div>
      <template v-else>
        <div
          ref="log"
          role="log"
          aria-label="Skill 创建对话"
          tabindex="0"
          class="skill-conversation scrollbar-visible min-h-0 flex-1 overflow-auto"
          @scroll.passive="rememberScroll"
        >
          <div class="skill-answer">
            <SkillIcon v-if="connection?.provider === AiProvider.Codex" name="reply-codex" />
            <AgentBrand
              v-else-if="connection"
              :provider="connection.provider"
              :name="connection.name"
              :size="20"
            />
            <SkillIcon v-else name="title-book" />
            <div class="min-w-0">
              <p class="skill-speaker">{{ label }}</p>
              <p class="skill-opening">{{ skillOpening }}</p>
            </div>
          </div>
          <template v-for="(turn, index) in history" :key="index">
            <p class="skill-request">{{ turn.input }}</p>
            <div
              v-if="
                turn.reply || (index === history.length - 1 && busy && stage === SkillStage.Clarify)
              "
              class="skill-answer"
            >
              <SkillIcon v-if="connection?.provider === AiProvider.Codex" name="reply-codex" />
              <AgentBrand
                v-else-if="connection"
                :provider="connection.provider"
                :name="connection.name"
                :size="20"
              />
              <SkillIcon v-else name="title-book" />
              <div class="min-w-0">
                <div class="flex justify-between gap-2">
                  <p class="skill-speaker">{{ label }}</p>
                  <span
                    v-if="
                      index === history.length - 1 &&
                      turn.reply &&
                      stage === SkillStage.Clarify &&
                      !busy
                    "
                    class="skill-badge skill-waiting"
                    >待回复</span
                  >
                </div>
                <BotReplyMarkdown v-if="turn.reply || live" :text="turn.reply || live" />
                <p v-else class="skill-muted" role="status">正在回复…</p>
              </div>
            </div>
          </template>
          <p v-if="stage !== SkillStage.Clarify && busy" class="skill-muted" role="status">
            {{ subtitle }}
          </p>
        </div>
        <div
          v-if="error"
          role="alert"
          class="flex flex-wrap items-center justify-between gap-2 text-danger"
        >
          <span>{{ error }}</span>
          <form v-if="conflict" class="flex flex-wrap gap-2" @submit.prevent="run">
            <Input v-model="name" aria-label="修改 Skill 目录名称" maxlength="64" />
            <Button type="submit" :disabled="!name.trim()">保存 Skill</Button>
          </form>
          <Button v-else-if="history.length" variant="outline" :disabled="busy" @click="run">
            {{
              stage === SkillStage.Clarify
                ? '重试回复'
                : stage === SkillStage.Save
                  ? '重试保存'
                  : '重试生成'
            }}
          </Button>
          <Button v-else variant="outline" :disabled="busy" @click="load(preferred)"
            >重新读取 Agent</Button
          >
        </div>
        <form class="skill-composer" @submit.prevent="submit">
          <InputGroup
            class="flex-col items-stretch gap-1.5 rounded-xl bg-muted p-2 shadow-none dark:bg-muted"
          >
            <ConversationTextInput
              ref="composer"
              v-model="draft"
              rows="1"
              maxlength="3000"
              aria-label="Skill 对话消息"
              :placeholder="history.length ? '补充你的 Skill 想法…' : '描述你的 Skill 创意…'"
              class="min-h-5 px-0 text-xs leading-5"
              @send="submit"
            />
            <InputGroupAddon align="block-end" class="justify-end p-0">
              <Button type="submit" :disabled="!canSend"><SkillIcon name="send" />发送</Button>
            </InputGroupAddon>
          </InputGroup>
        </form>
      </template>
    </div>
    <template #footer>
      <span class="skill-muted">
        {{
          saved
            ? '新 Skill 已出现在「我的 Skills」。'
            : stage === SkillStage.Clarify
              ? 'Agent 会根据你的回复继续核对，信息齐全后开始生成。'
              : '关闭窗口后，可以从列表重新打开进度。'
        }}
      </span>
      <div class="flex gap-2">
        <template v-if="saved">
          <Button variant="ghost" @click="open = false"><SkillIcon name="done" />完成</Button>
          <Button @click="viewSaved"><SkillIcon name="send" class="rotate-90" />查看 Skill</Button>
        </template>
        <Button v-else variant="ghost" @click="cancel"
          ><SkillIcon name="cancel" />{{
            busy || (history.length && !conflict) ? '关闭' : '取消'
          }}</Button
        >
      </div>
    </template>
  </SkillDialogFrame>
</template>
