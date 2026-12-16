<script setup lang="ts">
/** AI 设置私有命名连接编辑区。独立连接管理和目录的自定义入口共用同一工作台草稿；
 * 操作绑定所选的已保存连接，离开编辑区取消目录读取和授权等待。
 */
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onScopeDispose,
  ref,
  useId,
  useTemplateRef,
  watch
} from 'vue'
import FeedbackModelEditor from './FeedbackModelEditor.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import { AiProvider } from '@/pages/bot/types'
import { aiProviderLabels } from '@/pages/bot/data'
import AiProfileGateway from './AiProfileGateway.vue'
import AiProgramField from './AiProgramField.vue'
import AiToolAuth from './AiToolAuth.vue'
import { gatewayFields, profileGateways } from './profile-gateway'
import { buildEffortChoices, effortSelectValue, selectedEffort } from './effort-select'
import { readAIProfileCatalog, readAIProfileTemplate, type AIProfile } from '@/services/ai-profiles'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import { SettingsConnection } from '@/services/conversation-settings'
import {
  AIDiagnostic,
  AIModelSource,
  Effort,
  isConnectionProvider,
  type AICatalog
} from '@/services/workbench-settings'
import type { NamedAIProfilesState } from '../../composables/useNamedAIProfiles'

/** 列表和目录共同使用的编辑状态。 */
const props = defineProps<{
  /** 由设置页持有的草稿及操作。 */ editor: NamedAIProfilesState
  /** 为 true 时只显示当前连接表单，用于独立管理页。 */ inline?: boolean
  /** 目录返回的所有 Agent，作为新增连接模板。 */ directoryEntries?: AgentDirectoryEntry[]
}>()

/** 本区块回传已保存或收起动作，由父级处理目录导航。 */
const emit = defineEmits<{ /** 取消编辑后返回 AI 总览。 */ close: [] }>()

/** 原生终端按需加载 xterm。 */
const AiNativeTerminal = defineAsyncComponent(() => import('./AiNativeTerminal.vue'))
/** 当前目录编辑区是否展开，草稿由宿主持有。 */
const editorOpen = ref(props.inline === true)
/** 区块标题在快捷新增后负责接收键盘焦点。 */
const editorHeading = useTemplateRef<HTMLHeadingElement>('editorHeading')
/** 最新新增且需要直接展开网关的草稿身份。 */
const gatewayDraftId = ref('')
/** 构造目录草稿期间阻止重复请求。 */
const templateLoading = ref(false)
/** 发现路径或解析模板失败后的提示。 */
const templateError = ref('')
/** 离开编辑器时取消正在读取的 Go 模板。 */
let templateRequest: AbortController | undefined
/** 诊断阶段对应的公开状态文本。 */
const diagnosticLabels: Record<AIDiagnostic, string> = {
  [AIDiagnostic.Pending]: '待检查',
  [AIDiagnostic.Unavailable]: '连接不可用',
  [AIDiagnostic.Missing]: '未安装',
  [AIDiagnostic.Configured]: '已配置',
  [AIDiagnostic.Authenticated]: '已登录',
  [AIDiagnostic.SignedOut]: '未登录',
  [AIDiagnostic.Failed]: '检查失败'
}
/** 本次打开的编辑状态引用。 */
const {
  draft,
  saved: savedSettings,
  diagnostics,
  checking,
  selected,
  selectedId,
  busy,
  error,
  notice
} = props.editor
/** 新建连接的初始模板。 */
const newProvider = ref<string>(AiProvider.Codex)
/** 现有默认选项使用保留值，持久化时转换为空字符串。 */
const auto = '__brand_default__'
/** 默认模型在选择器中使用保留值，保存在 Go 仍为空字符串。 */
const inherit = '__model_default__'
/** 命名连接固定使用 CLI，选择控件仅用于显示当前值。 */
const connectionModes = [{ value: SettingsConnection.ACP, label: 'CLI' }] as const
/** 完整目录及目录外的品牌和自定义模板，每个工具只出现一次。 */
const providers = computed(() => {
  const entries = props.directoryEntries ?? []
  const catalog = entries.map(({ id, name }) => ({ value: id, label: name }))
  const manual = Object.entries(aiProviderLabels)
    .filter(([provider]) => !entries.some(({ id }) => id === provider))
    .map(([value, label]) => ({ value, label }))
  return [...catalog, ...manual]
})
/** 尚未持久化的连接可沿用已有的 CLI 初始档位预设。 */
const unsavedEfforts = [
  { value: Effort.None, label: '无' },
  { value: Effort.Minimal, label: '最小' },
  { value: Effort.Low, label: '低' },
  { value: Effort.Medium, label: '中' },
  { value: Effort.High, label: '高' },
  { value: Effort.XHigh, label: '超高' },
  { value: Effort.Max, label: '最大' },
  { value: Effort.Ultra, label: '极高' }
]
/** 只有已启用的连接能作为默认选择。 */
const defaults = computed(() => [
  { value: auto, label: '沿用品牌默认' },
  ...(draft.value?.profiles ?? [])
    .filter((item) => item.enabled)
    .map((item) => ({
      value: item.id,
      label: item.name
    }))
])

/** 当前已保存连接，诊断和认证只使用这份配置。 */
const persisted = computed(() =>
  savedSettings.value?.profiles.find((item) => item.id === selected.value?.id)
)
/** 当前连接名称的行内校验消息。 */
const nameProblem = computed(() => props.editor.nameProblems.value.get(selectedId.value))
/** 输入框与其错误消息共用的唯一关联 ID。 */
const nameErrorId = useId()
/** 当前工具支持时，专用网关字段使用对应配置策略。 */
const gateway = computed(() => selected.value && profileGateways[selected.value.provider])
/** 当前品牌的专用网关字段由网关区维护。 */
const dedicatedFields = computed(() => gatewayFields(gateway.value))
/** 保留原数组索引，移除其他变量时也不会动到网关字段。 */
const otherEnvironment = computed(() =>
  (selected.value?.environment ?? [])
    .map((variable, index) => ({ variable, index }))
    .filter(({ variable }) => !dedicatedFields.value.has(variable.name))
)
/** 其他变量误填网关键时显示引导。 */
const environmentHint = ref('')
/** 使用不同程序、方式或环境时先完成保存，再允许检查及登录。 */
const launchDirty = computed(() => {
  const current = selected.value
  const saved = persisted.value
  return (
    !current ||
    !saved ||
    current.command !== saved.command ||
    current.mode !== saved.mode ||
    JSON.stringify(current.args) !== JSON.stringify(saved.args) ||
    JSON.stringify(current.environment) !== JSON.stringify(saved.environment)
  )
})
/** 已保存的 Codex 或 Claude CLI 可在当前连接下管理原生账号。 */
const canManageAuth = computed(
  () =>
    persisted.value?.mode === SettingsConnection.ACP &&
    (persisted.value.provider === AiProvider.Codex ||
      persisted.value.provider === AiProvider.Claude)
)
/** 只有 Go 确认的目录连接能打开专用授权终端。 */
const catalogLoginHint = computed(() =>
  launchDirty.value
    ? undefined
    : props.directoryEntries?.find((entry) => entry.profileId === persisted.value?.id)?.loginHint
)
/** 用户展开当前连接的认证控制。 */
const showAuth = ref(false)
/** Go 查询的连接级模型和等级。 */
const catalog = ref<AICatalog>()
/** 能力查询失败的可见反馈。 */
const catalogError = ref('')
/** 正在加载能力，保存时允许继续手填模型。 */
const catalogBusy = ref(false)
/** 刷新按钮触发重新探测。 */
const catalogRevision = ref(0)
/** 已从实际目录选择的模型，手填未知 ID 时先读默认能力。 */
const catalogModel = computed(() => {
  const model = selected.value?.preferences.model ?? ''
  return catalog.value?.models.some((item) => item.value === model) ? model : ''
})
/** 展示已保存配置的模型来源。 */
const catalogSource = computed(() => {
  switch (catalog.value?.source) {
    case AIModelSource.Tool:
      return '由当前工具返回'
    case AIModelSource.Configuration:
      return '来自此连接的模型配置'
    case AIModelSource.Aliases:
      return 'Claude 官方别名'
    default:
      return ''
  }
})
/** 模型下拉保留已有自定义选项。 */
const modelOptions = computed(() => {
  const current = selected.value?.preferences.model
  const options = [{ value: inherit, label: '工具默认' }, ...(catalog.value?.models ?? [])]
  if (current && !options.some((option) => option.value === current))
    options.push({ value: current, label: current })
  return options
})
/** 从工具的确认列表选取等级；需要时保留当前保存项。 */
const effortOptions = computed(() =>
  buildEffortChoices(
    persisted.value ? (catalog.value?.efforts ?? []) : unsavedEfforts,
    selected.value?.preferences.effort
  )
)

watch(selectedId, () => {
  catalog.value = undefined
  showAuth.value = false
  environmentHint.value = ''
})
watch(
  [editorOpen, persisted, launchDirty, catalogModel, catalogRevision],
  async ([open, saved, changed, model], _, onCleanup) => {
    if (!open || saved?.mode !== SettingsConnection.ACP || changed) {
      catalog.value = undefined
      catalogError.value = ''
      catalogBusy.value = false
      return
    }
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    catalogBusy.value = true
    catalogError.value = ''
    try {
      const options = await readAIProfileCatalog(saved.id, model, controller.signal)
      if (!controller.signal.aborted) catalog.value = options
    } catch (failure) {
      if (!controller.signal.aborted)
        catalogError.value = failure instanceof Error ? failure.message : '无法读取该连接的模型目录'
    } finally {
      if (!controller.signal.aborted) catalogBusy.value = false
    }
  },
  { immediate: true }
)

/** 显示目录的命名连接编辑器，并把焦点移到区块标题。
 * @returns 等待编辑区完成渲染和焦点定位。
 */
async function openEditor(): Promise<void> {
  editorOpen.value = true
  props.editor.edit()
  await nextTick()
  editorHeading.value?.focus()
}

defineExpose({ openEditor })
onScopeDispose(() => templateRequest?.abort())

/** 重读连接的诊断，登录结束时仅刷新当前连接。
 * @returns 最新公开状态已读取。
 */
async function checkSelected(): Promise<void> {
  if (!persisted.value || launchDirty.value) return
  await props.editor.check(persisted.value.id)
}

/** 保存当前编辑内容。请求 Go 校验，必要时弹出信任确认。 */
function save(): void {
  void props.editor.save()
}

/** 显式取消这次草稿并收起编辑器。 */
function close(): void {
  templateRequest?.abort()
  templateLoading.value = false
  templateError.value = ''
  props.editor.discard()
  editorOpen.value = false
  emit('close')
}

/** 修改当前模型的草稿值。
 * @param value Go 返回的模型 ID 或工具默认。
 */
function chooseModel(value: string): void {
  if (selected.value) selected.value.preferences.model = value === inherit ? '' : value
}

/** 记录新增连接的已知目录模板或自定义品牌。
 * @param value 选择器的选项值。
 */
function chooseBrand(value: string): void {
  if (providers.value.some((option) => option.value === value)) newProvider.value = value
}

/** 将 Go 目录模板或手工品牌转成可编辑的连接草稿。
 * @returns 模板读取与草稿更新均已结束，请求失败时展示错误。
 */
async function add(): Promise<void> {
  if (!draft.value || !props.editor.canAdd.value || templateLoading.value) return
  const choice = newProvider.value
  const entry = props.directoryEntries?.find(({ id }) => id === choice)
  const controller = new AbortController()
  templateRequest = controller
  templateError.value = ''
  templateLoading.value = true
  try {
    const template = entry
      ? await readAIProfileTemplate(entry.id, controller.signal)
      : isConnectionProvider(choice) && manualTemplate(choice)
    if (!template || !draft.value || controller.signal.aborted || !props.editor.canAdd.value) return
    const id = crypto.randomUUID()
    draft.value.profiles.push({ ...template, id, name: props.editor.suggestName(template.name) })
    selectedId.value = id
    gatewayDraftId.value = id
    notice.value = ''
  } catch (failure) {
    if (!controller.signal.aborted)
      templateError.value = failure instanceof Error ? failure.message : '无法读取连接模板'
  } finally {
    if (templateRequest === controller) {
      templateRequest = undefined
      templateLoading.value = false
    }
  }
}

/** 目录外工具使用空的启动配置，由用户设置本机入口或沿用品牌默认。
 * @param provider 用户选择的品牌。
 * @returns 可创建命名连接的初始设置。
 */
function manualTemplate(provider: AiProvider): AIProfile {
  return {
    id: '',
    provider,
    name: provider === AiProvider.Claude ? 'Claude' : aiProviderLabels[provider],
    mode: SettingsConnection.ACP,
    enabled: true,
    command: '',
    args: [],
    environment: [],
    preferences: { model: '', effort: Effort.Default }
  }
}

/** 将旧连接转为 CLI 草稿，保留连接身份和凭据，清除原先作为 SDK 宿主的 Python 路径。 */
function convertToCLI(): void {
  const profile = selected.value
  if (!profile || profile.mode === SettingsConnection.ACP) return
  if (profile.provider === AiProvider.Google) profile.command = ''
  profile.mode = SettingsConnection.ACP
  profile.enabled = true
}

/** 保存明确选择的思考等级。
 * @param value 等级选项。
 */
function chooseEffort(value: string): void {
  const effort = selectedEffort(value, effortOptions.value)
  if (selected.value && effort !== undefined) selected.value.preferences.effort = effort
}

/** 将多行输入拆为原样 argv，每行对应一个参数。
 * @param value 文本框当前内容，纯空行在提交时忽略。
 */
function setArgs(value: string | number): void {
  if (selected.value) selected.value.args = String(value).split('\n')
}

/** 引导使用网关专用区，避免同一变量同时出现在两个编辑区。
 * @param index 环境变量在完整草稿中的位置。
 * @param input 当前输入内容。
 */
function renameEnvironment(index: number, input: string | number): void {
  const variable = selected.value?.environment[index]
  if (!variable) return
  const name = String(input).trim()
  const isGatewayField = dedicatedFields.value.has(name)
  // 保留输入行，用户可直接在现有文本上修正变量名。
  environmentHint.value = isGatewayField ? '此字段请在「第三方网关」里编辑。' : ''
  variable.name = isGatewayField ? '' : name
}
</script>

<template>
  <section
    class="grid min-w-0 gap-4"
    :class="{ 'settings-card p-4': !inline }"
    aria-label="命名 AI 连接"
  >
    <div v-if="!inline" class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 ref="editorHeading" tabindex="-1">命名 AI 连接</h3>
        <p class="settings-caption">同一品牌可添加多个独立连接，供 Bot 和 Agent 选择。</p>
        <p v-if="savedSettings?.defaultId" class="settings-caption">
          默认：{{
            savedSettings.profiles.find((item) => item.id === savedSettings?.defaultId)?.name
          }}
        </p>
      </div>
      <Button v-if="!editorOpen" variant="outline" :disabled="busy" @click="openEditor"
        >管理命名连接</Button
      >
    </div>
    <fieldset
      v-if="editorOpen && draft"
      :disabled="busy || templateLoading"
      class="grid min-w-0 gap-4"
    >
      <div v-if="!inline" class="flex flex-wrap items-center gap-2">
        <SettingsSelect
          label="新增连接品牌"
          :model-value="newProvider"
          :options="providers"
          :disabled="busy || templateLoading"
          @update:model-value="chooseBrand"
        />
        <Button variant="outline" :disabled="!editor.canAdd.value || templateLoading" @click="add">
          {{ templateLoading ? '读取配置…' : '添加 AI 连接' }}
        </Button>
      </div>
      <div v-if="!inline && draft.profiles.length" class="grid gap-2">
        <SettingsSelect
          label="命名连接默认项"
          :model-value="draft.defaultId || auto"
          :options="defaults"
          :disabled="busy"
          @update:model-value="draft.defaultId = $event === auto ? '' : $event"
        />
        <div class="flex flex-wrap gap-2" aria-label="已添加的命名连接">
          <Button
            v-for="item in draft.profiles"
            :key="item.id"
            :aria-pressed="selectedId === item.id"
            :variant="selectedId === item.id ? 'default' : 'outline'"
            @click="selectedId = item.id"
            >{{ item.name || '未命名连接' }}</Button
          >
        </div>
      </div>
      <div
        v-if="selected && selected.mode !== SettingsConnection.ACP"
        class="settings-card grid min-w-0 gap-2 p-4"
      >
        <p>{{ aiProviderLabels[selected.provider] }} · 旧接入方式</p>
        <p class="settings-caption">
          此连接已停用，原有记录仍可查看。改用 CLI 后保存即可重新启用。
        </p>
        <div class="flex flex-wrap gap-2">
          <Button variant="outline" @click="convertToCLI">改用 CLI</Button>
          <Button variant="outline" @click="editor.requestRemove(selected)">移除此连接</Button>
        </div>
      </div>
      <div v-else-if="selected" class="grid min-w-0 gap-4">
        <div class="settings-card grid gap-3 p-4">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="grid gap-1">
              <h3>{{ selected.name || aiProviderLabels[selected.provider] }}</h3>
              <p
                v-if="persisted?.mode === SettingsConnection.ACP"
                class="settings-caption"
                role="status"
              >
                {{ aiProviderLabels[selected.provider] }} · CLI ·
                {{ diagnosticLabels[diagnostics[selected.id]?.status ?? AIDiagnostic.Pending] }}
                <template v-if="diagnostics[selected.id]?.version">
                  · 版本 {{ diagnostics[selected.id]?.version }}
                </template>
                <template v-if="diagnostics[selected.id]?.checkedAt">
                  · 检查时间 {{ new Date(diagnostics[selected.id]!.checkedAt).toLocaleString() }}
                </template>
              </p>
            </div>
            <div v-if="persisted?.mode === SettingsConnection.ACP" class="flex flex-wrap gap-2">
              <Button
                variant="outline"
                :disabled="launchDirty || checking.includes(selected.id)"
                @click="checkSelected"
              >
                {{ checking.includes(selected.id) ? '检查中…' : '检查此连接' }}
              </Button>
              <Button
                v-if="canManageAuth"
                variant="outline"
                :disabled="launchDirty"
                :aria-expanded="showAuth"
                @click="showAuth = !showAuth"
              >
                管理登录
              </Button>
            </div>
          </div>
          <AiToolAuth
            v-if="persisted && canManageAuth && showAuth && !launchDirty"
            :key="persisted.id"
            :provider="persisted.provider"
            :profile-id="persisted.id"
            @check="checkSelected"
          />
          <AiNativeTerminal
            v-if="persisted && catalogLoginHint"
            :key="persisted.id"
            :connection-id="persisted.id"
            :name="persisted.name"
            :login-hint="catalogLoginHint"
          />
          <div class="profile-identity">
            <label class="grid gap-1 settings-caption">
              连接名称
              <Input
                v-model="selected.name"
                maxlength="60"
                :aria-invalid="!!nameProblem"
                :aria-describedby="nameProblem ? nameErrorId : undefined"
              />
            </label>
            <div class="grid gap-1 settings-caption">
              <span>品牌</span>
              <p class="profile-brand">{{ aiProviderLabels[selected.provider] }}</p>
            </div>
            <div class="grid gap-1 settings-caption">
              <span>接入方式</span>
              <SettingsSelect
                label="命名连接接入方式"
                :model-value="SettingsConnection.ACP"
                :options="connectionModes"
                class="w-full"
                disabled
              />
            </div>
          </div>
          <p v-if="nameProblem" :id="nameErrorId" class="settings-caption text-danger" role="alert">
            {{ nameProblem }}
          </p>
          <div class="flex items-center gap-2 text-sm">
            <Switch
              v-model="selected.enabled"
              aria-label="启用此连接"
              :disabled="selected.id === draft.defaultId"
            />
            <span>启用此连接</span>
          </div>
        </div>
        <AiProfileGateway
          v-if="gateway"
          :key="selected.id"
          v-model="selected.environment"
          :gateway="gateway"
          :start-expanded="selected.id === gatewayDraftId"
        />
        <div class="settings-card grid gap-3 p-4">
          <h3>模型与启动环境</h3>
          <div v-if="persisted" class="grid gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span>模型</span>
              <SettingsSelect
                class="min-w-0 flex-1"
                label="连接模型"
                :model-value="selected.preferences.model || inherit"
                :options="modelOptions"
                :disabled="catalogBusy || launchDirty"
                @update:model-value="chooseModel"
              />
              <Button
                variant="ghost"
                :disabled="catalogBusy || launchDirty"
                @click="catalogRevision++"
                >刷新模型目录</Button
              >
            </div>
            <p v-if="launchDirty" class="settings-caption">
              保存启动设置后可检查连接和读取模型目录。
            </p>
            <p v-else-if="catalogBusy" class="settings-caption" role="status">正在读取模型目录…</p>
            <p v-else-if="catalogError" class="settings-caption text-danger" role="alert">
              {{ catalogError }}
            </p>
            <p v-else-if="catalogSource" class="settings-caption">{{ catalogSource }}</p>
          </div>
          <label class="grid gap-1 text-sm"
            >自定义模型 ID
            <Input
              v-model.trim="selected.preferences.model"
              maxlength="160"
              placeholder="工具默认"
            />
          </label>
          <div class="flex flex-wrap items-center gap-2">
            <span>思考等级</span>
            <SettingsSelect
              label="命名连接思考等级"
              :model-value="effortSelectValue(selected.preferences.effort)"
              :options="effortOptions"
              :disabled="busy"
              @update:model-value="chooseEffort"
            />
          </div>
          <FeedbackModelEditor
            v-if="persisted?.enabled"
            :target="{ connectionId: persisted.id }"
            :version="savedSettings?.revision ?? 0"
            :catalog="catalog"
            :disabled="busy || launchDirty"
          />
          <AiProgramField
            :key="selected.id"
            v-model="selected.command"
            :provider="selected.provider"
          />
          <label v-if="selected.provider === AiProvider.External" class="grid gap-1 text-sm"
            >启动参数（每行一项）
            <Textarea :model-value="selected.args.join('\n')" @update:model-value="setArgs" />
          </label>
          <component :is="gateway ? 'details' : 'section'" class="min-w-0">
            <summary v-if="gateway" class="cursor-pointer py-1 text-sm">其他环境变量</summary>
            <h4 v-else class="pb-2 text-sm">连接环境变量</h4>
            <div class="grid gap-2">
              <p class="settings-caption">填写工具所需的变量名和值。每条连接单独生效。</p>
              <div
                v-for="{ variable, index } in otherEnvironment"
                :key="index"
                class="flex flex-wrap items-center gap-2"
              >
                <Input
                  :model-value="variable.name"
                  aria-label="环境变量名"
                  class="min-w-32 flex-1"
                  :disabled="variable.stored"
                  @update:model-value="renameEnvironment(index, $event)"
                />
                <Input
                  v-model="variable.value"
                  aria-label="环境变量值"
                  type="password"
                  autocomplete="new-password"
                  class="min-w-32 flex-1"
                  :placeholder="variable.stored ? '已保存，留空沿用' : '输入变量值'"
                />
                <Button
                  variant="outline"
                  @click="
                    selected.environment.splice(index, 1);
                    environmentHint = ''
                  "
                  >移除变量</Button
                >
              </div>
              <p v-if="environmentHint" class="settings-caption text-danger" role="alert">
                {{ environmentHint }}
              </p>
              <div>
                <Button
                  variant="outline"
                  :disabled="selected.environment.length >= 32"
                  @click="selected.environment.push({ name: '', stored: false })"
                >
                  添加环境变量
                </Button>
              </div>
            </div>
          </component>
          <AiNativeTerminal
            v-if="
              savedSettings?.profiles.some(
                (item) =>
                  item.id === selected?.id &&
                  item.enabled &&
                  item.mode === SettingsConnection.ACP &&
                  item.provider !== AiProvider.External
              )
            "
            :key="selected.id"
            :connection-id="selected.id"
            :name="selected.name"
          />
        </div>
        <div>
          <Button
            variant="outline"
            :disabled="selected.id === draft.defaultId"
            @click="editor.requestRemove(selected)"
            >移除此连接</Button
          >
          <p v-if="selected.id === draft.defaultId" class="settings-caption">
            移除或停用前请切换默认连接。
          </p>
          <p v-else class="settings-caption">
            移除后历史会保留，使用该连接的会话将无法发送新消息。
          </p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          v-if="editor.dirty.value"
          :disabled="editor.hasNameProblems.value || !!environmentHint"
          @click="save"
          >保存命名连接</Button
        >
        <Button variant="outline" @click="editor.requestReload">重新读取</Button>
        <Button variant="ghost" @click="close">取消编辑</Button>
      </div>
      <p
        v-if="editor.hasNameProblems.value && !nameProblem"
        class="settings-caption text-danger"
        role="alert"
      >
        请检查其他连接的名称后再保存。
      </p>
    </fieldset>
    <p v-if="error" role="alert" class="settings-caption text-danger">{{ error }}</p>
    <p v-if="templateError" role="alert" class="settings-caption text-danger">
      {{ templateError }}
    </p>
    <p v-if="notice" role="status" class="settings-caption">{{ notice }}</p>
  </section>
</template>

<style scoped>
.profile-identity {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.profile-brand {
  display: grid;
  align-items: center;
  min-height: 28px;
  padding-inline: 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  color: var(--foreground);
}
@media (max-width: 650px) {
  .profile-identity {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
