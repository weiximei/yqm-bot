<script setup lang="ts">
/** 任务页私有差异浮层，对照最近正式用例与当前建议稿。编辑动作回到既有用例编辑器。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import type { TestAsset, TestRequirement } from '@/services/testing-types'

/** 当前打开的改稿及其来源。 */
const props = defineProps<{
  /** 受控开关。 */ open: boolean
  /** 规则的确认原话和当前预期。 */ requirement?: TestRequirement
  /** 规则更正前关联的用例。 */ prior?: TestAsset
  /** 当前生成的改稿。 */ proposal?: TestAsset
}>()
/** 告知任务页关闭或进入编辑。 */
const emit = defineEmits<{
  /** 关闭本次比较。 */ close: []
  /** 继续编辑指定建议稿。 */ edit: [id: string]
}>()
/** 原用例最近正式版本，无发布记录时可查看原草稿。 */
const version = computed(() => props.prior?.versions.at(-1))
/** 对照已有版本的标题、预期和步骤名称。 */
const previous = computed(() => version.value?.definition ?? props.prior?.draft)
</script>

<template>
  <Dialog :open="open" @update:open="!$event && emit('close')">
    <DialogContent class="max-h-[88dvh] max-w-[760px] overflow-y-auto">
      <DialogTitle>预期结果对照</DialogTitle>
      <DialogDescription>{{
        proposal?.draft.name || '查看规则明确后的用例修订。'
      }}</DialogDescription>
      <div class="grid gap-3 sm:grid-cols-2">
        <article class="rounded-md bg-warning-bg p-3">
          <h3 class="text-sm font-medium text-warning">
            原预期{{ version ? ' · V' + version.number : '' }}
          </h3>
          <p class="mt-2 break-words text-sm">
            {{ previous?.goal || '原用例不可用或未记录预期。' }}
          </p>
          <ol
            v-if="previous?.steps?.length"
            class="mt-3 list-inside list-decimal space-y-1 text-xs"
          >
            <li v-for="(step, index) in previous.steps" :key="index">{{ step.name }}</li>
          </ol>
        </article>
        <article class="rounded-md bg-success-bg p-3">
          <h3 class="text-sm font-medium text-success">修改草稿</h3>
          <p class="mt-2 break-words text-sm">{{ proposal?.draft.goal || '草稿未记录预期。' }}</p>
          <ol
            v-if="proposal?.draft.steps?.length"
            class="mt-3 list-inside list-decimal space-y-1 text-xs"
          >
            <li v-for="(step, index) in proposal.draft.steps" :key="index">{{ step.name }}</li>
          </ol>
        </article>
      </div>
      <article v-if="requirement" class="testing-panel">
        <h3 class="text-sm font-medium">需求依据</h3>
        <p class="mt-2 whitespace-pre-wrap break-words text-sm">{{ requirement.source }}</p>
      </article>
      <footer class="testing-dialog-actions">
        <Button size="sm" variant="outline" @click="emit('close')">返回任务</Button>
        <Button v-if="proposal" size="sm" @click="emit('edit', proposal.id)">编辑修改草稿</Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>
