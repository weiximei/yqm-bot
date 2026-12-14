<script setup lang="ts">
/** 私有运行历史。保存过滤状态、打开持久报告，不从示例生成数据。 */
import { computed, ref } from 'vue'
import { Search } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { TestOutcome, type TestRun } from '@/services/testing-types'
import { outcomeLabel, testDate, triggerLabel } from '../../presentation'
import RunState from './RunState.vue'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import FailureGroups from './FailureGroups.vue'
/** 当前项目或全局报告列表。 */
const props = defineProps<{
  /** 最近持久报告。 */ runs: TestRun[]
  /** 当前项目身份，空时显示全局。 */ projectId: string
  /** 工作台是否可见。 */ active: boolean
}>()
/** 打开报告。 */
const emit = defineEmits<{
  /** 报告 ID，聚合结果同时返回项目。 */ run: [id: string, projectId?: string]
}>()
/** 运行历史当前是否查看同类故障。 */
const grouped = ref(false)
/** 名称、环境或报告编号搜索。 */
const query = ref('')
/** 本轮过滤状态，空值不限。 */
const status = ref<TestOutcome | ''>('')
/** 过滤后按受理时间倒序。 */
const visible = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return props.runs
    .filter(
      (run) =>
        (!status.value || run.status === status.value) &&
        [run.id, run.name, run.environment.name].some((value) =>
          value.toLowerCase().includes(needle)
        )
    )
    .sort((a, b) => Date.parse(b.created) - Date.parse(a.created))
})
</script>
<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div>
        <h2>运行历史</h2>
        <p>查看保存的版本快照、执行过程和报告。</p>
      </div>
    </header>
    <div class="testing-actions" aria-label="运行历史视图">
      <Button
        size="sm"
        :variant="grouped ? 'outline' : 'default'"
        :aria-pressed="!grouped"
        @click="grouped = false"
        >运行记录</Button
      >
      <Button
        size="sm"
        :variant="grouped ? 'default' : 'outline'"
        :aria-pressed="grouped"
        @click="grouped = true"
        >重复失败</Button
      >
    </div>
    <FailureGroups
      v-if="grouped"
      :project-id="projectId"
      :visible="active"
      @run="(id, owner) => emit('run', id, owner)"
    />
    <template v-else>
      <div class="testing-actions">
        <label class="relative flex-1"
          ><Search
            class="pointer-events-none absolute top-2 left-2 size-4 text-muted-foreground" /><Input
            v-model="query"
            class="pl-8"
            type="search"
            placeholder="搜索名称、环境或运行编号"
            aria-label="搜索运行记录"
        /></label>
        <select v-model="status" class="testing-select" aria-label="筛选结果">
          <option value="">全部结果</option>
          <option v-for="item in TestOutcome" :key="item" :value="item">
            {{ outcomeLabel[item] }}
          </option>
        </select>
      </div>
      <article class="testing-panel">
        <div class="testing-panel-heading">
          <h3>运行记录</h3>
          <span class="testing-muted">{{ visible.length }} 项</span>
        </div>
        <p v-if="!visible.length" class="testing-empty">暂无符合条件的运行。</p>
        <div v-else class="testing-table-wrap">
          <table class="testing-table">
            <thead>
              <tr>
                <th scope="col">运行</th>
                <th scope="col">结果</th>
                <th scope="col">环境与版本</th>
                <th scope="col">来源</th>
                <th scope="col">开始时间</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="run in visible" :key="run.id">
                <td>{{ run.name }}<br /><small class="testing-muted">{{ run.id }}</small></td>
                <td><RunState :status="run.status" /></td>
                <td>{{ run.environment.name }} · {{ run.environment.version || '—' }}</td>
                <td>{{ triggerLabel[run.trigger] }}</td>
                <td>{{ testDate(run.created) }}</td>
                <td>
                  <Button size="sm" variant="outline" @click="emit('run', run.id)"
                    ><TestingActionIcon name="open" />打开报告</Button
                  >
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </article>
    </template>
  </section>
</template>
