<script setup lang="ts">
/** 设置私有记忆详情，显式建立当前项目内单跳关系，提供证据与逐次评价。 */
import { ref, onScopeDispose, computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ReviewState } from '@/services/learning'
import { Action, Relation, type Edge } from '@/services/insights'
import { memoryRead, PageSchema, type Entry } from '@/services/memory'
import { useInsights } from '@/components/business/memory/useInsights'
import UsageList from '@/components/business/memory/UsageList.vue'
/** 关联操作固定当前记忆和修订。 */
const props = defineProps<{ /** 当前条目。 */ entry: Entry }>()
/** 展开后才加载关联和证据。 */
const open = ref(false)
/** 当前版本的可见关联。 */
const { data, busy, save, refresh, error, load } = useInsights(() =>
  open.value
    ? { path: '/relations', query: { scope: props.entry.scope, memoryId: props.entry.id } }
    : undefined
)
/** 关联类型，默认双向相关。 */
const relation = ref(Relation.Related)
/** 当前页可选对端。 */
const choices = ref<Entry[]>([])
/** 下拉框选择的目标。 */
const selected = ref('')
/** 已核验的目标快照。 */
const target = computed(() => choices.value.find((v) => v.id === selected.value))
/** 最近搜索无可用对端。 */
const empty = ref(false)
/** 查找关键字。 */
const keyword = ref('')
/** 正在查找时可取消。 */
let request: AbortController | undefined
/** 查询同项目未暂停的目标。
 * @returns 查询完成或展示错误。
 */
async function search() {
  request?.abort()
  const { signal } = (request = new AbortController())
  selected.value = ''
  choices.value = []
  empty.value = false
  try {
    const page = await memoryRead(
      'memories?' + new URLSearchParams({ scope: props.entry.scope, q: keyword.value }),
      PageSchema,
      signal
    )
    if (!signal.aborted)
      choices.value = page.items.filter((v) => v.id !== props.entry.id && !v.paused)
    if (!signal.aborted) empty.value = !choices.value.length
  } catch {
    if (!signal.aborted) error.value = '无法读取相关记忆'
  }
}
/** 使用关系的原始方向更新，反向查看也保持例外语义。
 * @param edge 已核验对端。
 * @param action 重新确认或解除。
 * @returns 提交后刷新。
 */
async function update(edge: Edge, action: Action) {
  const forward = props.entry.id === edge.source
  await save({
    action,
    id: edge.id,
    version: edge.version,
    source: edge.source,
    target: edge.target,
    from: forward ? props.entry.version : edge.other,
    to: forward ? edge.other : props.entry.version
  })
}
onScopeDispose(() => request?.abort())
</script>
<template>
  <Button type="button" variant="outline" size="sm" @click="open = !open"
    >依据、关联与使用反馈</Button
  >
  <div v-if="open" class="grid min-w-0 gap-3 rounded-lg bg-muted/40 p-3 text-sm">
    <p v-if="error" role="alert" class="text-danger">
      {{ error }} <Button size="sm" @click="refresh">刷新</Button>
    </p>
    <template v-if="data">
      <div v-for="r of data.evidence" :key="r.id">
        <strong>{{
          r.state === ReviewState.Disputed ? (r.failed ? '检查失败' : '人工质疑') : '采纳依据'
        }}</strong>
        <p v-for="item in r.evidence" :key="item.origin">
          {{ new Date(item.at).toLocaleString() }} · {{ item.input }} · {{ item.origin }}
        </p>
      </div>
      <template v-if="!entry.paused"
        ><h4>相关规则</h4>
        <div v-for="edge in data.edges" :key="edge.id" class="flex flex-wrap items-center gap-2">
          <span
            >{{
              edge.relation === Relation.Related
                ? '相关'
                : edge.source === entry.id
                  ? '例外对应的通则'
                  : '存在例外'
            }}
            · {{ edge.title }} v{{ edge.other }}</span
          >
          <details class="basis-full">
            <summary class="cursor-pointer">查看规则内容</summary>
            <p>{{ edge.statement }}</p>
          </details>
          <div v-if="edge.previous" class="basis-full">
            <p>上次确认的当前规则 · {{ edge.previous[0] }}</p>
            <p>上次确认的关联规则 · {{ edge.previous[1] }}</p>
            <p>现在的关联规则 · {{ edge.statement }}</p>
          </div>
          <Button
            v-if="edge.stale"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="update(edge, Action.Reconfirm)"
            >内容已变，重新确认</Button
          >
          <Button variant="ghost" size="sm" :disabled="busy" @click="update(edge, Action.Unlink)"
            >解除关联</Button
          >
        </div>
        <form class="flex flex-wrap items-center gap-2" @submit.prevent="search">
          <Input
            class="min-w-0 flex-1"
            v-model="keyword"
            placeholder="输入同项目记忆标题"
            aria-label="关联搜索"
          />
          <Button type="submit" variant="outline" size="sm">查找关联记忆</Button>
        </form>
        <p v-if="empty" role="status">未找到其他可关联记忆，请换个关键词。</p>
        <div v-if="choices.length" class="flex flex-wrap gap-2">
          <select v-model="relation" aria-label="关系类型">
            <option :value="Relation.Related">相关</option>
            <option :value="Relation.Exception">当前是以下规则的例外</option>
          </select>
          <select v-model="selected" class="max-w-full" aria-label="目标记忆">
            <option disabled value="">选择目标</option>
            <option v-for="choice in choices" :value="choice.id" :key="choice.id">
              {{ choice.title }}
            </option>
          </select>
          <Button
            v-if="target"
            size="sm"
            :disabled="busy"
            @click="
              save({
                action: Action.Link,
                version: 0,
                relation,
                source: entry.id,
                from: entry.version,
                target: target.id,
                to: target.version
              })
            "
            >确认关联</Button
          >
          <p v-if="target" class="basis-full">{{ target.statement }}</p>
        </div>
      </template>
      <strong>使用反馈</strong>
      <p v-if="!data.uses.length">暂无已确认的项目使用记录。</p>
      <UsageList :uses="data.uses" :busy="busy" @save="save" />
      <Button v-if="data.next" size="sm" variant="outline" @click="load(data.next)"
        >下一页明细</Button
      >
    </template>
  </div>
</template>
