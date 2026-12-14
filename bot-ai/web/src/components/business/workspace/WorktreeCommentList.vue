<script setup lang="ts">
/** 审查抽屉私有列表。按路径展示当前、已交接和历史批注，所有操作由抽屉接收。 */
import { computed } from 'vue'
import { Copy, Search } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { ReviewSide, type ReviewComment, type ReviewReceipt } from '@/services/worktree-comments'
import { ReviewFilter } from './useWorktreeComments'
import WorktreeGlyph from './WorktreeGlyph.vue'

/** 列表的受控分类、选择和行数据。 */
const props = defineProps<{
  /** 各分类按服务端原始内容展示。 */ grouped: Record<ReviewFilter, ReviewComment[]>
  /** 当前分类由使用者选择。 */ filter: ReviewFilter
  /** 待交接批注中主动取消的身份。 */ omitted: ReadonlySet<string>
  /** 操作中暂停重复变更。 */ busy: boolean
  /** 当前比较的短提交摘要。 */ commits: string
  /** 清理后的历史只提供原片段、复制和复核。 */ archive?: boolean
}>()
/** 列表动作由抽屉决定路由、校验与异步状态。 */
const emit = defineEmits<{
  /** 返回当前 Diff。 */ back: []
  /** 更换可见批注分类。 */ filter: [value: ReviewFilter]
  /** 设定一条意见是否纳入预览。 */ select: [id: string, checked: boolean]
  /** 回到原代码行。 */ locate: [item: ReviewComment]
  /** 以旧正文开始手工选择新行。 */ reanchor: [item: ReviewComment]
  /** 复制一条原始意见。 */ copy: [item: ReviewComment]
  /** 设置或撤销用户已解决标记。 */ resolve: [item: ReviewComment]
  /** 导航到实际交接的轮次。 */ receipt: [item: ReviewReceipt]
}>()
/** 按原侧路径聚合选中分类，保持片段可追溯。 */
const files = computed(() => {
  const grouped = new Map<string, ReviewComment[]>()
  for (const item of props.grouped[props.filter]) {
    const file = grouped.get(item.anchor.path) ?? []
    file.push(item)
    grouped.set(item.anchor.path, file)
  }
  return [...grouped].sort(([a], [b]) => a.localeCompare(b))
})
/** 对应 Figma 的标签文字，在每个类别后追加条数。 */
const labels = {
  [ReviewFilter.Pending]: '待交接',
  [ReviewFilter.Handed]: '已交接',
  [ReviewFilter.Old]: '旧版本'
}
</script>

<template>
  <div class="space-y-3">
    <div v-if="!archive" class="flex flex-wrap items-center justify-between gap-1">
      <Button size="xs" variant="ghost" @click="emit('back')"
        ><WorktreeGlyph name="back" class="!size-3.5" />返回 Diff</Button
      >
      <span class="font-mono text-[11px] text-muted-foreground">{{ commits }}</span>
    </div>
    <div v-if="!archive" class="flex flex-wrap gap-1" aria-label="批注状态筛选">
      <Button
        v-for="value in Object.values(ReviewFilter)"
        :key="value"
        size="xs"
        variant="ghost"
        :class="filter === value ? 'bg-accent text-accent-foreground' : 'text-muted-foreground'"
        :aria-pressed="filter === value"
        @click="emit('filter', value)"
      >
        {{ labels[value] }} {{ grouped[value].length }}
      </Button>
    </div>
    <p v-if="!files.length" class="rounded-md border bg-surface p-3 text-xs text-muted-foreground">
      此分类暂无批注。
    </p>
    <section v-for="[path, notes] in files" :key="path" class="grid gap-2">
      <h3 class="flex items-center gap-2 break-all font-mono text-[11px] text-muted-foreground">
        <WorktreeGlyph name="file" class="!size-3.5" />{{ path }}
      </h3>
      <article
        v-for="item in notes"
        :key="item.id"
        class="grid gap-2 rounded-md border bg-surface p-2.5"
      >
        <div class="flex flex-wrap items-center gap-2">
          <Checkbox
            v-if="filter === ReviewFilter.Pending"
            :model-value="!omitted.has(item.id)"
            :aria-label="`选择批注 · ${item.anchor.path} · 第 ${item.anchor.line} 行`"
            :disabled="busy"
            @update:model-value="emit('select', item.id, $event === true)"
          />
          <span
            v-if="filter === ReviewFilter.Old"
            class="rounded bg-warning-bg px-1.5 py-0.5 text-[11px] text-warning"
            >旧版本</span
          >
          <span
            class="rounded px-1.5 py-0.5 text-[11px]"
            :class="
              item.anchor.side === ReviewSide.Before
                ? 'bg-danger-bg text-danger'
                : 'bg-success-bg text-success'
            "
          >
            {{ item.anchor.side === ReviewSide.Before ? '修改前' : '修改后' }}第
            {{ item.anchor.line }} 行
          </span>
          <Button
            v-if="filter !== ReviewFilter.Old"
            size="xs"
            variant="ghost"
            class="ml-auto"
            @click="emit('locate', item)"
            ><Search />定位</Button
          >
          <span v-else class="ml-auto font-mono text-[11px] text-muted-foreground">{{
            (item.anchor.side === ReviewSide.Before
              ? item.version.baseCommit
              : item.version.sourceCommit
            ).slice(0, 7)
          }}</span>
        </div>
        <code class="whitespace-pre-wrap break-all font-mono text-[11px] text-muted-foreground">{{
          item.snippet
        }}</code>
        <p class="whitespace-pre-wrap break-words text-xs">{{ item.text }}</p>
        <div v-if="filter !== ReviewFilter.Pending" class="flex flex-wrap gap-1">
          <Button
            v-if="!archive && filter === ReviewFilter.Old && !item.resolved"
            size="xs"
            variant="ghost"
            :disabled="busy"
            @click="emit('reanchor', item)"
            ><WorktreeGlyph name="plus" class="!size-3.5" />复制到新版本</Button
          >
          <Button
            v-if="filter === ReviewFilter.Old"
            size="xs"
            variant="ghost"
            @click="emit('copy', item)"
            ><Copy />复制批注</Button
          >
          <Button
            v-if="item.receipt"
            size="xs"
            variant="ghost"
            @click="emit('receipt', item.receipt!)"
            ><WorktreeGlyph name="arrow" class="!size-3.5" />查看会话</Button
          >
          <Button
            size="xs"
            variant="ghost"
            class="ml-auto"
            :disabled="busy"
            @click="emit('resolve', item)"
          >
            <WorktreeGlyph :name="item.resolved ? 'refresh' : 'check'" class="!size-3.5" />{{
              item.resolved ? '重新打开' : '标记已解决'
            }}
          </Button>
        </div>
      </article>
    </section>
  </div>
</template>
