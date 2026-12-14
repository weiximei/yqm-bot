<script setup lang="ts">
/** Bot 对话区的私有非模态设置侧栏。已读取的配置复制为表单，关闭或重置只影响本地副本。 */
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'
import { X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Switch } from '@/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import {
  BotFileAccess,
  BotReplyStyle,
  createConversationDefaults,
  type ConversationSettings,
  type ConversationSettingsView
} from '@/services/conversation-settings'
import { BotKind, type BotEntry } from '../../types'
import BotIcon from '../shared/BotIcon.vue'

/** 空目录在选择器内使用固定占位值，保存时转回空串。 */
const defaultDirectory = '__bot_default__'
/** 会话及服务读写状态由对话区控制。 */
const props = defineProps<{
  /** 当前选中的 Bot 或群聊。 */ bot: BotEntry
  /** 首次打开时读取的设置，加载或读取失败时为空。 */ view?: ConversationSettingsView
  /** 查询尚未完成。 */ loading: boolean
  /** 保存尚未完成。 */ saving: boolean
  /** 当前会话正在读写消息，保存暂缓。 */ blocked: boolean
  /** 可展示的读写错误，空串表示没有错误。 */ error: string
}>()
/** 侧栏动作通过对话区执行。 */
const emit = defineEmits<{
  /** 取消编辑并关闭。 */ close: []
  /** 重试读取当前会话。 */ retry: []
  /** 保存当前表单。 */ save: [settings: ConversationSettings]
  /** 打开当前助手的配置。 */ configure: []
  /** 打开公共 AI 设置。 */ connection: []
}>()
/** 加载或重试读到设置后，复制新的初值以编辑。 */
const form = ref({ ...(props.view?.settings ?? createConversationDefaults()) })
/** 面板打开后将焦点放到关闭操作，便于用 Esc 或 Tab。 */
const header = useTemplateRef('header')
/** 当前表单的目录选项，默认值转换和无效值处理由 Go 最终校验。 */
const directorySelection = computed({
  /** 读取目录或选择器占位。
   * @returns 路径或默认占位值。
   */
  get: () => form.value.directory || defaultDirectory,
  /** 写入目录配置副本。
   * @param value 选择器提供的路径或占位值。
   */
  set: (value: string) => {
    form.value.directory = value === defaultDirectory ? '' : value
  }
})
/** 已保存目录从配置移除后，继续显示原值以便用户换选。 */
const orphanedDirectory = computed(() => {
  const selected = props.view?.settings.directory
  return selected && !props.view?.workspaces.some((item) => item.path === selected) ? selected : ''
})

/** 保存仅由 Go 完成，等待响应时保持当前表单。 */
function submit(): void {
  if (props.view && !props.saving && !props.blocked) emit('save', { ...form.value })
}

watch(
  () => props.view,
  (view) => {
    if (view) form.value = { ...view.settings }
  }
)
onMounted(() => header.value?.querySelector('button')?.focus())
</script>

<template>
  <aside
    id="bot-conversation-settings"
    class="bot-conversation-settings"
    aria-label="对话设置"
    :aria-busy="loading || saving"
    @keydown.esc.stop="!saving && emit('close')"
  >
    <header ref="header" class="flex h-[88px] shrink-0 items-center gap-4 px-3 py-2">
      <div class="flex min-w-0 flex-1 flex-col gap-1">
        <h2 class="text-[14px] font-medium leading-[22px]">对话设置</h2>
        <p class="text-[11px] leading-4 text-muted-foreground">{{ bot.name }} · 当前对话</p>
      </div>
      <Button
        variant="ghost"
        class="size-7 rounded-md p-0"
        aria-label="关闭对话设置"
        :disabled="saving"
        @click="emit('close')"
        ><X class="size-4"
      /></Button>
    </header>

    <p v-if="loading" class="px-6 text-sm text-muted-foreground" role="status">正在读取对话设置…</p>
    <div v-else-if="!view" class="flex flex-col items-start gap-3 px-6">
      <p class="text-sm text-danger" role="alert">{{ error }}</p>
      <Button type="button" size="sm" variant="outline" @click="emit('retry')">重试</Button>
    </div>
    <form v-else class="flex min-h-0 flex-1 flex-col" @submit.prevent="submit">
      <fieldset :disabled="saving" class="min-h-0 min-w-0 flex-1 overflow-y-auto p-6">
        <div class="flex flex-col gap-4">
          <div class="flex flex-col gap-1 rounded-lg bg-accent p-3 text-[12px] leading-5">
            <p class="text-primary">仅当前对话生效</p>
            <p class="text-muted-foreground">保存在此对话中，新建对话使用 Bot 默认设置。</p>
          </div>
          <label class="bot-field">
            本次补充指令
            <Textarea
              v-model="form.instructions"
              aria-label="本次补充指令"
              :maxlength="20000"
              placeholder="请优先引用已提供的资料，回答保持简洁，标出待核实项。"
              class="bot-form-control resize-none"
            />
          </label>
          <div class="bot-field">
            <label for="bot-reply-style">回复风格</label>
            <Select v-model="form.style" :disabled="saving">
              <SelectTrigger id="bot-reply-style" aria-label="回复风格" class="bot-form-control">
                <SelectValue />
              </SelectTrigger>
              <SelectContent class="bot-portal">
                <SelectItem :value="BotReplyStyle.Concise">简洁清晰</SelectItem>
                <SelectItem :value="BotReplyStyle.Detailed">详细解释</SelectItem>
                <SelectItem :value="BotReplyStyle.Structured">结构化呈现</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="flex items-center justify-between gap-4">
            <label for="bot-context" class="flex flex-col gap-1 text-[14px] leading-6">
              携带对话上下文
              <span class="text-[12px] leading-5 text-muted-foreground"
                >关闭后不自动发送近期历史，主动引用仍随本次消息发送。</span
              >
            </label>
            <Switch
              id="bot-context"
              v-model="form.context"
              aria-label="携带对话上下文"
              :disabled="saving"
            />
          </div>
          <div v-if="bot.kind !== BotKind.Group" class="bot-field">
            <label for="bot-session-directory">本次工作目录</label>
            <Select v-model="directorySelection" :disabled="saving || !view.localWorkspace">
              <SelectTrigger
                id="bot-session-directory"
                aria-label="本次工作目录"
                class="bot-form-control"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent class="bot-portal">
                <SelectItem :value="defaultDirectory">跟随 Bot 默认</SelectItem>
                <SelectItem v-if="orphanedDirectory" :value="orphanedDirectory">{{
                  orphanedDirectory
                }}</SelectItem>
                <SelectItem
                  v-for="workspace in view.workspaces"
                  :key="workspace.path"
                  :value="workspace.path"
                  >{{ workspace.name }}</SelectItem
                >
              </SelectContent>
            </Select>
            <p v-if="!view.localWorkspace" class="text-xs text-muted-foreground">
              当前连接不使用本机工作目录。
            </p>
          </div>
          <p v-else class="text-xs text-muted-foreground">群成员各自使用配置中的工作目录。</p>
          <div v-if="view.restrictedTools" class="bot-field">
            <label for="bot-file-access">文件访问</label>
            <Select v-model="form.fileAccess" :disabled="saving">
              <SelectTrigger id="bot-file-access" aria-label="文件访问" class="bot-form-control">
                <SelectValue />
              </SelectTrigger>
              <SelectContent class="bot-portal">
                <SelectItem :value="BotFileAccess.Native">原生工具</SelectItem>
                <SelectItem :value="BotFileAccess.ReadOnly">受限文本</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <p
            v-if="view.localWorkspace || bot.kind === BotKind.Group"
            class="text-[12px] leading-5 text-muted-foreground"
          >
            工具需要审批时，会在当前对话提示。
            <template v-if="bot.kind === BotKind.Group"
              >受限文本仅应用于支持此模式的成员。</template
            >
          </p>
          <p class="text-[12px] leading-5 text-muted-foreground">
            {{
              blocked ? '当前会话正在处理消息，稍后可保存设置。' : '保存后用于当前对话之后的消息。'
            }}
          </p>
        </div>
      </fieldset>
      <p v-if="error" class="px-6 text-xs text-danger" role="alert">{{ error }}</p>
      <footer class="flex h-[72px] shrink-0 items-center justify-end gap-3 px-6 py-4">
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button
              type="button"
              variant="ghost"
              class="mr-auto px-2"
              aria-label="更多对话操作"
              :disabled="saving"
              >更多</Button
            >
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" class="bot-menu w-56">
            <DropdownMenuItem
              v-if="bot.kind === BotKind.Assistant"
              class="bot-menu-item"
              @select="emit('configure')"
              >配置助手</DropdownMenuItem
            >
            <DropdownMenuItem class="bot-menu-item" @select="emit('connection')">
              检查 AI 连接
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Button
          type="button"
          variant="outline"
          class="gap-1 bg-muted"
          :disabled="saving"
          @click="form = createConversationDefaults()"
          ><BotIcon name="action-reset" :size="16" />重置</Button
        >
        <Button type="submit" class="gap-1" :disabled="saving || blocked">
          <BotIcon name="action-save" :size="16" />{{ saving ? '正在保存…' : '保存设置' }}
        </Button>
      </footer>
    </form>
  </aside>
</template>

<style scoped>
.bot-conversation-settings {
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
  width: min(400px, 100%);
  min-height: 0;
  background: var(--surface);
}
.bot-conversation-settings textarea.bot-form-control {
  field-sizing: content;
  height: auto;
  min-height: var(--control-height);
  max-height: 96px;
}
@media (max-width: 900px) {
  .bot-conversation-settings {
    position: absolute;
    inset: 0 0 0 auto;
    z-index: 10;
    border-inline-start: 1px solid var(--border);
  }
}
</style>
