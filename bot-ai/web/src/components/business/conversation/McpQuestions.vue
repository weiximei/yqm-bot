<script setup lang="ts">
/** 工作台单实例确认窗口。轮询串行执行并在卸载时释放，参数不可改写，候选分享仅发送确认后的正文。 */
import { useMcpActors } from './useMcpActors'
import { onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { LocalRequestError } from '@/services/local-request'
import { questions, mcpRead, answerMcp, capabilities } from '@/services/mcp-center'
/** 当前最先显示的确认单。 */
const current = shallowRef<ReturnType<typeof questions.parse>[number]>()
/** 可编辑的候选正文，仅在本机内存保留。 */
const text = ref('')
/** 写入未完成时禁止重复点击。 */
const busy = ref(false)
/** 服务未确认时不推断操作成功。 */
const error = ref('')
/** 窗口生命周期。 */
const life = new AbortController()
/** 下一次单次查询的定时器。 */
let timer: number | undefined
/** 在已有审批过期后撤下窗口。旧服务不启动轮询。
 * @param first 首次检查能力。
 * @returns 完成本次查询，失败时保留待确认状态并显示错误。
 */
async function poll(first = false) {
  try {
    if (first) await mcpRead('/capabilities', capabilities, life.signal)
    const list = await mcpRead('/questions', questions, life.signal)
    if (life.signal.aborted || busy.value) return
    if (!list.some((q) => q.id === current.value?.id)) {
      current.value = list[0]
      text.value = current.value?.text ?? ''
      error.value = ''
    }
  } catch (e) {
    if (first && e instanceof LocalRequestError && e.status === 404) {
      life.abort()
      return
    }
    if (!life.signal.aborted && current.value) error.value = '确认单读取失败，请检查连接'
  } finally {
    if (!life.signal.aborted) timer = window.setTimeout(() => poll(), 1500)
  }
}
/** 只提交当前操作，失败时等下一次读回。
 * @param allow 用户明确同意。
 * @returns 确认后关闭，提交失败在窗口内提示。
 */
async function decide(allow: boolean) {
  const q = current.value
  if (!q || busy.value) return
  busy.value = true
  try {
    await answerMcp(q.id, allow, allow && q.share ? text.value : '', life.signal)
    if (!life.signal.aborted) {
      current.value = undefined
      text.value = ''
    }
  } catch {
    if (!life.signal.aborted) error.value = '未确认，操作可能已过期'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}
poll(true).catch(() => {
  if (!life.signal.aborted) error.value = '无法读取 MCP 确认单'
})
onScopeDispose(() => {
  life.abort()
  clearTimeout(timer)
})
/** 当前执行者名称仅供核对，不作为授权目标。 */
const actorLabel = useMcpActors(() => !!current.value)
</script>
<template>
  <Dialog
    :open="!!current"
    @update:open="
      (v) => {
        if (!v) decide(false)
      }
    "
    ><DialogContent v-if="current" class="max-h-[90vh] overflow-auto">
      <DialogTitle>{{ current.share ? '确认分享汇总' : '确认本次 MCP 调用' }}</DialogTitle>
      <DialogDescription class="break-all">{{
        current.share
          ? '以下正文将进入' + current.audience + '。请移除不应分享的内容。'
          : current.name + ' · ' + current.tools?.join('、') + '。请核对参数和操作影响。'
      }}</DialogDescription>
      <p class="break-all text-xs text-muted-foreground">执行者 {{ actorLabel(current.target) }}</p>
      <textarea
        v-if="current.share"
        v-model="text"
        aria-label="待分享正文"
        class="min-h-44 w-full rounded border bg-background p-3"
      />
      <pre
        v-else
        class="max-h-64 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-3"
        >{{ text }}</pre>
      <p v-if="current.relay" class="text-xs text-muted-foreground">
        后续成员只接收确认后的正文，当前 {{ Array.from(text).length }} / 6000 字
      </p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="busy" @click="decide(false)">{{
          current.share ? '取消分享' : '拒绝'
        }}</Button>
        <Button
          :disabled="
            busy ||
            (current.share && !text.trim()) ||
            (current.relay && Array.from(text).length > 6000)
          "
          @click="decide(true)"
          >{{ current.share ? '确认分享' : '仅允许此次' }}</Button
        >
      </div>
    </DialogContent></Dialog
  >
</template>
