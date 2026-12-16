<script setup lang="ts">
/** 设置页私有 Skill 入口。管理本机列表、文件详情和浮层，隐藏时保留创建任务并释放过期的视图读取。 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import {
  deleteSkill,
  editSkill,
  readSkill,
  readSkillFile,
  readSkills,
  skillMainFile,
  type SkillDetail,
  type SkillSummary
} from '@/services/skills'
import SkillAuthorDialog from './SkillAuthorDialog.vue'
import SkillDialogFrame from './SkillDialogFrame.vue'
import SkillActivity from './SkillActivity.vue'
import SkillDiscovery from './SkillDiscovery.vue'
import { centerRead, indexSchema } from '@/services/skill-center'
import { ChatResourceOrigin } from '@/services/cli-skills'
import SkillGovernance from './SkillGovernance.vue'
import SkillFiles from './SkillFiles.vue'
import SkillIcon from './SkillIcon.vue'
import SkillImportDialog from './SkillImportDialog.vue'
import SkillList from './SkillList.vue'
import { SkillStage, useSkillAuthor } from './useSkillAuthor'
import './skills.css'

/** 已打开的编辑操作，唯一值防止同时弹两个模态。 */
enum Operation {
  /** 更新主文件。 */ Edit = 'edit',
  /** 确认删除整个目录。 */ Delete = 'delete'
}

/** 设置外壳控制可见性和来源连接。 */
const props = defineProps<{
  /** 我的 Skills 是否为当前可视分类。 */ active: boolean
  /** Agent 工作台最近选定的连接键，未选为空。 */ preferredAgent: string
}>()
/** Go 已确认文件库列表。 */ const skills = shallowRef<SkillSummary[]>([])
/** 首次读回前避免显示空态。 */ const loaded = ref(false)
/** 是否有读取中的列表请求。 */ const loading = ref(false)
/** 列表及详情的读取错误。 */ const error = ref('')
/** 记录最近已确认的编辑、导入或删除反馈。 */ const notice = ref('')
/** 当前详情 ID，空时显示清单。 */ const activeId = ref('')
/** Go 确认的当前详情，可先展示从列表取得的标题。 */ const detail = shallowRef<SkillDetail>()
/** 经版本中心核验的只读包，按独立身份展示。 */
const systems = shallowRef<ReturnType<typeof indexSchema.parse>>([])
/** 当前打开的文件路径，初始为 SKILL.md。 */ const file = ref(skillMainFile)
/** 已取得的 UTF-8 文件正文，二进制或未读取为 undefined。 */ const text = ref<string>()
/** 文件读取失败时提供局部重试。 */ const fileError = ref('')
/** 是否有文件正在读取。 */ const fileLoading = ref(false)
/** 创建窗口可隐藏，任务继续。 */ const authorOpen = ref(false)
/** 导入窗口是否打开。 */ const importOpen = ref(false)
/** 当前编辑或删除浮层。 */ const operation = ref<Operation>()
/** 用户编辑原文件时使用的独立草稿。 */ const editText = ref('')
/** 阶段失败反馈，关闭操作时清除。 */ const actionError = ref('')
/** 删除前展示受影响的绑定和已受理调用。 */
const impact = ref('')
/** 受控编辑、删除请求的运行状态。 */ const writing = ref(false)
/** 只有激活分类才显示浮层，切换后可从列表找回创建任务。 */
const visibleAuthor = computed({
  get: () => props.active && authorOpen.value,
  set: (value) => {
    authorOpen.value = value
  }
})
/** 只在激活分类时显示导入窗口。 */
const visibleImport = computed({
  get: () => props.active && importOpen.value,
  set: (value) => {
    importOpen.value = value
  }
})
/** 当前激活的修改弹窗。 */
const visibleOperation = computed({
  get: () => props.active && !!operation.value,
  set: (value) => {
    if (!value) operation.value = undefined
  }
})
/** 当前详情标题，详情请求完成前复用列表记录。 */
const heading = computed(
  () =>
    detail.value?.name ??
    skills.value.find((item) => item.id === activeId.value)?.name ??
    '我的 Skills'
)
/** URL 分类切换后或内容导航完成时的焦点归属。 */ const title = useTemplateRef('title')
/** 内容区域独立滚动，以免切页时保留旧的滚动位置。 */ const scroll = useTemplateRef('scroll')
/** 页面卸载时取消读取与未结束的客户端订阅。 */ const lifetime = new AbortController()
/** 列表或详情请求的局部生命周期，导航时取消。 */ let reading: AbortController | undefined
/** 当前文件读取并发闸门。 */ let readingFile: AbortController | undefined
/** 已开始的独立创建不会从页面切换中清除。 */ const author = useSkillAuthor(upsert)
/** 列表任务卡的读状态。 */
const { task, stage, busy, idea, label } = author
/** 未完成的对话可从任务卡恢复。 */ const hasTask = computed(
  () => !!task.value && stage.value !== SkillStage.Saved
)
/** 创建卡跟随真实生成阶段。 */
const taskStatus = computed(
  () =>
    ({
      [SkillStage.Clarify]: '核对想法',
      [SkillStage.Generate]: '生成 Skill',
      [SkillStage.Validate]: '校验文件',
      [SkillStage.Save]: '保存',
      [SkillStage.Saved]: '已保存'
    })[stage.value]
)

/** 同步单项落盘结果并避免较早的列表响应覆盖新数据。
 * @param item 最近确认的技能详情。
 */
async function upsert(item: SkillDetail): Promise<void> {
  // 列表读取取消后，若是首次进入仍发起一份完整列表。
  if (!activeId.value && loading.value) reading?.abort()
  skills.value = [item, ...skills.value.filter((entry) => entry.id !== item.id)]
  if (props.active && !activeId.value && loading.value) await loadList()
}

/** 读取 Skill 清单，旧导航上的响应不会更新新页面。
 * @returns 读取及反馈已结算。
 */
async function loadList(): Promise<void> {
  reading?.abort()
  const controller = new AbortController()
  reading = controller
  loading.value = true
  error.value = ''
  try {
    const values = await readSkills(controller.signal)
    if (controller.signal.aborted) return
    skills.value = values
    loaded.value = true
    const items = await centerRead('', indexSchema, controller.signal)
    if (!controller.signal.aborted)
      systems.value = items.filter((x) => x.origin === ChatResourceOrigin.Builtin)
  } catch (failure) {
    if (!controller.signal.aborted) error.value = message(failure)
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

/** 选择一个相对文件并读取纯预览。
 * @param path 当前已验证文件清单中的相对路径。
 * @returns 文件读取及失败反馈已结算。
 */
async function pick(path: string): Promise<void> {
  readingFile?.abort()
  const target = activeId.value
  if (!target) return
  const controller = new AbortController()
  readingFile = controller
  file.value = path
  text.value = undefined
  fileError.value = ''
  fileLoading.value = true
  try {
    const value = await readSkillFile(target, path, controller.signal)
    if (!controller.signal.aborted) text.value = value
  } catch (failure) {
    if (!controller.signal.aborted) fileError.value = message(failure)
  } finally {
    if (!controller.signal.aborted) fileLoading.value = false
  }
}

/** 打开详情并读取当前技能最新文件目录。
 * @param id 要进入的技能目录标识。
 * @param resetFile 是否回到 SKILL.md。
 * @returns 详情及主文件读取已尝试结算。
 */
async function view(id: string, resetFile = true): Promise<void> {
  reading?.abort()
  readingFile?.abort()
  const controller = new AbortController()
  reading = controller
  activeId.value = id
  detail.value = undefined
  text.value = undefined
  error.value = ''
  loading.value = true
  try {
    if (resetFile) await focusTitle()
    if (controller.signal.aborted) return
    const value = await readSkill(id, controller.signal)
    if (controller.signal.aborted) return
    detail.value = value
    await pick(resetFile || !value.files.includes(file.value) ? skillMainFile : file.value)
  } catch (failure) {
    if (!controller.signal.aborted) error.value = message(failure)
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

/** 回到列表并重新读取本机库。
 * @returns 列表已尝试刷新。
 */
async function back(): Promise<void> {
  if (!activeId.value) return
  readingFile?.abort()
  activeId.value = ''
  detail.value = undefined
  await focusTitle()
  if (props.active && !activeId.value) await loadList()
}

/** 浏览器完成渲染后校准滚动和页面标题焦点。
 * @returns 视图已更新。
 */
async function focusTitle(): Promise<void> {
  await nextTick()
  if (!props.active) return
  if (scroll.value) scroll.value.scrollTop = 0
  title.value?.focus({ preventScroll: true })
}

/** 显示独立创作流程或回到仍在进行的任务。
 * @returns Agent 可用连接已尝试读取。
 */
async function create(): Promise<void> {
  authorOpen.value = true
  if (!hasTask.value) await author.start(props.preferredAgent)
}

/** 显示删除确认或读取要编辑的原始 Markdown。
 * @param mode 明确由用户选择的操作。
 * @returns 编辑初始草稿或删除弹窗已就绪。
 */
async function manage(mode: Operation): Promise<void> {
  const target = detail.value
  if (!target || writing.value) return
  actionError.value = ''
  if (mode === Operation.Delete) {
    operation.value = mode
    return
  }
  const controller = new AbortController()
  readingFile?.abort()
  readingFile = controller
  writing.value = true
  try {
    const raw = await readSkillFile(target.id, skillMainFile, controller.signal, true)
    if (controller.signal.aborted || detail.value?.revision !== target.revision) return
    if (raw === undefined) throw new Error('无法读取 SKILL.md 的正文')
    editText.value = raw
    operation.value = mode
  } catch (failure) {
    if (!controller.signal.aborted) error.value = message(failure)
  } finally {
    if (!lifetime.signal.aborted) writing.value = false
  }
}

/** 执行用户在弹窗里明确确认的编辑或删除。
 * @returns 本机写入和当前视图回读已结算。
 */
async function confirm(): Promise<void> {
  const target = detail.value
  if (!target || !operation.value || writing.value) return
  writing.value = true
  actionError.value = ''
  try {
    if (operation.value === Operation.Delete) {
      await deleteSkill(target, lifetime.signal)
      if (lifetime.signal.aborted) return
      skills.value = skills.value.filter((entry) => entry.id !== target.id)
      notice.value = '已删除 ' + target.name
      operation.value = undefined
      if (props.active) await back()
      else {
        activeId.value = ''
        detail.value = undefined
      }
    } else {
      await editSkill(target, editText.value, lifetime.signal)
      if (lifetime.signal.aborted) return
      notice.value = '已保存修改'
      operation.value = undefined
      if (props.active) await view(target.id, false)
    }
  } catch (failure) {
    if (!lifetime.signal.aborted) actionError.value = message(failure)
  } finally {
    if (!lifetime.signal.aborted) writing.value = false
  }
}

/** 将本机请求错误转换为可显示文本。
 * @param failure 当前请求抛出的异常。
 * @returns 本机业务提示或通用失败信息。
 */
function message(failure: unknown): string {
  return failure instanceof Error ? failure.message : '无法访问本机 Skill 库，请重试。'
}

/** 导入成功后让新增条目立刻出现在清单。
 * @param value Go 已确认的技能详情。
 */
async function imported(value: SkillDetail): Promise<void> {
  await upsert(value)
  notice.value = '已导入 ' + value.name
}

watch(
  () => props.active,
  (active) => {
    if (!active) {
      authorOpen.value = importOpen.value = false
      if (!writing.value) operation.value = undefined
      reading?.abort()
      readingFile?.abort()
      loading.value = fileLoading.value = false
      return
    }
    if (activeId.value) return view(activeId.value, false)
    return loadList()
  },
  { immediate: true }
)
defineExpose({ back })

onScopeDispose(() => {
  lifetime.abort()
  reading?.abort()
  readingFile?.abort()
})
</script>

<template>
  <div class="settings-detail skill-settings">
    <header class="settings-header">
      <div class="settings-column settings-header-content">
        <div class="min-w-0">
          <Button
            v-if="activeId"
            variant="ghost"
            class="settings-back"
            aria-label="返回我的 Skills"
            @click="back"
          >
            <SkillIcon name="back" />我的 Skills
          </Button>
          <h1 ref="title" tabindex="-1" class="wrap-anywhere">{{ heading }}</h1>
          <p class="settings-subtitle">
            {{
              activeId ? '查看 Skill 内容与附带文件。' : '创建、导入和整理保存在本机的个人 Skills。'
            }}
          </p>
        </div>
        <div class="settings-actions">
          <template v-if="!activeId">
            <Button variant="outline" @click="importOpen = true"
              ><SkillIcon name="import" />导入 Skill</Button
            >
            <Button @click="create"><SkillIcon name="create" />创建 Skill</Button>
          </template>
          <template v-else-if="detail">
            <Button variant="outline" :disabled="writing" @click="manage(Operation.Edit)"
              ><SkillIcon name="edit" />编辑 Skill</Button
            >
            <Button
              variant="outline"
              class="skill-danger"
              :disabled="writing"
              @click="manage(Operation.Delete)"
              ><SkillIcon name="delete" />删除</Button
            >
          </template>
        </div>
      </div>
    </header>
    <div
      ref="scroll"
      class="settings-scroll scrollbar-visible"
      aria-label="我的 Skills 设置内容"
      tabindex="0"
    >
      <div class="settings-column settings-body">
        <div v-if="error" role="alert" class="skill-card skill-split p-3 text-danger">
          <span>{{ error }}</span>
          <Button variant="outline" @click="activeId ? view(activeId, false) : loadList()"
            >重新读取</Button
          >
        </div>
        <p v-if="notice" role="status" class="skill-muted">{{ notice }}</p>
        <p v-if="loading && (activeId ? !detail : !loaded)" role="status" class="skill-muted">
          正在读取 Skills…
        </p>
        <template v-if="!activeId">
          <details v-for="pack in systems" :key="pack.skillId" class="skill-card grid gap-2 p-3">
            <summary class="cursor-pointer font-medium">
              系统内置 · {{ pack.name }}
              <span class="text-muted-foreground text-xs">v{{ pack.packageVersion }}</span>
            </summary>
            <SkillGovernance :slug="pack.slug" :system-id="pack.skillId" @copied="loadList" />
          </details>
          <section
            v-if="hasTask && !authorOpen"
            class="skill-card skill-split p-3"
            aria-label="当前 Skill 创建任务"
          >
            <div class="flex min-w-0 items-center gap-2">
              <SkillIcon name="task" class="text-muted-foreground" />
              <div class="min-w-0">
                <p class="skill-section-title truncate">
                  {{ idea ? '正在创建 · ' + idea : '正在创建 Skill' }}
                </p>
                <p class="skill-muted">{{ label }} · {{ taskStatus }}</p>
              </div>
            </div>
            <div class="flex items-center gap-2">
              <span v-if="busy && stage !== SkillStage.Clarify" class="skill-badge skill-info">{{
                taskStatus
              }}</span>
              <Button variant="outline" @click="authorOpen = true"
                ><SkillIcon name="view" />{{
                  stage === SkillStage.Clarify ? '继续核对' : '查看进度'
                }}</Button
              >
            </div>
          </section>
          <template v-if="active">
            <SkillDiscovery />
            <SkillActivity @view="view" />
          </template>
          <SkillList
            v-if="loaded"
            :skills="skills"
            @view="view"
            @create="create"
            @import="importOpen = true"
          />
        </template>
        <template v-else-if="detail"
          ><SkillGovernance
            @impact="impact = $event"
            :key="detail.id + detail.revision"
            :slug="detail.id" />
          <SkillFiles
            :key="detail.id"
            :skill="detail"
            :current="file"
            :text="text"
            :loading="fileLoading"
            :error="fileError"
            @pick="pick"
        /></template>
      </div>
    </div>
    <SkillAuthorDialog
      v-model="visibleAuthor"
      :author="author"
      :preferred="preferredAgent"
      @view="view($event.id)"
    />
    <SkillImportDialog v-model="visibleImport" @saved="imported" />
    <SkillDialogFrame
      v-if="operation && detail"
      v-model="visibleOperation"
      :locked="writing"
      :title="operation === Operation.Edit ? '编辑 Skill' : '删除「' + detail.name + '」？'"
      :icon="operation === Operation.Edit ? 'title-edit' : 'title-delete'"
      :width="operation === Operation.Edit ? 620 : 476"
      :height="operation === Operation.Edit ? 402 : 250"
      :description="
        operation === Operation.Edit
          ? detail.name + ' · SKILL.md'
          : '删除后会从「我的 Skills」移除该 Skill 和附带的文件。'
      "
    >
      <div class="min-h-0 overflow-auto">
        <label v-if="operation === Operation.Edit" class="grid gap-1 skill-muted">
          <span>SKILL.md <span class="text-danger">*</span></span>
          <Textarea v-model="editText" class="h-[172px] min-h-20 bg-background text-foreground" />
        </label>
        <p v-else class="skill-muted">
          此操作无法撤销。{{ impact }} 已发布快照和调用历史仍将保留。
        </p>
        <p v-if="actionError" role="alert" class="mt-2 text-danger">{{ actionError }}</p>
      </div>
      <template #footer>
        <span class="skill-muted">{{
          operation === Operation.Edit ? '保存前校验 SKILL.md。' : '请确认要删除的 Skill。'
        }}</span>
        <div class="flex gap-2">
          <Button variant="ghost" :disabled="writing" @click="operation = undefined"
            ><SkillIcon name="cancel" />取消</Button
          >
          <Button
            v-if="operation === Operation.Edit"
            :disabled="writing || !editText.trim()"
            @click="confirm"
            ><SkillIcon name="save" />保存修改</Button
          >
          <Button v-else variant="outline" class="skill-danger" :disabled="writing" @click="confirm"
            ><SkillIcon name="delete" />删除 Skill</Button
          >
        </div>
      </template>
    </SkillDialogFrame>
  </div>
</template>
