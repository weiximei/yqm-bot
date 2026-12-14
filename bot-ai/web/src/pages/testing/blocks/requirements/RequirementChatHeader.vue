<script setup lang="ts">
/** 需求会话的私有标题栏。受控模型随会话使用，标题、任务及测试点操作由工作区协调。 */
import { computed, useTemplateRef } from 'vue'
import { Button } from '@/components/ui/button'
import type { RequirementModelSelection } from '@/services/requirement-chat'
import RequirementIcon from './RequirementIcon.vue'
import RequirementModelMenu from './RequirementModelMenu.vue'

/** 当前会话与两种视口下的面板状态。 */
const props = defineProps<{
  /** 项目名称，用于会话上下文。 */ projectName: string
  /** 标题的实际显示值，空白会话由工作区传入默认标题。 */ title: string
  /** 是否已经提交过需求或回答。 */ started: boolean
  /** 已绑定的开发任务名称，未绑定为空。 */ taskName: string
  /** 当前会话的测试点总数。 */ count: number
  /** 宽屏面板是否展示。 */ panelOpen: boolean
  /** 窄屏的测试点浮层是否已打开。 */ narrowOpen: boolean
  /** 是否读取当前工作台的可用模型。 */ active: boolean
  /** 会话加载或写入时禁用会话操作。 */ disabled: boolean
}>()

/** 标题栏只发布操作，模型覆盖由当前会话持有。 */
const emit = defineEmits<{
  /** 打开已绑定的任务或选择新关联。 */ task: []
  /** 切换宽屏测试点。 */ points: []
  /** 打开窄屏测试点。 */ narrowPoints: []
  /** 浏览当前项目的会话历史。 */ history: []
  /** 创建当前项目下的空会话。 */ create: []
}>()

/** 公共模型浮层使用的当前会话覆盖，空连接沿用工作台默认。 */
const model = defineModel<RequirementModelSelection>({ required: true })
/** 宽屏测试点按钮在面板关闭后仍保留，用于恢复键盘焦点。 */
const pointsButton = useTemplateRef('pointsButton')
/** 控件可访问名称保留总数，首轮空白正文可省略视觉上的零。 */
const pointsLabel = computed(() => `测试点 ${props.count}`)

/** 从宽屏测试点关闭按钮返回标题栏入口。 */
function focusPoints(): void {
  if (pointsButton.value?.$el instanceof HTMLButtonElement)
    pointsButton.value.$el.focus({ preventScroll: true })
}

defineExpose({ focusPoints })
</script>

<template>
  <header class="requirement-toolbar">
    <div class="requirement-heading">
      <span class="requirement-symbol size-[30px]"><RequirementIcon name="sparkles" /></span>
      <div class="min-w-0">
        <h2 class="truncate text-base leading-6 font-medium" :title="title">{{ title }}</h2>
        <p class="truncate text-xs leading-[18px] text-muted-foreground">
          {{ projectName }} · {{ started ? '需求转测试' : '新会话' }}
        </p>
      </div>
    </div>
    <div class="requirement-toolbar-actions">
      <RequirementModelMenu v-model="model" :active="active" :disabled="disabled" />
      <Button
        class="requirement-toolbar-button"
        size="sm"
        variant="ghost"
        :disabled="disabled"
        :aria-label="taskName || '关联开发任务'"
        :title="taskName || '关联开发任务'"
        @click="emit('task')"
      >
        <RequirementIcon name="layers" />
        <span class="max-w-28 truncate">{{ taskName || '关联开发任务' }}</span>
      </Button>
      <Button
        ref="pointsButton"
        class="requirement-toolbar-button requirement-show-desktop"
        size="sm"
        :variant="panelOpen ? 'secondary' : 'ghost'"
        :aria-label="pointsLabel"
        :title="pointsLabel"
        :aria-expanded="panelOpen"
        aria-controls="requirement-docked-points"
        @click="emit('points')"
      >
        <RequirementIcon name="panel" />
        <span>{{ count ? pointsLabel : '测试点' }}</span>
      </Button>
      <Button
        class="requirement-toolbar-button requirement-show-mobile"
        size="sm"
        variant="ghost"
        :aria-label="pointsLabel"
        :title="pointsLabel"
        :aria-expanded="narrowOpen"
        aria-haspopup="dialog"
        @click="emit('narrowPoints')"
      >
        <RequirementIcon name="panel" />
        <span>{{ count ? pointsLabel : '测试点' }}</span>
      </Button>
      <Button
        class="requirement-toolbar-button"
        size="sm"
        variant="ghost"
        :disabled="disabled"
        aria-label="历史会话"
        title="历史会话"
        @click="emit('history')"
      >
        <RequirementIcon name="history" /><span>历史会话</span>
      </Button>
      <Button
        class="requirement-toolbar-button"
        size="sm"
        variant="secondary"
        :disabled="disabled"
        aria-label="新建会话"
        title="新建会话"
        @click="emit('create')"
      >
        <RequirementIcon name="plus" /><span>新建会话</span>
      </Button>
    </div>
  </header>
</template>
