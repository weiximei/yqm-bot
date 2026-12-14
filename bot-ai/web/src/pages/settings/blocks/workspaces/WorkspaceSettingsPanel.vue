<script setup lang="ts">
/** 设置页私有空间表单。用受控副本编辑名称与绝对路径，由 Go 校验并保存。访问规则可展开，目录活动由父级读回。 */
import { computed } from 'vue'
import { Clock } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import type { Workspace, WorkspaceActivity } from '@/services/workbench-settings'
import { SettingsActionIcon } from '../../types'

/** 当前可选空间和受控编辑位置。 */
const props = defineProps<{
  /** 已保存项与当前页面空白草稿。 */ spaces: readonly Workspace[]
  /** 当前正在编辑的空间，空时仅显示新增入口。 */ current?: Workspace
  /** 服务请求开始后临时禁用操作。 */ busy: boolean
  /** 是否已取得真实空间列表。 */ loaded: boolean
  /** 当前表单路径是否与 Go 已确认的路径一致。 */ registered: boolean
  /** 当前已登记空间的实际使用计数。 */ activity?: WorkspaceActivity
  /** 当前目录活动状态读取失败提示。 */ activityError: string
}>()

/** 给可用的活动计数生成来自各入口的摘要。 */
const activeTasks = computed(() => {
  const activity = props.activity
  if (!activity) return ''
  return [
    activity.bot ? `Bot · ${activity.bot} 项活动任务` : '',
    activity.agent ? `Agent · ${activity.agent} 项活动任务` : ''
  ]
    .filter(Boolean)
    .join('　')
})
/** 用户意图由父级处理。 */
const emit = defineEmits<{
  /** 切换当前编辑空间。 */ select: [id: string]
  /** 提交编辑副本给页面。 */ change: [space: Workspace]
  /** 重试服务读取。 */ retry: []
}>()

/** 更新空间的一个字段，保留身份和版本。
 * @param field 当前编辑字段。
 * @param value 用户输入。
 */
function edit(field: 'name' | 'root', value: string | number): void {
  if (props.current && !props.current.worktree)
    emit('change', { ...props.current, [field]: String(value) })
}
</script>

<template>
  <div class="settings-stack">
    <p v-if="!loaded && busy" class="settings-caption" role="status">正在读取工作空间…</p>
    <Button v-else-if="!loaded" variant="outline" class="self-start" @click="emit('retry')"
      ><SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />重新读取工作空间</Button
    >
    <template v-else>
      <section class="settings-card grid gap-3 p-4" aria-label="已登记目录">
        <div class="flex items-center justify-between gap-2">
          <h3>已登记目录</h3>
          <span class="settings-caption">{{ spaces.length }} 个工作空间</span>
        </div>
        <div class="flex flex-wrap gap-2" aria-label="选择工作空间">
          <Button
            v-for="space in spaces"
            :key="space.id"
            variant="ghost"
            :class="{ 'bg-sidebar-item-selected': current?.id === space.id }"
            :aria-pressed="current?.id === space.id"
            :disabled="busy"
            @click="emit('select', space.id)"
          >
            <SettingsIcon :name="SettingsActionIcon.Folder" :size="16" />{{
              space.name || '新工作空间'
            }}
          </Button>
        </div>
        <div v-if="current" class="space-fields">
          <label class="space-field">
            空间名称
            <Input
              :model-value="current.name"
              required
              :maxlength="40"
              :disabled="busy || !!current.worktree"
              @update:model-value="edit('name', $event)"
            />
          </label>
          <label class="space-field">
            根目录
            <Input
              :model-value="current.root"
              required
              :maxlength="2000"
              :disabled="busy || !!current.worktree"
              placeholder="输入当前系统的绝对目录"
              @update:model-value="edit('root', $event)"
            />
          </label>
        </div>
        <p v-if="current" class="settings-caption">
          {{
            current.worktree
              ? '由独立任务管理，可从 Agent 工作台打开或清理。'
              : '保存前验证本机绝对路径。可以在 Bot 和 Agent 工作台选择已登记目录。'
          }}
        </p>
      </section>
      <section class="space-access">
        <h3>目录访问规则</h3>
        <details class="space-rule">
          <summary>
            <span>
              <span>允许的根目录</span>
              <span class="settings-caption">{{ current?.root || '请先登记工作空间。' }}</span>
            </span>
            <span class="space-rule-state">
              {{ registered ? '只读' : '待确认' }}<SettingsIcon name="chevron" :size="16" />
            </span>
          </summary>
          <p class="settings-caption space-rule-detail">
            支持本机目录的连接可在已登记的根目录及其子目录中工作。保存设置时会验证实际路径。
          </p>
        </details>
        <details class="space-rule">
          <summary>
            <span>
              <span>目录外的路径</span>
              <span class="settings-caption">访问范围变化需要重新确认</span>
            </span>
            <span class="space-rule-state">受限<SettingsIcon name="chevron" :size="16" /></span>
          </summary>
          <p class="settings-caption space-rule-detail">
            使用其他目录前需重新登记并选择。运行中的任务继续使用开始时确认的目录。
          </p>
        </details>
        <p class="settings-caption">Bot 与 Agent 共用目录活动状态。修改空间只影响后续任务。</p>
      </section>
      <section v-if="registered" class="space-activity" aria-label="目录占用" role="status">
        <h3>
          <Clock :size="16" :stroke-width="1.5" aria-hidden="true" />
          {{ activeTasks ? '此目录有活动任务' : '目录占用' }}
        </h3>
        <p class="settings-caption">
          {{ activeTasks || activityError || (activity ? '暂无活动任务。' : '正在检查目录占用…') }}
        </p>
      </section>
    </template>
  </div>
</template>

<style scoped>
.space-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2.7fr);
  gap: 12px;
}
@media (max-width: 600px) {
  .space-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
.space-field {
  display: grid;
  gap: 4px;
}
.space-access,
.space-activity {
  display: grid;
  gap: 8px;
  padding: 14px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
}
.space-rule {
  border-bottom: 1px solid var(--border);
}
.space-rule summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 56px;
  padding: 8px 0;
  cursor: pointer;
  border-radius: inherit;
}
.space-rule summary:hover {
  background: var(--hover);
}
.space-rule summary > span:first-child {
  display: grid;
  gap: 4px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.space-rule-state,
.space-activity h3 {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.space-rule[open] .settings-icon {
  transform: rotate(180deg);
}
.space-rule-detail {
  padding: 0 12px 12px;
}
</style>
