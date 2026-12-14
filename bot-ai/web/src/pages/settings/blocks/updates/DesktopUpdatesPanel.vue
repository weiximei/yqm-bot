<script setup lang="ts">
/** 设置的桌面软件更新区块。离开时释放进度读取，已确认的安装由桌面持有。无事件或插槽。 */
import { computed, onMounted, onUnmounted, ref } from 'vue'
import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import { Button } from '@/components/ui/button'
import {
  desktopApplication,
  DesktopUpdateAction,
  DesktopUpdatePhase,
  readDesktopUpdate,
  type DesktopUpdateState
} from '@/services/desktop-updates'

/** 环境检测打开时可发现从原软件更新分类发起的任务。 */
const props = defineProps<{
  /** 空闲时继续读取原生状态，默认只跟踪进行中的任务。 */ monitor?: boolean
}>()
/** 当前包版本由桌面提供。 */
const version = desktopApplication()?.version || '开发构建'
/** 当前 Desktop 状态，首次读取前为空。 */
const state = ref<DesktopUpdateState>()
/** 首次快照返回前先禁用动作，避免旧快照覆盖首次操作。 */
const loading = ref(true)
/** 普通检查或确认调用正在等待回复时为 true。 */
const requesting = ref(false)
/** 桥接失败反馈，下一次动作前清空。 */
const error = ref('')
/** 关闭区块时取消尚未确认的调用，避免过期响应写回。 */
const lifetime = new AbortController()
/** 单个进度刷新定时器，离开时回收。 */
let timer: ReturnType<typeof setTimeout> | undefined
/** 正在读取的状态快照，执行新操作时取消以免旧响应覆盖新状态。 */
let statusRequest: AbortController | undefined
/** 用户暂缓的候选版本，主动重新检查可再次查看。 */
const deferred = ref('')
/** 等待或安装期间禁用重复提交。 */
const busy = computed(() => loading.value || requesting.value || shouldPoll(state.value?.phase))
/** 当前应显示的候选版本，暂缓后暂不展示。 */
const candidate = computed(() =>
  state.value?.phase === DesktopUpdatePhase.Available && state.value.version !== deferred.value
    ? state.value
    : undefined
)
/** 发布说明解释器省略原始 HTML，只解析 Markdown。 */
const releaseMarkdown = new Marked({
  renderer: {
    /** 忽略原始 HTML。
     * @returns 空文本。
     */
    html: () => ''
  }
})
/** 发布说明只保留标题、列表、段落及文字格式，避免主动内容和外链请求。 */
const notes = computed(() =>
  DOMPurify.sanitize(releaseMarkdown.parse(candidate.value?.notes || '', { async: false }), {
    ALLOWED_TAGS: [
      'h1',
      'h2',
      'h3',
      'h4',
      'h5',
      'h6',
      'p',
      'ul',
      'ol',
      'li',
      'em',
      'strong',
      'code',
      'pre',
      'br'
    ],
    ALLOWED_ATTR: []
  })
)
/** 用用户浏览器的中文日期格式展示发行日期。 */
const releaseDate = computed(() => {
  const raw = candidate.value?.date
  const date = raw ? new Date(raw) : undefined
  return date && Number.isFinite(date.getTime()) ? date.toLocaleDateString('zh-CN') : ''
})
/** 把原生阶段转换为可供读屏播报的反馈。 */
const message = computed(() => {
  if (error.value) return error.value
  if (state.value?.message) return state.value.message
  switch (state.value?.phase) {
    case DesktopUpdatePhase.Current:
      return '当前已是最新版本。'
    case DesktopUpdatePhase.Checking:
      return '正在检查更新…'
    case DesktopUpdatePhase.Confirming:
      return '请在确认窗口选择是否安装。'
    case DesktopUpdatePhase.Stopping:
      return '正在关闭本机服务…'
    case DesktopUpdatePhase.Installing:
      return state.value.percent === 100 ? '正在验证并安装更新…' : '正在下载更新…'
    case DesktopUpdatePhase.Restarting:
      return '正在重启应用…'
    case DesktopUpdatePhase.Unavailable:
      return '当前构建或安装目录不支持应用内更新。'
    default:
      return ''
  }
})

/** 判断后台操作是否需要继续读取进度。
 * @param phase 当前阶段，首次加载为空。
 * @returns 需要再次读取时返回 true。
 */
function shouldPoll(phase?: DesktopUpdatePhase): boolean {
  return (
    phase === DesktopUpdatePhase.Checking ||
    phase === DesktopUpdatePhase.Confirming ||
    phase === DesktopUpdatePhase.Stopping ||
    phase === DesktopUpdatePhase.Installing ||
    phase === DesktopUpdatePhase.Restarting
  )
}

/** 读取最新状态，操作进行时按固定频率逐次刷新。 */
async function refresh(): Promise<void> {
  const current = new AbortController()
  statusRequest = current
  const signal = AbortSignal.any([lifetime.signal, current.signal])
  try {
    const snapshot = await readDesktopUpdate(DesktopUpdateAction.Status, signal)
    if (signal.aborted) return
    state.value = snapshot
    error.value = ''
  } catch (cause) {
    if (!signal.aborted) {
      error.value = cause instanceof Error ? cause.message : '无法读取桌面更新状态。'
      state.value = undefined
    }
  } finally {
    if (statusRequest === current) statusRequest = undefined
    if (!signal.aborted) {
      loading.value = false
      schedule()
    }
  }
}

/** 等待实际进度更新；环境检测在空闲时减少读取频率。 */
function schedule(): void {
  clearTimeout(timer)
  if (shouldPoll(state.value?.phase)) timer = setTimeout(refresh, 400)
  else if (props.monitor) timer = setTimeout(refresh, 3000)
}

/** 发起检查或候选版本的安装确认，调用结束后继续读取后台安装进展。
 * @param action 检查或安装动作。
 */
async function run(action: DesktopUpdateAction.Check | DesktopUpdateAction.Install): Promise<void> {
  if (busy.value) return
  statusRequest?.abort()
  clearTimeout(timer)
  requesting.value = true
  error.value = ''
  if (action === DesktopUpdateAction.Check) {
    deferred.value = ''
    state.value = {
      phase: DesktopUpdatePhase.Checking,
      percent: 0,
      version: '',
      notes: '',
      date: '',
      message: ''
    }
  }
  try {
    const snapshot = await readDesktopUpdate(action, lifetime.signal, candidate.value?.version)
    if (!lifetime.signal.aborted) state.value = snapshot
  } catch (cause) {
    if (!lifetime.signal.aborted) {
      error.value = cause instanceof Error ? cause.message : '桌面更新失败。'
      state.value = undefined
    }
  } finally {
    if (!lifetime.signal.aborted) {
      requesting.value = false
      schedule()
    }
  }
}

onMounted(refresh)
onUnmounted(() => {
  lifetime.abort()
  clearTimeout(timer)
})
</script>

<template>
  <section class="settings-card space-y-4 p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-sm text-muted-foreground">
        当前版本 <span class="text-foreground">{{ version }}</span>
      </p>
      <Button variant="outline" :disabled="busy" @click="run(DesktopUpdateAction.Check)"
        >检查更新</Button
      >
    </div>
    <p v-if="message" class="text-sm text-muted-foreground" role="status">{{ message }}</p>
    <progress
      v-if="state?.phase === DesktopUpdatePhase.Installing"
      class="h-2 w-full accent-primary"
      :value="state.percent"
      max="100"
      aria-label="下载进度"
    />
    <div v-if="candidate" class="space-y-3 border-t border-border pt-4">
      <h2 class="text-base font-semibold">版本 {{ candidate.version }}</h2>
      <p v-if="releaseDate" class="text-sm text-muted-foreground">{{ releaseDate }}</p>
      <h3 class="text-sm font-medium">更新内容</h3>
      <div v-if="notes" class="release-notes space-y-2 break-words text-sm" v-html="notes" />
      <p v-else class="text-sm text-muted-foreground">此版本暂无更新说明。</p>
      <div class="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" :disabled="busy" @click="deferred = candidate.version">稍后</Button>
        <Button :disabled="busy" @click="run(DesktopUpdateAction.Install)">安装并重启</Button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.release-notes :deep(:is(h1, h2, h3, h4, h5, h6)) {
  font-weight: 600;
}
.release-notes :deep(ul) {
  list-style: disc;
  padding-inline-start: 1.25rem;
}
.release-notes :deep(ol) {
  list-style: decimal;
  padding-inline-start: 1.25rem;
}
.release-notes :deep(pre) {
  white-space: pre-wrap;
}
</style>
