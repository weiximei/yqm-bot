<script setup lang="ts">
/** 运行历史私有区块。查询当前范围的失败组，打开报告由父页处理。隐藏或卸载时终止请求。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { testing } from '@/services/testing'
import { TestFailureCategory, type TestFailureGroup } from '@/services/testing-types'
import { testDate } from '../../presentation'

const props = defineProps<{
  /** 项目 ID，空值为全局。 */ projectId: string
  /** 当前工作台可见时才查询。 */ visible: boolean
}>()
const emit = defineEmits<{ /** 报告和项目身份。 */ run: [id: string, projectId: string] }>()
/** 已读取的近期聚合。 */
const groups = ref<TestFailureGroup[]>([])
/** 当前正在查询。 */
const loading = ref(false)
/** 加载失败原因，空值为无。 */
const error = ref('')
/** 手动重试时更新的请求序号。 */
const attempt = ref(0)
/** 每次渲染新增的最大组数。 */
const pageSize = 30
/** 当前可展示的组数上限。 */
const limit = ref(pageSize)
/** 分批展示的组。 */
const displayed = computed(() => groups.value.slice(0, limit.value))
/** 协议中的类别对应的用户用语。 */
const labels: Record<TestFailureCategory, string> = {
  [TestFailureCategory.Operation]: '步骤失败',
  [TestFailureCategory.Assertion]: '断言不符',
  [TestFailureCategory.Target]: '定位失败',
  [TestFailureCategory.Login]: '需要登录',
  [TestFailureCategory.Blocked]: '执行受阻',
  [TestFailureCategory.Browser]: '浏览器故障'
}

watch(
  [() => props.visible, () => props.projectId, attempt],
  async ([visible, projectId], _previous, cleanup) => {
    groups.value = []
    error.value = ''
    limit.value = pageSize
    loading.value = visible
    if (!visible) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const result = await testing.failureGroups(projectId, controller.signal)
      if (!controller.signal.aborted) groups.value = result
    } catch (reason) {
      if (!controller.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取失败聚合。'
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true }
)
</script>

<template>
  <article class="testing-panel">
    <div class="testing-panel-heading">
      <h3>失败聚合</h3>
      <span v-if="!loading && !error" class="testing-muted">{{ groups.length }} 组</span>
    </div>
    <p v-if="loading" role="status" class="testing-empty">正在核对近期运行…</p>
    <div v-else-if="error" class="testing-panel-row flex flex-wrap items-center gap-2">
      <p role="alert" class="text-danger">{{ error }}</p>
      <Button variant="outline" size="sm" @click="attempt++">重试</Button>
    </div>
    <p v-else-if="!groups.length" class="testing-empty">近期没有可聚合的失败。</p>
    <template v-else>
      <details v-for="group in displayed" :key="group.id" class="testing-panel-row">
        <summary class="cursor-pointer wrap-anywhere">
          <span class="font-medium"
            >{{ group.case }}{{ group.step ? ' · ' + group.step : '' }}</span
          >
          <span class="ml-2 text-xs text-muted-foreground">
            {{ group.environment }} · {{ labels[group.category] }} ·
            {{ group.occurrences.length }} 轮 · {{ group.resolved ? '复测通过' : '待复测' }}
          </span>
        </summary>
        <p v-if="group.occurrences[0]" class="testing-muted mt-2">
          最早 {{ testDate(group.occurrences.at(-1)?.at ?? '') }} · 最近
          {{ testDate(group.occurrences[0].at) }}
        </p>
        <ul class="mt-2 grid gap-2">
          <li
            v-for="entry in group.occurrences"
            :key="entry.runId"
            class="flex flex-wrap items-center gap-2"
          >
            <span>{{ testDate(entry.at) }} · {{ entry.version || '版本未登记' }}</span>
            <Button variant="outline" size="xs" @click="emit('run', entry.runId, group.projectId)"
              >打开失败报告</Button
            >
          </li>
          <li v-if="group.resolved" class="flex flex-wrap items-center gap-2">
            <span class="text-success"
              >复测通过 · {{ group.resolved.version || '版本未登记' }}</span
            >
            <Button
              variant="outline"
              size="xs"
              @click="emit('run', group.resolved.runId, group.projectId)"
              >打开复测报告</Button
            >
          </li>
        </ul>
      </details>
      <div v-if="limit < groups.length" class="testing-panel-row">
        <Button variant="outline" size="sm" @click="limit += pageSize">显示更多</Button>
      </div>
    </template>
  </article>
</template>
