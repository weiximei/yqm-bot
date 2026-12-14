<script setup lang="ts">
/** 用例私有步骤弹窗。受控 open 切换时复制 step，保存后通过 save 交付独立副本。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  TestAction,
  TestLocator,
  TestOptionMatch,
  TestPhase,
  type TestStep
} from '@/services/testing-types'
import { actionLabel, newStep, phaseLabel } from '../../presentation'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { locatorLabel } from '../recording/locatorPresentation'
import StepExtendedFields from './StepExtendedFields.vue'
/** 原步骤，未传入时创建默认草稿。 */
const props = defineProps<{ /** 打开时复制的当前步骤。 */ step?: TestStep }>()
/** 交给用例编辑器替换步骤。 */
const emit = defineEmits<{ /** 新步骤数据。 */ save: [value: TestStep] }>()
/** 控制弹窗状态。 */
const open = defineModel<boolean>('open', { required: true })
/** 各动作共享编辑草稿。 */
const draft = ref<TestStep>(newStep())
/** 条件和循环的内容在 YAML 中编辑，表单保留已经写入的步骤块。 */
const availableActions = computed(() =>
  Object.values(TestAction).filter(
    (action) =>
      action === draft.value.action || ![TestAction.If, TestAction.Repeat].includes(action)
  )
)
/** 此动作是否显示页面定位。 */
const needsTarget = computed(
  () =>
    ![
      TestAction.Open,
      TestAction.Reload,
      TestAction.HTTPStatus,
      TestAction.HTTPRequest,
      TestAction.URLEquals,
      TestAction.If,
      TestAction.Repeat
    ].includes(draft.value.action)
)
/** 允许使用当前标签页或区域而省略目标的动作。 */
const targetOptional = computed(() =>
  [TestAction.Screenshot, TestAction.Press, TestAction.Scroll].includes(draft.value.action)
)
/** 语义步骤可核对父区域与标签页约束。 */
const hasSemanticScope = computed(
  () =>
    !!draft.value.scopeLocator ||
    [TestLocator.Role, TestLocator.Label, TestLocator.CSS, TestLocator.XPath].includes(
      draft.value.locator ?? TestLocator.TestID
    )
)
/** 此动作需要的值语义。 */
const valueLabel = computed(() => {
  switch (draft.value.action) {
    case TestAction.Open:
    case TestAction.HTTPStatus:
    case TestAction.HTTPRequest:
      return '站内相对路径'
    case TestAction.URLEquals:
      return '预期页面路径'
    case TestAction.TextEquals:
    case TestAction.ValueEquals:
    case TestAction.AttributeEquals:
      return '预期文本'
    case TestAction.Fill:
      return '输入值'
    case TestAction.SelectOption:
      return draft.value.optionBy === TestOptionMatch.Label ? '选项显示文字' : '选项值（value）'
    case TestAction.Press:
      return '按键或组合键'
    case TestAction.Upload:
      return '夹具文件名'
    case TestAction.Download:
      return '预期文件名（可选）'
    default:
      return ''
  }
})

/** 切换动作时去掉默认导航路径，下载文件名保持可选。
 * @param event 动作选择框的变更事件。
 */
function changeAction(event: Event): void {
  const action = (event.target as HTMLSelectElement).value as TestAction
  const current = draft.value
  const value =
    action === TestAction.Download || (current.action === TestAction.Open && current.value === '/')
      ? ''
      : current.value
  draft.value = { ...current, action, value }
}
/** 保存当前步骤，并清除与所选动作或定位策略无关的字段。 */
function save(): void {
  const value = { ...draft.value }
  if (value.locator !== TestLocator.Role) value.role = undefined
  if (value.scopeLocator !== TestLocator.Role) value.scopeRole = undefined
  if (!value.scope) {
    value.scopeLocator = undefined
    value.scopeRole = undefined
  }
  if (value.action === TestAction.ManualInput) {
    value.value = ''
    value.output = ''
  }
  if (value.action !== TestAction.SelectOption) value.optionBy = undefined
  if (value.action !== TestAction.Download) {
    value.expectedSHA256 = undefined
    value.expectedDownloadText = undefined
  }
  if (value.action !== TestAction.Drag) value.destination = undefined
  if (value.action !== TestAction.AttributeEquals) value.attribute = undefined
  if (value.action !== TestAction.CountEquals) value.count = undefined
  if (value.action !== TestAction.Scroll) {
    value.scrollX = undefined
    value.scrollY = undefined
  }
  if (value.action !== TestAction.HTTPRequest) {
    value.method = undefined
    value.body = undefined
    value.jsonPath = undefined
    value.expectedJSON = undefined
  }
  if (value.action !== TestAction.If) {
    value.condition = undefined
    value.elseSteps = undefined
  }
  if (value.action !== TestAction.Repeat) value.times = undefined
  if (value.action !== TestAction.Repeat && value.action !== TestAction.If) value.steps = undefined
  emit('save', value)
  open.value = false
}

watch(open, (visible) => {
  if (visible) {
    const step = props.step ?? newStep()
    draft.value = {
      ...step,
      locator: step.locator ?? TestLocator.TestID,
      optionBy: step.optionBy ?? TestOptionMatch.Value
    }
  }
})
</script>
<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[88dvh] max-w-[466px] overflow-auto">
      <DialogTitle>用例步骤与断言</DialogTitle>
      <DialogDescription
        >页面动作会在真实 Chromium
        中执行。点击等交互动作需在指定区域定位到唯一目标。</DialogDescription
      >
      <form class="testing-dialog-body" @submit.prevent="save">
        <label class="testing-field">步骤名称<Input v-model="draft.name" required /></label>
        <label class="testing-field"
          >阶段<select v-model="draft.phase" class="testing-select">
            <option v-for="phase in TestPhase" :key="phase" :value="phase">
              {{ phaseLabel[phase] }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >动作<select :value="draft.action" class="testing-select" @change="changeAction">
            <option v-for="action in availableActions" :key="action" :value="action">
              {{ actionLabel[action] }}
            </option>
          </select></label
        >
        <template v-if="needsTarget">
          <label class="testing-field">
            定位方式
            <select v-model="draft.locator" class="testing-select">
              <option v-for="strategy in TestLocator" :key="strategy" :value="strategy">
                {{ locatorLabel[strategy] }}
              </option>
            </select>
          </label>
          <label class="testing-field"
            >定位标识 · {{ locatorLabel[draft.locator ?? TestLocator.TestID]
            }}<Input v-model="draft.target" :required="!targetOptional"
          /></label>
          <label v-if="draft.locator === TestLocator.Role" class="testing-field"
            >可访问角色<Input v-model="draft.role" required placeholder="button"
          /></label>
          <label v-if="!hasSemanticScope" class="testing-field"
            >父区域 · data-testid<Input v-model="draft.scope" placeholder="可选，限制定位范围"
          /></label>
          <template v-else>
            <label class="testing-field"
              >父区域定位方式<select v-model="draft.scopeLocator" class="testing-select">
                <option :value="undefined">data-testid</option>
                <option v-for="strategy in TestLocator" :key="strategy" :value="strategy">
                  {{ locatorLabel[strategy] }}
                </option>
              </select></label
            >
            <label class="testing-field"
              >父区域<Input v-model="draft.scope" placeholder="可选，留空表示整个页面"
            /></label>
            <label
              v-if="draft.scopeLocator === TestLocator.Role && draft.scope"
              class="testing-field"
              >父区域角色<Input v-model="draft.scopeRole" required placeholder="region"
            /></label>
            <label class="testing-field"
              >标签页路径<Input v-model="draft.pagePath" placeholder="可选，例如 /orders"
            /></label>
            <p v-if="draft.frames?.length" class="testing-muted">
              同源框架 · {{ draft.frames.join(' → ') }}
            </p>
          </template>
        </template>
        <label v-if="draft.action === TestAction.SelectOption" class="testing-field">
          选项匹配方式
          <select v-model="draft.optionBy" class="testing-select">
            <option :value="TestOptionMatch.Value">选项值（value）</option>
            <option :value="TestOptionMatch.Label">显示文字</option>
          </select>
        </label>
        <label v-if="valueLabel" class="testing-field"
          >{{ valueLabel
          }}<Input
            v-model="draft.value"
            :required="
              [
                TestAction.Open,
                TestAction.HTTPStatus,
                TestAction.HTTPRequest,
                TestAction.URLEquals,
                TestAction.Press,
                TestAction.Upload
              ].includes(draft.action)
            "
        /></label>
        <div v-if="draft.action === TestAction.Fill" class="testing-actions">
          <Button size="xs" variant="outline" @click="draft.value = '{{credential.username}}'"
            >引用测试账号</Button
          >
          <Button size="xs" variant="outline" @click="draft.value = '{{credential.password}}'"
            >引用测试密码</Button
          >
        </div>
        <p v-if="draft.action === TestAction.ManualInput" class="testing-muted">
          运行会暂停在此步骤。用户在浏览器观察面板填写后，下一步骤继续执行。
        </p>
        <label
          v-if="[TestAction.HTTPStatus, TestAction.HTTPRequest].includes(draft.action)"
          class="testing-field"
          >预期 HTTP 状态码<Input
            :model-value="draft.expectedStatus ?? 200"
            type="number"
            :min="100"
            :max="599"
            @update:model-value="draft.expectedStatus = Number($event)"
        /></label>
        <label v-if="draft.action === TestAction.Read" class="testing-field"
          >本轮输出名称<Input v-model="draft.output" required placeholder="例如 orderId"
        /></label>
        <StepExtendedFields v-model="draft" />
        <footer class="testing-dialog-actions">
          <Button variant="outline" size="sm" @click="open = false"
            ><TestingActionIcon name="cancel" />取消</Button
          ><Button type="submit" size="sm"><TestingActionIcon name="save" />保存步骤</Button>
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
