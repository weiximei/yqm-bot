<script setup lang="ts">
/** Agent 私有对话输入区。组合官方 Prompt Input 的通用控件。
 * 正文和附件由父级控制，发出发送、保存和停止事件，并通过 focus() 支持恢复正文焦点。
 * 运行时发送位置显示带无障碍名称的停止图标。
 */
import { computed, ref, useTemplateRef } from 'vue'
import { Square } from '@lucide/vue'
import type { PermissionChoice, PermissionTarget } from '@/services/ai-permissions'
import ConnectionPermissionMenu from '@/components/business/conversation/ConnectionPermissionMenu.vue'
import CliCommandMenu from '@/components/business/conversation/CliCommandMenu.vue'
import type { NativeCommand } from '@/services/native-conversation'
import WorktreeGlyph from '@/components/business/workspace/WorktreeGlyph.vue'
import { Button } from '@/components/ui/button'
import ConversationFileCard from '@/components/business/conversation/ConversationFileCard.vue'
import ConversationActionsMenu from '@/components/business/conversation/ConversationActionsMenu.vue'
import {
  attachmentAction,
  ConversationActionId,
  type McpMenu,
  type ConversationAction
} from '@/components/business/conversation/conversation-actions'
import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'
import WorkspaceFilePicker from '@/components/business/conversation/WorkspaceFilePicker.vue'
import { WorkspaceFileOwner } from '@/services/workspace-files'
import { InputGroupAddon } from '@/components/ui/input-group'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'

/** 当前会话可用能力与执行状态。 */
const props = defineProps<{
  /** 当前接收者的 MCP 菜单，未确定目标时省略。 */ mcpMenu?: McpMenu
  /** Go 正在执行本会话。 */ running: boolean
  /** 当前独立任务的名称，普通会话留空。 */ worktree?: string
  /** 可安全发出停止请求。 */ canStop: boolean
  /** 停止正在确认。 */ stopping: boolean
  /** 原生反馈正在等待，提示先处理卡片。 */ waiting: boolean
  /** 加载本机数据或当前会话状态冲突。 */ busy: boolean
  /** 已有回复时显示继续输入文案。 */ followUp: boolean
  /** 输入是否与已保存草稿不同。 */ dirty: boolean
  /** 最近一次保存经过服务确认。 */ notice: string
  /** 当前会话的连接和待探测模型。 */ permissionTarget: PermissionTarget
  /** 对话处于前台时显示 CLI 补全并启用原生权限选项预读。 */ active: boolean
  /** 触发菜单时提供连接相关的可访问名称。 */ permissionLabel: string
  /** 本会话已公开的 CLI 命令。 */ commands?: readonly NativeCommand[]
  /** 当前会话登记的工作区，临时会话留空。 */ workspaceId?: string
}>()
/** 用户可编辑的纯文本值。 */
const text = defineModel<string>({ required: true })
/** 仅保存在本窗口当前聊天下的用户选中文件。 */
const files = defineModel<File[]>('files', { required: true })
/** 该会话下一轮请求的权限策略，由父级按会话保留。 */
const permission = defineModel<PermissionChoice>('permission')
/** 父级负责持久化和工具执行。 */
const emit = defineEmits<{
  /** 请求发送本次内容。 */ send: []
  /** 显式保存当前草稿。 */ save: []
  /** 停止本轮。 */ stop: []
}>()
/** 文件选择控件，保留浏览器明确授权的 File 对象。 */ const picker = useTemplateRef('picker')
/** 工作区文件选择与本机系统选择器协调。 */ const workspacePicker =
  useTemplateRef('workspacePicker')
/** 取消附件操作可返回加号菜单的入口。 */
const workspaceActions = useTemplateRef('workspaceActions')
/** 当前 Agent 的附件和保存草稿操作，供加号与斜杠菜单共用。 */
const actions = computed<ConversationAction[]>(() => [
  attachmentAction((range) =>
    workspacePicker.value?.openSearch(
      '',
      range,
      range ? undefined : () => workspaceActions.value?.focus()
    )
  ),
  {
    id: ConversationActionId.SaveDraft,
    label: '保存草稿',
    disabled: !props.dirty || props.busy,
    select: () => emit('save')
  }
])
/** 文本区域组件，用于快捷操作聚焦。 */ const input = useTemplateRef('message')
/** 本次附件校验失败的提示。 */ const error = ref('')
/** 有内容且当前可以发送。 */
const ready = computed(
  () =>
    !props.busy &&
    !props.running &&
    !workspacePicker.value?.open &&
    (!!text.value.trim() || files.value.length > 0)
)

/** 核对本机选中文件数量和总量，与执行请求有界限制对应。
 * @param selected 浏览器或工作区明确选中的文件。
 * @param replace 重新选择时替换的旧快照。
 * @returns 是否已经写入本草稿。
 */
function add(selected: readonly File[], replace?: File): boolean {
  if (props.running || props.busy || !selected.length) return false
  const values = [...files.value.filter((file) => file !== replace), ...selected]
  const images = values.filter((file) => file.type.startsWith('image/'))
  const textFiles = values.filter((file) => !file.type.startsWith('image/'))
  if (
    images.length > 3 ||
    images.some(
      (file) =>
        !['image/png', 'image/jpeg', 'image/gif'].includes(file.type) ||
        !file.size ||
        file.size > 2 * 1024 * 1024
    )
  ) {
    error.value = '最多附加 3 张 PNG、JPEG 或 GIF 图片，每张至多 2 MiB。'
    return false
  }
  if (
    textFiles.length > 6 ||
    textFiles.some((file) => !file.size) ||
    textFiles.reduce((sum, file) => sum + file.size, 0) > 18_000
  ) {
    error.value = '每次可附加最多 6 个非空文本文件，合计不超过 18 KB。'
    return false
  }
  files.value = values
  error.value = ''
  return true
}

/** 浏览器选择返回后保存授权的文件对象，允许再次选中相同文件。
 * @param event 文件输入事件。
 * @returns 选中文件和焦点处理结束。
 */
async function picked(event: Event): Promise<void> {
  const field = event.currentTarget
  if (!(field instanceof HTMLInputElement)) return
  const accepted = add(Array.from(field.files ?? []))
  field.value = ''
  if (accepted) await workspacePicker.value?.finishBrowse()
  else await workspacePicker.value?.cancelBrowse()
}

/** 保留拖入文件，正文粘贴仍使用原生行为。
 * @param event 浏览器拖入文件事件。
 */
function drop(event: DragEvent): void {
  if (event.dataTransfer?.files.length) add(Array.from(event.dataTransfer.files))
}

/** 粘贴用户明确复制的图片，普通文字仍交给浏览器处理。
 * @param event 文本区域的剪贴板事件。
 */
function paste(event: ClipboardEvent): void {
  const images = Array.from(event.clipboardData?.files ?? []).filter((file) =>
    file.type.startsWith('image/')
  )
  if (!images.length) return
  event.preventDefault()
  add(images)
}

/** 聚焦实际输入元素，供提示快捷操作和继续处理使用。 */
function focus(): void {
  input.value?.focus()
}

defineExpose({ focus })
</script>

<template>
  <form @submit.prevent="ready && emit('send')" @dragover.prevent @drop.prevent="drop">
    <input
      ref="picker"
      type="file"
      multiple
      accept="image/png,image/jpeg,image/gif,text/*,.md,.json,.yaml,.yml,.csv,.ts,.js,.go,.toml,.xml,.log"
      class="sr-only"
      tabindex="-1"
      aria-label="选择图片或文本附件"
      @change="picked"
      @cancel="workspacePicker?.cancelBrowse()"
    />
    <ConversationComposer>
      <WorkspaceFilePicker
        ref="workspacePicker"
        v-model="text"
        :scope="{ owner: WorkspaceFileOwner.Agent, id: permissionTarget.id }"
        :context="workspaceId"
        :files="files"
        :accept="(file, replace) => add([file], replace)"
        :disabled="running || busy || waiting || !active"
        v-slot="{ open, controls: fileControls, activeOption: fileOption }"
        @browse="picker?.click()"
      >
        <CliCommandMenu
          :mcp-menu="mcpMenu"
          v-model="text"
          :connection="permissionTarget"
          :commands="commands"
          :actions="actions"
          :skill-scope="{ workspaceId }"
          :active="active"
          :disabled="running || busy || waiting || open"
          v-slot="{ controls, activeOption }"
        >
          <ConversationTextInput
            ref="message"
            v-model="text"
            maxlength="20000"
            rows="1"
            aria-label="Agent 消息内容"
            aria-autocomplete="list"
            :aria-controls="fileControls ?? controls"
            :aria-activedescendant="fileOption ?? activeOption"
            :readonly="waiting"
            :placeholder="
              waiting
                ? '请先处理上方反馈请求，也可以停止执行。'
                : followUp
                  ? worktree
                    ? '在当前工作区继续…'
                    : '继续处理的补充要求…'
                  : '描述任务，或附加文件…'
            "
            class="min-h-5 px-0 text-[13px] leading-5"
            @send="ready && emit('send')"
            @paste="paste"
          />
        </CliCommandMenu>
      </WorkspaceFilePicker>
      <div v-if="files.length" class="flex flex-wrap gap-2">
        <ConversationFileCard
          v-for="(file, index) in files"
          :key="index"
          :file="file"
          :disabled="running || busy"
          @remove="
            files = files.filter((_, position) => position !== index);
            error = ''
          "
          @reselect="workspacePicker?.openSearch($event)"
        />
      </div>
      <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <InputGroupAddon align="block-end" class="flex-wrap gap-3 p-0">
        <ConversationActionsMenu
          v-if="!running"
          ref="workspaceActions"
          :actions="actions"
          :disabled="busy || waiting"
        />
        <span
          v-if="worktree"
          class="inline-flex items-center gap-1 rounded-[5px] bg-surface px-2 py-1 text-[11px] text-muted-foreground"
          :title="worktree"
          ><WorktreeGlyph name="layers" class="!size-3.5" />当前独立工作区</span
        >
        <ConnectionPermissionMenu
          :conversation-id="permissionTarget.id"
          :active="active"
          :visible="!running"
          :targets="[permissionTarget]"
          :selections="{ [permissionTarget.id]: permission }"
          :label="permissionLabel"
          :disabled="busy"
          @select="(_, value) => (permission = value)"
        />
        <span class="flex-1 text-[11px] text-dim" role="status">{{ notice }}</span>
        <Button
          v-if="running"
          aria-label="停止"
          title="停止执行"
          type="button"
          size="icon"
          variant="destructive"
          :disabled="!canStop || stopping"
          :aria-busy="stopping"
          @click="emit('stop')"
        >
          <Square class="size-4" :stroke-width="1.5" aria-hidden="true" />
        </Button>
        <Button
          v-else
          type="submit"
          size="sm"
          class="rounded-md disabled:bg-hover disabled:text-muted-foreground disabled:opacity-100"
          :disabled="!ready"
          ><ConversationFileIcon name="send" />发送</Button
        >
      </InputGroupAddon>
    </ConversationComposer>
  </form>
</template>
