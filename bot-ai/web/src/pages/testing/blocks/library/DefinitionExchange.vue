<script setup lang="ts">
/** 用例库私有定义交换区。项目切换时释放请求，导入只允许确认当前预检内容。 */
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { testing } from '@/services/testing'
import type { TestProject, DefinitionPreview } from '@/services/testing-types'
/** 当前项目和可绑定的环境。 */
const props = defineProps<{ /** 目标项目。 */ project: TestProject }>()
/** 写入成功后通知工作台刷新索引。 */
const emit = defineEmits<{ /** 已创建新定义。 */ refresh: [] }>()
/** 仅在本地编辑的可移植文件包。 */
const text = ref('')
/** 目标环境，必须由用户选择。 */
const environmentId = ref('')
/** 预览令牌仅对本次定义与环境有效。 */
const preview = shallowRef<DefinitionPreview>()
/** 提交期间禁止改动预览依据。 */
const busy = ref(false)
/** 结果与失败提示。 */
const message = ref('')
/** 卸载时释放本机请求。 */
const lifetime = new AbortController()
onScopeDispose(() => lifetime.abort())
watch(
  [text, environmentId],
  () => {
    preview.value = undefined
    message.value = ''
  },
  { flush: 'sync' }
)
/** 执行一次导出、预览或明确确认的导入。
 * @param exporting 是否读取当前正式定义。
 * @param confirm 是否使用原预览令牌保存。
 * @returns 失败保留原文并展示冲突。
 */
async function exchange(exporting = false, confirm = false): Promise<void> {
  if (busy.value || (confirm && !preview.value?.token)) return
  busy.value = true
  try {
    const result = await testing.definitions(
      props.project.id,
      environmentId.value,
      exporting ? '' : text.value,
      confirm ? preview.value?.token : undefined,
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    text.value = result.text
    preview.value = result
    message.value = result.imported
      ? '已导入，计划默认关闭，请核对任务断言和本机设置。'
      : exporting
        ? '已导出当前定义。复制前请检查手填文本和注释中的敏感内容。'
        : '预检通过，确认后在当前项目创建新定义。'
    if (result.imported) emit('refresh')
  } catch (reason) {
    if (!lifetime.signal.aborted) {
      preview.value = undefined
      message.value = reason instanceof Error ? reason.message : '无法核对定义包'
    }
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}
</script>
<template>
  <details class="min-w-0 rounded-lg border p-3 text-sm">
    <summary class="cursor-pointer font-medium">导入与导出测试定义</summary>
    <div class="mt-3 grid min-w-0 gap-3">
      <p class="text-muted-foreground">
        复制项目的正式 YAML 或粘贴待导入的定义包。登录态、历史报告和启用权限留在原项目。
      </p>
      <textarea
        v-model="text"
        class="min-w-0 rounded-md border bg-background p-3 font-mono text-xs"
        rows="10"
        spellcheck="false"
        :disabled="busy"
        aria-label="测试定义包 YAML"
      />
      <div class="testing-actions">
        <Button size="sm" variant="outline" :disabled="busy || !!text" @click="exchange(true)"
          >导出当前定义</Button
        >
        <Button size="sm" variant="ghost" :disabled="busy || !text" @click="text = ''"
          >清空输入</Button
        >
        <select
          v-model="environmentId"
          aria-label="导入目标环境"
          class="testing-select"
          :disabled="busy"
        >
          <option disabled value="">选择本机目标环境</option>
          <option v-for="env in project.environments" :key="env.id" :value="env.id">
            {{ env.name }}
          </option>
        </select>
        <Button
          size="sm"
          variant="outline"
          :disabled="busy || !text || !environmentId"
          @click="exchange()"
          >预检导入</Button
        >
        <Button v-if="preview?.token" size="sm" :disabled="busy" @click="exchange(false, true)"
          >确认导入</Button
        >
      </div>
      <p role="status" class="break-words">{{ message }}</p>
      <ul v-if="preview" class="max-h-48 overflow-auto font-mono text-xs">
        <li v-for="path in preview.paths" :key="path">{{ path }}</li>
      </ul>
    </div>
  </details>
</template>
