<script setup lang="ts">
/** 私有自动运行页面和规则浮层。套件及环境均绑定已保存记录。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  AssetKind,
  TestTrigger,
  TestViewport,
  type TestAsset,
  type TestDevelopmentTask,
  type TestProject,
  type TestRule
} from '@/services/testing-types'
import { currentDefinition, testDate, triggerLabel, viewportLabel } from '../../presentation'
import RuleSelectionDialog from './RuleSelectionDialog.vue'
/** 当前项目、回归套件及已保存配置。 */
const props = defineProps<{
  /** 当前项目。 */ project?: TestProject
  /** 同项目所有资产。 */ assets: TestAsset[]
  /** 本项目的自动规则。 */ rules: TestRule[]
  /** 本项目可关联的开发任务。 */ tasks: TestDevelopmentTask[]
  /** 请求正在保存。 */ busy: boolean
  /** 接口失败提示。 */ error: string
}>()
/** 自动规则保存意图。 */
const emit = defineEmits<{ /** 新建或更新规则。 */ save: [value: TestRule] }>()
/** 规则弹窗是否显示，提交成功由父级关闭。 */
const open = defineModel<boolean>('open', { required: true })
/** 自动规则可用的触发方式。 */
const triggers = [TestTrigger.Schedule, TestTrigger.Deployment, TestTrigger.CI] as const
/** 筛出已保存且属于该项目的套件。 */
const suites = computed(() =>
  props.assets.filter((item) => item.kind === AssetKind.Suite && currentDefinition(item))
)
/** 在当前弹窗中编辑的独立副本。 */
const draft = ref<TestRule>()
/** 进入只读变更选测预览的固定规则。 */
const previewRule = ref<TestRule>()
/** 已选的当前套件。 */
const asset = computed(() => suites.value.find((item) => item.id === draft.value?.start.assetId))

/** 编辑已保存配置或打开新建规则。
 * @param value 既有规则，可空。
 */
function edit(value?: TestRule): void {
  if (!props.project) return
  draft.value = value
    ? { ...value, taskId: value.taskId ?? '', start: { ...value.start } }
    : {
        id: '',
        name: '',
        enabled: true,
        trigger: TestTrigger.Schedule,
        interval: 60,
        lastRun: '',
        taskId: '',
        start: {
          projectId: props.project.id,
          assetId: suites.value[0]?.id ?? '',
          version: 0,
          current: true,
          environmentId: props.project.environments[0]?.id ?? '',
          viewport: TestViewport.Desktop,
          parameters: {}
        }
      }
  open.value = true
}

/** 任务关联确定该规则部署环境，取消选择时保留当前环境。 */
function chooseTask(): void {
  if (!draft.value) return
  const task = props.tasks.find(({ id }) => id === draft.value?.taskId)
  if (task) draft.value.start.environmentId = task.environmentId
}

/** 定时回归保存套件身份，部署和 CI 可以关联开发任务。 */
function chooseTrigger(): void {
  if (draft.value?.trigger === TestTrigger.Schedule) draft.value.taskId = ''
}

/** 确认规则配置，由页面返回结果。 */
function submit(): void {
  if (draft.value)
    emit('save', {
      ...draft.value,
      start: { ...draft.value.start, version: 0, current: true },
      interval: draft.value.trigger === TestTrigger.Schedule ? Number(draft.value.interval) : 0,
      lastRun: draft.value.lastRun || '0001-01-01T00:00:00Z'
    })
}
</script>
<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>自动运行</h2>
        <p>配置部署、CI 和定时自动回归，按受影响模块查看选测依据。</p>
      </div>
      <Button size="sm" :disabled="!project" @click="edit()">
        <TestingActionIcon name="add" />新建自动运行规则
      </Button>
    </header>
    <article class="testing-panel">
      <div class="testing-panel-heading">
        <h3>自动运行规则</h3>
        <span class="testing-muted">{{ rules.length }} 项</span>
      </div>
      <p v-if="!rules.length" class="testing-empty">
        暂无自动规则。请先配置测试环境并保存回归套件。
      </p>
      <div v-for="rule in rules" :key="rule.id" class="testing-panel-row">
        <div>
          <strong>{{ rule.name }}</strong>
          <p class="testing-muted">
            {{ triggerLabel[rule.trigger] }} · {{ rule.enabled ? '已启用' : '已关闭' }} · 最近触发
            {{ testDate(rule.lastRun) }}
            <span v-if="rule.taskId">
              · {{ tasks.find(({ id }) => id === rule.taskId)?.name || '关联开发任务' }}</span
            >
          </p>
        </div>
        <div class="testing-actions">
          <Button
            v-if="rule.trigger !== TestTrigger.Schedule"
            size="sm"
            variant="ghost"
            @click="previewRule = rule"
            >预览选测</Button
          >
          <Button size="sm" variant="outline" @click="edit(rule)">
            <TestingActionIcon name="edit" />编辑规则
          </Button>
        </div>
      </div>
    </article>
    <article class="testing-panel">
      <h3>变更选测</h3>
      <p class="testing-muted mt-2">
        部署或本机 CI 可提交修改的模块和共享依赖。匹配依据写入运行报告，没有匹配时运行完整套件。
      </p>
    </article>
  </section>
  <RuleSelectionDialog :rule="previewRule" @close="previewRule = undefined" />
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[88dvh] max-w-[596px] overflow-auto">
      <DialogTitle>自动运行规则</DialogTitle
      ><DialogDescription>每次触发时运行所选套件及其成员的当前脚本。</DialogDescription>
      <form v-if="draft" class="testing-dialog-body" @submit.prevent="submit">
        <label class="testing-field">规则名称<Input v-model="draft.name" required /></label>
        <label class="testing-field"
          >触发方式<select v-model="draft.trigger" class="testing-select" @change="chooseTrigger">
            <option v-for="trigger in triggers" :key="trigger" :value="trigger">
              {{ triggerLabel[trigger] }}
            </option>
          </select></label
        >
        <label v-if="draft.trigger === TestTrigger.Schedule" class="testing-field"
          >定时周期（分钟）<Input
            v-model="draft.interval"
            type="number"
            :min="1"
            :max="43200"
            required
        /></label>
        <label v-else class="testing-field"
          >开发任务<select v-model="draft.taskId" class="testing-select" @change="chooseTask">
            <option value="">独立回归</option>
            <option v-for="task in tasks" :key="task.id" :value="task.id">{{ task.name }}</option>
          </select></label
        >
        <label class="testing-field"
          >回归套件<select v-model="draft.start.assetId" class="testing-select" required>
            <option value="" disabled>没有已保存套件</option>
            <option v-for="item in suites" :key="item.id" :value="item.id">
              {{ currentDefinition(item)?.name }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >测试环境<select
            v-model="draft.start.environmentId"
            class="testing-select"
            :disabled="!!draft.taskId"
            required
          >
            <option value="" disabled>没有已配置环境</option>
            <option v-for="item in project?.environments" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >视口<select v-model="draft.start.viewport" class="testing-select">
            <option v-for="item in TestViewport" :key="item" :value="item">
              {{ viewportLabel[item] }}
            </option>
          </select></label
        >
        <label class="flex items-center gap-2 text-sm"
          >启用规则<Switch v-model="draft.enabled"
        /></label>
        <p
          v-if="draft.id && draft.trigger !== TestTrigger.Schedule"
          class="testing-muted wrap-break-word"
        >
          本机触发接口 /api/v1/testing/rules/{{ draft.id }}/trigger
        </p>
        <p v-if="error" class="text-xs text-danger" role="alert">{{ error }}</p>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" @click="open = false"
            ><TestingActionIcon name="cancel" />取消</Button
          ><Button size="sm" type="submit" :disabled="busy || !asset || !draft.start.environmentId"
            ><TestingActionIcon name="save" />保存规则</Button
          >
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
