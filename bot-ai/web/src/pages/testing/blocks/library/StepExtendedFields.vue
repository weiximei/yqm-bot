<script setup lang="ts">
/** 用例步骤弹窗私有字段。通过受控 modelValue 接收步骤，字段变化时交回独立草稿。 */
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { TestAction, TestRequestMethod, type TestStep } from '@/services/testing-types'

/** 当前草稿，由上层统一保存。 */
const step = defineModel<TestStep>({ required: true })

/** 应用表单字段，保留原步骤的其他内容。
 * @param fields 当前输入对应的字段及值。
 */
function patch(fields: Partial<TestStep>): void {
  step.value = { ...step.value, ...fields }
}
</script>

<template>
  <label v-if="step.action === TestAction.Drag" class="testing-field">
    拖拽目标
    <Input
      :model-value="step.destination"
      required
      placeholder="沿用源的定位方式和父区域"
      @update:model-value="patch({ destination: String($event) })"
    />
  </label>
  <template v-if="step.action === TestAction.Scroll">
    <label class="testing-field"
      >横向像素<Input
        :model-value="step.scrollX ?? 0"
        type="number"
        @update:model-value="patch({ scrollX: Number($event) })"
    /></label>
    <label class="testing-field"
      >纵向像素<Input
        :model-value="step.scrollY ?? 0"
        type="number"
        @update:model-value="patch({ scrollY: Number($event) })"
    /></label>
  </template>
  <label v-if="step.action === TestAction.AttributeEquals" class="testing-field">
    HTML 属性名
    <Input
      :model-value="step.attribute"
      required
      placeholder="例如 aria-expanded"
      @update:model-value="patch({ attribute: String($event) })"
    />
  </label>
  <label v-if="step.action === TestAction.CountEquals" class="testing-field">
    预期匹配数量
    <Input
      :model-value="step.count"
      type="number"
      :min="0"
      required
      @update:model-value="patch({ count: $event === '' ? undefined : Number($event) })"
    />
  </label>
  <template v-if="step.action === TestAction.HTTPRequest">
    <label class="testing-field"
      >请求方法
      <select
        :value="step.method ?? TestRequestMethod.Get"
        class="testing-select"
        @change="patch({ method: ($event.target as HTMLSelectElement).value as TestRequestMethod })"
      >
        <option v-for="method in TestRequestMethod" :key="method" :value="method">
          {{ method }}
        </option>
      </select>
    </label>
    <label class="testing-field"
      >请求体 JSON<Textarea
        :model-value="step.body ?? ''"
        :rows="3"
        @update:model-value="patch({ body: String($event) })"
    /></label>
    <label class="testing-field"
      >响应 JSON Pointer<Input
        :model-value="step.jsonPath"
        placeholder="例如 /data/status，留空时比较整个响应"
        @update:model-value="patch({ jsonPath: String($event) })"
    /></label>
    <label class="testing-field"
      >预期 JSON<Textarea
        :model-value="step.expectedJSON ?? ''"
        :rows="2"
        placeholder="留空时只核对 HTTP 状态码"
        @update:model-value="patch({ expectedJSON: String($event) })"
    /></label>
  </template>
  <template v-if="step.action === TestAction.Download">
    <label class="testing-field">
      文件 SHA-256（可选）
      <Input
        :model-value="step.expectedSHA256"
        @update:model-value="patch({ expectedSHA256: String($event) })"
      />
    </label>
    <label class="testing-actions">
      <input
        type="checkbox"
        :checked="step.expectedDownloadText !== undefined"
        @change="
          patch({
            expectedDownloadText: ($event.target as HTMLInputElement).checked ? '' : undefined
          })
        "
      />
      校验完整文件文本
    </label>
    <label v-if="step.expectedDownloadText !== undefined" class="testing-field">
      预期文件文本
      <Textarea
        :model-value="step.expectedDownloadText"
        :rows="3"
        @update:model-value="patch({ expectedDownloadText: String($event) })"
      />
    </label>
  </template>
  <p
    v-if="step.action === TestAction.If || step.action === TestAction.Repeat"
    class="testing-muted"
  >
    条件和步骤块可在「编辑 YAML」中修改。
  </p>
  <p v-if="step.action === TestAction.Upload" class="testing-muted">
    文件名对应当前测试项目的 fixtures 目录。
  </p>
</template>
