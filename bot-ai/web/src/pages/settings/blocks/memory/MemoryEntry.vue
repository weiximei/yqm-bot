<script setup lang="ts">
/** 私有记忆行，显示当前版本、按需加载来源及提供记录，所有变更交给父组件。 */
import KnowledgeLinks from './KnowledgeLinks.vue'
import { onScopeDispose, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Action,
  Reason,
  EvidenceSchema,
  memoryRead,
  type Evidence,
  type Entry,
  type Change
} from '@/services/memory'
/** 只读条目及当前操作权限。 */
const props = defineProps<{
  /** 当前修订。 */ entry: Entry
  /** 父级正在写入。 */ busy: boolean
  /** 临时聊天限制新写入。 */ temporary: boolean
}>()
/** 请求编辑或提交当前修订动作。 */
defineEmits<{ /** 进入编辑状态。 */ edit: []; /** 有版本保护的操作。 */ save: [change: Change] }>()
/** 二次确认遗忘，默认折叠。 */
const confirming = ref(false)
/** 尚未读取时为空。 */
const evidence = shallowRef<Evidence>()
/** 查询状态，含失败原因。 */
const status = ref('')
/** 卸载取消请求。 */
const controller = new AbortController()
/** 显示或关闭来源和版本历史。
 * @returns 失败时保留当前条目并提示。
 */
async function inspect() {
  if (evidence.value) {
    evidence.value = undefined
    return
  }
  status.value = '读取中…'
  try {
    const data = await memoryRead(
      'memories/' + encodeURIComponent(props.entry.id) + '/evidence',
      EvidenceSchema,
      controller.signal
    )
    if (!controller.signal.aborted) {
      evidence.value = data
      status.value = ''
    }
  } catch {
    if (!controller.signal.aborted) status.value = '无法读取，请刷新范围'
  }
}
/** 导出用户当前可见的单条记忆，及时释放临时链接。 */
function download() {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(
    new Blob([JSON.stringify(props.entry, null, 2)], { type: 'application/json' })
  )
  link.download = 'memory-' + props.entry.id + '.json'
  try {
    link.click()
  } finally {
    URL.revokeObjectURL(link.href)
  }
}
onScopeDispose(() => controller.abort())
</script>
<template>
  <article class="settings-card memory-box">
    <div class="memory-row">
      <h3>{{ entry.title }}</h3>
      <span class="settings-caption"
        >{{ entry.paused ? '已暂停 · ' : entry.pinned ? '已固定 · ' : '' }}v{{
          entry.version
        }}</span
      >
    </div>
    <p v-if="entry.adoption" class="settings-caption">
      {{
        entry.paused
          ? '自动采纳 · 已暂停，恢复前会重新检查授权与证据'
          : '自动采纳 · 两个独立任务验证通过'
      }}。纠正后改为手动维护。
    </p>
    <p class="memory-body">{{ entry.statement }}</p>
    <div class="flex flex-wrap gap-1">
      <Button size="sm" variant="outline" :disabled="busy || temporary" @click="$emit('edit')"
        >纠正</Button
      >
      <Button
        size="sm"
        variant="ghost"
        :disabled="busy || temporary"
        @click="$emit('save', { entry, action: entry.pinned ? Action.Unpin : Action.Pin })"
        >{{ entry.pinned ? '取消固定' : '固定' }}</Button
      >
      <Button
        size="sm"
        variant="ghost"
        :disabled="busy || temporary"
        @click="$emit('save', { entry, action: entry.paused ? Action.Resume : Action.Pause })"
        >{{ entry.paused ? '恢复' : '暂停' }}</Button
      >
      <Button size="sm" variant="ghost" :disabled="status === '读取中…'" @click="inspect">{{
        evidence ? '收起记录' : '来源与记录'
      }}</Button>
      <Button size="sm" variant="ghost" @click="download">导出</Button>
      <Button
        size="sm"
        class="text-danger"
        variant="ghost"
        :disabled="busy"
        @click="confirming = true"
        >遗忘</Button
      >
    </div>
    <KnowledgeLinks
      v-if="entry.scope.startsWith('workspace:') && !temporary && !busy"
      :entry="entry"
    />
    <div v-if="confirming" class="memory-grid">
      <p>
        将删除此记忆的全部版本、索引和提供记录，无法恢复。原聊天、已发出的请求和导出文件不受影响。
      </p>
      <div class="memory-row">
        <Button size="sm" variant="outline" @click="confirming = false">保留</Button
        ><Button :disabled="busy" size="sm" @click="$emit('save', { entry, action: Action.Forget })"
          >确认遗忘</Button
        >
      </div>
    </div>
    <p v-if="status" role="status">{{ status }}</p>
    <template v-if="evidence">
      <hr />
      <p>来源 · {{ entry.origin ? evidence.source || '原发言已不可用' : '手动填写' }}</p>
      <h3>版本记录</h3>
      <p v-for="v in evidence.versions" :key="v.version" class="settings-caption">
        v{{ v.version }} ·
        {{
          v.action === Action.AutoSave
            ? '自动采纳 · '
            : v.action === Action.AutoPause
              ? '自动暂停 · '
              : ''
        }}
        {{ new Date(v.updated).toLocaleString() }} · {{ v.title }} —
        {{ v.statement }}
      </p>
      <h3>本轮提供记录</h3>
      <p v-if="!evidence.uses.length" class="settings-caption">暂无提供记录</p>
      <p v-for="u in evidence.uses" :key="u.turn + u.version" class="settings-caption">
        {{ u.sent ? '已提供' : '选入，发送未确认' }} · v{{ u.version }} ·
        {{ u.reason === Reason.Pinned ? '已固定' : '关键词匹配' }} · {{ u.connection }} ·
        {{ new Date(u.at).toLocaleString() }} · {{ u.turn }}
      </p>
    </template>
  </article>
</template>
