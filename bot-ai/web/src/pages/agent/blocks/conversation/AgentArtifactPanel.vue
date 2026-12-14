<script setup lang="ts">
/** Agent 私有文件结果区。只读取用户所选的项目文本，卸载后结束相关请求。 */
import { computed, defineAsyncComponent, onMounted, onScopeDispose, ref } from 'vue'
import { FolderOpen, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { readAgentArtifact, revealAgentArtifact, type AgentArtifact } from '@/services/agent'

/** 每次选择新文件都由页面按路径重新挂载。 */
const props = defineProps<{
  /** 当前保存会话身份。 */ session: string
  /** 当前项目根目录，用于显示文件位置。 */ project: string
  /** 用户选择的项目相对路径。 */ path: string
}>()
/** 关闭回到当前对话。 */
const emit = defineEmits<{ /** 用户关闭文件面板。 */ close: [] }>()
/** 安全 Markdown 实现，与对话正文共用。 */
const Markdown = defineAsyncComponent(
  () => import('@/components/business/bot/BotReplyMarkdown.vue')
)
/** 面板的取消边界。 */ const life = new AbortController()
onScopeDispose(() => life.abort())
/** 已校验且与当前项目关联的文本。 */ const artifact = ref<AgentArtifact>()
/** 读取或打开失败时的公开说明。 */ const error = ref('')
/** 等待本机打开文件夹。 */ const opening = ref(false)
/** 使用当前项目路径的分隔形式显示文件位置。 */
const location = computed(() => {
  const separator = props.project.includes('\\') ? '\\' : '/'
  return props.project.replace(/[\\/]+$/, '') + separator + props.path.replaceAll('/', separator)
})

/** 读取真实文件，切换项目或关闭时取消。
 * @returns 面板被文件或读取状态填充。
 */
async function load(): Promise<void> {
  try {
    const result = await readAgentArtifact(props.session, props.path, life.signal)
    if (!life.signal.aborted) artifact.value = result
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法预览项目文件'
  }
}

/** 用户点击后通过本地 Go 打开所选文件所在目录。
 * @returns 本机操作或失败已反馈。
 */
async function reveal(): Promise<void> {
  if (opening.value || !artifact.value) return
  opening.value = true
  error.value = ''
  try {
    await revealAgentArtifact(props.session, artifact.value.path, life.signal)
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法打开本机文件夹'
  } finally {
    if (!life.signal.aborted) opening.value = false
  }
}

onMounted(load)
</script>

<template>
  <aside class="agent-artifact" aria-label="项目文件预览">
    <header class="flex items-start justify-between gap-2 border-b pb-3">
      <div class="min-w-0">
        <h2 class="break-all text-base font-medium">{{ path }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">
          项目文件预览<span v-if="artifact"> · {{ (artifact.bytes / 1024).toFixed(1) }} KB</span>
        </p>
      </div>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        aria-label="关闭文件预览"
        @click="emit('close')"
        ><X
      /></Button>
    </header>
    <p v-if="error" role="alert" class="pt-3 text-sm text-danger">{{ error }}</p>
    <p v-else-if="!artifact" role="status" class="pt-3 text-sm text-muted-foreground">
      正在读取项目文件…
    </p>
    <template v-if="artifact">
      <div class="min-h-0 flex-1 overflow-auto py-4">
        <Markdown v-if="artifact.path.toLowerCase().endsWith('.md')" :text="artifact.text" />
        <pre v-else class="text-xs whitespace-pre-wrap">{{ artifact.text }}</pre>
      </div>
      <footer class="grid shrink-0 gap-2 rounded-lg border p-3">
        <p class="text-[11px] text-dim">原文件位置</p>
        <p class="text-xs break-all text-muted-foreground">{{ location }}</p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          class="w-fit"
          :disabled="opening"
          @click="reveal"
          ><FolderOpen />在文件夹中查看</Button
        >
      </footer>
    </template>
  </aside>
</template>

<style scoped>
.agent-artifact {
  display: flex;
  flex: 0 0 min(488px, 45%);
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--border);
  background: var(--surface);
  padding: 24px 48px 24px 32px;
}
@media (max-width: 760px) {
  .agent-artifact {
    position: absolute;
    z-index: 3;
    inset: 125px 0 0;
    padding: 16px;
  }
}
</style>
