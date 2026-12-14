<script setup lang="ts">
/** 测试项目私有工作空间字段，读公共登记列表，通过受控值回传 ID，空串解除关联。 */
import { onMounted, onScopeDispose, computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { listWorkspaces, type Workspace } from '@/services/workbench-settings'

/** 项目保存期间保持当前选择。 */
const props = defineProps<{
  /** 父表单正在提交。 */ busy: boolean
}>()
/** 父表单正在编辑的公共工作空间 ID，旧项目可能省略此字段。 */
const workspaceId = defineModel<string | undefined>()
/** 表单下拉使用空串显示未关联项目，并把用户的选择交给父表单。 */
const selection = computed({
  /** @returns 当前 ID，未关联时为空串。 */
  get: () => workspaceId.value ?? '',
  /** @param value 已选登记 ID，空字符串表示解除原关联。 */
  set: (value: string) => {
    workspaceId.value = value
  }
})
/** 公共登记及独立任务按原列表顺序展示。 */
const spaces = ref<Workspace[]>([])
/** 等待本机服务返回目录时禁用选择。 */
const loading = ref(false)
/** 列表读取失败后保留当前值并提供重试入口。 */
const failed = ref(false)
/** 当前选中项，登记已移除或列表未就绪时为空。 */
const selected = computed(() => spaces.value.find(({ id }) => id === workspaceId.value))
/** 由设置管理的常规工作空间。 */
const projects = computed(() => spaces.value.filter(({ worktree }) => !worktree))
/** 显式选中时才使用的独立任务工作空间。 */
const worktrees = computed(() => spaces.value.filter(({ worktree }) => !!worktree))
/** 字段卸载即结束查询，避免关闭设置后提交过期结果。 */
const lifetime = new AbortController()
onScopeDispose(() => lifetime.abort())

/** 读取设置登记列表，失败时显示重试并保留原关联。
 * @returns 本次查询收尾。
 */
async function load(): Promise<void> {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    const result = await listWorkspaces(lifetime.signal)
    if (!lifetime.signal.aborted) spaces.value = result
  } catch {
    if (!lifetime.signal.aborted) failed.value = true
  } finally {
    if (!lifetime.signal.aborted) loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="grid gap-1">
    <label class="testing-field">
      关联工作空间
      <select v-model="selection" class="testing-select" :disabled="props.busy || loading">
        <option value="">不关联工作空间</option>
        <option v-if="workspaceId && !selected" :value="workspaceId">
          {{ loading || failed ? '当前关联' : '当前关联已不可用' }}
        </option>
        <optgroup v-if="projects.length" label="已登记目录">
          <option v-for="space in projects" :key="space.id" :value="space.id">
            {{ space.name }}
          </option>
        </optgroup>
        <optgroup v-if="worktrees.length" label="独立任务工作区">
          <option v-for="space in worktrees" :key="space.id" :value="space.id">
            {{ space.name }}（{{ space.worktree?.branch }}）
          </option>
        </optgroup>
      </select>
    </label>
    <p v-if="loading" class="testing-muted" role="status">正在读取公共工作空间…</p>
    <div v-else-if="failed" class="flex flex-wrap items-center gap-2">
      <p class="text-xs text-danger" role="alert">无法读取公共工作空间。</p>
      <Button type="button" size="xs" variant="outline" :disabled="props.busy" @click="load"
        >重试</Button
      >
    </div>
    <p v-else-if="selected" class="testing-muted break-all">{{ selected.root }}</p>
    <p v-else-if="!spaces.length" class="testing-muted">可在「设置 → 工作空间」登记目录。</p>
  </div>
</template>
