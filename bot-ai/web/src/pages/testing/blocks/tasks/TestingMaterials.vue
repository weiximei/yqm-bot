<script setup lang="ts">
/** 任务私有资料区。浏览已关联工作空间或从浏览器选择文件，导入或重试成功后通知页面更新。 */
import { ref, useTemplateRef, watch } from 'vue'
import { FileImage, FileText, FolderOpen } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { aiProviderLabels } from '@/pages/bot/data'
import {
  aiConnectionKey,
  AiExecutionAccess,
  readAIRuntimeChoices,
  type AIConnectionChoice
} from '@/services/ai-runtime'
import { testing } from '@/services/testing'
import {
  TestMaterialKind,
  TestMaterialState,
  type TestMaterial,
  type TestMaterialDirectorySelection,
  type TestMaterialUpload
} from '@/services/testing-types'
import MaterialDirectoryBrowser from './MaterialDirectoryBrowser.vue'

/** 已登记任务及其资料索引。 */
const props = defineProps<{
  /** 文件归属任务。 */ taskId: string
  /** 测试项目关联的公共工作空间，空值仅显示浏览器上传。 */ workspaceId?: string
  /** 按导入顺序展示的资料。 */ materials: TestMaterial[]
}>()
/** 通知页面重新加载任务。 */
const emit = defineEmits<{ /** 登记或重试后更新工作台。 */ refresh: [] }>()
/** 支持的原型和文本格式。 */
const accepted = '.md,.markdown,.png,.jpg,.jpeg,.gif'
/** 文件分析状态的可读文案。 */
const stateLabel: Record<TestMaterialState, string> = {
  [TestMaterialState.Pending]: '待分析',
  [TestMaterialState.Ready]: '已分析',
  [TestMaterialState.Failed]: '处理失败'
}
/** 导入或重试浮层。 */
const open = ref(false)
/** 选中文件，每次打开清空。 */
const files = ref<File[]>([])
/** 是否在导入表单内浏览关联工作空间。 */
const browsingWorkspace = ref(false)
/** 已确认的关联子目录，和浏览器文件互斥。 */
const workspaceDirectory = ref<TestMaterialDirectorySelection>()
/** 系统目录选择器，按钮触发。 */
const directoryPicker = useTemplateRef<HTMLInputElement>('directoryPicker')
/** 系统多文件选择器，按钮触发。 */
const filesPicker = useTemplateRef<HTMLInputElement>('filesPicker')
/** 正在重试的既有资料，新导入时为空。 */
const retry = ref<TestMaterial>()
/** Go 返回的可用于后台分析的连接。 */
const choices = ref<AIConnectionChoice[]>([])
/** 空值表示使用默认模型。 */
const connection = ref('')
/** 请求或选择错误，在相应操作区显示。 */
const error = ref('')
/** 模型目录读取提示，默认连接仍可操作。 */
const choicesError = ref('')
/** 表单正在读取本地文件或等待 Go 确认登记。 */
const busy = ref(false)
/** 仅当前弹窗及任务可使用的取消控制。 */
let controller: AbortController | undefined
watch(
  [open, () => props.taskId, () => props.workspaceId],
  ([visible, id, workspace], previous, cleanup) => {
    controller = undefined
    busy.value = false
    if (previous && (id !== previous[1] || workspace !== previous[2])) {
      open.value = false
      return
    }
    if (!visible) return
    const request = new AbortController()
    controller = request
    cleanup(() => request.abort())
    files.value = []
    browsingWorkspace.value = false
    workspaceDirectory.value = undefined
    choices.value = []
    connection.value = retry.value?.connection ?? ''
    error.value = ''
    choicesError.value = ''
    return readAIRuntimeChoices(request.signal, AiExecutionAccess.Restricted)
      .then((value) => {
        if (!request.signal.aborted) choices.value = value
      })
      .catch(() => {
        if (!request.signal.aborted)
          choicesError.value = '未能加载 AI 连接，仍可使用工作台默认连接。'
      })
  }
)

/** 打开导入浮层，或对一份已保存内容重新选择模型。
 * @param material 可重试的文件，空表示导入。
 */
function show(material?: TestMaterial): void {
  retry.value = material
  open.value = true
}

/** 选择工作空间子目录，清除先前的浏览器文件选择。
 * @param selection 当前任务中已确认的公共登记修订与路径。
 */
function selectWorkspaceDirectory(selection: TestMaterialDirectorySelection): void {
  workspaceDirectory.value = selection
  files.value = []
  error.value = ''
  browsingWorkspace.value = false
}

/** 从选择器收集受支持的文件，并在浏览器端限制上传量。
 * @param event 原生文件选择器事件。
 */
function selectFiles(event: Event): void {
  const input = event.currentTarget
  if (!(input instanceof HTMLInputElement)) return
  const extensions = accepted.split(',')
  const selected = Array.from(input.files ?? []).filter((file) =>
    extensions.some((extension) => file.name.toLowerCase().endsWith(extension))
  )
  input.value = ''
  files.value = []
  if (!selected.length) {
    error.value = '未找到 Markdown 或受支持的原型图片。'
    return
  }
  if (
    selected.length > 32 ||
    selected.reduce((sum, file) => sum + file.size, 0) > 10 * 1024 * 1024
  ) {
    error.value = '每批最多 32 份资料，合计最多 10 MiB。'
    return
  }
  error.value = ''
  files.value = selected
  workspaceDirectory.value = undefined
  browsingWorkspace.value = false
}

/** 读取单个文件，失败时保留文件名用于诊断。
 * @param file 浏览器明确授权读取的用户文件。
 * @param signal 关窗或切换任务时终止读取。
 * @returns 带目录相对位置的文件内容或读取失败标记。
 */
function readFile(file: File, signal: AbortSignal): Promise<TestMaterialUpload> {
  const name = file.webkitRelativePath || file.name
  return new Promise((resolve) => {
    const reader = new FileReader()
    /** 清理取消订阅，读取失败时交由 Go 保存诊断。 */
    function settle(): void {
      signal.removeEventListener('abort', cancel)
      const data = typeof reader.result === 'string' ? (reader.result.split(',', 2)[1] ?? '') : ''
      resolve({ name, data, unreadable: !data })
    }
    /** 当当前任务不再接收结果时取消原生读取。 */
    function cancel(): void {
      reader.abort()
    }
    reader.onloadend = settle
    signal.addEventListener('abort', cancel, { once: true })
    if (signal.aborted) settle()
    else {
      try {
        reader.readAsDataURL(file)
      } catch {
        settle()
      }
    }
  })
}

/** 提交已确认的目录，或串行读取浏览器文件；失败时保留选择。
 * @returns 提交受理时通知上层刷新，失败时留在表单显示原因。
 */
async function submit(): Promise<void> {
  const signal = controller?.signal
  if (!signal || busy.value) return
  const taskId = props.taskId
  busy.value = true
  error.value = ''
  try {
    if (retry.value) {
      await testing.retryMaterial(taskId, retry.value.id, connection.value, signal)
    } else if (workspaceDirectory.value) {
      await testing.importMaterialDirectory(
        taskId,
        workspaceDirectory.value,
        connection.value,
        signal
      )
    } else {
      const uploads: TestMaterialUpload[] = []
      for (const file of files.value) {
        uploads.push(await readFile(file, signal))
        if (signal.aborted) return
      }
      await testing.importMaterials(taskId, uploads, connection.value, signal)
    }
    if (signal.aborted) return
    emit('refresh')
    open.value = false
  } catch (cause) {
    if (!signal.aborted) error.value = cause instanceof Error ? cause.message : '资料登记失败。'
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
</script>

<template>
  <article class="testing-panel">
    <div class="testing-panel-heading">
      <h3>需求资料</h3>
      <Button size="sm" variant="outline" @click="show()"><FolderOpen />导入需求目录</Button>
    </div>
    <p v-if="!materials.length" class="testing-empty">
      导入需求文档和原型图，与本任务的澄清和验收规则一起查看。
    </p>
    <div v-for="item in materials" :key="item.id" class="testing-panel-row">
      <div class="min-w-0">
        <div class="testing-actions break-all text-sm">
          <component
            :is="item.kind === TestMaterialKind.Markdown ? FileText : FileImage"
            class="size-4"
            aria-hidden="true"
          />
          {{ item.name }}
        </div>
        <p v-if="item.error" class="mt-1 text-xs text-danger">{{ item.error }}</p>
      </div>
      <div class="testing-actions shrink-0">
        <span class="testing-muted">{{ stateLabel[item.state] }}</span>
        <Button v-if="item.digest" as-child size="xs" variant="ghost">
          <a :href="testing.materialURL(taskId, item.id)" target="_blank" rel="noopener"
            >查看原件</a
          >
        </Button>
        <Button
          v-if="item.digest && item.state === TestMaterialState.Failed"
          size="xs"
          variant="outline"
          @click="show(item)"
          >重试分析</Button
        >
      </div>
    </div>
    <Dialog v-model:open="open">
      <DialogContent class="max-h-[88dvh] max-w-[520px] overflow-y-auto">
        <DialogTitle>{{ retry ? '重试分析资料' : '导入需求目录与原型图' }}</DialogTitle>
        <DialogDescription>{{
          retry ? retry.name : '选择需求目录或文件。模型会分析资料，推断和冲突会列为待确认项。'
        }}</DialogDescription>
        <form class="testing-dialog-body" @submit.prevent="submit">
          <template v-if="!retry">
            <div class="testing-actions">
              <Button
                v-if="workspaceId"
                type="button"
                size="sm"
                variant="outline"
                :disabled="busy || browsingWorkspace"
                @click="browsingWorkspace = true"
              >
                <FolderOpen />从关联工作空间选择
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                :disabled="busy"
                @click="directoryPicker?.click()"
              >
                <FolderOpen />选择需求目录
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                :disabled="busy"
                @click="filesPicker?.click()"
              >
                <FileImage />选择需求文档或原型图
              </Button>
              <input
                ref="directoryPicker"
                class="hidden"
                aria-label="需求目录"
                type="file"
                webkitdirectory
                multiple
                @change="selectFiles"
              />
              <input
                ref="filesPicker"
                class="hidden"
                aria-label="需求文档或原型图"
                type="file"
                :accept="accepted"
                multiple
                @change="selectFiles"
              />
            </div>
            <MaterialDirectoryBrowser
              v-if="workspaceId && browsingWorkspace"
              :task-id="taskId"
              :workspace-id="workspaceId"
              @selected="selectWorkspaceDirectory"
              @cancel="browsingWorkspace = false"
            />
            <p v-if="workspaceDirectory" class="testing-muted break-all">
              已选子目录：{{ workspaceDirectory.path }}
            </p>
            <p v-else-if="!browsingWorkspace" class="testing-muted">
              支持 Markdown、PNG、JPEG、GIF。已选 {{ files.length }} 份资料。
            </p>
            <ul v-if="files.length" class="max-h-28 list-disc overflow-y-auto pl-5 text-sm">
              <li v-for="(file, index) in files" :key="index" class="break-all">
                {{ file.webkitRelativePath || file.name }}
              </li>
            </ul>
          </template>
          <label class="testing-field">
            AI 连接
            <select v-model="connection" class="testing-select" :disabled="busy">
              <option value="">工作台默认连接</option>
              <option
                v-if="connection && !choices.some((item) => aiConnectionKey(item) === connection)"
                :value="connection"
              >
                已保存的连接（当前不可用）
              </option>
              <option
                v-for="item in choices"
                :key="aiConnectionKey(item)"
                :value="aiConnectionKey(item)"
              >
                {{ item.name || aiProviderLabels[item.provider] }}
              </option>
            </select>
          </label>
          <p v-if="choicesError" class="testing-muted">{{ choicesError }}</p>
          <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
          <footer class="testing-dialog-actions">
            <Button size="sm" variant="outline" @click="open = false">取消</Button>
            <Button
              size="sm"
              type="submit"
              :disabled="
                busy || browsingWorkspace || (!retry && !files.length && !workspaceDirectory)
              "
              >{{ busy ? '正在提交…' : retry ? '重试分析' : '导入资料' }}</Button
            >
          </footer>
        </form>
      </DialogContent>
    </Dialog>
  </article>
</template>
