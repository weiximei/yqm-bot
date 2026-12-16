<script setup lang="ts">
/** 公共会话技能选择器，受控输出本轮引用。目标切换即清空并取消旧读取，默认项需展示后才会提交。
 * @example
 * <SkillPicker v-model="selection" :target="{ ownerId: session.id, agent: true }" />
 */
import { computed, shallowRef, ref, watch } from 'vue'
import {
  BindingMode,
  SelectionMode,
  centerRead,
  skillCatalog,
  type SkillTarget,
  type SkillSelection
} from '@/services/skill-center'
import { ChatResourceOrigin } from '@/services/cli-skills'
import { LocalRequestError } from '@/services/local-request'
import { Button } from '@/components/ui/button'
/** 外层控制实际接收者。 */
const props = defineProps<{
  /** 已选执行目标。 */ target: SkillTarget
  /** 多成员分配必须逐个手动选择。 */ manual?: boolean
  /** 正在提交时禁止修改。 */ disabled?: boolean
}>()
/** 当前选择，未指定时允许快捷输入。 */
const selected = defineModel<SkillSelection>()
/** 核验过的目录。 */
const catalog = shallowRef<ReturnType<typeof skillCatalog.parse>>()
/** 可恢复的加载错误。 */
const failure = ref('')
/** 重新读取代次。 */
const revision = ref(0)
/** 输入过滤词，按来源名和摘要本地匹配。 */
const search = ref('')
/** 过滤时保留当前选择，避免列表变化导致视觉误选。 */
const options = computed(() =>
  catalog.value?.items.filter(
    (x) =>
      x.skillId === value.value ||
      [x.name, x.description, x.slug].join(' ').toLowerCase().includes(search.value.toLowerCase())
  )
)
/** 目标身份值变化才刷新，输入正文变化不触发请求。 */
const key = computed(() => JSON.stringify(props.target))
/** 当前明确或默认选择的展示值。 */
const value = computed(() =>
  selected.value?.mode === SelectionMode.None
    ? ''
    : (selected.value?.items?.[0]?.skillId ??
      (selected.value?.mode === SelectionMode.Inherit ? catalog.value?.defaults[0]?.skillId : ''))
)
/** 当前选项说明。 */
const active = computed(() => catalog.value?.items.find((x) => x.skillId === value.value))
watch(
  [key, revision],
  async (_, __, cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    search.value = ''
    catalog.value = undefined
    failure.value = ''
    selected.value = undefined
    try {
      const data = await centerRead('/catalog', skillCatalog, controller.signal, props.target)
      if (controller.signal.aborted) return
      catalog.value = data
      if (!props.manual && data.defaults.length === 1)
        selected.value = { mode: SelectionMode.Inherit, previewId: data.previewId }
    } catch (error) {
      if (
        !controller.signal.aborted &&
        !(error instanceof LocalRequestError && error.status === 404)
      )
        failure.value = '技能目录读取失败'
    }
  },
  { immediate: true }
)
// 本轮受理后父级释放选择。下一轮重读默认值，明确清空在本轮始终保留。
watch(selected, (next, previous) => {
  if (!next && previous && catalog.value && !props.manual) revision.value++
})
/** 从已显示目录提取允许提交的字段，清空后本轮不继承。
 * @param event 原生选择事件。
 */
function choose(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const id = event.target.value
  const item = catalog.value?.items.find((x) => x.skillId === id)
  selected.value = item
    ? {
        mode: SelectionMode.Explicit,
        previewId: catalog.value?.previewId,
        items: [
          {
            origin: item.origin,
            skillId: item.skillId,
            versionId: item.versionId,
            memberId: item.memberId
          }
        ]
      }
    : { mode: SelectionMode.None }
}
</script>
<template>
  <div
    v-if="catalog?.items.length || failure"
    class="flex min-w-0 flex-wrap items-center gap-2 px-2 py-1 text-xs text-muted-foreground"
  >
    <input
      v-if="catalog && catalog.items.length > 4"
      v-model.trim="search"
      aria-label="筛选平台技能"
      placeholder="筛选技能"
      class="w-24 rounded-md border border-border bg-background px-2 py-1 text-foreground"
    />
    <label v-if="catalog" class="flex min-w-0 items-center gap-2"
      >技能
      <select
        aria-label="本轮平台技能"
        class="max-w-56 rounded-md border border-border bg-background px-2 py-1 text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        :disabled="disabled"
        :value="value"
        @change="choose"
      >
        <option value="">本轮不使用</option>
        <option
          v-for="entry in options"
          :key="entry.skillId"
          :value="entry.skillId"
          :disabled="!!entry.reason"
        >
          {{ entry.origin === ChatResourceOrigin.Builtin ? '系统内置 · ' : '' }}{{ entry.name }} ·
          {{ entry.slug }} · {{ entry.versionId.slice(0, 8) }}
          {{
            entry.reason ||
            (entry.mode === BindingMode.Recommend
              ? '推荐'
              : entry.mode === BindingMode.Default
                ? '默认'
                : '')
          }}
        </option>
      </select></label
    >
    <span v-if="active" :title="active.description" class="max-w-full truncate text-primary"
      >{{ selected?.mode === SelectionMode.Inherit ? '默认 · ' : ''
      }}{{ active.description.slice(0, 32) }} · {{ active.scope.split(':')[0] }} ·
      {{ active.versionId.slice(0, 8) }}
      {{ Object.values(active.requires).filter(Boolean).join(' · ') }}</span
    >
    <span v-else-if="(catalog?.defaults.length ?? 0) > 1">多个默认值，请手动选择</span>
    <a
      v-if="
        catalog?.items.some(
          (x) => x.origin === ChatResourceOrigin.Builtin && x.reason.includes('MCP')
        )
      "
      class="text-primary underline"
      href="/?workspace=settings&amp;section=mcp"
      target="_blank"
      rel="noopener noreferrer"
      >内置技能待授权</a
    >
    <span v-if="failure" role="alert">{{ failure }}</span>
    <Button type="button" size="sm" variant="ghost" :disabled="disabled" @click="revision++"
      >刷新技能</Button
    >
  </div>
</template>
