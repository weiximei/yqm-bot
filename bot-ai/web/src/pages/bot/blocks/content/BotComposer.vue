<script setup lang="ts">
/** Bot 私有单聊和群聊输入区，组合官方 Prompt Input 的通用控件。
 * 草稿、附件、成员与受众由对话区控制；本组件处理键盘、输入法和选择，通过事件回传操作意图。
 * 暴露 focusInput() 和 openMemberPicker()，供同页对话区定位正文或发起成员选择。
 */
import { computed, nextTick, ref, useId, useTemplateRef, watch } from 'vue'
import { Layers, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import CliCommandMenu from '@/components/business/conversation/CliCommandMenu.vue'
import ConversationActionsMenu from '@/components/business/conversation/ConversationActionsMenu.vue'
import {
  attachmentAction,
  ConversationActionId,
  type ConversationAction
} from '@/components/business/conversation/conversation-actions'
import ConversationFileCard from '@/components/business/conversation/ConversationFileCard.vue'
import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'
import WorkspaceFilePicker from '@/components/business/conversation/WorkspaceFilePicker.vue'
import { workspaceAttachment, type WorkspaceFileScope } from '@/services/workspace-files'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import type { NativeCommand, NativeCommandConnection } from '@/services/native-conversation'
import type { CliSkillScope } from '@/services/cli-skills'
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle
} from '@/components/ui/attachment'
import { InputGroupAddon } from '@/components/ui/input-group'
import { ChatAudience } from '@/services/chat'
import { botImageByteLimit, isImageFile } from '@/services/bot-images'
import { ImageDraftState, type BotImageDraft } from '../../composables/useBotImageDrafts'
import type { BotEntry, BotMessageQuote } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'
import BotEmojiPicker from './BotEmojiPicker.vue'
import BotMessageSourceBar from './BotMessageSource.vue'

/** 草稿由归属 Bot 的上层区块控制。 */
const draft = defineModel<string>({ required: true })
/** 当前草稿选中的具体成员身份和顺序，全员模式下为空数组。 */
const memberIds = defineModel<string[]>('memberIds', { required: true })
/** 受控的全员选择；undefined 表示按具体成员选择。 */
const audience = defineModel<ChatAudience | undefined>('audience', { required: true })
/** 明确附加的本地文件，在 Go 受理前随本会话草稿保存。 */
const attachments = defineModel<File[]>('attachments', { required: true })
/** 本轮是否要求助手给出可确认的结果。 */
const resultRequested = defineModel<boolean>('resultRequested', { required: true })
/** 是否允许发送由当前会话与上一个请求状态决定。 */
const props = defineProps<{
  /** 当前消息继续使用的独立任务名称。 */ worktree?: string
  /** 历史正在读取或错误尚未恢复时禁止发送。 */ disabled: boolean
  /** 请求生成中，防止重复提交。 */ busy: boolean
  /** 本轮等待处理一次性授权。 */ waitingPermission?: boolean
  /** 最新结果等待接受或继续。 */ resultReady?: boolean
  /** 当前群的独立成员；单聊不传。 */ members?: readonly BotEntry[]
  /** 本轮主动引用的旧消息，空值隐藏预览。 */ quote?: BotMessageQuote
  /** 引用 Bot 时提示的成员，确认前不作为接收者。 */ suggestedMember?: BotEntry
  /** 群负责人已受理可停止的整轮任务。 */ canStopGroup?: boolean
  /** 正在等待整轮停止终态。 */ stoppingGroup?: boolean
  /** 重新分配保留原消息，输入区仅用于选择成员。 */ groupSource?: BotMessageQuote
  /** 负责人没有可靠匹配时，要求用户明确选择成员。 */ requiresMember?: boolean
  /** 当前画像文件对应的上传及缩略图状态。 */ imageDrafts: ReadonlyMap<File, BotImageDraft>
  /** 当前明确回复者公布的 CLI 命令。 */ commands?: readonly NativeCommand[]
  /** 当前明确回复者使用的连接，未选择回复者时不显示命令入口。 */ commandConnection?: NativeCommandConnection
  /** Skill 所属会话、回复者及独立工作区的已登记身份。 */ skillScope?: CliSkillScope
  /** 当前文件查询使用的会话与工作区身份。 */ fileScope: WorkspaceFileScope
  /** 工作区或已保存的会话设置变化时更新。 */ fileContext?: string
  /** 当前 Bot 是否在前台，可见时接受输入框补全。 */ active: boolean
}>()
/** 抛出由用户明确触发的输入区操作。 */
const emit = defineEmits<{
  /** 打开独立工作区任务表单。 */ worktree: []
  /** 打开已有独立任务的选择表单。 */ existingWorktree: []
  /** 提交当前草稿，无载荷。 */ send: []
  /** 打开独立助手指令编辑。 */ teach: []
  /** 清除引用及其建议，不清正文或附件。 */ clearQuote: []
  /** 定位草稿所附的旧消息。 */ locateQuote: []
  /** 用户明确选用群成员建议。 */ confirmSuggestedMember: []
  /** 移除建议，不影响引用或已选择的成员。 */ dismissSuggestedMember: []
  /** 请求停止当前群轮次。 */ stopGroup: []
  /** 取消重新分配。 */ clearGroupSource: []
  /** 用户要求重试上传一张失败的图片。 */ retryImage: [file: File]
}>()
/** 输入和成员选择共同归属的表单元素。 */
const form = useTemplateRef('form')
/** 正文输入提供聚焦能力，原生范围操作仍在表单内。 */
const messageInput = useTemplateRef('messageInput')
/** 只在用户选择附加文件时打开的浏览器文件选择器。 */
const fileInput = useTemplateRef('fileInput')
/** 协调系统选择和项目文件搜索。 */
const workspacePicker = useTemplateRef('workspacePicker')
/** 取消附件选择时的加号入口。 */
const workspaceActions = useTemplateRef('workspaceActions')
/** 最近一次文件选择失败提示，无错误时为空。 */
const attachmentError = ref('')

/** 将草稿的业务上传状态映射到官方附件卡的视觉状态。 */
const imageAttachmentStates = {
  [ImageDraftState.Uploading]: 'uploading',
  [ImageDraftState.Ready]: 'done',
  [ImageDraftState.Failed]: 'error'
} as const satisfies Record<ImageDraftState, string>

/** 读取当前图片的视觉状态，上传记录初始化前显示待处理样式。
 * @param file 当前附件的 File 实例。
 * @returns 官方附件卡用于呈现的状态。
 */
function imageAttachmentState(
  file: File
): 'idle' | (typeof imageAttachmentStates)[ImageDraftState] {
  const state = props.imageDrafts.get(file)?.state
  return state === undefined ? 'idle' : imageAttachmentStates[state]
}

/** 收集用户选择的文件，校验总字节数后交由父级在发送时解码。
 * @param event 浏览器文件输入的 change 事件。
 * @returns 校验及焦点恢复结束。
 */
async function addAttachments(event: Event): Promise<void> {
  if (!(event.target instanceof HTMLInputElement)) return
  const accepted = addFiles(Array.from(event.target.files ?? []))
  event.target.value = ''
  if (accepted) await workspacePicker.value?.finishBrowse()
  else await workspacePicker.value?.cancelBrowse()
}

/** 从文件选择器、粘贴或拖拽接收用户提供的附件。
 * @param incoming 本次需要追加的文件。
 * @param replace 重新选择时要替换的旧项目文件。
 * @returns 文件是否已保存到草稿。
 */
function addFiles(incoming: readonly File[], replace?: File): boolean {
  if (!canEdit.value || props.groupSource || !incoming.length) return false
  const files = [...attachments.value.filter((file) => file !== replace), ...incoming]
  const images = files.filter(isImageFile)
  const texts = files.filter((file) => !isImageFile(file))
  if (images.length > 3 || images.some((file) => !file.size || file.size > botImageByteLimit)) {
    attachmentError.value = '每轮最多附加 3 张图片，每张最多 2 MB。'
    return false
  }
  if (
    texts.length > 6 ||
    texts.some((file) => !file.size) ||
    texts.reduce((bytes, file) => bytes + file.size, 0) > 80_000
  ) {
    attachmentError.value = '每轮最多附加 6 个非空文本文件，合计不超过 80 KB。'
    return false
  }
  attachmentError.value = ''
  attachments.value = files
  return true
}

/** 粘贴图片时追加到本轮草稿，普通文本继续交给浏览器。
 * @param event 输入框的原生粘贴事件。
 */
function pasteImages(event: ClipboardEvent): void {
  const files = Array.from(event.clipboardData?.files ?? []).filter(isImageFile)
  if (!files.length) return
  if (!event.clipboardData?.getData('text/plain')) event.preventDefault()
  addFiles(files)
}

/** 拖入文件时阻止浏览器导航，文本选择拖动维持原有编辑行为。
 * @param event 拖放文件的浏览器事件。
 */
function dropFiles(event: DragEvent): void {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  if (event.type === 'drop') addFiles(Array.from(event.dataTransfer.files))
}

/** 在父区块切换到新会话后，聚焦已挂载的正文输入。 */
function focusInput(): void {
  messageInput.value?.focus()
}

/** 将候选插入当前选区并保留 @ 标签，浮层关闭时恢复原光标。
 * @param value 用户主动选择的表情或颜文字。
 */
async function insertEmoji(value: string): Promise<void> {
  const input = form.value?.querySelector('textarea')
  if (!input || !canEdit.value || props.groupSource) return
  const { selectionStart, selectionEnd } = input
  const text = draft.value.slice(0, selectionStart) + value + draft.value.slice(selectionEnd)
  if (text.length > input.maxLength) return
  draft.value = text
  await nextTick()
  const caret = selectionStart + value.length
  input.setSelectionRange(caret, caret)
}

/** 暴露正文焦点入口给同页对话区。 */
defineExpose({ focusInput, openMemberPicker })
/** 浮层在当前输入中使用的可访问列表 ID。 */
const listId = useId()
/** 是否正在选择群成员。 */
const pickerOpen = ref(false)
/** 键盘当前高亮选项，从 0 开始。 */
const highlighted = ref(0)
/** 全员选项与标签共享的可见名称。 */
const allLabel = '全员'
/** 群聊候选项指向全员受众或一位可点选的成员。 */
type MentionOption =
  | {
      /** 全员受众，Go 在发送时确认实际成员。 */ audience: ChatAudience.All
      /** 全员项无具体成员。 */ member?: never
    }
  | {
      /** 指定成员的展示信息与稳定身份。 */ member: BotEntry
      /** 具体成员通过 ID 发送。 */ audience?: never
    }
/** 编辑器中正在输入的临时 @ 片段；按钮触发时为空。 */
const mention = ref<{
  /** 起始光标的 UTF-16 偏移，包含 @。 */ start: number
  /** 片段结束的 UTF-16 偏移。 */ end: number
  /** 用户正在匹配的成员名。 */ query: string
} | null>(null)
/** 已选成员按点选顺序展示，使用当前群成员的展示信息。 */
const selected = computed(() => {
  const available = new Map(props.members?.map((member) => [member.id, member]))
  return memberIds.value.flatMap((id) => available.get(id) ?? [])
})
// 群成员更新后移除已经失效的选择，避免隐藏项阻止继续编辑草稿。
watch(
  () => props.members,
  () => {
    if (selected.value.length !== memberIds.value.length)
      memberIds.value = selected.value.map((member) => member.id)
  }
)
/** 筛选可选成员和全员项；未输入关键词时优先高亮具体成员。 */
const candidates = computed<MentionOption[]>(() => {
  const query = mention.value?.query.normalize('NFKC').trim().toLowerCase() ?? ''
  const members =
    props.members?.filter(
      (member) =>
        !memberIds.value.includes(member.id) &&
        member.name.normalize('NFKC').toLowerCase().includes(query)
    ) ?? []
  const options: MentionOption[] = members.map((member) => ({ member }))
  if (props.members?.length && !props.groupSource && !audience.value && allLabel.includes(query)) {
    const all: MentionOption = { audience: ChatAudience.All }
    if (query) options.unshift(all)
    else options.push(all)
  }
  return options
})
/** 只有正文中匹配 @file 的临时片段才展示附件候选。按钮打开的列表用于选成员。 */
const showFileOption = computed(() => {
  const range = mention.value
  if (!range || props.groupSource) return false
  const keyword = range.query.normalize('NFKC').toLowerCase()
  return 'file'.startsWith(keyword) || /^file\s/.test(keyword)
})
/** 当前 @ 菜单的文件入口索引。 */
const fileOptionIndex = computed(() => candidates.value.length)
/** 是否允许编辑及选择成员。 */
const canEdit = computed(() => !props.disabled && !props.busy)
/** 工具栏与斜杠列表按当前会话暴露同一批工作台操作。 */
const actions = computed<ConversationAction[]>(() => {
  const items: ConversationAction[] = [
    attachmentAction((range) =>
      workspacePicker.value?.openSearch(
        '',
        range,
        range ? undefined : () => workspaceActions.value?.focus()
      )
    ),
    {
      id: ConversationActionId.Worktree,
      label: props.worktree ? '新建另一工作区' : '在独立工作区执行',
      description: '用独立检出处理当前任务',
      commandMenu: true,
      submenu: true,
      select: () => emit('worktree')
    },
    {
      id: ConversationActionId.ExistingWorktree,
      label: '使用已有独立工作区',
      submenu: true,
      select: () => emit('existingWorktree')
    }
  ]
  if (props.worktree)
    items.push({
      id: ConversationActionId.ContinueWorktree,
      label: '继续当前工作区',
      select: focusInput
    })
  if (!props.members)
    items.push(
      {
        id: ConversationActionId.FinishTask,
        label: '做到完成',
        description: '要求 Bot 完成当前任务',
        commandMenu: true,
        select: () => {
          resultRequested.value = true
        }
      },
      {
        id: ConversationActionId.Teach,
        label: '教它一项任务',
        submenu: true,
        select: () => emit('teach')
      }
    )
  return items
})
// 完整 @file 可以直接取得附件焦点；群成员菜单与附件面板只显示其中一个。
watch(
  () => workspacePicker.value?.open,
  (visible) => {
    if (visible) closePicker()
  }
)
/** 输入提示反映当前可处理的授权、结果或消息。 */
const placeholder = computed(() => {
  if (props.waitingPermission) return '等待你处理上方请求，或停止当前执行'
  if (props.resultReady) return '确认上方结果，或继续补充修改意见…'
  return props.members ? '继续发消息，或用 @ 指定成员…' : '继续描述你的目标…'
})
/** 选择完成后发送正文；权限和验证仍由 Go 负责。 */
const canSend = computed(
  () =>
    canEdit.value &&
    !pickerOpen.value &&
    !workspacePicker.value?.open &&
    attachments.value.every(
      (file) => !isImageFile(file) || props.imageDrafts.get(file)?.state === ImageDraftState.Ready
    ) &&
    (!!draft.value.trim() || attachments.value.length > 0 || !!props.groupSource) &&
    (!props.requiresMember || memberIds.value.length > 0) &&
    (!props.members ||
      (audience.value === ChatAudience.All && props.members.length > 0) ||
      selected.value.length === memberIds.value.length)
)

/** 关闭成员选择并释放临时匹配范围。 */
function closePicker(): void {
  pickerOpen.value = false
  mention.value = null
}

/** 通过 @ 按钮手动打开完整成员列表。 */
function togglePicker(): void {
  if (pickerOpen.value) {
    closePicker()
    return
  }
  workspacePicker.value?.dismiss()
  mention.value = null
  highlighted.value = 0
  pickerOpen.value = true
}

/** 群负责人需要用户明确选择时打开成员菜单并聚焦正文。 */
function openMemberPicker(): void {
  if (!props.members || !canEdit.value) return
  focusInput()
  if (!pickerOpen.value) togglePicker()
}

/** 跟踪光标前的 @ 文本。邮件地址中的 @ 不用作群成员触发符。
 * @param event 原生文本输入事件。
 */
function trackMention(event: Event): void {
  if (
    !props.members ||
    workspacePicker.value?.open ||
    !(event.target instanceof HTMLTextAreaElement) ||
    (event instanceof InputEvent && event.isComposing)
  )
    return
  if (event instanceof InputEvent && event.inputType.startsWith('insertFrom')) {
    closePicker()
    return
  }
  const end = event.target.selectionStart
  const before = event.target.value.slice(0, end)
  const match = /[@＠]([^@＠\n]{0,40})$/.exec(before)
  if (!match || (match.index > 0 && /[\w.]/.test(before.charAt(match.index - 1)))) {
    closePicker()
    return
  }
  mention.value = { start: match.index, end, query: match[1] ?? '' }
  highlighted.value = 0
  pickerOpen.value = true
}

/** 更新互斥的全员或指定成员选择，移除临时 @ 片段并恢复光标。
 * @param option 当前高亮或点选的受众。
 * @returns DOM 更新和焦点恢复结束。
 */
async function chooseOption(option: MentionOption): Promise<void> {
  if (!canEdit.value || (option.member && memberIds.value.includes(option.member.id))) return
  const range = mention.value
  if (range) draft.value = draft.value.slice(0, range.start) + draft.value.slice(range.end)
  memberIds.value = option.member ? [...memberIds.value, option.member.id] : []
  audience.value = option.audience
  closePicker()
  await nextTick()
  const textarea = form.value?.querySelector('textarea')
  textarea?.focus()
  if (range) textarea?.setSelectionRange(range.start, range.start)
}

/** 从正文 @ 补全进入附件面板，保留原受众；临时片段已关闭时结束操作。
 * @returns 项目文件搜索获得焦点后完成。
 */
async function chooseFileMention(): Promise<void> {
  const range = mention.value
  if (!range) return
  closePicker()
  await workspacePicker.value?.openMention(range)
}

/** 移除指定成员，同时保留其他成员的顺序和输入正文。
 * @param id 被移除的成员身份。
 */
function removeMember(id: string): void {
  memberIds.value = memberIds.value.filter((memberId) => memberId !== id)
}

/** 用方向键移动浮层高亮，收起时保留输入框原生行为。
 * @param event 当前键盘事件。
 * @param offset 移动方向，向上为 -1，向下为 1。
 */
function moveOption(event: KeyboardEvent, offset: number): void {
  const count = candidates.value.length + Number(showFileOption.value)
  if (!pickerOpen.value || !count || event.isComposing) return
  event.preventDefault()
  highlighted.value = (highlighted.value + offset + count) % count
  document.getElementById(listId + '-' + highlighted.value)?.scrollIntoView({ block: 'nearest' })
}

/** 焦点移出输入区时关闭成员列表，点击候选期间仍保留列表。
 * @param event 表单内的焦点转移事件。
 */
function leaveComposer(event: FocusEvent): void {
  if (!(event.relatedTarget instanceof Node) || !form.value?.contains(event.relatedTarget))
    closePicker()
}

/** 将按键和按钮入口汇合到同一个发送事件。 */
function submit(): void {
  if (canSend.value) emit('send')
}

/** 输入框请求提交时优先确认高亮的群成员，其次发送。
 * @returns 选择或提交处理结束。
 */
async function submitFromInput(): Promise<void> {
  if (pickerOpen.value) {
    const option = candidates.value[highlighted.value]
    if (option) await chooseOption(option)
    else if (showFileOption.value) await chooseFileMention()
    return
  }
  submit()
}
</script>

<template>
  <form
    ref="form"
    class="bot-reading-column bot-chat-composer"
    :aria-label="members ? '群聊输入' : '单聊输入'"
    @submit.prevent="submit"
    @focusout="leaveComposer"
    @keydown.esc="closePicker"
  >
    <input
      ref="fileInput"
      type="file"
      multiple
      accept="image/png,image/jpeg,image/gif,text/*,.md,.json,.yaml,.yml,.csv,.ts,.go,.py"
      hidden
      @change="addAttachments"
      @cancel="workspacePicker?.cancelBrowse()"
    />
    <ConversationComposer class="bot-composer-surface">
      <div
        v-if="pickerOpen"
        :id="listId"
        role="listbox"
        aria-label="选择 @ 成员"
        class="bot-member-picker"
      >
        <div
          class="flex h-[37px] shrink-0 items-center gap-2 border-b border-border px-3 text-[13px] font-medium"
        >
          <ConversationFileIcon name="members" class="text-muted-foreground" />提及群成员
        </div>
        <div class="min-h-0 overflow-y-auto px-2 py-1">
          <Button
            v-for="(option, index) in candidates"
            :id="listId + '-' + index"
            :key="option.member?.id ?? ChatAudience.All"
            type="button"
            role="option"
            :aria-selected="index === highlighted"
            variant="ghost"
            class="h-9 w-full justify-start gap-2 text-[13px] aria-selected:bg-hover"
            @mousedown.prevent
            @pointermove="highlighted = index"
            @click="chooseOption(option)"
          >
            <BotAvatar v-if="option.member" :kind="option.member.avatar" :size="24" />
            <span class="min-w-0 flex-1 truncate text-left">{{
              option.member?.name ?? allLabel
            }}</span>
            <span
              v-if="option.member"
              aria-hidden="true"
              class="shrink-0 text-[11px] text-muted-foreground"
              >群成员</span
            >
          </Button>
          <p v-if="!candidates.length" class="px-2 py-1 text-sm text-muted-foreground">
            没有匹配的未选成员
          </p>
        </div>
        <div v-if="showFileOption" class="shrink-0 border-t border-border p-2">
          <Button
            :id="listId + '-' + fileOptionIndex"
            type="button"
            role="option"
            variant="ghost"
            :aria-selected="fileOptionIndex === highlighted"
            class="h-[39px] w-full justify-start gap-2 text-[13px] aria-selected:bg-accent"
            @mousedown.prevent
            @pointermove="highlighted = fileOptionIndex"
            @click="chooseFileMention"
          >
            <ConversationFileIcon name="reference" class="text-primary" />
            附件
            <kbd
              class="rounded-md border border-border bg-muted px-1.5 text-[11px] text-muted-foreground"
              >@file</kbd
            >
            <ConversationFileIcon name="next" class="ml-auto text-muted-foreground" />
          </Button>
        </div>
      </div>
      <div v-if="quote" class="flex min-w-0 items-start gap-1">
        <BotMessageSourceBar
          :source="quote"
          :author="quote.author"
          :disabled="disabled"
          @locate="emit('locateQuote')"
        />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="取消引用"
          :disabled="!canEdit"
          @click="emit('clearQuote')"
          ><X class="size-4"
        /></Button>
      </div>
      <div
        v-if="groupSource"
        class="flex min-w-0 items-center gap-2 rounded-sm bg-surface p-2 text-xs text-muted-foreground"
      >
        <span class="shrink-0">重新分配</span>
        <span class="min-w-0 flex-1 truncate text-foreground">{{ groupSource.summary }}</span>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="取消重新分配"
          @click="emit('clearGroupSource')"
          ><X class="size-4"
        /></Button>
      </div>
      <WorkspaceFilePicker
        ref="workspacePicker"
        v-model="draft"
        :scope="fileScope"
        :context="fileContext"
        :files="attachments"
        :accept="(file, replace) => addFiles([file], replace)"
        :disabled="!active || !canEdit || !!groupSource"
        v-slot="{ open, controls: fileControls, activeOption: fileOption }"
        @browse="fileInput?.click()"
      >
        <CliCommandMenu
          v-model="draft"
          :connection="commandConnection"
          :commands="commands"
          :actions="actions"
          :skill-scope="skillScope"
          :active="active"
          :disabled="!canEdit || !!groupSource || pickerOpen || open"
          v-slot="{ controls, activeOption }"
        >
          <ConversationTextInput
            ref="messageInput"
            class="min-h-6 px-0 text-[13px] leading-5"
            v-model="draft"
            aria-label="消息内容"
            aria-autocomplete="list"
            :placeholder="placeholder"
            rows="1"
            :maxlength="20000"
            :disabled="disabled || busy"
            :readonly="!!groupSource"
            :aria-controls="fileControls ?? (pickerOpen ? listId : controls)"
            :aria-activedescendant="
              fileOption ?? (pickerOpen ? listId + '-' + highlighted : activeOption)
            "
            @input="trackMention"
            @compositionend="trackMention"
            @keydown.down="moveOption($event, 1)"
            @keydown.up="moveOption($event, -1)"
            @send="submitFromInput"
            @paste="pasteImages"
            @dragover="dropFiles"
            @drop="dropFiles"
          />
        </CliCommandMenu>
      </WorkspaceFilePicker>
      <p v-if="attachmentError" role="alert" class="text-xs text-danger">{{ attachmentError }}</p>
      <div v-if="attachments.length || resultRequested" class="flex flex-wrap gap-1">
        <template v-for="(file, index) in attachments" :key="imageDrafts.get(file)?.id ?? index">
          <Attachment
            v-if="isImageFile(file) && !workspaceAttachment(file)?.issue"
            :id="workspaceAttachment(file)?.cardId"
            :tabindex="workspaceAttachment(file) ? -1 : undefined"
            size="xs"
            :state="imageAttachmentState(file)"
            class="min-w-0 flex-nowrap bg-surface"
          >
            <AttachmentMedia
              v-if="
                imageDrafts.get(file)?.state !== ImageDraftState.Failed &&
                imageDrafts.get(file)?.preview
              "
              variant="image"
              class="!size-11"
            >
              <img :src="imageDrafts.get(file)?.preview" :alt="file.name" />
            </AttachmentMedia>
            <AttachmentContent>
              <AttachmentTitle>{{ file.name }}</AttachmentTitle>
              <AttachmentDescription
                v-if="imageDrafts.get(file)?.state === ImageDraftState.Uploading"
                role="status"
              >
                正在上传 · {{ imageDrafts.get(file)?.progress }}%
              </AttachmentDescription>
              <AttachmentDescription
                v-else-if="imageDrafts.get(file)?.state === ImageDraftState.Failed"
                class="break-words whitespace-normal text-danger"
                role="alert"
              >
                {{ imageDrafts.get(file)?.error }}
              </AttachmentDescription>
              <AttachmentDescription
                v-else-if="workspaceAttachment(file)"
                :title="workspaceAttachment(file)?.path"
                class="truncate text-[11px]"
                >{{ workspaceAttachment(file)?.path }}</AttachmentDescription
              >
            </AttachmentContent>
            <AttachmentActions>
              <AttachmentAction
                v-if="imageDrafts.get(file)?.state === ImageDraftState.Failed"
                size="sm"
                :aria-label="'重试上传 ' + file.name"
                :disabled="!canEdit"
                @click="emit('retryImage', file)"
                >重试</AttachmentAction
              >
              <AttachmentAction
                size="icon-sm"
                :aria-label="'移除附件 ' + file.name"
                :disabled="!canEdit"
                @click="attachments = attachments.filter((_, position) => position !== index)"
              >
                <X :size="16" aria-hidden="true" />
              </AttachmentAction>
            </AttachmentActions>
          </Attachment>
          <ConversationFileCard
            v-else
            :file="file"
            :disabled="!canEdit"
            @remove="
              attachments = attachments.filter((_, position) => position !== index);
              attachmentError = ''
            "
            @reselect="workspacePicker?.openSearch($event)"
          />
        </template>
        <Button
          v-if="resultRequested"
          type="button"
          variant="secondary"
          size="sm"
          :disabled="!canEdit"
          aria-label="取消做到完成"
          @click="resultRequested = false"
          ><BotIcon name="target" :size="14" />做到完成 ×</Button
        >
      </div>
      <InputGroupAddon align="block-end" class="justify-between gap-3 p-0">
        <div class="flex min-w-0 flex-wrap items-center gap-1">
          <ConversationActionsMenu
            ref="workspaceActions"
            :actions="actions"
            :disabled="!canEdit || !!groupSource"
          />
          <span
            v-if="worktree"
            class="inline-flex items-center gap-1 rounded-[5px] bg-surface px-2 py-1 text-[11px] text-muted-foreground"
            :title="worktree"
            ><Layers class="size-3.5" />当前独立工作区</span
          >
          <BotEmojiPicker
            :disabled="!canEdit || !!groupSource"
            @insert="insertEmoji"
            @restore-focus="focusInput"
          />
          <div v-if="suggestedMember" class="flex min-w-0 items-center gap-1">
            <Button
              type="button"
              variant="outline"
              size="sm"
              :disabled="!canEdit"
              @click="emit('confirmSuggestedMember')"
              >建议 @{{ suggestedMember.name }}</Button
            >
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="移除建议成员"
              :disabled="!canEdit"
              @click="emit('dismissSuggestedMember')"
              ><X class="size-4"
            /></Button>
          </div>
          <Button
            v-if="audience === ChatAudience.All"
            type="button"
            variant="secondary"
            size="sm"
            :disabled="!canEdit"
            :aria-label="'移除 @' + allLabel"
            @click="audience = undefined"
          >
            <span>@{{ allLabel }}</span><span aria-hidden="true">×</span>
          </Button>
          <Button
            v-for="member in selected"
            :key="member.id"
            type="button"
            variant="secondary"
            size="sm"
            class="max-w-full"
            :disabled="!canEdit"
            :aria-label="'移除 @' + member.name"
            @click="removeMember(member.id)"
          >
            <span class="truncate">@{{ member.name }}</span><span aria-hidden="true">×</span>
          </Button>
          <Button
            v-if="members"
            type="button"
            variant="outline"
            size="sm"
            :disabled="!canEdit"
            :aria-expanded="pickerOpen"
            :aria-controls="pickerOpen ? listId : undefined"
            aria-haspopup="listbox"
            @click="togglePicker"
          >
            @ 选择成员
          </Button>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <Button
            v-if="canStopGroup"
            size="sm"
            type="button"
            variant="ghost"
            class="h-7 bg-danger-bg text-danger"
            :disabled="stoppingGroup"
            @click="emit('stopGroup')"
          >
            <BotIcon name="action-stop" :size="16" />{{ stoppingGroup ? '正在停止…' : '停止执行' }}
          </Button>
          <Button
            size="sm"
            type="submit"
            :disabled="!canSend"
            class="rounded-md disabled:bg-hover disabled:text-muted-foreground disabled:opacity-100"
            aria-label="发送消息"
          >
            <ConversationFileIcon name="send" />发送
          </Button>
        </div>
      </InputGroupAddon>
    </ConversationComposer>
    <p class="flex justify-between gap-2 text-[11px] leading-[18px] text-dim">
      <span>Enter 发送 · Shift+Enter 换行</span
      ><span class="hidden sm:inline">草稿仅属于当前会话</span>
    </p>
  </form>
</template>

<style scoped>
.bot-chat-composer {
  position: relative;
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
  gap: 8px;
  margin-block: 10px 24px;
}
.bot-composer-surface:has(.bot-member-picker) {
  border-color: var(--primary);
  box-shadow: none;
}
.bot-member-picker {
  position: absolute;
  z-index: 10;
  bottom: calc(100% + 8px);
  inset-inline: -1px;
  display: flex;
  flex-direction: column;
  max-height: min(300px, 54dvh);
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 12px;
  color: var(--popover-foreground);
  background: var(--popover);
  box-shadow: var(--navigation-shadow);
}
</style>
