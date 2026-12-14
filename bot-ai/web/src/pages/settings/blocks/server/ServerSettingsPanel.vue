<script setup lang="ts">
/** 设置页私有服务区。保留终端草稿及重启回执，active 变为 false 时关闭重启确认。卸载时取消等待，无事件和插槽。 */
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { CircleAlert } from '@lucide/vue'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '../../types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import {
  isPtyBackend,
  PtyBackend,
  readServerSettings,
  restartLocalServer,
  saveServerSettings,
  type ServerSettings
} from '@/services/server-settings'

/** 页面可见性控制传送到页面根部的确认框。 */
const props = defineProps<{ /** 只有本机服务分类显示时为 true。 */ active: boolean }>()
/** 当前面板的有界操作，互斥执行。 */
enum Operation {
  /** 可进行操作。 */ Idle = 'idle',
  /** 读取服务器配置。 */ Loading = 'loading',
  /** 持久化终端选择。 */ Saving = 'saving',
  /** 等待新服务实例。 */ Restarting = 'restarting'
}

/** 对应稳定枚举的可见标签。 */
const backendLabels: Record<PtyBackend, string> = {
  [PtyBackend.Auto]: '自动选择',
  [PtyBackend.Go]: '系统终端模式',
  [PtyBackend.Node]: '兼容终端模式'
}
/** 终端后端的下拉选项。 */
const options = Object.values(PtyBackend).map((value) => ({ value, label: backendLabels[value] }))
/** 所有面板请求随组件卸载取消。 */
const lifetime = new AbortController()
/** Go 确认的持久化设置及运行身份。 */
const settings = shallowRef<ServerSettings>()
/** 用户尚未保存的选择。 */
const draft = ref(PtyBackend.Auto)
/** 当前异步阶段，初次挂载时读取。 */
const operation = ref(Operation.Idle)
/** 重启动作要求用户确认。 */
const confirmRestart = ref(false)
/** 最近一次已确认的操作结果。 */
const notice = ref('')
/** 最近一次请求的公开失败提示。 */
const error = ref('')
/** 只有未保存的有效变更才启用保存。 */
const dirty = computed(() => !!settings.value && draft.value !== settings.value.ptyBackend)
/** 保存和重启期间保留当前展示并阻止重复操作。 */
const busy = computed(() => operation.value !== Operation.Idle)

/** 更新经过校验的终端草稿。
 * @param value 下拉事件返回的后端值。
 */
function setDraft(value: string): void {
  if (isPtyBackend(value)) draft.value = value
}

/** 应用 Go 已确认的最新设置，清除旧实例和草稿。
 * @param value 已验证的本机配置。
 */
function applySettings(value: ServerSettings): void {
  settings.value = value
  draft.value = value.ptyBackend
}

/** 串行执行本机操作，卸载后忽略旧请求的响应。
 * @param phase 当前操作 ID。
 * @param action 实际 HTTP 操作。
 * @param completed 操作确认后的可见提示。
 * @returns 操作结束，失败显示在面板上。
 */
async function perform(
  phase: Operation,
  action: () => Promise<ServerSettings>,
  completed = ''
): Promise<void> {
  if (busy.value) return
  operation.value = phase
  notice.value = ''
  error.value = ''
  try {
    const result = await action()
    if (!lifetime.signal.aborted) {
      applySettings(result)
      notice.value = completed
    }
  } catch (problem) {
    if (!lifetime.signal.aborted) {
      error.value = problem instanceof Error ? problem.message : '本机服务请求失败'
    }
  } finally {
    if (!lifetime.signal.aborted) operation.value = Operation.Idle
  }
}

/** 读取本机服务状态供初次显示和错误恢复。
 * @returns 读取结束，失败显示在面板上。
 */
function load(): Promise<void> {
  return perform(Operation.Loading, () => readServerSettings(lifetime.signal))
}

/** 保存当前草稿，新打开的终端开始使用新选择。
 * @returns 保存结束，失败保留草稿。
 */
function save(): Promise<void> {
  const selected = draft.value
  return perform(
    Operation.Saving,
    () => saveServerSettings(selected, lifetime.signal),
    '终端设置已保存'
  )
}

/** 在显式确认后重启当前服务，等待新实例上线。
 * @returns 重启确认结束，失败显示在面板上。
 */
async function restart(): Promise<void> {
  const id = settings.value?.instanceId
  if (!id || dirty.value) return
  confirmRestart.value = false
  await perform(
    Operation.Restarting,
    () => restartLocalServer(id, lifetime.signal),
    '本机服务已重启'
  )
}

watch(
  () => props.active,
  (active) => {
    if (!active) confirmRestart.value = false
  }
)
onMounted(load)
onUnmounted(() => lifetime.abort())
</script>

<template>
  <div class="settings-stack">
    <section class="settings-card grid gap-3 p-4">
      <div class="grid gap-1">
        <h3 class="font-medium">原生终端</h3>
        <p class="text-xs text-muted-foreground">保存后对新打开的终端生效。</p>
      </div>
      <div class="grid gap-1.5">
        <span class="settings-caption">终端运行方式</span>
        <div class="flex flex-wrap items-center gap-2">
          <SettingsSelect
            label="终端运行方式"
            :model-value="draft"
            :options="options"
            class="w-full max-w-[280px]"
            :disabled="busy || !settings"
            @update:model-value="setDraft"
          />
          <Button v-if="dirty" :disabled="busy" @click="save">
            <SettingsIcon :name="SettingsActionIcon.Save" :size="16" />保存终端设置
          </Button>
        </div>
      </div>
      <p v-if="settings" class="text-xs text-muted-foreground">
        新终端优先使用 {{ backendLabels[settings.effectivePtyBackend] }}。
      </p>
    </section>
    <section class="settings-card flex flex-wrap items-center justify-between gap-3 p-4">
      <div class="grid gap-1">
        <h3>本机服务</h3>
        <p class="settings-caption">重启会关闭原生终端，并中断正在进行的请求。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <span
          v-if="settings && !error && operation !== Operation.Restarting"
          class="rounded bg-success/10 px-1.5 text-success"
          >已连接</span
        >
        <Button
          variant="outline"
          class="border-danger text-danger hover:text-danger"
          :disabled="busy || !settings || dirty"
          @click="confirmRestart = true"
        >
          <SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />重启本机服务
        </Button>
        <Button v-if="error" variant="ghost" :disabled="busy" @click="load">刷新状态</Button>
      </div>
    </section>
    <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
    <p
      v-else-if="operation === Operation.Restarting"
      role="status"
      class="text-xs text-muted-foreground"
    >
      正在等待本机服务重新上线…
    </p>
    <p v-else-if="notice" role="status" class="text-xs text-muted-foreground">{{ notice }}</p>

    <Dialog v-model:open="confirmRestart">
      <DialogContent
        :show-close-button="false"
        class="gap-2.5 rounded-[10px] bg-surface p-3.5 sm:max-w-[408px]"
      >
        <DialogTitle class="flex items-center gap-2 text-sm font-medium"
          ><CircleAlert :size="17" :stroke-width="1.5" />确认重启本机服务</DialogTitle
        >
        <DialogDescription
          >当前原生终端和正在进行的请求会结束，已保存的数据会保留。</DialogDescription
        >
        <div class="flex justify-end gap-2">
          <Button variant="ghost" size="sm" @click="confirmRestart = false"
            ><SettingsIcon :name="SettingsActionIcon.Cancel" :size="16" />取消</Button
          >
          <Button
            variant="outline"
            size="sm"
            class="border-danger text-danger hover:text-danger"
            @click="restart"
            ><SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />确认重启</Button
          >
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>
