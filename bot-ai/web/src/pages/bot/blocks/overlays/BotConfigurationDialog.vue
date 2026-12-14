<script setup lang="ts">
/** Bot 私有创建／配置弹窗：打开时复制 initial，取消丢弃本地编辑；save 只提交副本。
 * 头像用 shadcn Popover，字段复用 Input、Textarea、Select；新增与编辑共用 BotFieldHelp 的填写说明。
 * 帮助只接收字段身份，不填充示例；焦点和 Esc 由 Reka 管理，首焦点显式落在名称输入。
 */
import { computed, ref, watch } from 'vue'
import { readAIProfiles, type AIProfile } from '@/services/ai-profiles'
import { listWorkspaces, type Workspace } from '@/services/workbench-settings'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Popover, PopoverTrigger, PopoverContent } from '@/components/ui/popover'
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem
} from '@/components/ui/select'
import { aiProviderLabels, botProviderIcon } from '../../data'
import { AiProvider, BotConfigurationField, type BotConfiguration } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import { avatarOptions, portraitOptions } from '../shared/avatars'
import BotIcon from '../shared/BotIcon.vue'
import BotFieldHelp from './BotFieldHelp.vue'

/** 父级受控开关；关闭不会保存数据。 */
const open = defineModel<boolean>('open', { required: true })
/** 表单输入来源和版本说明，组件不会修改 initial。 */
const props = defineProps<{
  /** main 正在提交，禁止重复保存、输入和关闭。 */ busy?: boolean
  /** 打开时复制的配置。 */ initial: BotConfiguration
  /** true 修改下一版本，false 创建。 */ configure: boolean
  /** 校验失败由父级反馈；空串无错误。 */ error: string
  /** 当前 Bot 版本，用于下一版本说明。 */ version: number
}>()
/** 提交有效的本地配置副本，由父级完成保存和关闭。 */
const emit = defineEmits<{
  /** 当前窗口本地配置，不表示持久化或外部工具已就绪。 */ save: [configuration: BotConfiguration]
}>()
/** 独立编辑副本，不以表单双向绑定修改父级记录。 */
const form = ref<BotConfiguration>({ ...props.initial })
/** 头像浮层状态，关主弹窗时同步收起。 */
const avatarOpen = ref(false)
/** 当前选中的头像说明，未知显示未选择。 */
const avatarLabel = computed(
  () =>
    [...avatarOptions, ...portraitOptions].find((avatar) => avatar.id === form.value.avatar)
      ?.label ?? '未选择'
)
/** 表单必填及字段长度边界，HTML 与提交函数共同校验。 */
const valid = computed(
  () =>
    form.value.name.trim().length > 0 &&
    form.value.name.length <= 40 &&
    form.value.instructions.trim().length > 0 &&
    form.value.instructions.length <= 20000 &&
    form.value.purpose.length <= 500 &&
    form.value.directory.length <= 2000
)
/** 只列出可选的命名连接，保留当前已保存但停用的连接标签。 */
const profiles = ref<AIProfile[]>([])
/** 当前连接依 UUID 选择，旧记录沿用品牌。 */
const selectedConnection = computed(() => form.value.connectionId || form.value.provider)
/** 当前触发器名称，闭合时也能显示异步加载后的命名连接。 */
const selectedConnectionLabel = computed(() =>
  form.value.connectionId
    ? (profiles.value.find((item) => item.id === form.value.connectionId)?.name ?? '原命名连接')
    : aiProviderLabels[form.value.provider]
)
/** 命名连接加载失败时在连接字段显示状态。 */
const connectionError = ref('')
/** 本机已经登记的目录，作为可选快捷填入项。 */
const workspaces = ref<Workspace[]>([])
/** 工作目录读取失败时保留手动输入。 */
const workspaceError = ref('')

watch(open, async (value, _, cleanup) => {
  avatarOpen.value = false
  if (!value) return
  form.value = { ...props.initial }
  profiles.value = []
  connectionError.value = ''
  const load = new AbortController()
  cleanup(() => load.abort())
  workspaces.value = []
  workspaceError.value = ''
  const [settings, folders] = await Promise.allSettled([
    readAIProfiles(load.signal),
    listWorkspaces(load.signal)
  ])
  if (load.signal.aborted) return
  if (settings.status === 'fulfilled') profiles.value = settings.value.profiles
  else connectionError.value = '无法读取命名连接'
  if (folders.status === 'fulfilled') workspaces.value = folders.value
  else workspaceError.value = '无法读取已登记的目录，可直接输入路径'
})

/** 将连接选择映射回品牌和独立身份。
 * @param value 选择器的品牌或连接 UUID。
 */
function chooseConnection(value: unknown): void {
  const named = profiles.value.find((item) => item.id === value && item.enabled)
  if (named) {
    form.value.connectionId = named.id
    form.value.provider = named.provider
    return
  }
  const provider = Object.values(AiProvider).find((option) => option === value)
  if (provider) {
    delete form.value.connectionId
    form.value.provider = provider
  }
}

/** 提交时保留字段值并复制对象，不将无效状态上报为成功。 */
function submit(): void {
  if (valid.value && !props.busy) emit('save', { ...form.value })
}

/** 打开弹窗时聚焦名称，避免新增的帮助按钮成为默认焦点而自动展开说明。
 * @param event Dialog 自动聚焦事件；阻止默认聚焦后选取当前已挂载的名称输入。
 */
function focusName(event: Event): void {
  event.preventDefault()
  document.getElementById('bot-name')?.focus()
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      overlay-class="bot-dialog-overlay"
      @open-auto-focus="focusName"
      :class="['bot-portal bot-configuration-dialog', { 'bot-configuring': configure }]"
      :show-close-button="!busy"
    >
      <form class="bot-configuration-form" :aria-busy="busy" @submit.prevent="submit">
        <fieldset :disabled="busy" class="contents">
          <div class="flex flex-col gap-1 pr-8">
            <DialogTitle class="text-sm font-medium leading-[22px]">{{
              configure ? '配置' + initial.name : '新建 Bot'
            }}</DialogTitle
            ><DialogDescription class="text-xs leading-[18px]">{{
              configure
                ? '当前版本 v' + version + ' · 修改后保存为 v' + (version + 1)
                : '给它一个名字，设定工作方式。悬浮问号查看填写示例。'
            }}</DialogDescription>
          </div>
          <div class="flex items-center gap-3">
            <BotAvatar :kind="form.avatar" :size="40" />
            <div v-if="!configure" class="flex flex-1 flex-col gap-1">
              <span class="text-[13px] font-medium leading-5">Bot 头像</span
              ><span class="text-[12px] leading-5 text-muted-foreground">{{ avatarLabel }}</span>
            </div>
            <Popover v-model:open="avatarOpen">
              <PopoverTrigger as-child
                ><Button
                  type="button"
                  variant="outline"
                  :class="[
                    'h-7 gap-1 rounded-md text-xs',
                    configure ? 'border-transparent bg-transparent' : 'bg-muted'
                  ]"
                  ><BotIcon name="action-image" :size="16" />{{
                    configure ? '更换头像' : '选择头像'
                  }}</Button
                ></PopoverTrigger
              >
              <PopoverContent align="end" :side-offset="12" class="bot-portal bot-avatar-picker">
                <div class="flex justify-between">
                  <h3 class="text-[16px] font-medium leading-[26px]">选择头像</h3>
                  <span class="text-[12px] leading-5 text-muted-foreground"
                    >{{ avatarOptions.length + portraitOptions.length }} 款角色</span
                  >
                </div>
                <div class="bot-avatar-grid">
                  <Button
                    v-for="avatar in avatarOptions"
                    :key="avatar.id"
                    type="button"
                    variant="outline"
                    :aria-label="avatar.label"
                    :aria-pressed="avatar.id === form.avatar"
                    :class="['bot-avatar-choice', { 'bot-selected': avatar.id === form.avatar }]"
                    @click="form.avatar = avatar.id"
                    ><BotAvatar :kind="avatar.id" :size="30"
                  /></Button>
                </div>
                <p class="text-xs text-muted-foreground">手绘角色</p>
                <div class="bot-avatar-grid">
                  <Button
                    v-for="avatar in portraitOptions"
                    :key="avatar.id"
                    type="button"
                    variant="outline"
                    :aria-label="avatar.label"
                    :aria-pressed="avatar.id === form.avatar"
                    :class="['bot-avatar-choice', { 'bot-selected': avatar.id === form.avatar }]"
                    @click="form.avatar = avatar.id"
                    ><BotAvatar :kind="avatar.id" :size="30"
                  /></Button>
                </div>
                <p class="text-[12px] leading-5 text-primary">已选择：{{ avatarLabel }}</p>
              </PopoverContent>
            </Popover>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div class="bot-field">
              <div class="bot-field-label">
                <label for="bot-name">名称</label
                ><span class="text-danger" aria-hidden="true">*</span>
                <BotFieldHelp :field="BotConfigurationField.Name" />
              </div>
              <Input
                id="bot-name"
                v-model="form.name"
                aria-label="Bot 名称"
                required
                :maxlength="40"
                class="bot-form-control"
              />
            </div>
            <div class="bot-field">
              <div class="bot-field-label">
                <label for="bot-purpose">用途</label>
                <BotFieldHelp :field="BotConfigurationField.Purpose" />
              </div>
              <Input
                id="bot-purpose"
                v-model="form.purpose"
                aria-label="Bot 用途"
                :maxlength="500"
                class="bot-form-control"
              />
            </div>
          </div>
          <div class="bot-field">
            <div class="bot-field-label">
              <label for="bot-instructions">指令</label
              ><span class="text-danger" aria-hidden="true">*</span>
              <BotFieldHelp :field="BotConfigurationField.Instructions" />
            </div>
            <Textarea
              id="bot-instructions"
              v-model="form.instructions"
              aria-label="Bot 指令"
              required
              :maxlength="20000"
              class="bot-form-control resize-none"
            />
          </div>
          <div class="bot-field">
            <div class="bot-field-label">
              <label for="bot-provider">共享工具连接</label>
              <BotFieldHelp :field="BotConfigurationField.Connection" />
            </div>
            <Select :model-value="selectedConnection" @update:model-value="chooseConnection"
              ><SelectTrigger id="bot-provider" aria-label="共享工具连接" class="bot-form-control"
                ><BotIcon :name="botProviderIcon(form.provider)" :size="16" /><SelectValue
                  class="flex-1 text-left"
                  >{{ selectedConnectionLabel }}</SelectValue
                ><template #icon><BotIcon name="chevron" :size="16" /></template></SelectTrigger
              ><SelectContent class="bot-portal"
                ><SelectItem
                  v-for="(label, provider) in aiProviderLabels"
                  :key="provider"
                  :value="provider"
                  >{{ label }}</SelectItem
                >
                <SelectItem
                  v-for="item in profiles"
                  :key="item.id"
                  :value="item.id"
                  :disabled="!item.enabled"
                  >{{ item.name }}</SelectItem
                >
                <SelectItem
                  v-if="
                    form.connectionId && !profiles.some((item) => item.id === form.connectionId)
                  "
                  :value="form.connectionId"
                  disabled
                  >原命名连接</SelectItem
                ></SelectContent
              ></Select
            >
            <p v-if="connectionError" role="status" class="text-xs text-muted-foreground">
              {{ connectionError }}
            </p>
          </div>
          <div class="bot-field">
            <div class="bot-field-label">
              <label for="bot-directory">默认工作目录（可选）</label>
              <BotFieldHelp :field="BotConfigurationField.Directory" />
            </div>
            <div class="relative">
              <Input
                id="bot-directory"
                v-model="form.directory"
                aria-label="默认工作目录"
                :maxlength="2000"
                placeholder="选择工作目录或输入路径"
                class="bot-form-control pr-8"
              />
              <DropdownMenu>
                <DropdownMenuTrigger as-child>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    class="absolute inset-y-0 right-1 h-7 w-7"
                    aria-label="选择已登记的工作目录"
                  >
                    <BotIcon name="chevron" :size="16" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" class="bot-menu w-72 max-w-[calc(100vw-32px)]">
                  <DropdownMenuItem
                    v-for="workspace in workspaces"
                    :key="workspace.id"
                    :title="workspace.root"
                    class="bot-menu-item"
                    @select="form.directory = workspace.root"
                  >
                    <span class="truncate">{{ workspace.name }}</span>
                  </DropdownMenuItem>
                  <p v-if="!workspaces.length" class="p-2 text-xs text-muted-foreground">
                    {{ workspaceError || '可在设置登记目录，也可直接输入路径。' }}
                  </p>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>
          <div v-if="configure" class="rounded-xl bg-accent p-3 text-xs leading-5">
            <p class="font-medium text-primary">新配置用于之后发起的任务</p>
            <p class="text-muted-foreground">已运行的任务保留原配置版本。</p>
          </div>
          <p v-if="!configure" class="text-[12px] leading-5 text-muted-foreground">
            创建后，你可以随时修改头像和配置。
          </p>
          <p v-if="error" role="alert" class="text-[12px] leading-5 text-danger">{{ error }}</p>
          <div class="mt-auto flex justify-end gap-2">
            <Button
              type="button"
              :variant="configure ? 'ghost' : 'outline'"
              :class="['bot-action', configure ? 'text-muted-foreground' : 'bg-muted']"
              @click="open = false"
              ><BotIcon name="action-cancel" :size="16" />取消</Button
            ><Button type="submit" class="bot-action" :disabled="!valid || busy"
              ><BotIcon :name="configure ? 'action-save' : 'action-bot'" :size="16" />{{
                configure ? '保存新版本' : '创建 Bot'
              }}</Button
            >
          </div>
        </fieldset>
      </form>
    </DialogContent>
  </Dialog>
</template>

<style>
.bot-configuration-dialog {
  width: min(560px, calc(100vw - 24px));
  max-width: none;
  height: min(502px, calc(100dvh - 32px));
  padding: 16px;
  border-radius: 12px;
  overflow-y: auto;
  display: flex;
}
.bot-configuration-dialog.bot-configuring {
  height: min(620px, calc(100dvh - 32px));
}
.bot-configuration-dialog [data-slot='dialog-close'] {
  top: 18px;
  right: 16px;
  width: 20px;
  height: 20px;
}
.bot-configuration-form {
  width: 100%;
  min-height: 100%;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.bot-configuration-form .bot-field {
  gap: 4px;
  font-size: 12px;
  font-weight: 400;
  line-height: 18px;
}
.bot-configuration-form .bot-form-control,
.bot-configuration-form .bot-action {
  height: 28px;
}
#bot-directory {
  padding-inline-end: 32px;
}
.bot-configuration-form textarea.bot-form-control {
  height: 80px;
  min-height: 80px;
}
.bot-avatar-picker {
  width: 328px;
  max-width: calc(100vw - 32px);
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border-radius: 8px;
}
.bot-avatar-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 4px;
}
.bot-avatar-choice {
  width: 100%;
  height: var(--control-height-xl);
  padding: 0;
  border-radius: 12px;
  background: var(--muted);
}
.bot-avatar-choice.bot-selected {
  border: 2px solid var(--primary);
  background: var(--accent);
}
</style>
