<script setup lang="ts">
/** 任务私有目录选择器。只浏览项目关联范围，选定子目录后回传相对路径，释放未完成请求。 */
import { onMounted, onScopeDispose, ref } from 'vue'
import { ArrowUp, Folder, RotateCcw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { testing } from '@/services/testing'
import type {
  TestMaterialDirectory,
  TestMaterialDirectorySelection
} from '@/services/testing-types'

/** 当前任务及项目设置中的工作空间关联。 */
const props = defineProps<{
  /** 目录只用于此开发任务。 */ taskId: string
  /** 预期的公共登记 ID，改变时由父级关闭。 */ workspaceId: string
}>()
/** 选择器只回传目录选项，确认导入由父表单负责。 */
const emit = defineEmits<{
  /** 可用于提交的登记修订与相对路径。 */ selected: [selection: TestMaterialDirectorySelection]
  /** 放弃浏览，回到导入表单。 */ cancel: []
}>()
/** 当前已确认的浏览页。 */
const directory = ref<TestMaterialDirectory>()
/** 文件系统查询尚未完成。 */
const loading = ref(false)
/** 当前浏览错误，允许回到工作空间根重试。 */
const error = ref('')
/** 当前页查询的取消控制。 */
let request: AbortController | undefined
onScopeDispose(() => request?.abort())

/** 进入一层目录，首次打开或回到根重试时取得最新登记修订。
 * @param path 工作空间内的相对路径，空串为根。
 * @param workspaceVersion 已浏览的工作空间修订，默认读取最新根目录。
 * @returns 本次查询结束，错误在选择器内展示。
 */
async function browse(path = '', workspaceVersion = 0): Promise<void> {
  request?.abort()
  const controller = new AbortController()
  request = controller
  loading.value = true
  error.value = ''
  try {
    const result = await testing.materialDirectories(
      props.taskId,
      { workspaceId: props.workspaceId, workspaceVersion, path },
      controller.signal
    )
    if (!controller.signal.aborted) directory.value = result
  } catch (cause) {
    if (!controller.signal.aborted)
      error.value = cause instanceof Error ? cause.message : '无法读取关联工作空间。'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

/** 回传仍有效的非根目录与其登记修订。 */
function choose(): void {
  const value = directory.value
  if (!value?.path || loading.value || error.value) return
  emit('selected', {
    workspaceId: props.workspaceId,
    workspaceVersion: value.workspaceVersion,
    path: value.path
  })
}

onMounted(() => browse())
</script>

<template>
  <section class="grid min-w-0 gap-2 rounded-lg border p-3" aria-label="工作空间子目录">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <p class="min-w-0 break-all text-sm">
        {{ directory?.workspaceName || '关联工作空间'
        }}<template v-if="directory?.path"> / {{ directory.path }}</template>
      </p>
      <Button
        v-if="directory?.path"
        type="button"
        size="xs"
        variant="outline"
        :disabled="loading || !!error"
        @click="browse(directory.parent, directory.workspaceVersion)"
        ><ArrowUp />上一级</Button
      >
    </div>
    <p v-if="loading" class="testing-muted" role="status">正在读取子目录…</p>
    <div v-else-if="error" class="grid justify-items-start gap-2">
      <p class="text-xs text-danger" role="alert">{{ error }}</p>
      <Button type="button" size="xs" variant="outline" @click="browse()"
        ><RotateCcw />从工作空间根重试</Button
      >
    </div>
    <template v-else-if="directory">
      <ul v-if="directory.directories.length" class="grid max-h-36 gap-1 overflow-y-auto">
        <li v-for="entry in directory.directories" :key="entry.path">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            class="h-auto w-full justify-start whitespace-normal break-all text-left"
            @click="browse(entry.path, directory.workspaceVersion)"
            ><Folder />{{ entry.name }}</Button
          >
        </li>
      </ul>
      <p v-else class="testing-muted">此处没有可浏览的子目录。</p>
      <p v-if="directory.truncated" class="testing-muted">此处只显示部分子目录。</p>
    </template>
    <div class="testing-actions justify-end">
      <Button type="button" size="xs" variant="outline" @click="emit('cancel')">取消浏览</Button>
      <Button
        type="button"
        size="xs"
        :disabled="!directory?.path || loading || !!error"
        @click="choose"
        >选择此子目录</Button
      >
    </div>
  </section>
</template>
