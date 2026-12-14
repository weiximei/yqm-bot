<script setup lang="ts">
/** 测试编排私有列表。页面提供资产和运行索引，筛选只影响展示，右栏插槽承载 AI 表单。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { currentDefinition, lastVersion } from '../../presentation'
import type { TestAsset, TestRun } from '@/services/testing-types'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import RunState from '../runs/RunState.vue'

const props = defineProps<{
  /** 所属项目的显示名称，空值表示无项目。 */ project: string
  /** 已筛选到当前项目的流程资产。 */ flows: TestAsset[]
  /** 当前项目的运行列表，按最新优先。 */ runs: TestRun[]
  /** AI 编排表单是否展开。 */ drafting: boolean
}>()
const emit = defineEmits<{
  /** 打开空白流程。 */ create: []
  /** 打开 AI 编排表单。 */ draft: []
  /** 打开已有流程。 */ edit: [flow: TestAsset]
}>()
defineSlots<{
  /** 页面传入受控的 AI 编排表单。 */
  draft?: () => unknown
}>()

/** 流程列表可选状态。 */
enum FlowFilter {
  /** 所有状态。 */ All = '',
  /** 暂未启用当前定义。 */ Draft = 'draft',
  /** 已启用当前定义。 */ Saved = 'saved'
}
/** 名称或 ID 查询。 */
const query = ref('')
/** 默认显示所有状态。 */
const status = ref(FlowFilter.All)
/** 以真实资产及其最近运行生成表格行。 */
const rows = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return props.flows.flatMap((flow) => {
    const saved = !!currentDefinition(flow)
    if (
      (status.value && status.value !== (saved ? FlowFilter.Saved : FlowFilter.Draft)) ||
      (needle &&
        ![flow.id, flow.draft.name].some((value) => value.toLocaleLowerCase().includes(needle)))
    )
      return []
    return [{ flow, saved, run: props.runs.find((run) => run.start.assetId === flow.id) }]
  })
})
</script>

<template>
  <section class="testing-section min-w-0">
    <header class="testing-heading min-h-[72px] items-center border-b pb-4">
      <div>
        <h2 class="!text-[28px] !leading-10">测试编排</h2>
        <p v-if="project">查看或编辑{{ project }}中的测试流程。</p>
      </div>
      <div class="testing-actions">
        <Button size="sm" variant="outline" :disabled="!project" @click="emit('create')">
          <TestingActionIcon name="flow-create" />手动新建
        </Button>
        <Button size="sm" :disabled="!project" :aria-expanded="drafting" @click="emit('draft')">
          <TestingActionIcon name="flow-draft" />AI 编排
        </Button>
      </div>
    </header>
    <div class="grid items-start gap-3" :class="{ 'flow-library-with-draft': drafting }">
      <div class="grid min-w-0 gap-3">
        <div class="testing-actions">
          <label class="relative flex min-w-40 flex-1 items-center sm:max-w-64">
            <TestingActionIcon
              name="flow-search"
              class="pointer-events-none absolute left-2.5 text-muted-foreground"
            />
            <Input
              v-model="query"
              class="pl-8"
              type="search"
              placeholder="搜索流程名称或编号"
              aria-label="搜索流程名称或编号"
            />
          </label>
          <select v-model="status" class="testing-select" aria-label="筛选流程状态">
            <option :value="FlowFilter.All">全部状态</option>
            <option :value="FlowFilter.Draft">草稿</option>
            <option :value="FlowFilter.Saved">已保存</option>
          </select>
          <span class="ml-auto text-muted-foreground">{{ rows.length }} 个流程</span>
        </div>
        <div class="overflow-auto rounded-xl border bg-card">
          <table v-if="rows.length" class="w-full text-left text-xs">
            <thead class="bg-secondary text-muted-foreground">
              <tr>
                <th class="px-3 py-2 font-normal" scope="col">流程名称</th>
                <th class="px-2 py-2 font-normal" scope="col">状态</th>
                <th class="px-2 py-2 font-normal" scope="col">最近运行</th>
                <th class="px-2 py-2 font-normal" scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="{ flow, saved, run } in rows" :key="flow.id" class="border-t">
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-2">
                    <TestingActionIcon class="text-primary" name="flow-record" />
                    <div class="min-w-0">
                      <p class="break-words text-[13px] font-medium">{{ flow.draft.name }}</p>
                      <p class="mt-0.5 text-[11px] text-muted-foreground">
                        <span :title="flow.id">{{ flow.id }}</span> ·
                        {{ flow.draft.members.length }} 个环节
                      </p>
                    </div>
                  </div>
                </td>
                <td class="px-2 py-2">
                  <span
                    class="rounded px-1.5 py-1 whitespace-nowrap"
                    :class="
                      saved ? 'bg-success-bg text-success' : 'bg-accent text-accent-foreground'
                    "
                  >
                    {{
                      saved && !flow.current && lastVersion(flow)
                        ? 'V' + lastVersion(flow)
                        : saved
                          ? '已保存'
                          : '草稿'
                    }}
                  </span>
                </td>
                <td class="px-2 py-2 whitespace-nowrap">
                  <RunState v-if="run" :status="run.status" />
                  <span v-else class="text-muted-foreground">尚未试跑</span>
                </td>
                <td class="px-2 py-2">
                  <Button
                    size="xs"
                    variant="ghost"
                    class="text-primary"
                    @click="emit('edit', flow)"
                  >
                    编辑<TestingActionIcon name="flow-edit" />
                  </Button>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-else class="testing-empty">
            {{ project ? '暂无符合条件的测试流程。' : '请先在「项目与环境」创建测试项目。' }}
          </p>
        </div>
      </div>
      <slot v-if="drafting" name="draft" />
    </div>
  </section>
</template>

<style scoped>
@media (min-width: 1050px) {
  .flow-library-with-draft {
    grid-template-columns: minmax(0, 1fr) minmax(280px, 365px);
  }
}
</style>
