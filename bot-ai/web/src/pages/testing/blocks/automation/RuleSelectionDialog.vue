<script setup lang="ts">
/** 自动运行私有区块。以固定规则预览变更范围和候选理由，无执行副作用。 */
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'
import { testing } from '@/services/testing'
import type { TestRule, TestRunSelection } from '@/services/testing-types'

/** 已保存规则决定固定套件及环境。 */
const props = defineProps<{ /** 当前选中的规则，未打开时为空。 */ rule?: TestRule }>()
/** 关闭后清除当前规则。 */
const emit = defineEmits<{ /** 返回自动运行页面。 */ close: [] }>()
/** 每行一个明确的模块或文件路径。 */
const changes = ref('')
/** 当前预览结果。 */
const preview = shallowRef<TestRunSelection>()
/** 查询失败提示。 */
const error = ref('')
/** 当前是否正在计算。 */
const pending = ref(false)
/** 与本次打开规则相绑定的查询。 */
let active: AbortController | undefined
onScopeDispose(() => active?.abort())

watch(
  () => props.rule?.id,
  () => {
    active?.abort()
    pending.value = false
    changes.value = ''
    preview.value = undefined
    error.value = ''
  }
)

/** 提交人员选择的变更说明，显示后端实际清单。 */
async function inspect(): Promise<void> {
  if (!props.rule || pending.value) return
  const request = new AbortController()
  active = request
  error.value = ''
  preview.value = undefined
  pending.value = true
  try {
    const found = await testing.previewSelection(
      props.rule.id,
      changes.value
        .split('\n')
        .map((value) => value.trim())
        .filter(Boolean),
      request.signal
    )
    if (!request.signal.aborted) preview.value = found
  } catch (reason) {
    if (!request.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '无法计算选测范围。'
  } finally {
    if (!request.signal.aborted) pending.value = false
  }
}
</script>

<template>
  <Dialog :open="!!rule" @update:open="!$event && emit('close')">
    <DialogContent class="max-h-[88dvh] max-w-[600px] overflow-y-auto">
      <DialogTitle>预览选测范围</DialogTitle>
      <DialogDescription>{{ rule?.name }}</DialogDescription>
      <form class="testing-dialog-body" @submit.prevent="inspect">
        <label class="testing-field"
          >变更模块或文件<Textarea
            v-model="changes"
            rows="4"
            maxlength="4000"
            placeholder="每行一项，例如 src/components/ConfirmDialog.vue"
        /></label>
        <p v-if="error" class="text-xs text-danger" role="alert">{{ error }}</p>
        <article v-if="preview" class="testing-panel">
          <h3>{{ preview.full ? '完整套件' : '建议执行清单' }}</h3>
          <div v-for="(item, index) in preview.items" :key="index" class="testing-panel-row">
            <div>
              <p>{{ item.name }} · {{ item.version ? 'V' + item.version : '当前脚本' }}</p>
              <p class="testing-muted">{{ item.reason }}</p>
            </div>
          </div>
        </article>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" @click="emit('close')">关闭</Button>
          <Button size="sm" type="submit" :disabled="pending">{{
            pending ? '正在核对…' : '查看推荐'
          }}</Button>
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
