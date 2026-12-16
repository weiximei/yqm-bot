<script setup lang="ts">
/** 设置私有记忆中心，协调本机策略、范围查询、纠正和遗忘。无外部属性和事件。 */
import { onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  Action,
  OverviewSchema,
  PageSchema,
  memoryRead,
  memoryWrite,
  type Change,
  type Entry,
  type Overview
} from '@/services/memory'
import ProjectInbox from '@/components/business/memory/ProjectInbox.vue'
import { notifyInsights } from '@/components/business/memory/useInsights'
import WeeklyGrowth from './WeeklyGrowth.vue'
import LearningPanel from './LearningPanel.vue'
import MemoryEditor from '@/components/business/memory/MemoryEditor.vue'
import MemoryEntry from './MemoryEntry.vue'

/** 当前授权和可见范围，未读完时不提供写入。 */
const view = shallowRef<Overview>()
/** 当前选定范围键。 */
const scope = ref('')
/** 本次输入的搜索词。 */
const query = ref('')
/** 已加载的记忆，切换范围立即清空。 */
const items = shallowRef<Entry[]>([])
/** 下一页游标，空串为末页。 */
const next = ref('')
/** 待纠正对象，未选择时为空。 */
const editing = shallowRef<Entry>()
/** 控制编辑区展开状态。 */
const open = ref(false)
/** 串行处理写入，防止重复提交。 */
const saving = ref(false)
/** 手工改动后通知复盘区重读，保留未提交的整理设置。 */
const reviewRevision = ref(0)
/** 读取中禁用重复翻页。 */
const loading = ref(false)
/** 提交回执或错误提示。 */
const notice = ref('')
/** 当前请求拥有者，切换目标取消前次读取。 */
let reader: AbortController | undefined
/** 卸载后停止更新本地状态。 */
let disposed = false
/** 重试同一份请求复用指纹和请求 ID。 */
let pending: { /** 输入快照。 */ text: string; /** 重放标识。 */ id: string } | undefined
/** 刷新目录或指定范围，忽略已经失效的读取。
 * @param reload 同时加载策略与授权目录。
 * @param append 保留前页并追加。
 * @returns 完成或展示读取错误。
 */
async function load(reload = false, append = false) {
  reader?.abort()
  reader = new AbortController()
  const { signal } = reader
  loading.value = true
  if (!append) {
    items.value = []
    next.value = ''
  }
  try {
    if (reload) {
      const data = await memoryRead('memory/settings', OverviewSchema, signal)
      if (signal.aborted) return
      view.value = data
      if (!data.scopes.some((v) => v.id === scope.value)) scope.value = data.scopes[0]?.id ?? ''
    }
    const params = new URLSearchParams({ scope: scope.value, q: query.value, after: next.value })
    const page = await memoryRead('memories?' + params, PageSchema, signal)
    if (signal.aborted) return
    items.value = [...items.value, ...page.items]
    next.value = page.next
  } catch (error) {
    if (!signal.aborted) notice.value = error instanceof Error ? error.message : '读取失败'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
/** 提交显式动作，失败保留草稿，成功后重新读取版本。
 * @param change 已核对范围、版本和目标的用户动作。
 * @returns 处理完毕，失败显示本地服务错误。
 */
async function save(change: Change) {
  if (saving.value) return
  saving.value = true
  notice.value = ''
  const text = JSON.stringify(change)
  try {
    if (pending?.text !== text) pending = { text, id: crypto.randomUUID() }
    await memoryWrite(change, pending.id)
    if (disposed) return
    pending = undefined
    notifyInsights()
    if (!change.policy) {
      if (change.entry) reviewRevision.value++
      open.value = false
      editing.value = undefined
      query.value = ''
    }
    notice.value =
      change.action === Action.Forget
        ? '已遗忘，原聊天记录仍保留。'
        : change.policy
          ? '读取设置已更新。'
          : '记忆已保存。'
    await load(true)
  } catch (error) {
    if (!disposed) notice.value = error instanceof Error ? error.message : '保存失败，请刷新核对'
  } finally {
    if (!disposed) saving.value = false
  }
}
/** 只变更指定的连接授权，保留其他当前可见连接。
 * @param id 用户明确切换的连接键。
 * @returns 提交后刷新，失败保留旧开关。
 */
async function toggleConnection(id: string) {
  const data = view.value
  if (!data) return
  const connections = data.connections
    .map((v) => v.id)
    .filter((key) => data.policy.connections.includes(key) !== (id === key))
  await save({ action: Action.Configure, policy: { ...data.policy, connections } })
}
/** 只暂停所选范围的条目，不改变其他范围或删除任何内容。
 * @param active 当前范围是否允许参与检索。
 * @returns 服务端确认后更新开关，失败保留原值。
 */
async function setReadable(active: boolean) {
  const policy = view.value?.policy
  if (!policy) return
  const muted = policy.muted.filter((id) => id !== scope.value)
  if (!active) muted.push(scope.value)
  await save({ action: Action.Configure, policy: { ...policy, muted } })
}
/** 打开创建或纠正表单。
 * @param item 当前版本，省略表示创建。
 */
function edit(item?: Entry) {
  editing.value = item
  open.value = true
}
/** 切换范围清空搜索和草稿。
 * @returns 加载新范围后完成。
 */
async function changeScope() {
  open.value = false
  editing.value = undefined
  query.value = ''
  notice.value = ''
  await load()
}
onMounted(() => load(true))
onScopeDispose(() => {
  disposed = true
  reader?.abort()
})
</script>
<template>
  <div class="memory-grid">
    <p v-if="notice" role="status" class="settings-caption">{{ notice }}</p>
    <template v-if="view">
      <p v-if="!view.indexed" role="status" class="settings-caption">
        全文索引不可用，当前仅从各授权范围优先固定的 30 条记忆中匹配。
      </p>
      <section class="settings-card memory-box">
        <div class="memory-row">
          <h3>读取长期记忆</h3>
          <Switch
            aria-label="读取长期记忆"
            :model-value="view.policy.enabled"
            :disabled="saving"
            @update:model-value="
              save({ action: Action.Configure, policy: { ...view.policy, enabled: $event } })
            "
          />
        </div>
        <p class="settings-caption">
          仅向下方已授权的连接发送相关内容。群聊只使用群内共享记忆。关闭对话上下文时不读取。
        </p>
        <div v-for="conn in view.connections" :key="conn.id" class="memory-row">
          <span>{{ conn.label }}</span
          ><Switch
            :aria-label="'允许向 ' + conn.label + ' 提供记忆'"
            :disabled="saving"
            :model-value="view.policy.connections.includes(conn.id)"
            @update:model-value="toggleConnection(conn.id)"
          />
        </div>
        <p v-if="!view.connections.length" class="settings-caption">
          当前没有可用连接，可先手动保存记忆。
        </p>
        <hr />
        <div class="memory-row">
          <h3>临时聊天</h3>
          <Switch
            aria-label="临时聊天"
            :disabled="saving"
            :model-value="view.policy.temporary"
            @update:model-value="
              save({ action: Action.Configure, policy: { ...view.policy, temporary: $event } })
            "
          />
        </div>
        <p class="settings-caption">
          开启后，本机所有新请求暂停记忆读写和原生续接。聊天记录仍会保存，退出临时模式后可作为会话历史使用。
        </p>
      </section>
      <section class="memory-grid">
        <div class="memory-row">
          <select
            v-model="scope"
            aria-label="记忆范围"
            :disabled="saving || open"
            @change="changeScope"
          >
            <option v-for="option in view.scopes" :key="option.id" :value="option.id">
              {{ option.label }}
            </option>
          </select>
          <Button size="sm" :disabled="saving || open || view.policy.temporary" @click="edit()"
            >新增记忆</Button
          >
        </div>
        <div class="memory-row">
          <label for="memory-scope-enabled">允许读取此范围的记忆</label>
          <Switch
            id="memory-scope-enabled"
            aria-label="允许读取此范围的记忆"
            :model-value="!view.policy.muted.includes(scope)"
            :disabled="saving || open || loading"
            @update:model-value="setReadable"
          />
        </div>
        <template
          v-if="
            scope.startsWith('workspace:') &&
            !view.policy.temporary &&
            !view.policy.muted.includes(scope)
          "
        >
          <ProjectInbox
            :key="'inbox' + scope"
            :scope="scope"
            :revision="reviewRevision"
            @changed="
              reviewRevision++;
              load()
            "
          />
          <WeeklyGrowth :key="'weekly' + scope" :scope="scope" :revision="reviewRevision" />
        </template>
        <LearningPanel
          v-if="scope && !view.policy.temporary && !view.policy.muted.includes(scope)"
          :key="scope"
          :scope="scope"
          :revision="reviewRevision"
          :connections="view.connections"
          @saved="
            notifyInsights();
            load()
          "
        />
        <MemoryEditor
          v-if="open"
          :key="editing?.id"
          :entry="editing"
          :scope="scope"
          :busy="saving"
          @cancel="open = false"
          @save="save"
        />
        <form v-else class="memory-row" @submit.prevent="load()">
          <Input
            v-model="query"
            aria-label="搜索记忆"
            placeholder="搜索当前范围的名称或内容"
            :disabled="loading || saving"
            class="min-w-0 flex-1"
          /><Button type="submit" variant="outline" size="sm" :disabled="saving || loading"
            >搜索</Button
          >
        </form>
        <p v-if="loading" role="status">读取中…</p>
        <div v-else-if="!items.length && !open" class="settings-card memory-box">
          <h3>此范围暂无匹配记忆</h3>
          <p class="settings-caption">
            可以保存一条项目约定，例如「订单金额以分存储」。固定后，每轮优先提供。
          </p>
        </div>
        <MemoryEntry
          v-for="item in items"
          :key="item.id + '-' + item.version"
          :entry="item"
          :busy="saving || open"
          :temporary="view.policy.temporary || view.policy.muted.includes(scope)"
          @edit="edit(item)"
          @save="save"
        />
        <Button
          v-if="next"
          variant="outline"
          :disabled="loading || saving"
          @click="load(false, true)"
          >加载更多</Button
        >
      </section>
    </template>
    <Button v-if="!open" variant="ghost" :disabled="saving || loading" @click="load(true)"
      >刷新记忆中心</Button
    >
  </div>
</template>
<style>
.memory-grid,
.memory-box {
  display: grid;
  min-width: 0;
  gap: 12px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.memory-box {
  padding: 16px;
  gap: 10px;
}
.memory-row {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: space-between;
  align-items: center;
}
.memory-grid select {
  min-width: 0;
  max-width: 100%;
  padding: 7px 10px;
  border-radius: 7px;
  border: 1px solid var(--border);
  color: var(--foreground);
  background: var(--surface);
  text-overflow: ellipsis;
}
.memory-grid select:focus-visible {
  outline: 2px solid var(--ring);
}
.memory-grid hr {
  border-color: var(--border);
}
.memory-grid .settings-caption {
  color: var(--muted-foreground);
  line-height: 1.6;
}
.memory-grid .memory-body {
  white-space: pre-wrap;
  line-height: 1.65;
}
</style>
