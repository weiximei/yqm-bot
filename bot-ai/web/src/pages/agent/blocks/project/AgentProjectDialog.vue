<script setup lang="ts">
/** Agent 私有本地项目弹窗。页内浏览只回填路径，由 Go 排他创建或登记用户确认的目录。 */
import { computed, nextTick, onScopeDispose, ref, useTemplateRef } from 'vue'
import { Folder, FolderPlus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { registerAgentWorkspace, type Workspace } from '@/services/workbench-settings'
import { AgentProjectAction } from '../../types'
import AgentDirectoryBrowser from './AgentDirectoryBrowser.vue'

/** 打开时固定本次文件系统操作。 */
const props = defineProps<{ /** 新建或登记目录。 */ action: AgentProjectAction }>()
/** 成功后进入已登记项目，取消前不修改服务端。 */
const emit = defineEmits<{
  /** 用户关闭弹窗。 */ close: []
  /** Go 已确认存储项目。 */ saved: [project: Workspace]
}>()
/** 当前表单生命周期。 */ const life = new AbortController()
onScopeDispose(() => life.abort())
/** 用户输入的目录显示名。 */ const name = ref('')
/** 本机绝对路径，新建时为父目录。 */ const path = ref('')
/** 同一弹窗的登记重试复用此项目身份。 */ const id = crypto.randomUUID()
/** 保存进行中，避免重复提交。 */ const busy = ref(false)
/** 页内选择目录时暂时隐藏项目表单，保留名称、路径和错误提示。 */ const browsing = ref(false)
/** 返回项目表单时恢复到打开浏览的按钮。 */ const browseButton = useTemplateRef('browseButton')
/** 服务确认的失败原因。 */ const error = ref('')
/** 是否在父级创建一个新目录。 */ const creating = computed(
  () => props.action === AgentProjectAction.Create
)
/** 新建路径预览，实际规范化由 Go 完成。 */
const preview = computed(() => {
  const directory = path.value.trim()
  const separator = directory.includes('\\') ? '\\' : '/'
  return directory.replace(/[\\/]+$/, '') + separator + name.value.trim()
})

/** 退出目录选择并恢复到项目表单中的浏览按钮。
 * @returns 项目表单重新显示并尝试恢复焦点后完成。
 */
async function leaveBrowser(): Promise<void> {
  browsing.value = false
  await nextTick()
  const button = browseButton.value?.$el
  if (button instanceof HTMLElement) button.focus()
}

/** 回填已由 Go 解析的路径，打开已有目录时可自动填入尚未填写的项目名。
 * @param directory 用户明确确认的绝对路径。
 * @returns 恢复项目表单和焦点后完成，提交仍由用户操作。
 */
async function choose(directory: string): Promise<void> {
  path.value = directory
  error.value = ''
  if (!creating.value && !name.value.trim())
    name.value = directory.split(/[\\/]/).filter(Boolean).at(-1)?.slice(0, 40) ?? '根目录'
  await leaveBrowser()
}

/** 浏览时的关闭动作返回表单，项目保存期间保持弹窗。
 * @param open Reka 发出的目标开关状态。
 * @returns 关闭项目弹窗或从浏览返回后完成。
 */
async function setOpen(open: boolean): Promise<void> {
  if (open || busy.value) return
  if (browsing.value) await leaveBrowser()
  else emit('close')
}

/** 保存 Agent 项目及关联测试项目，失败保留输入和重试身份。
 * @returns 请求收尾。
 */
async function submit(): Promise<void> {
  if (busy.value || browsing.value || !path.value.trim() || !name.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    const project = await registerAgentWorkspace(
      { id, name: name.value.trim(), root: path.value.trim(), version: 0 },
      creating.value,
      life.signal
    )
    if (!life.signal.aborted) emit('saved', project)
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '项目保存失败'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog :open="true" @update:open="setOpen">
    <DialogContent
      class="max-h-[calc(100dvh-2rem)] w-[min(480px,calc(100vw-32px))] max-w-none gap-3 overflow-y-auto bg-surface p-4"
    >
      <DialogTitle class="text-sm font-medium">{{
        browsing ? '选择本机目录' : creating ? '新建项目' : '打开本地文件夹'
      }}</DialogTitle>
      <DialogDescription class="text-xs">{{
        browsing
          ? '进入目标文件夹后，选择当前目录。'
          : creating
            ? '创建一个本地文件夹作为项目。'
            : '将已有的本机目录添加到项目列表。'
      }}</DialogDescription>
      <AgentDirectoryBrowser
        v-if="browsing"
        :initial-path="path.trim()"
        @cancel="leaveBrowser"
        @select="choose"
      />
      <form v-else class="grid gap-3" @submit.prevent="submit">
        <label class="grid gap-1 text-xs"
          >项目名称
          <Input
            v-model="name"
            maxlength="40"
            required
            placeholder="输入项目名称"
            :disabled="busy"
          />
        </label>
        <label class="grid gap-1 text-xs"
          >{{ creating ? '存放位置' : '本地文件夹' }}
          <span class="flex items-center gap-2">
            <Input
              v-model="path"
              maxlength="2000"
              required
              placeholder="输入本机绝对路径"
              :disabled="busy"
            />
            <Button
              ref="browseButton"
              type="button"
              variant="outline"
              aria-label="选择本机目录"
              :disabled="busy"
              @click="browsing = true"
            >
              <Folder />浏览
            </Button>
          </span>
        </label>
        <div v-if="creating" class="grid gap-1 rounded-lg bg-background p-2 text-xs">
          <span class="text-muted-foreground">项目目录</span>
          <span class="flex items-center gap-2 break-all"
            ><Folder class="size-4 shrink-0" />{{
              path.trim() && name.trim() ? preview : '填写名称与存放位置'
            }}</span
          >
        </div>
        <p class="text-xs text-muted-foreground">同时在 AI 测试工作台创建关联项目。</p>
        <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
        <footer class="flex justify-end gap-2">
          <Button type="button" variant="outline" :disabled="busy" @click="emit('close')"
            >取消</Button
          >
          <Button type="submit" :disabled="busy || !path.trim() || !name.trim()"
            ><FolderPlus />{{ creating ? '创建并打开' : '添加并打开' }}</Button
          >
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
