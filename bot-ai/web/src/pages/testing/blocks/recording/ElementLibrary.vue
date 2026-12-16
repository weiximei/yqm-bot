<script setup lang="ts">
/** 录制页私有元素库。扫描由父层控制，合并仅预览，激活须显式提交。 */
import { ref, onScopeDispose, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { testing } from '@/services/testing'
import type { ElementSource } from '@/services/testing-types'
import type { TestRecording } from '@/services/testing-recording'
/** 同一受控会话的最新快照。 */
const props = defineProps<{
  /** 当前浏览器。 */ view: TestRecording
  /** 浏览器正处理命令。 */ busy: boolean
}>()
/** 扫描不触发页面点击。 */
const emit = defineEmits<{ /** 请求读取当前页面。 */ scan: [] }>()
/** 文件名，不含扩展名。 */
const id = ref('page')
/** 当前编辑状态。 */
const source = ref<ElementSource>()
/** 本次提交或读取结果。 */
const message = ref('')
/** 冲突时保留原文用于手动比较。 */
const previous = ref('')
/** 只允许一个读取或保存操作。 */
const pending = ref(false)
/** 卸载后忽略返回。 */
const controller = new AbortController()
onScopeDispose(() => controller.abort())
watch(id, () => {
  source.value = undefined
  message.value = ''
  previous.value = ''
})
/** 读取文件、从当前扫描生成差异或写入草稿。失败时不丢失编辑。
 * @param merge 是否合并当前候选。
 * @param save 是否确认写入。
 * @param activate 是否同时启用。
 * @returns 任务结束，错误留在面板。
 */
async function update(merge = false, save = false, activate = false): Promise<void> {
  if (pending.value) return
  pending.value = true
  const signal = controller.signal
  try {
    const key = { id: id.value, projectId: props.view.projectId }
    const old = source.value
    const next = await testing.elements(
      {
        ...(merge || save ? old : {}),
        ...key,
        recordingId: merge ? props.view.id : undefined,
        save,
        activate
      },
      signal
    )
    if (signal.aborted) return
    if (!save && old && old.text !== next.text) previous.value = old.text
    source.value = next
    message.value = save
      ? activate
        ? '已保存并生效，已有报告保留原定位'
        : '草稿已保存'
      : merge
        ? '请核对下方差异和引用范围'
        : next.changed
          ? '检测到外部修改，请核对后再保存'
          : '已读取，扫描或点选后可合并候选'
  } catch (reason) {
    if (!signal.aborted) message.value = reason instanceof Error ? reason.message : '元素库操作失败'
  } finally {
    if (!signal.aborted) pending.value = false
  }
}
</script>
<template>
  <details class="min-w-0 rounded-md border p-3 text-sm">
    <summary class="cursor-pointer font-medium">页面元素库 · YAML V2</summary>
    <div class="mt-3 grid min-w-0 gap-2">
      <label>页面 ID<Input v-model.trim="id" :disabled="pending" /></label>
      <div class="testing-actions">
        <Button size="sm" variant="outline" :disabled="pending || !id" @click="update()"
          >读取元素库</Button
        >
        <Button size="sm" variant="outline" :disabled="busy || pending" @click="emit('scan')"
          >扫描当前页</Button
        >
        <Button
          size="sm"
          :disabled="busy || pending || !source || !view.targets.length"
          @click="update(true)"
          >合并候选（{{ view.targets.length }}）</Button
        >
      </div>
      <p role="status" class="break-words">{{ message }}</p>
      <template v-if="source">
        <p class="text-muted-foreground">
          使用 @{{ id }}.控件ID 引用。扫描限当前视口，只合并唯一可操作的目标。
        </p>
        <p v-for="change in source.comparison" :key="change">{{ change }}</p>
        <details v-if="previous">
          <summary>比较修改前的内容</summary>
          <pre class="max-h-52 overflow-auto">{{ previous }}</pre>
        </details>
        <details v-if="source.current">
          <summary>生效版本</summary>
          <pre class="max-h-52 overflow-auto">{{ source.current }}</pre>
        </details>
        <textarea
          v-model="source.text"
          aria-label="元素 YAML"
          spellcheck="false"
          rows="12"
          class="w-full min-w-0 rounded-md border bg-background p-2 font-mono text-xs"
          :disabled="pending"
        />
        <p>影响范围：{{ source.references.join('、') || '暂无引用' }}</p>
        <div class="testing-actions">
          <Button size="sm" variant="outline" :disabled="pending" @click="update(false, true)"
            >保存元素草稿</Button
          >
          <Button size="sm" :disabled="pending" @click="update(false, true, true)"
            >确认元素生效</Button
          >
        </div>
      </template>
    </div>
  </details>
</template>
