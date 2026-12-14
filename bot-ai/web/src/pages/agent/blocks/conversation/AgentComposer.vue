<script setup lang="ts">
/** Agent 私有对话输入区。组合官方 Prompt Input 的通用控件。
 * 正文和附件由父级控制，发出发送、保存和停止事件，并通过 focus() 支持恢复正文焦点。
 */
import { computed, ref, useTemplateRef } from 'vue'
import { FileText, Paperclip, Save, Square, X } from '@lucide/vue'
import AgentIcon from '../shared/AgentIcon.vue'
import type { PermissionChoice, PermissionTarget } from '@/services/ai-permissions'
import ConnectionPermissionMenu from '@/components/business/conversation/ConnectionPermissionMenu.vue'
import CliCommandMenu from '@/components/business/conversation/CliCommandMenu.vue'
import type { NativeCommand } from '@/services/native-conversation'
import WorktreeGlyph from '@/components/business/workspace/WorktreeGlyph.vue'
import { Button } from '@/components/ui/button'
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentMedia,
  AttachmentTitle
} from '@/components/ui/attachment'
import { InputGroup, InputGroupAddon } from '@/components/ui/input-group'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'

/** 当前会话可用能力与执行状态。 */
const props = defineProps<{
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
/** 文本区域组件，用于快捷操作聚焦。 */ const input = useTemplateRef('message')
/** 本次附件校验失败的提示。 */ const error = ref('')
/** 有内容且当前可以发送。 */
const ready = computed(
  () => !props.busy && !props.running && (!!text.value.trim() || files.value.length > 0)
)

/** 核对本机选中文件数量和总量，与执行请求有界限制对应。
 * @param selected 浏览器明确选中或拖入的文件。
 */
function add(selected: readonly File[]): void {
  if (props.running) return
  const values = [...files.value, ...selected]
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
    return
  }
  if (
    textFiles.length > 6 ||
    textFiles.some((file) => !file.size) ||
    textFiles.reduce((sum, file) => sum + file.size, 0) > 18_000
  ) {
    error.value = '每次可附加最多 6 个非空文本文件，合计不超过 18 KB。'
    return
  }
  files.value = values
  error.value = ''
}

/** 浏览器选择返回后保存授权的文件对象，允许再次选中相同文件。
 * @param event 文件输入事件。
 */
function picked(event: Event): void {
  const field = event.currentTarget
  if (!(field instanceof HTMLInputElement)) return
  add(Array.from(field.files ?? []))
  field.value = ''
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
    />
    <InputGroup
      class="agent-composer gap-2 rounded-xl border-border bg-muted p-2 shadow-none dark:bg-muted"
    >
      <CliCommandMenu
        v-model="text"
        :connection="permissionTarget"
        :commands="commands"
        :skill-scope="{ workspaceId }"
        :active="active"
        :disabled="running || busy || waiting"
        v-slot="{ controls, activeOption }"
      >
        <ConversationTextInput
          ref="message"
          v-model="text"
          maxlength="20000"
          rows="1"
          aria-label="Agent 消息内容"
          aria-autocomplete="list"
          :aria-controls="controls"
          :aria-activedescendant="activeOption"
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
          class="min-h-5 px-0 text-xs leading-5"
          @send="ready && emit('send')"
          @paste="paste"
        />
      </CliCommandMenu>
      <div v-if="files.length" class="flex flex-wrap gap-1">
        <Attachment
          v-for="(file, index) in files"
          :key="index"
          size="xs"
          class="min-w-0 max-w-56 flex-nowrap bg-surface"
        >
          <AttachmentMedia class="size-4 bg-transparent">
            <FileText class="size-3" aria-hidden="true" />
          </AttachmentMedia>
          <AttachmentContent>
            <AttachmentTitle>{{ file.name }}</AttachmentTitle>
          </AttachmentContent>
          <AttachmentActions>
            <AttachmentAction
              :disabled="running"
              :aria-label="'移除 ' + file.name"
              @click="
                files = files.filter((_, position) => position !== index);
                error = ''
              "
            >
              <X />
            </AttachmentAction>
          </AttachmentActions>
        </Attachment>
      </div>
      <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <InputGroupAddon align="block-end" class="flex-wrap gap-3 p-0">
        <DropdownMenu v-if="!running">
          <DropdownMenuTrigger as-child>
            <Button
              type="button"
              variant="secondary"
              size="icon"
              class="rounded-full bg-[var(--color-input-action-bg)]"
              aria-label="输入功能"
              ><AgentIcon name="composerAdd"
            /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" side="top">
            <DropdownMenuItem @select="picker?.click()"
              ><Paperclip />附加图片或文本文件</DropdownMenuItem
            >
            <DropdownMenuItem :disabled="!dirty || busy" @select="emit('save')"
              ><Save />保存草稿</DropdownMenuItem
            >
          </DropdownMenuContent>
        </DropdownMenu>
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
          type="button"
          variant="destructive"
          :disabled="!canStop || stopping"
          @click="emit('stop')"
        >
          <Square class="size-4" :stroke-width="1.5" />{{ stopping ? '正在停止…' : '停止执行' }}
        </Button>
        <Button v-else type="submit" :disabled="!ready"><AgentIcon name="arrow" />发送</Button>
      </InputGroupAddon>
    </InputGroup>
  </form>
</template>

<style scoped>
.agent-composer {
  align-items: stretch;
}
</style>
