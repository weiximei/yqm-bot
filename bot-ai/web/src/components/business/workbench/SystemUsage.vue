<script setup lang="ts">
/** Bot、Agent 与用量共用的系统占用栏。只在工作台可见时刷新，悬浮或键盘聚焦读取资源详情，Reka 统一管理打开延迟和 Esc 关闭。
 * @example
 * <SystemUsage :active="pageVisible" />
 */
import { computed, onMounted, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { HoverCardContent, HoverCardRoot, HoverCardTrigger } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { readSystemUsage, type SystemUsage } from '@/services/system-usage'
import cpu from '@/assets/bot/cpu.svg'
import memory from '@/assets/bot/memory.svg'

/** 可见工作台可以采集，切换页面时释放请求和定时器。 */
const props = defineProps<{
  /** 消费组件所在的工作台页面可见。 */ active: boolean
}>()
/** 两类设备指标的稳定界面身份。 */
enum Metric {
  /** 整机 CPU 占用。 */ CPU = 'cpu',
  /** 物理内存占用。 */ Memory = 'memory'
}
/** 两组按钮保留稳定顺序和可访问名称。 */
const metrics = [
  { kind: Metric.CPU, name: 'CPU 占用', icon: cpu },
  { kind: Metric.Memory, name: '内存占用', icon: memory }
] as const
/** 当前展开的详情，打开另一项时原卡片关闭。 */
const expanded = ref<Metric>()
/** 浏览器是否显示此页。 */
const pageVisible = ref(false)
/** 服务最后成功确认的采样。 */
const usage = shallowRef<SystemUsage>()
/** 最近采样请求是否失败。 */
const unavailable = ref(false)
/** 浏览器按可见性事件恢复采样，切后台时不会轮询。 */
function syncVisibility(): void {
  pageVisible.value = document.visibilityState === 'visible'
}

onMounted(() => {
  syncVisibility()
  document.addEventListener('visibilitychange', syncVisibility)
})
onScopeDispose(() => document.removeEventListener('visibilitychange', syncVisibility))

watch(
  [() => props.active, pageVisible, expanded],
  ([active, visible, metric], _previous, cleanup) => {
    if (!active || !visible) {
      expanded.value = undefined
      return
    }
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    /** 确认本次采样后安排下一次，不累积在途请求。 */
    async function refresh(): Promise<void> {
      try {
        const snapshot = await readSystemUsage(metric !== undefined, controller.signal)
        if (!controller.signal.aborted) {
          usage.value = snapshot
          unavailable.value = false
        }
      } catch {
        if (!controller.signal.aborted) unavailable.value = true
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(refresh, 5000)
      }
    }
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    return refresh()
  },
  { immediate: true }
)

/** 每类资源的整机占用，未知时显示空值。 */
const percentages = computed(() => ({
  [Metric.CPU]: usage.value?.cpu ?? null,
  [Metric.Memory]: usage.value?.memory
    ? (usage.value.memory.used * 100) / usage.value.memory.total
    : null
}))

/** 显示采样值，空值使用占位横线。
 * @param value 百分比、空值或缺省。
 * @returns 已舍入的百分比文案。
 */
function percent(value: number | null | undefined): string {
  return value === null || value === undefined ? '—' : Math.round(value) + '%'
}

/** 将字节转换为用户可辨读的 MiB 或 GiB。
 * @param bytes 整机或进程采样的物理字节数。
 * @returns 最大合适二进制单位，未知时显示横线。
 */
function size(bytes?: number): string {
  if (bytes === undefined) return '—'
  const mib = bytes / (1024 * 1024)
  return mib >= 1024 ? (mib / 1024).toFixed(1) + ' GiB' : Math.round(mib) + ' MiB'
}

/** 内存主值使用统一的容量单位，避免把已用和总量按不同单位连接。
 * @param memory 最近采样的总量和已用字节。
 * @returns 当前主值，采样缺失时显示占位。
 */
function memoryUsage(memory?: SystemUsage['memory']): string {
  if (!memory) return '—'
  const gib = 1024 ** 3
  const unit = memory.total >= gib ? gib : 1024 ** 2
  const format = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 })
  return (
    format.format(memory.used / unit) +
    ' / ' +
    format.format(memory.total / unit) +
    (unit === gib ? ' GiB' : ' MiB')
  )
}

/** 更新独占的悬浮详情。
 * @param metric CPU 或内存。
 * @param visible 详情是否打开。
 */
function open(metric: Metric, visible: boolean): void {
  if (visible || expanded.value === metric) expanded.value = visible ? metric : undefined
}
</script>

<template>
  <div class="bot-system-usage flex items-center gap-6" role="group" aria-label="系统占用">
    <HoverCardRoot
      v-for="item in metrics"
      :key="item.kind"
      :open="expanded === item.kind"
      :open-delay="200"
      :close-delay="120"
      @update:open="open(item.kind, $event)"
    >
      <HoverCardTrigger as-child>
        <Button
          size="sm"
          type="button"
          variant="ghost"
          class="h-6 gap-2 rounded-sm px-0 text-sm text-muted-foreground"
          :aria-label="item.name + ' ' + percent(percentages[item.kind])"
          :aria-expanded="expanded === item.kind"
          @click="open(item.kind, true)"
        >
          <span
            class="system-usage-icon size-5"
            aria-hidden="true"
            :style="{ maskImage: 'url(' + JSON.stringify(item.icon) + ')' }"
          />
          <span
            class="bot-usage-ring"
            :style="{ '--metric-progress': (percentages[item.kind] ?? 0) + '%' }"
            aria-hidden="true"
          />
          <span>{{ percent(percentages[item.kind]) }}</span>
        </Button>
      </HoverCardTrigger>
      <HoverCardContent
        align="end"
        :side-offset="12"
        :collision-padding="8"
        class="bot-portal z-50 grid w-[288px] gap-3 rounded-lg border bg-muted p-4 shadow-lg"
        :aria-label="item.name + '详情'"
      >
        <p class="flex items-center gap-2 text-[13px] font-medium">
          <span
            class="system-usage-icon size-4"
            aria-hidden="true"
            :style="{ maskImage: 'url(' + JSON.stringify(item.icon) + ')' }"
          />{{ item.name }}
        </p>
        <div class="space-y-1">
          <p class="text-[28px] leading-10 font-bold tabular-nums">
            {{
              item.kind === Metric.CPU
                ? percent(percentages[item.kind])
                : memoryUsage(usage?.memory)
            }}
          </p>
          <p class="text-xs leading-5 text-muted-foreground">
            {{
              item.kind === Metric.CPU
                ? usage
                  ? '系统总体 · ' + usage.cores + ' 个逻辑核心'
                  : '系统总体'
                : '已用 / 总容量 · 当前占用 ' + percent(percentages[Metric.Memory])
            }}
          </p>
        </div>
        <dl
          class="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 border-t pt-3 text-sm leading-6 text-muted-foreground"
        >
          <template v-if="item.kind === Metric.Memory">
            <dt>可用内存</dt>
            <dd class="text-right text-foreground">
              {{ size(usage?.memory ? usage.memory.total - usage.memory.used : undefined) }}
            </dd>
          </template>
          <dt>本应用（含 CLI）</dt>
          <dd class="text-right text-foreground">
            {{
              item.kind === Metric.CPU ? percent(usage?.service?.cpu) : size(usage?.service?.rss)
            }}
          </dd>
          <dt>其中 CLI 子进程</dt>
          <dd class="text-right text-foreground">
            {{
              item.kind === Metric.CPU ? percent(usage?.children?.cpu) : size(usage?.children?.rss)
            }}
          </dd>
        </dl>
        <p
          v-if="unavailable || percentages[item.kind] === null"
          class="text-xs leading-5 text-muted-foreground"
        >
          当前无法读取占用数据
        </p>
        <p v-else class="text-xs leading-5 text-muted-foreground">
          {{
            item.kind === Metric.CPU
              ? '各项占用按整机 CPU 总能力计算'
              : '本应用占用已包含 CLI 子进程'
          }}
        </p>
      </HoverCardContent>
    </HoverCardRoot>
  </div>
</template>

<style scoped>
.system-usage-icon {
  display: inline-block;
  flex: none;
  background: currentColor;
  mask-repeat: no-repeat;
  mask-size: contain;
}
.bot-usage-ring {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: conic-gradient(var(--foreground) var(--metric-progress), var(--border) 0);
  mask-image: radial-gradient(circle at center, transparent 6px, black 6.5px);
}
@media (max-width: 640px) {
  .bot-system-usage {
    gap: 12px;
  }
}
</style>
