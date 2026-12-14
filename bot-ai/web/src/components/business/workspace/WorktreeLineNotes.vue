<script setup lang="ts">
/** 审查 diff 的行内编辑和已保存意见。只渲染当前真实代码行，用事件交由抽屉串行保存。 */
import { useId, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { ReviewSide, type ReviewComment, type ReviewLine } from '@/services/worktree-comments'
import WorktreeGlyph from './WorktreeGlyph.vue'

/** 由抽屉传入受控的行内状态。 */
const props = defineProps<{
  /** 真实修改侧和文件行号。 */ line: ReviewLine
  /** 该行编辑时的正文，未编辑时省略。 */ text?: string
  /** 当前行持久化的批注。 */ items?: readonly ReviewComment[]
  /** 操作结算前禁止重复提交。 */ busy: boolean
  /** 写入失败说明，仅在编辑该行时传入。 */ error?: string
}>()
/** 发送输入和用户显式操作，组件自身不写存储。 */
const emit = defineEmits<{
  /** 用户尚未保存的正文。 */ input: [text: string]
  /** 显式保存正在编辑的正文。 */ save: []
  /** 放弃本次编辑。 */ cancel: []
  /** 编辑一条既有未交接意见。 */ edit: [item: ReviewComment]
  /** 删除一条既有未交接意见。 */ remove: [item: ReviewComment]
}>()
/** 与辅助说明关联的控件 ID。 */ const label = useId()
/** 当前输入控件的外层，用于编辑后移动键盘焦点。 */ const editor =
  useTemplateRef<HTMLElement>('editor')
watch(
  () => props.text !== undefined,
  (opened) => {
    if (opened) editor.value?.querySelector('textarea')?.focus()
  },
  { immediate: true, flush: 'post' }
)
</script>

<template>
  <div
    v-if="text !== undefined"
    ref="editor"
    class="space-y-2 border-y bg-surface px-2.5 py-2 font-sans"
  >
    <span
      class="rounded px-1.5 py-0.5 text-[11px]"
      :class="
        line.side === ReviewSide.Before ? 'bg-danger-bg text-danger' : 'bg-success-bg text-success'
      "
    >
      {{ line.side === ReviewSide.Before ? '修改前' : '修改后' }}第 {{ line.line }} 行
    </span>
    <label :for="label" class="sr-only">批注正文</label>
    <Textarea
      :id="label"
      :model-value="text"
      :disabled="busy"
      placeholder="批注正文"
      class="min-h-16 text-xs"
      :aria-invalid="!!error"
      @update:model-value="emit('input', String($event ?? ''))"
    />
    <p v-if="error" class="text-xs text-danger" role="alert">{{ error }} 输入已保留。</p>
    <div class="flex flex-wrap justify-end gap-2">
      <Button variant="ghost" size="xs" :disabled="busy" @click="emit('cancel')">
        <WorktreeGlyph name="close" class="!size-3.5" />取消
      </Button>
      <Button size="xs" :disabled="busy" @click="emit('save')">
        <WorktreeGlyph :name="error ? 'refresh' : 'check'" class="!size-3.5" />{{
          busy ? '正在保存…' : error ? '重新保存' : '保存批注'
        }}
      </Button>
    </div>
  </div>
  <article
    v-for="item in items"
    :key="item.id"
    class="min-w-0 border-b bg-accent px-2.5 py-2 font-sans text-accent-foreground"
  >
    <span class="text-[11px] text-primary"
      >{{ line.side === ReviewSide.Before ? '修改前' : '修改后' }}第 {{ line.line }} 行</span
    >
    <p class="mt-1 whitespace-pre-wrap break-words text-xs">{{ item.text }}</p>
    <div class="mt-1 flex flex-wrap items-center gap-1">
      <span class="mr-auto text-[10px] text-muted-foreground">{{
        item.resolved ? '已解决' : item.receipt ? '已发送' : '已保存 · 待交接'
      }}</span>
      <template v-if="!item.receipt && !item.resolved">
        <Button variant="ghost" size="xs" :disabled="busy" @click="emit('edit', item)"
          ><WorktreeGlyph name="edit" class="!size-3.5" />编辑</Button
        >
        <Button variant="ghost" size="xs" :disabled="busy" @click="emit('remove', item)"
          ><WorktreeGlyph name="trash" class="!size-3.5 text-danger" />删除</Button
        >
      </template>
    </div>
  </article>
</template>
