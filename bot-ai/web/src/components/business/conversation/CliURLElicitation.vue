<script setup lang="ts">
/** Bot 和 Agent 共用的外部授权卡。展示由 Go 绑定到本轮的说明和网址，操作交给父卡处理。
 * @example
 * <CliURLElicitation v-if="question.url" :target="question.url" :title="question.title" :prompt="question.prompt" :busy="busy" @decide="decideURL" />
 */
import { Button } from '@/components/ui/button'
import { NativeURLDecision, type NativeURLTarget } from '@/services/native-conversation'

/** 当前轮次已经核验的请求投影。 */
defineProps<{
  /** CLI 的完整网址和浏览器解析出的目标域名。 */ target: NativeURLTarget
  /** 可信连接的来源标题，省略时使用通用标题。 */ title?: string
  /** CLI 请求说明，作为普通文字显示。 */ prompt: string
  /** 正在提交决定时禁用本卡按钮。 */ busy: boolean
}>()

/** 将用户对指定网址的明确决定交给当前轮次。 */
const emit = defineEmits<{
  /** 用户选择打开、拒绝或取消。 */ decide: [decision: NativeURLDecision]
}>()
</script>

<template>
  <section class="grid min-w-0 gap-3" aria-label="网页授权">
    <p class="text-sm font-medium text-warning">{{ title || 'CLI 请求打开授权网页' }}</p>
    <p class="text-sm wrap-break-word">{{ prompt }}</p>
    <div class="grid gap-1 rounded-md border bg-muted p-3">
      <p class="text-sm">目标地址 <strong class="break-all" dir="ltr">{{ target.host }}</strong></p>
      <code class="text-xs break-all text-muted-foreground" dir="ltr">{{ target.address }}</code>
      <p v-if="target.ambiguousHost" class="text-xs text-warning">请仔细核对国际化域名。</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <Button type="button" :disabled="busy" @click="emit('decide', NativeURLDecision.Accept)">
        打开授权网页
      </Button>
      <Button
        type="button"
        variant="outline"
        :disabled="busy"
        @click="emit('decide', NativeURLDecision.Decline)"
      >
        拒绝
      </Button>
      <Button
        type="button"
        variant="ghost"
        :disabled="busy"
        @click="emit('decide', NativeURLDecision.Cancel)"
      >
        取消
      </Button>
    </div>
  </section>
</template>
