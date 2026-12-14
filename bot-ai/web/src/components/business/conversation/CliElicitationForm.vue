<script setup lang="ts">
/** 共用的 CLI 非敏感表单。使用 Go 投影的原始字段键和固定选项，用户提交或跳过由父级发给 Go。
 * @example <CliElicitationForm :form="question.form" @submit="submitForm" @skip="skipForm" />
 */
import { shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import {
  NativeFieldType,
  type NativeForm,
  type NativeFormAnswer,
  type NativeFormField,
  type NativeFieldValue
} from '@/services/native-form'

/** 表单仅存活于当前问题卡片。父级以问题 ID 重建实例。 */
const props = defineProps<{
  /** 已经过服务端和前端验证的表单。 */ form: NativeForm
  /** 当前服务请求正在结算时禁用交互。 */ busy?: boolean
}>()
/** 明确提交或拒绝本次表单。 */
const emit = defineEmits<{
  /** 使用原始字段键提交结构化答案。 */ submit: [values: NativeFormAnswer]
  /** 跳过整份表单，无载荷。 */ skip: []
}>()
/** 用户填写的值只保存在当前表单，未填的可选字段不发送。 */
const draft = shallowRef<NativeFormAnswer>(
  Object.fromEntries(
    props.form.fields.flatMap((field) =>
      field.default === undefined ? [] : [[field.id, field.default]]
    )
  )
)

/** 读取某个字段的自有值，未填写时为空。
 * @param field 当前字段。
 * @returns 已填值或缺省。
 */
function fieldValue(field: NativeFormField): NativeFieldValue | undefined {
  return Object.hasOwn(draft.value, field.id) ? draft.value[field.id] : undefined
}

/** 写入或清空明确编辑的字段。
 * @param field 当前字段。
 * @param value 当前输入，空引用移除此字段。
 */
function setField(field: NativeFormField, value: NativeFieldValue | undefined): void {
  const next = { ...draft.value }
  if (value === undefined) delete next[field.id]
  else
    Object.defineProperty(next, field.id, {
      value,
      writable: true,
      enumerable: true,
      configurable: true
    })
  draft.value = next
}

/** 将选项控件索引转换回 CLI 的字符串或布尔值。
 * @param field 当前单选字段。
 * @param event 原生选择事件。
 */
function choose(field: NativeFormField, event: Event): void {
  if (!(event.target instanceof HTMLSelectElement)) return
  const index = event.target.value
  setField(
    field,
    index === ''
      ? undefined
      : field.type === NativeFieldType.Boolean
        ? index === '1'
        : field.options?.[Number(index)]?.value
  )
}

/** 计算当前单选控件的索引，保留值为空字符串的真实选项。
 * @param field 当前字段。
 * @returns 选项索引，未选时为空。
 */
function selectedIndex(field: NativeFormField): string {
  const value = fieldValue(field)
  if (typeof value === 'boolean') return value ? '1' : '0'
  const index = field.options?.findIndex((option) => option.value === value) ?? -1
  return index < 0 ? '' : String(index)
}

/** 返回当前多选控件中已有的选项。
 * @param field 当前字段。
 * @returns 已选原始值，没有选择时为空数组。
 */
function selections(field: NativeFormField): string[] {
  const value = fieldValue(field)
  return Array.isArray(value) ? value : []
}

/** 更新多选值，并保留用户主动清空的空列表。
 * @param field 当前字段。
 * @param option CLI 的选项值。
 * @param checked 本次是否选中。
 */
function toggle(field: NativeFormField, option: string, checked: boolean): void {
  const items = selections(field).filter((value) => value !== option)
  setField(field, checked ? [...items, option] : items)
}

/** 将简单输入的值转换成字段的 JSON 类型。
 * @param field 当前文本或数值字段。
 * @param value 输入组件发出的受控值。
 */
function typeValue(field: NativeFormField, value: string | number): void {
  if (field.type === NativeFieldType.String) setField(field, String(value))
  else setField(field, value === '' || !Number.isFinite(Number(value)) ? undefined : Number(value))
}

/** 取原生可编辑控件支持的值，避免将其他 JSON 类型传给输入组件。
 * @param field 当前输入字段。
 * @returns 要展示的文字或数字，未填时为空。
 */
function inputValue(field: NativeFormField): string | number {
  const value = fieldValue(field)
  return typeof value === 'string' || typeof value === 'number' ? value : ''
}
</script>

<template>
  <form class="grid gap-3" @submit.prevent="emit('submit', draft)">
    <fieldset
      v-for="field in form.fields"
      :key="field.id"
      :disabled="busy"
      class="grid min-w-0 gap-1.5"
    >
      <legend class="text-xs font-medium">
        {{ field.title }} <span v-if="field.required" aria-label="必填">*</span>
      </legend>
      <p v-if="field.description" class="text-xs text-muted-foreground">{{ field.description }}</p>
      <template v-if="field.type === NativeFieldType.Array">
        <label
          v-for="option in field.options"
          :key="option.value"
          class="flex items-center gap-2 text-xs"
        >
          <Checkbox
            :model-value="selections(field).includes(option.value)"
            @update:model-value="(checked) => toggle(field, option.value, checked === true)"
          />
          {{ option.title || option.value }}
        </label>
      </template>
      <select
        v-else-if="field.type === NativeFieldType.Boolean || field.options?.length"
        class="min-w-0 rounded-md border border-input bg-muted px-2 py-1 text-sm focus-visible:outline-ring"
        :aria-label="field.title"
        :required="field.required"
        :value="selectedIndex(field)"
        @change="choose(field, $event)"
      >
        <option value="">请选择</option>
        <template v-if="field.type === NativeFieldType.Boolean">
          <option value="1">是</option>
          <option value="0">否</option>
        </template>
        <option v-for="(option, index) in field.options" :key="option.value" :value="String(index)">
          {{ option.title || option.value }}
        </option>
      </select>
      <Input
        v-else
        :aria-label="field.title"
        :required="field.required"
        :model-value="inputValue(field)"
        :type="field.type === NativeFieldType.String ? 'text' : 'number'"
        :step="field.type === NativeFieldType.Integer ? '1' : 'any'"
        @update:model-value="(value) => typeValue(field, value)"
      />
    </fieldset>
    <div class="flex flex-wrap gap-2">
      <Button type="submit" size="sm" :disabled="busy">提交表单</Button>
      <Button type="button" size="sm" variant="outline" :disabled="busy" @click="emit('skip')"
        >跳过</Button
      >
    </div>
  </form>
</template>
