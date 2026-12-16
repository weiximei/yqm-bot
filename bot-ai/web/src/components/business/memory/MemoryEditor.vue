<script setup lang="ts">
/** 记忆中心与待核对事项共用编辑区，草稿仅在组件内保存，父级确认成功后关闭。 */
import { onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  Action,
  SourcesSchema,
  memoryRead,
  type Option,
  type Entry,
  type Change
} from '@/services/memory'
/** 当前范围、待纠正版本和提交锁。 */
const props = defineProps<{
  /** 用户已选范围。 */ scope: string
  /** 为空时创建。 */ entry?: Entry
  /** 写入进行中。 */ busy: boolean
}>()
/** 取消或将完整草稿交给父级保存。 */
defineEmits<{ /** 放弃修改。 */ cancel: []; /** 经过确认的手动记忆。 */ save: [change: Change] }>()
/** 范围内唯一名称。 */
const title = ref(props.entry?.title ?? '')
/** 包含条件的完整内容。 */
const statement = ref(props.entry?.statement ?? '')
/** 可选来源引用。 */
const origin = ref('')
/** 用户显式加载的最近发言。 */
const choices = shallowRef<Option[]>()
/** 来源请求提示。 */
const status = ref('')
/** 离开表单立即取消历史查询。 */
const controller = new AbortController()
/** 按需读取近期已结算发言。
 * @returns 成功展示来源选择，失败保留手填能力。
 */
async function sources() {
  status.value = '读取中…'
  try {
    const data = await memoryRead('memory/sources', SourcesSchema, controller.signal)
    if (!controller.signal.aborted) {
      choices.value = data
      status.value = data.length ? '' : '暂无可选发言'
    }
  } catch {
    if (!controller.signal.aborted) status.value = '暂时无法读取来源'
  }
}
/** 只在用户选择后带入原发言，保留可编辑的内容。 */
function pick() {
  statement.value = choices.value?.find((v) => v.id === origin.value)?.label ?? ''
}
onScopeDispose(() => controller.abort())
</script>
<template>
  <form
    class="settings-card memory-box"
    @submit.prevent="
      $emit('save', {
        action: entry ? Action.Correct : Action.Create,
        entry,
        scope,
        title,
        statement,
        origin
      })
    "
  >
    <h3>{{ entry ? '纠正记忆' : '保存到所选范围' }}</h3>
    <template v-if="!entry">
      <Button
        v-if="!choices"
        variant="outline"
        size="sm"
        type="button"
        :disabled="busy || status === '读取中…'"
        @click="sources"
        >从最近发言选择</Button
      >
      <select v-else v-model="origin" aria-label="来源发言" :disabled="busy" @change="pick">
        <option value="">手动填写</option>
        <option v-for="item in choices" :key="item.id" :value="item.id">{{ item.label }}</option>
      </select>
      <p v-if="status" class="settings-caption">{{ status }}</p>
    </template>
    <Input
      v-model="title"
      required
      aria-label="记忆名称"
      placeholder="名称，例如「金额单位」"
      :disabled="busy"
    />
    <Textarea
      v-model="statement"
      required
      aria-label="记忆内容"
      :rows="4"
      placeholder="写清适用条件和完整规则"
      :disabled="busy"
    />
    <p class="settings-caption">
      请核对共享范围，避免保存密钥或隐私。来源仅保留引用，正文独立保存。
    </p>
    <div class="memory-row">
      <Button variant="ghost" type="button" :disabled="busy" @click="$emit('cancel')">取消</Button
      ><Button type="submit" :disabled="busy || !statement.trim() || !title.trim()"
        >保存记忆</Button
      >
    </div>
  </form>
</template>
