<script setup lang="ts">
/** Bot 单聊与 Agent 聊天共用的模型切换器。连接、当前选项及跨连接动作由调用方提供，
 * 读取工作台预读的模型和档位目录，跨对话复用。无公开方法和插槽。
 * @example
 * import ModelSwitcher from '@/components/business/conversation/ModelSwitcher.vue'
 * <ModelSwitcher :active="active" :connections="connections" :preload="true" @change="selectModel" />
 */
import { computed, ref, shallowRef, watch } from 'vue'
import { Brain, ChevronDown } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import SettingsIcon, {
  type SettingsIconName
} from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'
import { DirectoryAgent } from '@/services/ai-agent-directory'
import claudeMark from '@/assets/model-switcher/claude.svg'
import geminiMark from '@/assets/model-switcher/gemini.svg'
import { Effort, type AIOption } from '@/services/workbench-settings'
import ModelEffortPicker from './ModelEffortPicker.vue'
import { modelEffortLabel, type ModelChoice } from './model-choice'
import {
  modelCatalogKey,
  modelConnectionKey,
  ModelCatalogState,
  useModelCatalogs
} from './useModelCatalogs'

/** 页面提供当前连接、可切换范围与执行保护。 */
const props = defineProps<{
  /** 按钮显示及打开时的当前选择。 */ active: ModelChoice
  /** 受当前入口和项目范围约束的候选连接。 */ connections: readonly ModelChoice[]
  /** 当前对话可见且连接设置已就绪时可以读取目录。 */ preload: boolean
  /** 轮次执行或连接提交在途时禁止选择。 */ disabled?: boolean
  /** 连接清单是否仍在读取。 */ loading?: boolean
  /** 清单读取失败时的可见原因。 */ error?: string
  /** 页面恢复已保存偏好的操作文案，缺省隐藏。 */ resetLabel?: string
  /** 选择其他连接需明确应用时的按钮文案，缺省立即应用。 */ foreignAction?: string
}>()

/** 只发出受控选项和生命周期通知。 */
const emit = defineEmits<{
  /** 当前模型及实际可编辑的等级，页面决定如何应用。 */ change: [value: ModelChoice]
  /** 清除本入口的覆盖选项。 */ reset: []
}>()

/** Popover 当前打开状态。 */ const open = ref(false)
/** 输入镜像，用于过滤当前连接的模型和查找连接。 */ const query = ref('')
/** 当前检视的选择，可能尚未应用到 Agent 标签。 */ const target = shallowRef<ModelChoice>()
/** 是否展开剩余模型，切换 CLI 时折回。 */ const expanded = ref(false)
/** 初始行数与 Figma 公共模型切换器一致。 */ const previewCount = 3

/** 全工作台共享目录。仅对尚未确认的模型补查。 */
const {
  probes,
  models: connectionModels,
  retry
} = useModelCatalogs(
  computed(() => props.preload),
  target
)
/** 当前目录的连接身份，命名连接可与同品牌共存。 */
const targetId = computed(() => target.value && modelConnectionKey(target.value))
/** 每个模型的目录按键读取，上一模型的档位不会回填到当前模型。 */
const probe = computed(() => target.value && probes.get(modelCatalogKey(target.value)))
/** 当前模型已确认的档位目录。 */
const snapshot = computed(() =>
  probe.value?.state === ModelCatalogState.Ready ? probe.value.catalog : undefined
)
/** 未取得当前档位时仍可显示同一连接已确认的模型清单。 */
const models = computed(
  () =>
    snapshot.value?.models ??
    (targetId.value ? connectionModels.get(targetId.value) : undefined) ??
    []
)
/** 当前目标尚在排队或正在读取。 */
const inspecting = computed(() => !!target.value && props.preload && !probe.value)
/** 本次 CLI 探测失败原因。 */
const catalogError = computed(() =>
  probe.value?.state === ModelCatalogState.Failed ? probe.value.message : ''
)
/** 当前入口要求将跨连接的变更暂存，等待明确应用。 */
const staged = computed(
  () =>
    !!props.foreignAction && !!targetId.value && targetId.value !== modelConnectionKey(props.active)
)
/** 输入规范化，不改变用户显示的原文本。 */ const search = computed(() =>
  query.value.trim().toLowerCase()
)
/** 目录列表保留当前连接并列出其余可选 CLI。 */ const connections = computed(() => {
  const choices = props.connections
  const items = choices.some(
    (choice) => modelConnectionKey(choice) === modelConnectionKey(props.active)
  )
    ? choices
    : [props.active, ...choices]
  const matches = search.value ? items.filter(matchesConnection) : []
  return matches.length ? matches : items
})
/** Bot 浏览或覆盖了连接默认模型时，仍可显式选回这条连接的默认值。 */
const connectionDefault = computed(() => {
  if (props.foreignAction || !target.value || !snapshot.value || search.value) return undefined
  const baseline = props.connections.find((choice) => modelConnectionKey(choice) === targetId.value)
  if (
    baseline &&
    (modelConnectionKey(props.active) !== targetId.value ||
      baseline.preferences.model !== target.value.preferences.model)
  )
    return baseline
  return undefined
})
/** 对当前检视目录进行实时搜索；搜索命中 CLI 名时展示该 CLI 全部模型。 */
const filteredModels = computed(() =>
  models.value.filter(
    (model) =>
      !search.value ||
      matchesConnection(target.value) ||
      (model.label + ' ' + model.value).toLowerCase().includes(search.value)
  )
)
/** 默认保留三行；已选模型始终出现在折叠预览中。 */
const visibleModels = computed(() => {
  const filtered = filteredModels.value
  if (expanded.value || search.value || filtered.length <= previewCount) return filtered
  const first = filtered.slice(0, previewCount)
  const selected = filtered.find((model) => model.value === target.value?.preferences.model)
  return selected && !first.includes(selected)
    ? [selected, ...first.slice(0, previewCount - 1)]
    : first
})
/** 预取到模型名后用于触发器，缺失时采用页面传入的名称。 */
const activeLabel = computed(
  () =>
    connectionModels
      .get(modelConnectionKey(props.active))
      ?.find((model) => model.value === props.active.preferences.model)?.label ||
    props.active.modelLabel
)

/** 触发器只查当前连接与模型的档位原始标签。 */
const activeEffortLabel = computed(() => {
  const result = probes.get(modelCatalogKey(props.active))
  return modelEffortLabel(
    props.active.preferences.effort,
    result?.state === ModelCatalogState.Ready ? result.catalog : undefined
  )
})

/** 根据固定品牌或已命名目录条目选择公共设置的品牌素材。
 * @param choice 当前连接。
 * @returns 已登记的素材名称。
 */
function brand(choice: ModelChoice): SettingsIconName {
  if (choice.provider === AiProvider.Google) return 'antigravity'
  if (choice.provider !== AiProvider.External) return choice.provider
  const first = choice.label.toLowerCase().split(/[\s·-]/, 1)[0]
  return Object.values(DirectoryAgent).find((agent) => agent === first) ?? 'navigationAi'
}

/** 匹配当前搜索词与 CLI 名称。
 * @param choice 正在检视的连接，缺省代表目录未就绪。
 * @returns 是否匹配当前搜索。
 */
function matchesConnection(choice?: ModelChoice): boolean {
  return !!choice && choice.label.toLowerCase().includes(search.value)
}

/** 切换检视目标，直到选择模型或等级再通知页面。
 * @param choice 要检视的连接。
 * @returns 检视目标已更新，所需查询已处理或排队。
 */
async function browse(choice: ModelChoice): Promise<void> {
  if (targetId.value === modelConnectionKey(choice)) return
  if (search.value && matchesConnection(choice)) query.value = ''
  expanded.value = false
  target.value =
    modelConnectionKey(choice) === modelConnectionKey(props.active) ? props.active : choice
  await retry(target.value)
}

/** 选择模型并恢复该模型的默认等级，使用全局目录中已确认的档位。
 * @param option 当前目录中的模型。
 */
function chooseModel(option: AIOption): void {
  if (!target.value || target.value.preferences.model === option.value || props.disabled) return
  update({
    ...target.value,
    modelLabel: option.label,
    preferences: { model: option.value, effort: Effort.Default }
  })
}

/** 更新当前模型的档位，复用已有模型目录。
 * @param effort 工具声明的等级，空值重置。
 */
function chooseEffort(effort: string): void {
  if (!target.value || props.disabled) return
  update({ ...target.value, preferences: { ...target.value.preferences, effort } })
}

/** 存储新选项，Agent 跨连接时等待确认。
 * @param choice 已验证的模型和等级。
 */
function update(choice: ModelChoice): void {
  target.value = choice
  if (!staged.value) emit('change', choice)
}

/** 提交其他 CLI 的选项，由页面用此连接创建新标签。 */
function applyForeign(): void {
  if (!target.value || inspecting.value || catalogError.value || props.disabled) return
  emit('change', target.value)
  open.value = false
}

/** 清除覆盖并关闭浮层，让入口重新展示保存的默认快照。 */
function reset(): void {
  emit('reset')
  open.value = false
}

watch(open, async (visible) => {
  query.value = ''
  expanded.value = false
  target.value = visible ? props.active : undefined
  if (visible) await retry(target.value)
})

watch([() => props.disabled, () => props.preload], ([disabled, preload]) => {
  if (disabled || !preload) open.value = false
})
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="outline"
        size="sm"
        type="button"
        class="h-7 w-[200px] max-w-[46vw] min-w-0 gap-1 rounded-full bg-surface px-2 text-[11px] font-normal has-[>svg]:px-2"
        aria-label="模型与思考等级"
        :aria-description="`${active.label}，${activeLabel}，思考等级${activeEffortLabel}`"
        :disabled="disabled || !preload"
        :title="
          error ||
          (active.preferences.effort ? activeLabel + ' · ' + activeEffortLabel : activeLabel)
        "
      >
        <SettingsIcon :name="brand(active)" :size="16" />
        <span class="flex-1 truncate text-left">{{ activeLabel }}</span>
        <Brain
          v-if="active.preferences.effort"
          class="size-3.5"
          :stroke-width="1.5"
          aria-hidden="true"
        />
        <span
          v-if="active.preferences.effort"
          class="max-w-[40%] shrink-0 truncate text-muted-foreground"
          >{{ activeEffortLabel }}</span
        >
        <ChevronDown class="size-3 text-muted-foreground" :stroke-width="1.5" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent
      align="end"
      :side-offset="8"
      class="model-switcher grid max-h-[min(480px,70dvh)] w-[292px] max-w-[min(calc(100vw-16px),var(--reka-popover-content-available-width))] grid-rows-[auto_minmax(0,1fr)_auto_auto] overflow-hidden rounded-xl bg-surface p-0"
      aria-label="模型与思考等级"
    >
      <div class="relative border-b px-2 py-1.5">
        <span
          class="model-search pointer-events-none absolute top-1/2 left-4 size-3.5 -translate-y-1/2 bg-current text-foreground"
          aria-hidden="true"
        />
        <Input
          v-model="query"
          type="search"
          aria-label="搜索模型或 CLI"
          placeholder="搜索模型或 CLI"
          class="h-7 rounded-[6px] border-border bg-background ps-7 pe-2 text-[13px] leading-5 shadow-none"
        />
      </div>
      <div class="flex min-h-0 overflow-y-auto">
        <div
          class="flex h-fit min-h-full w-[37px] shrink-0 flex-col gap-0.5 border-e bg-sidebar p-1"
          role="group"
          aria-label="AI 连接"
        >
          <Button
            v-for="choice in connections"
            :key="modelConnectionKey(choice)"
            variant="ghost"
            size="sm"
            type="button"
            class="size-7 rounded-[6px] p-0 text-foreground hover:bg-sidebar-item-hover aria-pressed:bg-sidebar-item-selected"
            :aria-label="choice.label"
            :title="choice.label"
            :aria-pressed="targetId === modelConnectionKey(choice)"
            @click="browse(choice)"
          >
            <span
              v-if="brand(choice) === AiProvider.Codex"
              class="model-codex size-4 shrink-0 bg-current"
              aria-hidden="true"
            />
            <img
              v-else-if="brand(choice) === AiProvider.Claude"
              :src="claudeMark"
              alt=""
              width="16"
              height="16"
            />
            <img
              v-else-if="brand(choice) === DirectoryAgent.Gemini"
              :src="geminiMark"
              alt=""
              width="16"
              height="16"
            />
            <SettingsIcon v-else :name="brand(choice)" :size="16" />
          </Button>
        </div>
        <div class="flex min-h-24 min-w-0 flex-1 flex-col gap-0.5 px-1.5 py-[5px]">
          <div class="flex items-center gap-1 px-1.5">
            <p class="flex-1 truncate text-[13px] leading-5 font-medium" :title="target?.label">
              {{ target?.label }}
            </p>
            <span
              v-if="!loading && !catalogError && snapshot"
              class="shrink-0 text-[11px] leading-4 text-muted-foreground"
              >{{ filteredModels.length }} 个模型</span
            >
          </div>
          <p
            v-if="loading || inspecting"
            role="status"
            class="px-2 text-xs leading-5 text-muted-foreground"
          >
            {{ loading ? '正在读取连接…' : '正在读取模型目录…' }}
          </p>
          <p v-if="error" role="alert" class="px-2 text-xs leading-5 text-danger">{{ error }}</p>
          <template v-if="catalogError">
            <p role="alert" class="px-2 text-xs leading-5 text-danger">{{ catalogError }}</p>
            <Button
              variant="ghost"
              size="xs"
              type="button"
              class="justify-start"
              @click="retry(target)"
            >
              重试读取模型目录
            </Button>
          </template>
          <Button
            v-for="option in visibleModels"
            :key="option.value"
            variant="ghost"
            size="sm"
            type="button"
            class="h-6 justify-between rounded-[6px] px-1.5 text-[13px] leading-5 font-normal hover:bg-sidebar-item-hover aria-pressed:bg-sidebar-item-selected aria-pressed:font-medium"
            :aria-pressed="option.value === target?.preferences.model"
            :title="option.label"
            :disabled="disabled"
            @click="chooseModel(option)"
          >
            <span class="truncate">{{ option.label }}</span>
            <span
              v-if="option.value === target?.preferences.model"
              class="model-check size-3.5 shrink-0 bg-current"
              aria-hidden="true"
            />
          </Button>
          <Button
            v-if="!search && !expanded && filteredModels.length > previewCount"
            variant="ghost"
            size="sm"
            type="button"
            class="h-6 justify-between px-1.5 text-[13px] leading-5 font-normal text-muted-foreground has-[>svg]:px-2"
            @click="expanded = true"
            >更多模型（{{ filteredModels.length - previewCount }}）<ChevronRight
              class="size-3.5"
              :stroke-width="1.5"
              aria-hidden="true"
          /></Button>
          <Button
            v-if="connectionDefault && (expanded || filteredModels.length <= previewCount)"
            variant="ghost"
            size="sm"
            type="button"
            class="h-6 justify-start px-1.5 text-[13px] font-normal text-muted-foreground"
            :disabled="disabled"
            @click="update(connectionDefault)"
            >使用连接默认模型</Button
          >
          <p
            v-if="snapshot && !filteredModels.length && !connectionDefault"
            class="px-2 text-xs leading-5 text-muted-foreground"
          >
            {{ search ? '当前 CLI 无匹配模型' : '使用连接默认模型' }}
          </p>
        </div>
      </div>
      <ModelEffortPicker
        v-if="!disabled && target"
        :value="target.preferences.effort"
        :catalog="snapshot"
        @change="chooseEffort"
      />
      <div v-if="staged || resetLabel" class="flex justify-end gap-2 border-t px-3 py-2">
        <Button
          v-if="resetLabel && !staged"
          variant="ghost"
          size="xs"
          type="button"
          :disabled="disabled"
          @click="reset"
          >{{ resetLabel }}</Button
        >
        <Button
          v-if="staged"
          variant="outline"
          size="xs"
          type="button"
          :disabled="disabled || inspecting || !!catalogError"
          @click="applyForeign"
          >{{ foreignAction }}</Button
        >
      </div>
    </PopoverContent>
  </Popover>
</template>

<style scoped>
.model-switcher {
  font-family: 'Noto Sans SC', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
}
/* Figma 原尺寸图标作前景遮罩，沿用当前主题颜色。 */
.model-search {
  mask: url('@/assets/model-switcher/search.svg') center no-repeat;
}
.model-check {
  mask: url('@/assets/model-switcher/check.svg') center no-repeat;
}
.model-more {
  mask: url('@/assets/model-switcher/chevron-right.svg') center no-repeat;
}
.model-codex {
  mask: url('@/assets/model-switcher/codex.svg') center no-repeat;
}
</style>
