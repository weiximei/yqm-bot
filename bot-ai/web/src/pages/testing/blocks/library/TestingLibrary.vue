<script setup lang="ts">
/** 私有用例和套件表格。搜索、模块、共享依赖筛选均在本地索引执行。 */
import { computed, ref } from 'vue'
import { Search } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Input } from '@/components/ui/input'
import { AssetKind, type TestAsset, type TestRun } from '@/services/testing-types'
import { assetLabel, currentDefinition } from '../../presentation'
import DefinitionExchange from './DefinitionExchange.vue'
import type { TestProject } from '@/services/testing-types'
import RunState from '../runs/RunState.vue'

/** 页面传入当前项目所属资产和报告。 */
const props = defineProps<{
  /** 用例或套件，测试编排从独立视图打开。 */ kind: AssetKind.Case | AssetKind.Suite
  /** 当前项目资产。 */ assets: TestAsset[]
  /** 当前项目报告。 */ runs: TestRun[]
  /** 没有项目时允许引导创建，不提交空归属。 */ hasProject: boolean
  /** 项目定义交换时需要显式绑定本机环境。 */ project?: TestProject
  /** 当前项目刚从试跑报告保存的用例。 */ savedFromTrial?: TestAsset
}>()
/** 资产操作和切换用例库页签。 */
const emit = defineEmits<{
  /** 已导入项目定义。 */ refresh: []
  /** 打开已登记站点的录制入口。 */ record: []
  /** 进入独立的测试编排入口。 */ flows: []
  /** 打开空编辑器。 */ create: []
  /** 打开 AI 起草浮层。 */ draft: []
  /** 编辑已保存资产。 */ edit: [value: TestAsset]
  /** 选择运行设置。 */ run: [value: TestAsset]
}>()
/** 可清空的名称、编号或目标查询。 */
const query = ref('')
/** 模块筛选，空表示不限。 */
const module = ref('')
/** 公共依赖筛选，空表示不限。 */
const dependency = ref('')
/** 本页签资产。 */
const items = computed(() => props.assets.filter((a) => a.kind === props.kind))
/** 模块和依赖来自已保存资产，不制造选项。 */
const modules = computed(() => [...new Set(items.value.map((a) => a.draft.module).filter(Boolean))])
/** 共享依赖去重列表。 */
const dependencies = computed(() => [
  ...new Set(items.value.flatMap((a) => a.draft.dependencies ?? []))
])
/** 应用用户填写的筛选条件。 */
const visible = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return items.value.filter(
    (item) =>
      (!needle ||
        [item.id, item.draft.name, item.draft.goal].some((value) =>
          value.toLowerCase().includes(needle)
        )) &&
      (!module.value || item.draft.module === module.value) &&
      (!dependency.value || item.draft.dependencies?.includes(dependency.value))
  )
})
</script>
<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>{{ kind === AssetKind.Suite ? '回归套件' : '用例库' }}</h2>
        <p v-if="savedFromTrial && kind === AssetKind.Case" role="status">
          已保存用例 {{ savedFromTrial.draft.name }}
        </p>
        <p v-else>
          {{
            kind === AssetKind.Suite
              ? '组织测试用例与编排流程，查看套件实测结果。'
              : '项目内的用例和测试流程。'
          }}
        </p>
      </div>
      <div class="testing-actions">
        <Button variant="outline" size="sm" :disabled="!hasProject" @click="emit('create')"
          ><TestingActionIcon name="add" />{{
            kind === AssetKind.Suite ? '新建回归套件' : '手动新建用例'
          }}</Button
        >
        <Button
          v-if="kind !== AssetKind.Suite"
          size="sm"
          :disabled="!hasProject"
          @click="emit('draft')"
          ><TestingActionIcon name="draft" />AI 起草用例</Button
        >
        <Button v-if="hasProject && kind === AssetKind.Case" size="sm" @click="emit('record')"
          ><TestingActionIcon name="record" />录制用例</Button
        >
      </div>
    </header>
    <DefinitionExchange
      v-if="project"
      :key="project.id"
      :project="project"
      @refresh="emit('refresh')"
    />
    <div v-if="kind === AssetKind.Case" class="testing-actions" aria-label="用例库类型">
      <Button size="sm" aria-pressed="true"><TestingActionIcon name="document" />测试用例</Button>
      <Button size="sm" variant="outline" @click="emit('flows')">
        <TestingActionIcon name="flow" />测试流程
      </Button>
    </div>
    <div class="testing-actions">
      <label class="relative flex min-w-[160px] flex-1 items-center">
        <Search class="pointer-events-none absolute left-2.5 size-4 text-muted-foreground" />
        <Input
          v-model="query"
          class="pl-8"
          type="search"
          placeholder="搜索名称或编号"
          aria-label="搜索名称或编号"
        />
      </label>
      <select v-model="module" class="testing-select" aria-label="筛选模块">
        <option value="">全部模块</option>
        <option v-for="item in modules" :key="item">{{ item }}</option>
      </select>
      <select v-model="dependency" class="testing-select" aria-label="筛选共享依赖">
        <option value="">全部共享依赖</option>
        <option v-for="item in dependencies" :key="item">{{ item }}</option>
      </select>
    </div>
    <article class="testing-panel">
      <div class="testing-panel-heading">
        <h3>{{ assetLabel[kind] }}</h3>
        <span class="testing-muted">{{ visible.length }} 项</span>
      </div>
      <p v-if="!visible.length" class="testing-empty">
        {{
          hasProject ? '暂无符合条件的' + assetLabel[kind] : '请先在「项目与环境」创建测试项目。'
        }}
      </p>
      <div v-else class="testing-table-wrap">
        <table class="testing-table">
          <thead>
            <tr>
              <th scope="col">{{ assetLabel[kind] }}</th>
              <th scope="col">模块</th>
              <th scope="col">状态</th>
              <th scope="col">结果</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in visible" :key="item.id">
              <td>{{ item.draft.name }}</td>
              <td>{{ item.draft.module || '—' }}</td>
              <td>{{ currentDefinition(item) ? '已保存' : '草稿' }}</td>
              <td>
                <RunState :status="runs.find((run) => run.start.assetId === item.id)?.status" />
              </td>
              <td>
                <div class="testing-actions">
                  <Button size="sm" variant="outline" @click="emit('edit', item)"
                    ><TestingActionIcon name="open" />打开</Button
                  >
                  <Button
                    v-if="currentDefinition(item)"
                    size="sm"
                    variant="ghost"
                    @click="emit('run', item)"
                    ><TestingActionIcon name="play" />运行</Button
                  >
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </article>
  </section>
</template>
