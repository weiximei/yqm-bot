<script setup lang="ts">
/** Agent 项目弹窗私有的目录选择区。只读取当前层目录，选中后将路径交给项目表单。
 * 初始化从表单路径或主目录开始，组件卸载时取消未完成的目录请求。
 */
import { computed, onMounted, onScopeDispose, ref, useTemplateRef } from 'vue'
import { ArrowUp, ChevronRight, Folder, HardDrive, House } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { browseWorkspaceDirectory, type WorkspaceDirectory } from '@/services/workbench-settings'

/** 父表单决定首次查看的路径。 */
const props = defineProps<{
  /** 表单中的本机绝对路径，空串从主目录开始。 */ initialPath: string
}>()

/** 选择器只回传用户确认的路径，关闭时由父表单恢复焦点。 */
const emit = defineEmits<{
  /** 用户取消，父表单保留原输入。 */ cancel: []
  /** 用户确认已成功读取的当前目录。 */ select: [path: string]
}>()

/** 浏览区域卸载时取消当次目录读取。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 用户编辑的跳转地址，导航成功后显示规范路径。 */
const address = ref(props.initialPath)
/** 最近成功读取的一层目录。 */
const current = ref<WorkspaceDirectory>()
/** 一次只读取一个目录，避免导航响应乱序。 */
const loading = ref(false)
/** 当前读取失败时的提示，下一次导航开始后清除。 */
const error = ref('')
/** 路径输入框用于浏览器打开时定位键盘焦点。 */
const addressInput = useTemplateRef('addressInput')
/** 仅当前输入和已读取目录一致时允许确认。 */
const selectable = computed(
  () => !!current.value && current.value.path === address.value && !error.value && !loading.value
)

/** 进入指定路径，只在成功读取后提交当前目录状态。
 * @param directory 要读取的绝对目录，空串进入主目录。
 * @returns 读取成功、显示错误或取消后完成。
 */
async function navigate(directory: string): Promise<void> {
  if (loading.value) return
  const field = addressInput.value?.$el
  if (field instanceof HTMLInputElement) field.focus({ preventScroll: true })
  loading.value = true
  address.value = directory
  error.value = ''
  try {
    const value = await browseWorkspaceDirectory(directory, life.signal)
    if (!life.signal.aborted) {
      current.value = value
      address.value = value.path
    }
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取本机目录'
  } finally {
    if (!life.signal.aborted) loading.value = false
  }
}

onMounted(() => navigate(props.initialPath))
</script>

<template>
  <div class="grid min-w-0 gap-3">
    <form class="flex min-w-0 gap-2" @submit.prevent="navigate(address.trim())">
      <Button
        type="button"
        size="icon"
        variant="outline"
        class="shrink-0"
        aria-label="上一级目录"
        title="上一级目录"
        :disabled="loading || !current?.parent"
        @click="current?.parent && navigate(current.parent)"
        ><ArrowUp
      /></Button>
      <Button
        type="button"
        size="icon"
        variant="outline"
        class="shrink-0"
        aria-label="主目录"
        title="主目录"
        :disabled="loading"
        @click="navigate('')"
        ><House
      /></Button>
      <Input
        ref="addressInput"
        v-model="address"
        aria-label="目录路径"
        placeholder="输入本机绝对路径"
        maxlength="2000"
        :readonly="loading"
      />
      <Button type="submit" variant="outline" class="shrink-0" :disabled="loading">前往</Button>
    </form>
    <div
      v-if="current?.volumes.length"
      class="flex flex-wrap gap-1"
      role="group"
      aria-label="本机磁盘"
    >
      <Button
        v-for="volume in current.volumes"
        :key="volume"
        type="button"
        variant="outline"
        size="xs"
        :disabled="loading"
        @click="navigate(volume)"
        ><HardDrive />{{ volume }}</Button
      >
    </div>
    <div
      class="scrollbar-visible max-h-[min(42dvh,22rem)] min-h-28 overflow-y-auto rounded-md border border-border p-1"
      :aria-busy="loading"
    >
      <p v-if="loading" role="status" class="px-2 py-3 text-xs text-muted-foreground">
        正在读取目录…
      </p>
      <p v-else-if="error" role="alert" class="px-2 py-3 text-xs text-danger">{{ error }}</p>
      <p v-else-if="!current?.directories.length" class="px-2 py-3 text-xs text-muted-foreground">
        此目录没有可显示的子文件夹
      </p>
      <ul v-else aria-label="子文件夹" class="grid gap-0.5">
        <li v-for="directory in current.directories" :key="directory.path" class="min-w-0">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            class="w-full min-w-0 justify-start gap-2 text-left font-normal"
            :title="directory.name"
            @click="navigate(directory.path)"
          >
            <Folder class="shrink-0 text-muted-foreground" />
            <span class="min-w-0 flex-1 truncate">{{ directory.name }}</span>
            <ChevronRight class="shrink-0 text-muted-foreground" />
          </Button>
        </li>
      </ul>
    </div>
    <p v-if="current?.truncated && !loading && !error" class="text-xs text-muted-foreground">
      此目录仅显示部分子文件夹，可输入完整路径前往。
    </p>
    <footer class="flex justify-end gap-2">
      <Button type="button" variant="outline" @click="emit('cancel')">取消</Button>
      <Button
        type="button"
        :disabled="!selectable"
        @click="selectable && current && emit('select', current.path)"
        >选择此目录</Button
      >
    </footer>
  </div>
</template>
