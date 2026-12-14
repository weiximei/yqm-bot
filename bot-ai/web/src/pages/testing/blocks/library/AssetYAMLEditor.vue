<script setup lang="ts">
/** 用例库私有源码浮层。开关和原文受控，父级读取、校验和应用，无公开方法。 */
import { computed, useId } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import YAMLSourceInput from './YAMLSourceInput.vue'

const props = defineProps<{
  /** 用例或流程，用于标题和输入标签。 */ kindLabel: string
  /** 当前资产已存在，可重新读取。 */ saved: boolean
  /** 读取或校验在途时暂停提交。 */ busy: boolean
  /** 文件在工作台外修改。 */ changed: boolean
  /** 相对工作台数据根的路径，空值时隐藏。 */ path: string
  /** 校验或读取失败消息，空串时隐藏。 */ error: string
}>()

const emit = defineEmits<{
  /** 按最新磁盘原文重新填充输入区。 */ reload: []
  /** 校验原文并应用到当前编辑副本。 */ apply: []
}>()

/** 由资产编辑器控制的浮层开关。 */
const open = defineModel<boolean>('open', { required: true })
/** 由资产编辑器提供的完整 YAML 文本。 */
const text = defineModel<string>('text', { required: true })
/** 关联原生输入框、可见标签及错误描述。 */
const inputId = useId()
/** Go 和 YAML 解析器给出的首个出错行，缺少行号时只展示消息。 */
const errorLine = computed(() => {
  const line = Number(props.error.match(/(?:第\s*|\bline\s+)(\d+)/i)?.[1])
  return Number.isSafeInteger(line) && line > 0 ? line : undefined
})
/** 从现有服务错误识别标题，通用读取失败保留原消息。 */
const errorTitle = computed(
  () => props.error.match(/^YAML (?:字段无效|语法错误)/)?.[0] ?? 'YAML 处理失败'
)
/** 用定位行号和字段名呈现已知错误，其他错误沿用原始诊断。 */
const errorDetail = computed(() => {
  const fields = [...props.error.matchAll(/\bline (\d+): field ([^\s]+) not found in type/g)]
  if (fields.length)
    return fields.map(([, line, field]) => `第 ${line} 行 · 无法识别字段 ${field}。`).join(' ')
  return props.error.startsWith(errorTitle.value + ':')
    ? props.error.slice(errorTitle.value.length + 1).trim()
    : props.error
})
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      :show-close-button="false"
      class="grid max-h-[90dvh] max-w-[calc(100%-1.5rem)] gap-2.5 overflow-auto rounded-xl bg-card p-3.5 text-card-foreground sm:max-w-[634px]"
    >
      <header class="flex items-center justify-between gap-2">
        <DialogTitle class="flex items-center gap-2 text-base leading-[26px] font-medium">
          <TestingActionIcon name="yaml-code-title" class="text-muted-foreground" />编辑{{
            kindLabel
          }}
          YAML
        </DialogTitle>
        <Button size="sm" variant="outline" @click="open = false">
          <TestingActionIcon name="yaml-close" />关闭
        </Button>
      </header>
      <DialogDescription class="text-xs leading-5">
        用 # 写注释。应用后可继续用表单编辑。
      </DialogDescription>
      <p v-if="path" class="break-all font-mono text-[11px] leading-4 text-muted-foreground">
        {{ path }}
      </p>
      <div
        v-if="error || changed"
        :id="inputId + '-notice'"
        :role="error ? 'alert' : 'status'"
        class="flex gap-2 rounded-lg border px-2 py-1.5 text-xs leading-5"
        :class="
          error
            ? 'border-danger bg-danger/15 text-danger'
            : 'border-warning bg-warning/15 text-warning'
        "
      >
        <TestingActionIcon :name="error ? 'yaml-error' : 'yaml-warning'" class="mt-0.5" />
        <div class="min-w-0">
          <p class="text-[13px] font-medium">{{ error ? errorTitle : '源文件已在工作台外更新' }}</p>
          <p class="break-words text-foreground">
            {{ errorDetail || '请核对后应用。重新读取 YAML 会读取磁盘原文。' }}
          </p>
        </div>
      </div>
      <div class="min-w-0 overflow-hidden rounded-lg border bg-background focus-within:border-ring">
        <div
          class="flex items-center min-h-[29px] justify-between border-b bg-secondary px-2 py-1 font-mono"
        >
          <label :for="inputId" class="flex items-center gap-2 text-xs">
            <TestingActionIcon name="yaml-code" class="text-muted-foreground" />{{ kindLabel }} YAML
          </label>
          <span aria-hidden="true" class="text-[11px] text-muted-foreground">YAML</span>
        </div>
        <YAMLSourceInput
          :id="inputId"
          v-model="text"
          :disabled="busy"
          :error-line="errorLine"
          :notice-id="error || changed ? inputId + '-notice' : undefined"
          :invalid="!!error"
          :compact="!!error || changed"
        />
      </div>
      <footer class="testing-dialog-actions flex-wrap [&>button]:h-[34px]">
        <Button v-if="saved" size="sm" variant="outline" :disabled="busy" @click="emit('reload')">
          <TestingActionIcon name="yaml-reload" />重新读取 YAML
        </Button>
        <Button size="sm" variant="outline" @click="open = false">
          <TestingActionIcon name="yaml-close" />取消
        </Button>
        <Button size="sm" :disabled="busy || !text.trim()" @click="emit('apply')">
          <TestingActionIcon name="yaml-apply" />校验并应用
        </Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>
