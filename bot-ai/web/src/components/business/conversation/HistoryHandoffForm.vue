<script setup lang="ts">
/** Bot 与 Agent 共用的历史交接表单。只复制可见历史，成功时返回已保存草稿，不发消息。
 * @example
 * <HistoryHandoffForm :detail="preview" @ready="openAgent" @cancel="showHistory" /> */
import { computed, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import {
  createAgentSession,
  readAgentConnections,
  readAgentArtifact,
  type AgentConnection,
  type AgentSession
} from '@/services/agent'
import {
  agentArtifactPaths,
  agentAttachmentUrl,
  encodeAttachment,
  readAttachmentFile,
  type AgentAttachment
} from '@/services/agent-attachments'
import type { HistoryPreview } from '@/services/conversation-history'
import { listWorkspaces, type Workspace } from '@/services/workbench-settings'
import { aiProviderLabels } from '@/pages/bot/data'
import { BotHistoryRole } from '@/pages/bot/types'
import handoffIcon from '@/assets/navigation/history-handoff.svg'

/** 权限范围继承预览的公开消息和归属。 */
const props = defineProps<{
  /** 进入编辑前已从 Go 读取的历史预览。 */ detail: HistoryPreview
  /** 源 Agent UUID，Bot 历史省略。 */ agentSource?: string
  /** 源 Agent 会话已登记了本机项目。 */ sourceProject?: boolean
  /** 交接建议的登记项目，空值使用临时目录。 */ workspaceId?: string
}>()
/** 取消恢复预览，成功返回已确认保存的 Agent 会话。 */
const emit = defineEmits<{
  /** 放弃本次交接编辑。 */ cancel: []
  /** Go 已成功创建会话及草稿。 */ ready: [session: AgentSession]
}>()
/** 离开当前交接表单时结束过期读取。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 会话草稿接口的 UTF-16 上限。 */
const maxDraft = 20_000
/** 项目选择器中的临时目录值，对外转为空串。 */
const temporary = '__temporary__'
/** 缺失历史显示名时使用固定的角色文案。 */
const roles: Record<BotHistoryRole, string> = {
  [BotHistoryRole.User]: '用户',
  [BotHistoryRole.Assistant]: '助手',
  [BotHistoryRole.Tool]: '工具'
}
/** 用户选择的历史范围，保存前仍可逐字编辑。 */
enum HandoffScope {
  /** 项目摘要和当前页最后十条公开消息。 */ Recent = 'recent',
  /** 本次预览已加载的公开消息。 */ Available = 'available'
}
/** 当前准备交接的公开消息范围。 */
const scope = ref(HandoffScope.Recent)
/** 根据用户选择填入真实公开消息，最后一段优先保留。
 * @param value 本次确认的内容范围。
 * @returns 受限且无控制字符的草稿。
 */
function buildDraft(value: HandoffScope): string {
  const messages =
    value === HandoffScope.Recent ? props.detail.messages.slice(-10) : props.detail.messages
  const transcript = messages
    .map((message) => (message.speaker || roles[message.role]) + '：\n' + message.body)
    .join('\n\n')
  const title = '接续「' + props.detail.entry.title + '」的工作。'
  const summary =
    value === HandoffScope.Recent && props.detail.entry.summary
      ? '\n\n近况：' + props.detail.entry.summary
      : ''
  return (title + summary + '\n\n' + transcript.slice(-18_000).replace(/^[\uDC00-\uDFFF]/, ''))
    .replaceAll('\u0000', '')
    .slice(0, maxDraft)
}
/** 用户审阅并修改交接任务，保存前保留本地编辑。 */
const draft = ref(buildDraft(scope.value))
/** 用户选择待传递内容范围时以对应的公开消息重新生成草稿。
 * @param value 当前选择器值。
 */
function chooseScope(value: string): void {
  if (value !== HandoffScope.Recent && value !== HandoffScope.Available) return
  scope.value = value
  draft.value = buildDraft(value)
}
/** 当前 Go 支持建立标签的连接和可选项目。 */
const connections = shallowRef<AgentConnection[]>([])
/** 已登记项目，受各连接自身能力约束。 */
const workspaces = shallowRef<Workspace[]>([])
/** 已选连接的命名 UUID 或固定品牌。 */
const connectionKey = ref('')
/** 选择的项目，默认临时目录。 */
const workspace = ref(props.workspaceId || temporary)
/** 读取选项或写入草稿时禁止重复提交。 */
const busy = ref(false)
/** 交接失败时保留原草稿并说明原因。 */
const error = ref('')
/** 重试相同未确认请求时沿用同一个会话 ID。 */
let previous:
  | { id: string; connection: string; workspace: string; draft: string; files: string }
  | undefined

/** 连接的选择值只取 Go 已知的品牌或命名身份。
 * @param item 当前可用的连接。
 * @returns 稳定的选择键值。
 */
function key(item: AgentConnection): string {
  return item.id || item.provider
}

/** 结果中引用的原始项目文件列表，经 Go 再次确认归属。 */
const projectFiles = computed(() => {
  if (!props.agentSource || !props.sourceProject) return []
  const messages =
    scope.value === HandoffScope.Recent ? props.detail.messages.slice(-10) : props.detail.messages
  return [
    ...new Set(
      messages.flatMap((message) =>
        message.role === BotHistoryRole.Assistant ? agentArtifactPaths(message.body) : []
      )
    )
  ]
})
/** 用户明确同意转交的项目结果。 */
const pickedPaths = ref<string[]>([])

/** 用户在当前预览明确选中的原件 ID。 */
const picked = ref<string[]>([])
/** 按交接范围提供当前可取得的原文件。 */
const availableFiles = computed(() => {
  const messages =
    scope.value === HandoffScope.Recent ? props.detail.messages.slice(-10) : props.detail.messages
  return [
    ...new Map(
      messages.flatMap((message) => message.attachments ?? []).map((file) => [file.id, file])
    ).values()
  ]
})
/** 按当前来源读取文件原件，再将指定快照带入交接草稿。
 * @param file 已选择的附件目录项。
 * @returns 已编码原文件。
 * @throws 原件读取或校验失败。
 */
async function handoffUpload(file: AgentAttachment) {
  const url = props.agentSource
    ? agentAttachmentUrl(props.agentSource, file.id)
    : '/api/v1/bots/' +
      encodeURIComponent(props.detail.entry.botId) +
      '/images/' +
      encodeURIComponent(file.id)
  return encodeAttachment(await readAttachmentFile(url, file, life.signal), life.signal)
}

/** 当前已确认可选的连接，未选择时为空。 */
const selected = computed(() => connections.value.find((item) => key(item) === connectionKey.value))
/** 与 Agent 工作台一致的实际临时或登记项目选择。 */
const projectOptions = computed(() => [
  { label: '临时对话', value: temporary },
  ...workspaces.value.map((item) => ({ label: item.name, value: item.id }))
])

/** 读取真实连接和已登记项目，加载期间保留用户输入。 */
async function load(): Promise<void> {
  busy.value = true
  error.value = ''
  const [available, projects] = await Promise.allSettled([
    readAgentConnections(life.signal),
    listWorkspaces(life.signal)
  ])
  if (life.signal.aborted) return
  if (available.status === 'fulfilled') {
    connections.value = available.value.filter((item) => item.available)
    const initial =
      connections.value.find((item) => item.provider !== props.detail.entry.provider) ??
      connections.value[0]
    connectionKey.value = initial ? key(initial) : ''
  } else error.value = '无法读取 Agent 连接'
  if (projects.status === 'fulfilled') workspaces.value = projects.value
  else if (!error.value) error.value = '无法读取工作空间，可用临时目录准备交接'
  busy.value = false
}

onMounted(load)

/** 创建真实 Agent 会话及草稿，失败保留所有可编辑内容。
 * @returns 服务确认保存后发出新会话。
 */
async function prepare(): Promise<void> {
  const connection = selected.value
  const text = draft.value.trim()
  if (!connection || !text || busy.value) return
  const directory =
    connection.localWorkspace && workspace.value !== temporary ? workspace.value : ''
  const connectionId = key(connection)
  const selectedFiles = availableFiles.value.filter((item) => picked.value.includes(item.id))
  const source = props.agentSource
  const paths = projectFiles.value.filter((path) => pickedPaths.value.includes(path))
  const files = JSON.stringify([selectedFiles.map((item) => item.id), paths])
  if (
    !previous ||
    previous.connection !== connectionId ||
    previous.workspace !== directory ||
    previous.draft !== text ||
    previous.files !== files
  )
    previous = {
      id: crypto.randomUUID(),
      connection: connectionId,
      workspace: directory,
      draft: text,
      files
    }
  busy.value = true
  error.value = ''
  try {
    if (
      selectedFiles.length + paths.length > 9 ||
      selectedFiles.filter((item) => item.mediaType.startsWith('image/')).length > 3
    )
      throw new Error('交接最多 9 个文件，其中最多 3 张图片。')
    const uploads = await Promise.all([
      ...selectedFiles.map(handoffUpload),
      ...paths.map(async (path) => {
        if (!source) throw new Error('无法确认源项目')
        const artifact = await readAgentArtifact(source, path, life.signal)
        if (artifact.bytes > 18_000) throw new Error('项目文件超过交接文本附件上限：' + path)
        return encodeAttachment(
          new File([artifact.text], path.split('/').at(-1) || '项目文件', { type: 'text/plain' }),
          life.signal
        )
      })
    ])
    const session = await createAgentSession(
      previous.id,
      directory,
      connection.provider,
      connection.id,
      life.signal,
      text,
      uploads
    )
    if (!life.signal.aborted) emit('ready', session)
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '未能保存交接草稿'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}
</script>

<template>
  <form class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto pb-2" @submit.prevent="prepare">
    <fieldset :disabled="busy" class="contents">
      <div class="grid gap-1 rounded-lg bg-muted p-3 text-xs">
        <span class="text-muted-foreground"
          >{{ detail.entry.botName }} · {{ aiProviderLabels[detail.entry.provider] }}</span
        >
        <strong class="font-medium break-words">{{ detail.entry.title }}</strong>
        <span class="text-[11px] text-dim">本页 {{ detail.messages.length }} 条消息</span>
      </div>
      <label class="bot-field">
        交接给
        <SettingsSelect
          v-model="connectionKey"
          label="目标 Agent"
          class="w-full"
          :disabled="busy"
          :options="
            connections.map((item) => ({
              value: key(item),
              label: item.name || aiProviderLabels[item.provider]
            }))
          "
        />
      </label>
      <label v-if="selected?.localWorkspace" class="bot-field">
        工作空间
        <SettingsSelect
          v-model="workspace"
          label="交接工作空间"
          class="w-full"
          :disabled="busy"
          :options="projectOptions"
        />
      </label>
      <label class="bot-field">
        传递内容
        <SettingsSelect
          :model-value="scope"
          label="传递内容"
          class="w-full"
          :options="[
            { value: HandoffScope.Recent, label: '交接摘要 + 本页最后 10 条消息' },
            { value: HandoffScope.Available, label: '预览中可读的全部消息' }
          ]"
          @update:model-value="chooseScope"
        />
      </label>
      <label class="bot-field min-h-40 flex-1 flex-nowrap">
        交接草稿
        <Textarea
          v-model="draft"
          class="max-h-[48dvh] min-h-32 flex-1 resize-none text-sm leading-6 [field-sizing:fixed]"
          :maxlength="maxDraft"
          aria-label="交接草稿"
        />
      </label>
      <fieldset v-if="availableFiles.length" class="grid gap-1 rounded-lg bg-muted p-2 text-xs">
        <legend class="px-1 text-muted-foreground">随交接复制原文件</legend>
        <label
          v-for="file in availableFiles"
          :key="file.id"
          class="flex items-center gap-2 break-all"
        >
          <input v-model="picked" type="checkbox" :value="file.id" />{{ file.name }}
        </label>
      </fieldset>
      <fieldset v-if="projectFiles.length" class="grid gap-1 rounded-lg bg-muted p-2 text-xs">
        <legend class="px-1 text-muted-foreground">随交接复制项目文件</legend>
        <label v-for="file in projectFiles" :key="file" class="flex items-center gap-2 break-all">
          <input v-model="pickedPaths" type="checkbox" :value="file" />{{ file }}
        </label>
      </fieldset>
      <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <p v-if="!busy && !connections.length" class="text-xs text-muted-foreground">
        请先在 AI 设置中启用 Agent 连接。
      </p>
      <footer class="mt-auto flex flex-wrap justify-end gap-2">
        <Button v-if="!connections.length && error" variant="ghost" type="button" @click="load"
          >重试</Button
        >
        <Button variant="outline" type="button" @click="emit('cancel')">返回预览</Button>
        <Button type="submit" :disabled="busy || !selected || !draft.trim()">
          <span
            class="size-4 shrink-0 bg-current [mask-size:contain] [mask-repeat:no-repeat]"
            aria-hidden="true"
            :style="{ maskImage: 'url(' + JSON.stringify(handoffIcon) + ')' }"
          />准备交接
        </Button>
      </footer>
    </fieldset>
  </form>
</template>
