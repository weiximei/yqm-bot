<script setup lang="ts">
/** 共用的工作台、CLI 命令和 Skill 补全。`/` 使用正式会话目录，首次使用品牌预读的目录。
 * `$` 显示 CLI 公布的 Skill 及当前范围内带来源的资源，选择只更新草稿，收起时取消查询。
 * mcpMenu 将本轮选择和单个服务器引用放入斜杠目录，重开时刷新可用范围，关闭不改已有选择。
 * 主对话用 platformOnly 从个人库读取已启用条目，选择后插入 $platform:别名，由服务复核版本及权限。
 * 放在 InputGroup 内，弹窗沿该输入框的外边框对齐，命令和 Skill 列表共用工作台的细滚动条。
 * @example
 * <InputGroup>
 *   <CliCommandMenu v-model="draft" :connection="connection" v-slot="{ controls, activeOption }">
 *     <InputGroupTextarea v-model="draft" :aria-controls="controls" :aria-activedescendant="activeOption" />
 *   </CliCommandMenu>
 * </InputGroup>
 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, useId, watch } from 'vue'
import {
  cliInvocationNamePrefix,
  isCodexSkillCommand,
  type NativeCommand,
  type NativeCommandConnection
} from '@/services/native-conversation'
import {
  ChatResourceOrigin,
  CliSkillSource,
  readCLISkills,
  type CliSkillCatalog,
  type CliSkillScope
} from '@/services/cli-skills'
import { centerRead, indexSchema } from '@/services/skill-center'
import { useCLICommandCatalog } from './useCLICommandCatalog'
import McpStatusDot from './McpStatusDot.vue'
import ConversationActionLabel from './ConversationActionLabel.vue'
import ConversationFileIcon from './ConversationFileIcon.vue'
import { ConversationActionId, type McpMenu, type ConversationAction } from './conversation-actions'

/** 由工作台提供当前连接与正式会话的目录。 */
const props = withDefaults(
  defineProps<{
    /** 当前目标的工具选择入口和服务器快捷引用，未确定接收者时省略。 */ mcpMenu?: McpMenu
    /** 主对话未点名时只补全个人库中可由主 Bot 安排的平台技能。 */ platformOnly?: boolean
    /** 当前工作台的可见操作，只有已注册命令的操作参与斜杠补全。 */ actions?: readonly ConversationAction[]
    /** 用于首次补全的连接，群聊未选择单个成员时为空。 */ connection?: NativeCommandConnection
    /** 正式会话的完整命令目录，空数组清空建议，缺省时显示品牌目录。 */ commands?: readonly NativeCommand[]
    /** 用于定位 Skill 工作目录的已登记身份，缺省读取全局目录。 */ skillScope?: CliSkillScope
    /** 对话是否在工作台前台，省略时可见。 */ active?: boolean
    /** 操作忙碌或编辑受限时关闭补全。 */ disabled?: boolean
  }>(),
  { active: true }
)
/** 父级渲染现有的文本域，列表和聚焦逻辑由此组件处理。 */
defineSlots<{
  /** 输入框插槽，绑定有值时的列表 ID 和高亮选项 ID。 */
  default: (props: {
    /** 可通过 aria-controls 关联的可见列表。 */ controls?: string
    /** 当前键盘高亮，供 aria-activedescendant 使用。 */ activeOption?: string
  }) => unknown
}>()
/** 父级控制的正文，补全只替换开头的命令。 */
const draft = defineModel<string>({ required: true })

/** 开头的命令和当前光标位置，保留原始草稿以识别外部更新。 */
interface CommandToken {
  /** 实际文本域，选择后用于恢复光标。 */ field: HTMLTextAreaElement
  /** 跟踪时的完整正文。 */ body: string
  /** 光标之前不含斜杠的匹配前缀。 */ prefix: string
  /** 当前输入触发的能力目录。 */ trigger: CliTrigger
  /** 命令结束的 UTF-16 位置。 */ end: number
}

/** 按原生输入符号选择补全目录。 */
enum CliTrigger {
  /** 斜杠命令。 */ Command = '/',
  /** CLI Skill。 */ Skill = '$'
}

/** 两类目录转换成同一交互选项。 */
interface Suggestion extends NativeCommand {
  /** 选中时填入的原生表达式。 */ insert: string
  /** 工作台操作有独立行为，原生命令和 Skill 省略。 */ action?: ConversationAction
  /** 与调用标识不同的可见名称。 */ displayName?: string
  /** 资源配置位置，普通命令省略。 */ origin?: ChatResourceOrigin
  /** 平台服务器的可用性与本轮限制，普通命令和 Skill 省略。 */ server?: McpMenu['servers'][number]
}

/** 来源标签使用设置实际管理位置。 */
const originLabels: Record<ChatResourceOrigin, string> = {
  [ChatResourceOrigin.CLI]: '来源 CLI',
  [ChatResourceOrigin.Platform]: '来源平台',
  [ChatResourceOrigin.Builtin]: '系统内置',
  [ChatResourceOrigin.Project]: '来源项目'
}

/** 当前输入的命令，移出命令或离开输入框时为空。 */
const token = shallowRef<CommandToken>()
/** 当前展开已读取的 Skill 目录，重新展开时会查询更新。 */
const skillCatalog = shallowRef<CliSkillCatalog>()
/** 当前 Skill 目录查询是否在途。 */
const skillLoading = ref(false)
/** 当前 Skill 目录的公开读取错误，空串表示没有错误。 */
const skillFailure = ref('')
/** 唯一在途的 Skill 查询，收起时取消。 */
let inspection: AbortController | undefined
/** 列表与选项使用组件实例唯一的无障碍 ID。 */
const listId = 'cli-commands-' + useId()
/** 当前键盘高亮项的位置，从零开始。 */
const highlighted = ref(0)
/** 输入法组合过程中不打开补全或拦截按键。 */
const composing = ref(false)
/** 文本仍与已跟踪输入相同时才显示建议。 */
const open = computed(
  () =>
    props.active &&
    (token.value?.trigger === CliTrigger.Command
      ? !!props.connection || !!props.actions?.length || !!props.mcpMenu
      : props.platformOnly || !!props.connection) &&
    !props.disabled &&
    !composing.value &&
    token.value?.body === draft.value
)
/** 可见的目录，关闭时为空，同时作为异步请求的依赖。 */
const visibleTrigger = computed(() => (open.value ? token.value?.trigger : undefined))
/** 当前界面和选项使用的目录。 */
const isSkill = computed(() => visibleTrigger.value === CliTrigger.Skill)
/** 当前连接的共享目录以及首次加载和失败提示。 */
const {
  catalog,
  loading: commandLoading,
  failure: commandFailure
} = useCLICommandCatalog(computed(() => props.connection))
/** 斜杠目录只显示斜杠命令，优先使用正式会话快照。 */
const availableCommands = computed(() =>
  (props.commands ?? catalog.value ?? []).filter((entry) => !isCodexSkillCommand(entry.name))
)
/** 正式会话公布的 Skill 优先，首次查询使用当前连接和工作目录。 */
const availableSkills = computed<Suggestion[]>(() => {
  const scoped = skillCatalog.value?.skills ?? []
  const native = props.commands?.filter((entry) => isCodexSkillCommand(entry.name)) ?? []
  const knownSkills = new Map(scoped.map((entry) => [entry.insert, entry]))
  const skills = native.length
    ? [
        ...native.map((command) => {
          const metadata = knownSkills.get(command.name)
          return {
            ...metadata,
            name: command.name.slice(1),
            insert: command.name,
            description: command.description || metadata?.description,
            hint: command.hint
          }
        }),
        ...scoped.filter(
          (entry) =>
            entry.origin === ChatResourceOrigin.Platform ||
            entry.origin === ChatResourceOrigin.Builtin
        )
      ]
    : scoped
  return skills.map((skill) => ({ ...skill, origin: skill.origin ?? ChatResourceOrigin.CLI }))
})
/** 只显示当前弹窗对应的等待状态。 */
const loading = computed(() =>
  isSkill.value ? skillLoading.value : props.commands === undefined && commandLoading.value
)
/** 只显示当前弹窗对应的错误。 */
const failure = computed(() =>
  isSkill.value ? skillFailure.value : props.commands === undefined ? commandFailure.value : ''
)
/** 当前连接或工作目录的固定身份，用于丢弃过期结果。 */
const scopeKey = computed(() =>
  JSON.stringify([
    props.platformOnly,
    props.connection?.provider,
    props.connection?.connectionId,
    props.connection?.model,
    props.skillScope?.workspaceId,
    props.skillScope?.botId,
    props.skillScope?.ownerId,
    props.skillScope?.conversationId
  ])
)
/** 按用户已输入的命令前缀筛选，保留 CLI 返回的顺序。 */
const nativeOptions = computed<Suggestion[]>(() => {
  const prefix = token.value?.prefix.toLowerCase() ?? ''
  const available = isSkill.value
    ? availableSkills.value
    : availableCommands.value.map((command) => ({
        ...command,
        insert: CliTrigger.Command + command.name
      }))
  return available.filter(
    (entry) =>
      entry.name.toLowerCase().startsWith(prefix) ||
      entry.insert.slice(1).toLowerCase().startsWith(prefix)
  )
})
/** 工作台操作按当前工具栏次序排列，与同名的原生选项分别保留。 */
const workbenchOptions = computed<Suggestion[]>(() => {
  if (isSkill.value) return []
  const prefix = token.value?.prefix.toLowerCase() ?? ''
  const actions = [...(props.actions ?? [])]
  const menu = props.mcpMenu
  const field = token.value?.field
  // 空目录不挤占已有键盘顺序，完整输入 /mcp 仍可查看配置引导。
  if (menu && field && (menu.showInList || prefix === 'mcp'))
    actions.push({
      id: ConversationActionId.Mcp,
      label: 'MCP',
      description: menu.description,
      shortcut: '/mcp',
      commandMenu: true,
      submenu: true,
      select: () => menu.open(field)
    })
  return actions.flatMap((action) => {
    if (
      !action.commandMenu ||
      action.disabled ||
      (!action.label.toLowerCase().startsWith(prefix) &&
        !action.shortcut?.slice(1).toLowerCase().startsWith(prefix))
    )
      return []
    return [{ name: action.label, insert: action.shortcut ?? '', action }]
  })
})
/** 服务器可按名称或 mcp 前缀筛选，禁用项仍展示原因。 */
const serverOptions = computed<Suggestion[]>(() => {
  if (visibleTrigger.value !== CliTrigger.Command) return []
  const prefix = token.value?.prefix.toLowerCase() ?? ''
  return (props.mcpMenu?.servers ?? [])
    .filter((server) => 'mcp'.startsWith(prefix) || server.name.toLowerCase().startsWith(prefix))
    .map((server) => ({
      name: server.name,
      insert: server.insert,
      server,
      description: server.reason ?? server.conflict,
      origin: ChatResourceOrigin.Platform
    }))
})
/** 每次展开只更新一次本机快照，继续输入筛选时复用结果。 */
watch(visibleTrigger, (trigger) => {
  if (trigger === CliTrigger.Command) props.mcpMenu?.refresh()
})
/** 键盘遍历与渲染顺序相同，工作台和服务器优先于原生命令。 */
const options = computed(() => [
  ...workbenchOptions.value,
  ...serverOptions.value,
  ...nativeOptions.value
])
/** 各组在同一滚动区内按实际行数确定高亮位置。 */
const sections = computed(() => [
  ...(workbenchOptions.value.length
    ? [{ label: '工作台命令', options: workbenchOptions.value, offset: 0 }]
    : []),
  ...(serverOptions.value.length
    ? [{ label: 'MCP 服务器', options: serverOptions.value, offset: workbenchOptions.value.length }]
    : []),
  ...(nativeOptions.value.length
    ? [
        {
          label: isSkill.value ? '' : 'CLI 原生命令 · 当前连接',
          options: nativeOptions.value,
          offset: workbenchOptions.value.length + serverOptions.value.length
        }
      ]
    : [])
])

/** 区分工作台操作和同名的原生命令。
 * @param command 选项可空。
 * @returns 该选项在本菜单中的稳定身份。
 */
function optionKey(command?: Suggestion): string | undefined {
  return command?.action ? 'workbench:' + command.action.id : command?.insert
}

/** 文本输入通过此值声明当前高亮选项。 */
const activeOption = computed(() =>
  open.value && options.value[highlighted.value] ? listId + '-' + highlighted.value : undefined
)

/** 关闭列表并保留正文。 */
function dismiss(): void {
  token.value = undefined
}

/** 取消在途 Skill 查询，晚到结果不得修改新的补全状态。 */
function cancelInspection(): void {
  inspection?.abort()
  inspection = undefined
  skillLoading.value = false
}

/** 在正文中识别开头的 CLI 引用，并跟踪光标处的名称前缀。
 * @param event 本次键入、点击或光标移动的原生事件。
 */
function track(event: Event): void {
  const field = event.target
  if (
    !(field instanceof HTMLTextAreaElement) ||
    composing.value ||
    (event instanceof InputEvent && event.isComposing)
  )
    return
  const body = field.value
  const trigger = body[0]
  if (trigger !== CliTrigger.Command && trigger !== CliTrigger.Skill) {
    dismiss()
    return
  }
  const end = 1 + cliInvocationNamePrefix(body.slice(1)).length
  const caret = field.selectionStart
  if (caret < 1 || caret > end || caret !== field.selectionEnd) {
    dismiss()
    return
  }
  const prefix = body.slice(1, caret)
  if (prefix !== token.value?.prefix || trigger !== token.value?.trigger) highlighted.value = 0
  token.value = { body, field, prefix, trigger, end }
}

/** 开始输入法组合时收起列表，以免抢占候选键。 */
function startComposition(): void {
  composing.value = true
}

/** 输入法提交文字后按最终输入重新识别命令。
 * @param event 文本输入完成组合时的原生事件。
 */
function finishComposition(event: CompositionEvent): void {
  composing.value = false
  track(event)
}

/** 每次打开 Skill 弹窗时读取当前连接及工作区的最新目录，自动安排时仅查询平台发布目录。
 * @returns 目录查询结算后完成。
 */
async function inspectSkills(): Promise<void> {
  if (!props.connection && !props.platformOnly) return
  const controller = new AbortController()
  inspection = controller
  skillLoading.value = true
  try {
    if (props.platformOnly) {
      const items = await centerRead('', indexSchema, controller.signal)
      if (controller.signal.aborted) return
      skillCatalog.value = {
        source: CliSkillSource.Local,
        skills: items
          .filter((item) => item.enabled && !item.pending && !item.invalid)
          .map((item) => ({
            name: item.slug,
            insert: '$' + item.origin + ':' + item.slug,
            origin: item.origin,
            description: item.name
          })),
        mcp: []
      }
    } else if (props.connection) {
      const skills = await readCLISkills(props.connection, props.skillScope, controller.signal)
      if (!controller.signal.aborted) skillCatalog.value = skills
    }
  } catch (error) {
    if (!controller.signal.aborted)
      skillFailure.value = error instanceof Error ? error.message : 'CLI Skill 读取失败'
  } finally {
    if (inspection === controller) {
      inspection = undefined
      skillLoading.value = false
    }
  }
}

/** 填入 CLI 的原生引用并保留已填写的参数。
 * @param entry 当前 CLI 可用的建议。
 * @returns 草稿更新并恢复光标后完成。
 */
async function choose(entry: Suggestion): Promise<void> {
  const current = token.value
  if (!open.value || !current || entry.server?.reason || entry.server?.conflict) return
  if (entry.action) {
    dismiss()
    if (entry.action.id === ConversationActionId.Attachment) {
      await entry.action.select({ body: current.body, start: 0, end: current.end })
    } else {
      draft.value = draft.value.slice(current.end).trimStart()
      await entry.action.select()
    }
    return
  }
  const tail = draft.value.slice(current.end)
  const appendSpace = !tail && (entry.hint || entry.server || current.trigger === CliTrigger.Skill)
  const prefix = entry.insert + (appendSpace ? ' ' : '')
  dismiss()
  draft.value = prefix + tail
  await nextTick()
  if (current.field.isConnected) {
    current.field.focus()
    current.field.setSelectionRange(prefix.length, prefix.length)
  }
}

/** 在工作台原有发送与成员快捷键之前处理命令补全。
 * @param event 文本域的按键。
 * @returns 选择或移动完成。
 */
async function handleKey(event: KeyboardEvent): Promise<void> {
  if (!open.value || composing.value || event.isComposing || event.keyCode === 229) return
  const count = options.value.length
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    dismiss()
  } else if (count && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
    event.preventDefault()
    event.stopPropagation()
    highlighted.value = (highlighted.value + (event.key === 'ArrowDown' ? 1 : count - 1)) % count
    await nextTick()
    if (activeOption.value)
      document.getElementById(activeOption.value)?.scrollIntoView({ block: 'nearest' })
  } else if (event.key === 'Enter' && !event.shiftKey) {
    const command = options.value[highlighted.value]
    if (!command && token.value?.body !== visibleTrigger.value) return
    event.preventDefault()
    event.stopPropagation()
    if (command) await choose(command)
  }
}

watch([scopeKey, isSkill], async ([key, visible], [previousKey]) => {
  cancelInspection()
  skillFailure.value = ''
  skillCatalog.value = undefined
  if (key !== previousKey) highlighted.value = 0
  if (visible) await inspectSkills()
})
watch(
  [options, () => token.value?.prefix, visibleTrigger],
  ([entries, prefix, trigger], [previous, previousPrefix, previousTrigger]) => {
    // 同一次筛选收到新快照时保留当前指向的命令，避免 Enter 选到另一行。
    const name =
      prefix === previousPrefix && trigger === previousTrigger
        ? optionKey(previous[highlighted.value])
        : undefined
    highlighted.value = Math.max(
      0,
      entries.findIndex((entry) => optionKey(entry) === name)
    )
  }
)
onScopeDispose(cancelInspection)
</script>

<template>
  <div
    class="flex w-full min-w-0"
    @input="track"
    @click="track"
    @focusout="dismiss"
    @keyup.left="track"
    @keyup.right="track"
    @keyup.home="track"
    @keyup.end="track"
    @compositionstart="startComposition"
    @compositionend="finishComposition"
    @keydown.capture="handleKey"
  >
    <slot :controls="open ? listId : undefined" :active-option="activeOption" />
    <div
      v-if="open"
      :data-conversation-command-menu="isSkill ? undefined : ''"
      class="absolute -inset-x-px bottom-full z-50 mb-2 rounded-[10px] border-border border bg-surface p-1.5 text-popover-foreground shadow-md"
    >
      <div
        :id="listId"
        role="listbox"
        :aria-label="platformOnly ? '平台技能' : isSkill ? 'CLI Skill' : 'CLI 命令'"
        class="scrollbar-visible scrollbar-slim max-h-[min(18rem,45dvh)] scrollbar-gutter-stable overflow-y-auto overscroll-contain"
      >
        <div
          v-for="section in sections"
          :key="section.label"
          role="group"
          :aria-label="section.label || undefined"
          :class="section.offset ? 'mt-0.5 border-t border-border' : undefined"
        >
          <p
            v-if="section.label"
            class="px-[7px] text-[11px] leading-[22px] text-muted-foreground"
            aria-hidden="true"
          >
            {{ section.label }}
          </p>
          <button
            v-for="(command, index) in section.options"
            :id="listId + '-' + (section.offset + index)"
            :key="optionKey(command)"
            type="button"
            role="option"
            tabindex="-1"
            :disabled="!!(command.server?.reason || command.server?.conflict)"
            :aria-selected="section.offset + index === highlighted"
            class="my-0.5 flex min-h-8 w-full min-w-0 items-center gap-2 rounded-md px-[7px] text-left text-[13px] hover:bg-hover aria-selected:bg-hover"
            :class="{ 'min-h-[30px]': !command.action && !isSkill }"
            @pointermove="highlighted = section.offset + index"
            @mousedown.prevent
            @click.stop="choose(command)"
          >
            <ConversationActionLabel v-if="command.action" :action="command.action" show-shortcut />
            <template v-else>
              <ConversationFileIcon
                v-if="!isSkill && !command.server"
                name="action-terminal"
                class="text-muted-foreground"
              />
              <span
                :class="isSkill ? 'min-w-0 py-1' : 'flex min-w-0 flex-wrap items-baseline gap-x-2'"
              >
                <span class="flex min-w-0 flex-wrap items-baseline gap-x-2">
                  <span class="break-all font-mono">{{
                    command.server
                      ? command.name
                      : isSkill
                        ? '$' + (command.displayName || command.name)
                        : command.insert
                  }}</span>
                  <span v-if="command.origin" class="text-xs text-muted-foreground">
                    {{ command.server ? 'MCP · ' : '' }}{{ originLabels[command.origin] }}
                  </span>
                  <span v-if="command.hint" class="text-xs text-muted-foreground">{{
                    command.hint
                  }}</span>
                </span>
                <span v-if="command.description" class="text-xs text-muted-foreground">{{
                  command.description
                }}</span>
              </span>
              <McpStatusDot v-if="command.server" :reason="command.server.reason" />
            </template>
          </button>
        </div>
      </div>
      <p
        v-if="
          !options.length ||
          (!isSkill && connection && (loading || failure || !availableCommands.length))
        "
        class="px-2 py-2 text-xs text-muted-foreground"
        role="status"
      >
        <template v-if="loading">{{
          platformOnly
            ? '正在读取平台技能…'
            : isSkill
              ? '正在读取 CLI Skill…'
              : '正在读取 CLI 命令…'
        }}</template>
        <template v-else-if="failure">{{ failure }}</template>
        <template v-else-if="platformOnly">没有匹配的可用平台技能</template>
        <template v-else-if="isSkill">
          {{
            skillCatalog?.source === CliSkillSource.Unavailable
              ? '当前连接没有提供可读取的 Skill 目录'
              : availableSkills.length
                ? '没有匹配的 CLI Skill'
                : '当前目录没有发现 CLI Skill'
          }}
        </template>
        <template v-else-if="connection && !availableCommands.length"
          >当前连接暂未公布 CLI 命令</template
        >
        <template v-else>没有匹配的命令</template>
      </p>
      <p
        v-else-if="isSkill && skillCatalog?.source === CliSkillSource.Local"
        class="px-2 py-1 text-xs text-muted-foreground"
      >
        {{ platformOnly ? '由主 Bot 安排执行助手' : '本机可发现的 Skill' }}
      </p>
    </div>
  </div>
</template>
