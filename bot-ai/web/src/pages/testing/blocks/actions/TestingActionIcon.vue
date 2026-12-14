<script setup lang="ts">
/**
 * AI 测试工作台私有按钮图标。通过 name 选择 Figma 原素材，颜色继承按钮语义前景。
 * 暂停素材使用设计中的两条圆角竖线。图标仅作装饰，无事件、插槽或公开方法。
 * @example
 * import TestingActionIcon from '../actions/TestingActionIcon.vue'
 * // <Button size="sm"><TestingActionIcon name="record" />录制用例</Button>
 */
import add from '@/assets/testing/actions/add.svg'
import back from '@/assets/testing/actions/back.svg'
import cancel from '@/assets/testing/actions/cancel.svg'
import checkConnection from '@/assets/testing/actions/check-connection.svg'
import check from '@/assets/testing/actions/check.svg'
import document from '@/assets/testing/actions/document.svg'
import download from '@/assets/testing/actions/download.svg'
import draft from '@/assets/testing/actions/draft.svg'
import edit from '@/assets/testing/actions/edit.svg'
import flow from '@/assets/testing/actions/flow.svg'
import history from '@/assets/testing/actions/history.svg'
import login from '@/assets/testing/actions/login.svg'
import open from '@/assets/testing/actions/open.svg'
import pick from '@/assets/testing/actions/pick.svg'
import play from '@/assets/testing/actions/play.svg'
import record from '@/assets/testing/actions/record.svg'
import rerun from '@/assets/testing/actions/rerun.svg'
import save from '@/assets/testing/actions/save.svg'
import stop from '@/assets/testing/actions/stop.svg'

import flowArrow from '@/assets/testing/library/flow-arrow.svg'
import flowCreate from '@/assets/testing/library/flow-create.svg'
import flowDelete from '@/assets/testing/library/flow-delete.svg'
import flowDocument from '@/assets/testing/library/flow-document.svg'
import flowDown from '@/assets/testing/library/flow-down.svg'
import flowDraft from '@/assets/testing/library/flow-draft.svg'
import flowDraftTitle from '@/assets/testing/library/flow-draft-title.svg'
import flowEdit from '@/assets/testing/library/flow-edit.svg'
import flowInspector from '@/assets/testing/library/flow-inspector.svg'
import flowLayer from '@/assets/testing/library/flow-layer.svg'
import flowList from '@/assets/testing/library/flow-list.svg'
import flowPlay from '@/assets/testing/library/flow-play.svg'
import flowRecord from '@/assets/testing/library/flow-record.svg'
import flowReplace from '@/assets/testing/library/flow-replace.svg'
import flowSave from '@/assets/testing/library/flow-save.svg'
import flowSearch from '@/assets/testing/library/flow-search.svg'
import flowSettings from '@/assets/testing/library/flow-settings.svg'
import yamlApply from '@/assets/testing/library/yaml-apply.svg'
import yamlClose from '@/assets/testing/library/yaml-close.svg'
import yamlCodeTitle from '@/assets/testing/library/yaml-code-title.svg'
import yamlCode from '@/assets/testing/library/yaml-code.svg'
import yamlError from '@/assets/testing/library/yaml-error.svg'
import yamlReload from '@/assets/testing/library/yaml-reload.svg'
import yamlWarning from '@/assets/testing/library/yaml-warning.svg'

import designArrow from '@/assets/testing/generation/arrow-right.svg'
import designCheck from '@/assets/testing/generation/check.svg'
import designClock from '@/assets/testing/generation/clock.svg'
import designDocument from '@/assets/testing/generation/document.svg'
import designMonitor from '@/assets/testing/generation/monitor.svg'
import designMonitorPrimary from '@/assets/testing/generation/monitor-primary.svg'
import designMonitorWarning from '@/assets/testing/generation/monitor-warning.svg'
import designProgress from '@/assets/testing/generation/progress-clock.svg'
import designSettings from '@/assets/testing/generation/settings.svg'
import designSparkles from '@/assets/testing/generation/sparkles.svg'
import designWarning from '@/assets/testing/generation/warning.svg'

/** 工作台动作和用例库图标的 Figma 原素材地址，槽位内保留原始尺寸。 */
const icons = {
  'design-arrow-right': designArrow,
  'design-check': designCheck,
  'design-clock': designClock,
  'design-document': designDocument,
  'design-monitor': designMonitor,
  'design-monitor-primary': designMonitorPrimary,
  'design-monitor-warning': designMonitorWarning,
  'design-progress-clock': designProgress,
  'design-settings': designSettings,
  'design-sparkles': designSparkles,
  'design-warning': designWarning,
  add,
  back,
  cancel,
  check,
  checkConnection,
  document,
  download,
  draft,
  edit,
  flow,
  history,
  login,
  open,
  pick,
  play,
  record,
  rerun,
  save,
  stop,
  'flow-arrow': flowArrow,
  'flow-create': flowCreate,
  'flow-delete': flowDelete,
  'flow-document': flowDocument,
  'flow-down': flowDown,
  'flow-draft': flowDraft,
  'flow-draft-title': flowDraftTitle,
  'flow-edit': flowEdit,
  'flow-inspector': flowInspector,
  'flow-layer': flowLayer,
  'flow-list': flowList,
  'flow-play': flowPlay,
  'flow-record': flowRecord,
  'flow-replace': flowReplace,
  'flow-save': flowSave,
  'flow-search': flowSearch,
  'flow-settings': flowSettings,
  'yaml-apply': yamlApply,
  'yaml-close': yamlClose,
  'yaml-code-title': yamlCodeTitle,
  'yaml-code': yamlCode,
  'yaml-error': yamlError,
  'yaml-reload': yamlReload,
  'yaml-warning': yamlWarning
}

/** 接收必填的视觉素材名。按钮可访问名称由调用方提供。 */
defineProps<{
  /** Figma SVG 素材名，pause 使用原稿的圆角矩形几何。 */
  name: keyof typeof icons | 'pause'
}>()
</script>

<template>
  <span
    aria-hidden="true"
    class="testing-action-icon"
    :data-action-icon="name"
    :style="
      name === 'pause' ? undefined : { '--testing-icon-mask': `url(&quot;${icons[name]}&quot;)` }
    "
  />
</template>

<style scoped>
.testing-action-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.testing-action-icon[data-action-icon='yaml-code-title'] {
  width: 18px;
  height: 18px;
}

.testing-action-icon:not([data-action-icon='pause']) {
  background: currentColor;
  mask: var(--testing-icon-mask) center no-repeat;
}

.testing-action-icon[data-action-icon='pause'] {
  position: relative;
}

.testing-action-icon[data-action-icon='pause']::before,
.testing-action-icon[data-action-icon='pause']::after {
  position: absolute;
  top: 3.5px;
  left: 4.8px;
  width: 1.5px;
  height: 9px;
  border-radius: 0.75px;
  background: currentColor;
  content: '';
}

.testing-action-icon[data-action-icon='pause']::after {
  left: 9.7px;
}
</style>
