<script setup lang="ts">
/** Web 共用的新建独立工作区弹窗。Bot 送出草稿，Agent 打开聊天或终端。关闭停止浏览器等候。
 * @example
 * <CreateWorktreeDialog v-model:open="open" :projects="projects" @created="startTask" />
 */
import { computed, ref, watch } from 'vue'
import {
  ArrowUp,
  Check,
  FileText,
  Folder,
  FolderPlus,
  Layers,
  Plus,
  Terminal,
  X
} from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import { GitAvailability, GitRepositoryState, readGit } from '@/services/git'
import {
  createTaskWorktree,
  readTaskBases,
  TaskLaunch,
  type TaskBase
} from '@/services/task-worktrees'
import type { Workspace } from '@/services/workbench-settings'
import GitStatusPanel from './GitStatusPanel.vue'

/** 父页面选择入口上下文。 */
const props = defineProps<{
  /** 可以选择的已登记项目。 */ projects: readonly Workspace[]
  /** 初始项目身份，默认第一个。 */ projectId?: string
  /** Bot 入口只呈现「发送并创建」。 */ bot?: boolean
  /** Bot 交接时从已有任务中选择。 */ existing?: boolean
  /** 首次打开时预填的任务名。 */ initialName?: string
  /** 受理时被占用的目录。填写时固定来源并在确认后执行指定动作。 */ occupiedDirectory?: string
  /** 占用确认后继续的原动作。 */ occupiedLaunch?: TaskLaunch
}>()
/** 创建弹窗的受控可见性。 */ const open = defineModel<boolean>('open', { required: true })
/** 发起方接收已登记的工作区及已选择的动作。 */
const emit = defineEmits<{
  /** Go 返回成功后的目录与执行入口。 */ created: [workspace: Workspace, launch: TaskLaunch]
}>()
/** 当前项目。 */ const selected = ref('')
/** 用户编辑的任务名。 */ const name = ref('')
/** 当前选中的分支名称，用于区分指向同一提交的分支。 */ const baseName = ref('')
/** 从已登记仓库读取的提交列表。 */ const bases = ref<TaskBase[]>([])
/** 当前分支的完整基准 SHA。 */ const base = computed(
  () => bases.value.find((item) => item.name === baseName.value)?.commit || ''
)
/** Git 检查结果。 */ const availability = ref<GitAvailability>()
/** Git 检查和分支读取中。 */ const checking = ref(false)
/** 创建请求已经提交。 */ const creating = ref(false)
/** 公开错误说明，空串表示无错误。 */ const error = ref('')
/** 用户点击手动复查后改变，从而重新读取。 */ const revision = ref(0)
/** 失败重试复用创建请求 ID，改参数时产生新 ID。 */ let attempt:
  | { key: string; id: string }
  | undefined
/** 本次创建的浏览器请求。 */ let createController: AbortController | undefined
/** 只允许从原登记项目创建。 */ const roots = computed(() =>
  props.projects.filter(
    (item) =>
      !!item.worktree === !!props.existing &&
      (!props.occupiedDirectory || item.id === props.projectId)
  )
)
/** 交接时所选既有任务，创建时为空。 */ const existingTask = computed(() =>
  props.existing ? roots.value.find((item) => item.id === selected.value) : undefined
)

watch(open, (visible) => {
  if (!visible) {
    createController?.abort()
    return
  }
  selected.value =
    roots.value.find((item) => item.id === props.projectId)?.id || roots.value[0]?.id || ''
  name.value = props.initialName?.trim().slice(0, 40) ?? ''
})

watch(
  [open, selected, revision],
  async ([visible, id], _old, onCleanup) => {
    if (!visible) return
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    checking.value = true
    availability.value = undefined
    baseName.value = ''
    bases.value = []
    error.value = ''
    try {
      const git = await readGit(controller.signal, id || undefined)
      if (controller.signal.aborted) return
      availability.value = git.status
      if (!id || git.status !== GitAvailability.Available) return
      if (props.existing) {
        if (!git.linkedWorktree) error.value = '工作区已移动或不可用，请重新检查。'
        return
      }
      if (git.repository && git.repository !== GitRepositoryState.Ready) {
        error.value = '当前项目无法创建独立工作区，请确认目录可用、属于 Git 仓库且已有提交。'
        return
      }
      const list = await readTaskBases(id, controller.signal)
      if (controller.signal.aborted) return
      bases.value = list
      baseName.value = list[0]?.name ?? ''
    } catch (failure) {
      if (!controller.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取项目基准'
    } finally {
      if (!controller.signal.aborted) checking.value = false
    }
  },
  { immediate: true }
)

/** 根据已选择的项目和基准创建任务。失败保留表单，可使用同一请求重试。
 * @param launch 成功后由页面打开的入口。
 * @returns Go 创建结果已结算。
 */
async function create(launch: TaskLaunch): Promise<void> {
  if (creating.value || !selected.value || !name.value.trim() || !base.value) return
  const key = JSON.stringify([selected.value, name.value.trim(), base.value])
  if (attempt?.key !== key) attempt = { key, id: crypto.randomUUID() }
  const controller = new AbortController()
  createController = controller
  creating.value = true
  error.value = ''
  try {
    const item = await createTaskWorktree(
      selected.value,
      attempt.id,
      name.value.trim(),
      base.value,
      controller.signal
    )
    if (controller.signal.aborted) return
    attempt = undefined
    emit('created', item, launch)
    open.value = false
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法创建独立工作区'
  } finally {
    if (createController === controller) creating.value = false
  }
}

/** 把已选择的任务交给 Bot，执行前由 Go 复核任务绑定。 */
function continueTask(): void {
  if (
    !existingTask.value ||
    checking.value ||
    error.value ||
    availability.value !== GitAvailability.Available
  )
    return
  emit('created', existingTask.value, TaskLaunch.Send)
  open.value = false
}
</script>

<template>
  <Dialog :open="open" @update:open="!creating && (open = $event)">
    <DialogContent
      class="max-h-[88dvh] grid-cols-[minmax(0,1fr)] gap-[13px] overflow-y-auto rounded-[10px] bg-surface px-[14px] py-[13px] sm:max-w-[466px]"
      :show-close-button="!creating"
    >
      <div class="flex items-center gap-2 pr-7">
        <DialogTitle class="text-[13px] font-bold">{{
          occupiedDirectory
            ? '当前工作区已有 Agent'
            : existing
              ? '使用已有独立工作区'
              : bot
                ? '在独立工作区执行'
                : '新建独立工作区'
        }}</DialogTitle>
        <Layers v-if="bot" class="size-4 text-muted-foreground" /><FolderPlus
          v-else
          class="size-4 text-muted-foreground"
        />
        <span
          v-if="availability === GitAvailability.Available"
          class="ml-auto flex items-center gap-1 rounded-[5px] bg-success-bg px-[7px] py-0.5 text-[11px] text-success"
          ><Check class="size-3" />Git 已就绪</span
        >
      </div>
      <DialogDescription class="text-xs">{{
        occupiedDirectory
          ? '是否创建独立工作区后继续？取消会保留本次输入。'
          : existing
            ? '使用已登记任务的目录和分支继续执行这条消息。'
            : bot
              ? '发送这条代码任务时创建，后续重试沿用同一工作区。'
              : '指定任务名和基准，从项目创建独立目录。'
      }}</DialogDescription>
      <div v-if="occupiedDirectory" class="grid gap-1 text-xs">
        <p class="break-all font-mono text-muted-foreground">{{ occupiedDirectory }}</p>
        <p v-if="!roots.length" class="text-warning">
          请先在「设置 → 工作空间」登记此目录的 Git 项目，然后重新发起任务。
        </p>
      </div>
      <div v-if="availability && availability !== GitAvailability.Available" class="grid gap-2">
        <GitStatusPanel />
        <Button variant="outline" size="sm" class="justify-self-start" @click="revision++"
          >重新检查并继续</Button
        >
      </div>
      <div class="grid min-w-0 gap-3 text-xs">
        <div class="grid min-w-0 gap-1">
          <label for="task-project">{{
            existing ? '任务工作区' : bot ? '项目目录' : '项目'
          }}</label>
          <Select v-model="selected" :disabled="creating || !!occupiedDirectory">
            <SelectTrigger id="task-project" class="h-8 w-full bg-background"
              ><Folder class="size-4" /><SelectValue
                class="mr-auto min-w-0 truncate text-left"
                :placeholder="existing ? '选择独立任务' : '选择登记项目'"
            /></SelectTrigger>
            <SelectContent
              ><SelectItem v-for="item in roots" :key="item.id" :value="item.id">{{
                item.name
              }}</SelectItem></SelectContent
            >
          </Select>
        </div>
        <p v-if="existingTask" class="break-all font-mono text-muted-foreground">
          {{ existingTask.root }}
        </p>
        <p v-else-if="existing && !roots.length" class="text-muted-foreground">
          当前没有已登记的独立工作区。
        </p>
        <label v-if="!existing" class="grid gap-1"
          >任务名<Input
            v-model="name"
            maxlength="40"
            class="h-8 bg-background"
            :disabled="creating"
        /></label>
        <div v-if="!existing" class="grid min-w-0 gap-1">
          <label for="task-base">基准</label>
          <Select v-model="baseName" :disabled="checking || creating || !bases.length">
            <SelectTrigger id="task-base" class="h-8 w-full bg-background font-mono"
              ><Layers class="size-4" />
              <span v-if="base" class="mr-auto min-w-0 truncate text-left">{{ baseName }}</span>
              <SelectValue v-else class="mr-auto" placeholder="选择基准提交" />
              <span v-if="base" class="text-muted-foreground">{{ base.slice(0, 7) }}</span>
            </SelectTrigger>
            <SelectContent
              ><SelectItem v-for="item in bases" :key="item.name" :value="item.name"
                >{{ item.name }} · {{ item.commit.slice(0, 8) }}</SelectItem
              ></SelectContent
            >
          </Select>
        </div>
      </div>
      <p v-if="!existing" class="flex items-start gap-2 text-[11px] text-muted-foreground">
        <FileText
          class="mt-0.5 size-3.5 shrink-0"
        />新目录从基准提交创建。原目录的未提交改动留在原目录。
      </p>
      <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <Button
        v-if="error && occupiedDirectory && !base"
        variant="outline"
        size="sm"
        class="justify-self-start"
        @click="revision++"
        >重新检查</Button
      >
      <p v-if="checking || creating" role="status" class="text-xs text-muted-foreground">
        {{ creating ? '正在创建工作区…' : '正在检查 Git 和基准…' }}
      </p>
      <div class="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" size="sm" :disabled="creating" @click="open = false"
          ><X />取消</Button
        >
        <Button
          v-if="occupiedLaunch"
          size="sm"
          :disabled="checking || creating || !name.trim() || !base"
          @click="create(occupiedLaunch)"
          ><Plus />确认创建并继续</Button
        >
        <Button
          v-else-if="existing"
          size="sm"
          :disabled="
            checking || !!error || !existingTask || availability !== GitAvailability.Available
          "
          @click="continueTask"
          ><ArrowUp />在此工作区发送</Button
        >
        <Button
          v-else-if="bot"
          size="sm"
          :disabled="checking || creating || !name.trim() || !base"
          @click="create(TaskLaunch.Send)"
          ><ArrowUp />发送并创建</Button
        >
        <template v-else>
          <Button
            size="sm"
            :disabled="checking || creating || !name.trim() || !base"
            @click="create(TaskLaunch.Chat)"
            ><Plus />创建并开始聊天</Button
          >
          <Button
            size="sm"
            variant="outline"
            :disabled="checking || creating || !name.trim() || !base"
            @click="create(TaskLaunch.Terminal)"
            ><Terminal />创建并打开终端</Button
          >
        </template>
      </div>
    </DialogContent>
  </Dialog>
</template>
