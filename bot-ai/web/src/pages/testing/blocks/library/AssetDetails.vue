<script setup lang="ts">
/** 用例库私有资产基本信息表单。共享受控定义，字段编辑以新对象回传，不保存文件。 */
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import type { TestDefinition } from '@/services/testing-types'

defineProps<{
  /** 主页面宽屏下使用两列，参数侧栏始终单列。 */ spacious?: boolean
}>()
/** 父级当前编辑的定义，步骤和环节保持原有引用。 */
const definition = defineModel<TestDefinition>({ required: true })

/** 更新一个基本信息字段，保持源文仍由父级同步。
 * @param field 更新的基本信息字段。
 * @param value 输入组件返回的值。
 */
function update(field: 'name' | 'module' | 'goal' | 'dependencies', value: string | number): void {
  const text = String(value)
  definition.value = {
    ...definition.value,
    [field]:
      field === 'dependencies'
        ? [
            ...new Set(
              text
                .split(/[,，]/)
                .map((part) => part.trim())
                .filter(Boolean)
            )
          ]
        : text
  }
}
</script>

<template>
  <div class="grid min-w-0 gap-3" :class="{ 'sm:grid-cols-2': spacious }">
    <label class="testing-field"
      >名称<Input
        :model-value="definition.name"
        maxlength="100"
        @update:model-value="update('name', $event)"
    /></label>
    <label class="testing-field"
      >所属模块<Input
        :model-value="definition.module"
        @update:model-value="update('module', $event)"
    /></label>
    <label class="testing-field"
      >测试目标<Textarea
        :model-value="definition.goal"
        rows="2"
        placeholder="明确本次需要验证的行为和预期"
        @update:model-value="update('goal', $event)"
    /></label>
    <label class="testing-field"
      >共享依赖<Input
        :model-value="definition.dependencies.join(', ')"
        placeholder="多个值以逗号分隔"
        @update:model-value="update('dependencies', $event)"
    /></label>
  </div>
</template>
