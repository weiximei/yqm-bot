<script setup lang="ts">
/** 模型切换器的单行思考等级控制。滑块按 CLI 目录排序，标签及提交值保留原样。
 * 受控 value 与 change 保持当前选项。Reka 管理拖动、键盘和焦点，无插槽及公开方法。
 * @example
 * import ModelEffortPicker from '@/components/business/conversation/ModelEffortPicker.vue'
 * <ModelEffortPicker :value="preferences.effort" :catalog="catalog" @change="selectEffort" />
 */
import { computed } from 'vue'
import { SliderRange, SliderRoot, SliderThumb, SliderTrack } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { Effort, type AICatalog } from '@/services/workbench-settings'
import { modelEffortLabel } from './model-choice'

/** 当前模型的实际等级目录和会话偏好。 */
const props = defineProps<{
  /** CLI 原始档位标识，空串还原工具默认。 */ value: string
  /** 当前模型已确认的目录，未取得时省略。 */ catalog?: AICatalog
}>()
/** 等级修改由 Bot 或 Agent 应用到当前对话。 */
const emit = defineEmits<{
  /** 当前目录选项的原始标识，空串表示恢复默认。 */ change: [value: string]
}>()

/** 依当前 CLI 的顺序排列，可选档位与上一次模型无关。 */
const options = computed(() => props.catalog?.efforts ?? [])
/** 当前档位的 CLI 标签，缺失则显示原始标识。 */
const label = computed(() => modelEffortLabel(props.value, props.catalog))
/** 滑块刻度索引，CLI 未声明默认档位时没有已确认的位置。 */
const selected = computed(() =>
  options.value.findIndex(({ value }) => value === (props.value || props.catalog?.currentEffort))
)
/** Reka 至少需要一个合法索引以处理点击和键盘。 */
const position = computed(() => [Math.max(0, selected.value)])

/** 将滑块索引还原为 CLI 档位并传给会话。
 * @param indices Reka 产生的离散索引。
 */
function select(indices?: number[]): void {
  const index = indices?.[0]
  const option = index === undefined ? undefined : options.value[index]
  if (option && option.value !== props.value) emit('change', option.value)
}

/** CLI 未公布当前位置时，允许在滑块初始位置显式选择第一个档位。 */
function chooseFirst(): void {
  if (selected.value < 0) select([0])
}
</script>

<template>
  <section v-if="options.length" class="border-t bg-sidebar px-2 py-[5px]" aria-label="思考等级">
    <div class="flex h-7 items-center gap-2">
      <Tooltip>
        <TooltipTrigger as-child>
          <span
            tabindex="0"
            class="flex h-6 w-12 shrink-0 items-center gap-[5px] rounded-sm font-medium text-primary outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <span class="effort-brain size-3.5 shrink-0 bg-foreground" aria-hidden="true" />
            <span dir="auto" class="min-w-0 truncate text-[13px] leading-5">{{ label }}</span>
          </span>
        </TooltipTrigger>
        <TooltipContent class="z-[60] max-w-[min(18rem,calc(100vw-16px))] break-all">
          {{ label }}
        </TooltipContent>
      </Tooltip>

      <SliderRoot
        v-if="options.length > 1"
        data-slot="effort-slider"
        :model-value="position"
        :min="0"
        :max="options.length - 1"
        :step="1"
        thumb-alignment="overflow"
        class="relative mx-[7px] flex h-5 min-w-0 flex-1 touch-none items-center select-none"
        @update:model-value="select"
        @click="chooseFirst"
        @keydown.home.capture="chooseFirst"
      >
        <SliderTrack class="relative h-1 w-full rounded-sm bg-hover">
          <SliderRange v-if="selected >= 0" class="absolute h-full rounded-sm bg-primary" />
          <span
            v-for="(option, index) in options"
            :key="option.value"
            aria-hidden="true"
            class="pointer-events-none absolute top-0 size-1 -translate-x-1/2"
            :class="
              index < selected
                ? 'effort-passed bg-primary-foreground'
                : 'effort-remaining bg-muted-foreground'
            "
            :style="{ left: (100 * index) / (options.length - 1) + '%' }"
          />
        </SliderTrack>
        <SliderThumb
          aria-label="思考等级"
          :aria-valuetext="label"
          class="effort-thumb block size-3.5 rounded-full border border-sidebar outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="selected < 0 ? 'bg-muted-foreground' : 'bg-primary'"
        />
      </SliderRoot>
      <div v-else class="flex min-w-0 flex-1 items-center justify-center">
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          class="size-5 p-0"
          :aria-label="options[0]?.label"
          :aria-pressed="selected === 0"
          @click="select([0])"
        >
          <span
            class="effort-thumb size-3.5 rounded-full border border-sidebar bg-primary"
            aria-hidden="true"
          />
        </Button>
      </div>

      <Button
        type="button"
        variant="ghost"
        size="xs"
        class="h-6 rounded-[6px] px-px text-[11px] leading-4 font-normal text-muted-foreground"
        :disabled="value === Effort.Default"
        @click="emit('change', Effort.Default)"
        >恢复默认</Button
      >
    </div>
  </section>
</template>

<style scoped>
/* 设计稿在各档位放置的原尺寸素材随语义颜色和实时位置渲染。 */
.effort-brain {
  mask: url('@/assets/model-switcher/brain.svg') center no-repeat;
}
.effort-passed {
  mask: url('@/assets/model-switcher/effort-passed.svg') center no-repeat;
}
.effort-remaining {
  mask: url('@/assets/model-switcher/effort-remaining.svg') center no-repeat;
}
.effort-thumb {
  mask: url('@/assets/model-switcher/effort-thumb.svg') center no-repeat;
  mask-origin: border-box;
}
</style>
