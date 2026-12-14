<script setup lang="ts">
/** 用例库私有 YAML 输入框。原生输入负责文本、焦点、选区和输入法，主题化镜像负责语法颜色。
 * 源文通过 update:modelValue 交给父组件。高亮请求随内容变更或卸载清理。
 * @example <YAMLSourceInput id="case-yaml" v-model="text" :disabled="busy" />
 */
import { computed, ref, shallowRef, watch } from 'vue'
import type { HighlightedToken } from '@/components/ui/code-block'
import { Textarea } from '@/components/ui/textarea'

const props = defineProps<{
  /** 输入控件 ID，由父级标签关联。 */ id: string
  /** 父级校验或读取时暂时禁用，默认可编辑。 */ disabled?: boolean
  /** 错误对应的 1 基行号，未提供则不高亮。 */ errorLine?: number
  /** 连接外部修改或错误提示。 */ noticeId?: string
  /** 服务报告无法读取或应用原文。 */ invalid?: boolean
  /** 有提示条时缩小可视编辑区域。 */ compact?: boolean
}>()

/** 由上层编辑器保存并提交的完整源文。 */
const text = defineModel<string>({ required: true })
/** 高亮计算预算，覆盖正常规模的 50 步用例及 30 个环节的编排。 */
const highlightLimits = { characters: 18000, lines: 450 }
/** 供镜像显示的连续语法颜色片段。 */
interface YAMLToken {
  /** 保持源文的原始字符。 */ content: string
  /** 本地主题角色对应的 CSS 类。 */ color: string
}
/** 本次源文的高亮行，等待或回退期间为空。 */
const tokens = shallowRef<YAMLToken[][] | null>(null)
/** 中文等输入法正在组字时使用原生文本。 */
const composing = ref(false)
/** 输入框的原生滚动偏移，单位为 CSS 像素。 */
const scroll = shallowRef({ left: 0, top: 0 })
/** 当前能够与源文对齐的着色行。 */
const visibleTokens = computed(() => (props.disabled || composing.value ? null : tokens.value))

/** 将 YAML 语法范围映射到工作台的主题角色。
 * @param token Shiki 返回的语法片段。
 * @returns 字段、值、注释或普通符号对应的 CSS 类。
 */
function tokenColor(token: HighlightedToken): string {
  const scopes = token.scopes ?? []
  if (scopes.some((scope) => scope.startsWith('comment.'))) return 'yaml-comment'
  if (scopes.includes('entity.name.tag.yaml')) return 'yaml-key'
  if (scopes.some((scope) => scope.startsWith('string.') || scope.startsWith('constant.')))
    return 'yaml-value'
  return 'yaml-symbol'
}

/** 合并同色的相邻范围，避免单个字段被 Shiki 拆成多个 DOM 片段。
 * @param lines 已核对与原文一致的高亮结果。
 * @returns 每行的连续着色片段。
 */
function displayLines(lines: HighlightedToken[][]): YAMLToken[][] {
  return lines.map((line) => {
    const display: YAMLToken[] = []
    for (const token of line) {
      const color = tokenColor(token)
      const previous = display.at(-1)
      if (previous?.color === color) previous.content += token.content
      else display.push({ content: token.content, color })
    }
    return display
  })
}

/** 行距以 CSS 像素计，与原生输入、镜像和行号一致。 */
const lineHeight = 21
/** 全文的换行数，空文档也显示第一行。 */
const lineCount = computed(() => text.value.split('\n').length)
/** 编辑区只为可视范围附近的行生成行号，长文本最多挂载 28 行。 */
const gutter = computed(() => {
  const first = Math.max(0, Math.floor(scroll.value.top / lineHeight) - 1)
  return {
    offset: first * lineHeight - scroll.value.top,
    lines: Array.from(
      { length: Math.max(0, Math.min(28, lineCount.value - first)) },
      (_, index) => first + index + 1
    )
  }
})

watch(
  () => props.errorLine,
  (line) => {
    if (!line || line > lineCount.value) return
    const input = document.getElementById(props.id)
    if (!(input instanceof HTMLTextAreaElement)) return
    const top = (line - 1) * lineHeight
    if (top < input.scrollTop || top + lineHeight > input.scrollTop + input.clientHeight)
      input.scrollTop = top - 3 * lineHeight
  },
  { flush: 'post' }
)

/** 让着色镜像跟随原生输入框的两个滚动方向。
 * @param event 原生文本框发出的滚动事件。
 */
function syncScroll(event: Event): void {
  const input = event.currentTarget
  if (input instanceof HTMLTextAreaElement)
    scroll.value = { left: input.scrollLeft, top: input.scrollTop }
}

watch(
  [text, composing],
  ([source, entering], _previous, onCleanup) => {
    tokens.value = null
    if (!source || entering) return
    let current = true
    const timer = setTimeout(async () => {
      try {
        const { highlightCode } = await import('@/components/ui/code-block/highlighter')
        if (!current) return
        const normalized = source.replace(/\r\n?/g, '\n')
        const lines = await highlightCode(normalized, 'yaml', highlightLimits, true)
        // 只有高亮结果完整覆盖源文时才接管显示，保持长文本和异常输入可见。
        if (
          current &&
          lines?.map((line) => line.map(({ content }) => content).join('')).join('\n') ===
            normalized
        )
          tokens.value = displayLines(lines)
      } catch {
        // 高亮资源暂不可用时，原生文本框仍可直接编辑、校验与保存。
      }
    }, 60)
    onCleanup(() => {
      current = false
      clearTimeout(timer)
    })
  },
  { immediate: true, flush: 'sync' }
)
</script>

<template>
  <div class="relative min-w-0 bg-background">
    <div
      v-if="errorLine && errorLine <= lineCount"
      data-slot="yaml-error-line"
      :data-line="errorLine"
      aria-hidden="true"
      class="pointer-events-none absolute inset-y-0 right-0 left-9 overflow-hidden"
    >
      <div
        class="absolute inset-x-0 h-[21px] bg-danger/15"
        :style="{ top: `${8 + (errorLine - 1) * lineHeight - scroll.top}px` }"
      />
    </div>
    <div
      v-if="visibleTokens"
      aria-hidden="true"
      data-slot="yaml-syntax"
      class="pointer-events-none absolute inset-y-0 right-0 left-9 overflow-hidden forced-colors:hidden"
    >
      <div
        class="yaml-source-layout"
        :style="{ transform: `translate(${-scroll.left}px, ${-scroll.top}px)` }"
      >
        <div v-for="(line, index) in visibleTokens" :key="index" class="min-h-lh">
          <span v-for="(token, position) in line" :key="position" :class="token.color">{{
            token.content
          }}</span>
        </div>
      </div>
    </div>
    <div
      aria-hidden="true"
      class="pointer-events-none absolute inset-y-0 left-0 w-9 overflow-hidden text-center font-mono text-[11px] leading-[21px] text-muted-foreground"
    >
      <div class="pt-2" :style="{ transform: `translateY(${gutter.offset}px)` }">
        <div
          v-for="line in gutter.lines"
          :key="line"
          :class="{ 'bg-danger/15 text-danger': errorLine === line }"
        >
          {{ line }}
        </div>
      </div>
    </div>
    <Textarea
      :id="id"
      v-model="text"
      wrap="off"
      spellcheck="false"
      :disabled="disabled"
      :aria-describedby="noticeId"
      :aria-invalid="invalid || undefined"
      class="yaml-source-layout relative ml-9 w-[calc(100%-2.25rem)] field-sizing-fixed min-h-0 resize-none overflow-auto rounded-none border-0 bg-transparent pl-0 shadow-none focus-visible:ring-0 dark:bg-transparent"
      :class="[
        compact ? 'h-[min(42dvh,224px)]' : 'h-[min(48dvh,267px)]',
        { 'yaml-source-highlighted': visibleTokens }
      ]"
      @scroll="syncScroll"
      @compositionstart="composing = true"
      @compositionend="composing = false"
    />
  </div>
</template>

<style scoped>
.yaml-source-layout {
  padding-block: 8px;
  font-family: var(--font-mono);
  font-size: 13px;
  line-height: 21px;
  font-variant-ligatures: none;
  white-space: pre;
  tab-size: 2;
}

.yaml-key {
  color: var(--primary);
}
.yaml-value {
  color: var(--info);
}
.yaml-comment {
  color: var(--muted-foreground);
}
.yaml-symbol {
  color: var(--foreground);
}

@media (forced-colors: none) {
  .yaml-source-highlighted {
    color: transparent;
    caret-color: var(--foreground);
  }

  .yaml-source-highlighted::selection {
    color: transparent;
    background-color: color-mix(in oklab, var(--primary) 28%, transparent);
  }
}
</style>
