<script setup lang="ts">
/** 主对话私有日程编辑器，打开时读取最新设置。仅显式保存授权，关闭取消读取。 */
import { onScopeDispose, ref } from 'vue'
import { BellRing } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Input } from '@/components/ui/input'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription
} from '@/components/ui/dialog'
import { Action, Mode, readDaily, changeDaily, type View } from '@/services/proactive'
import { OverviewSchema, memoryRead, type Option } from '@/services/memory'
/** 已保存后通知父级更新未读与关注状态。 */
const emit = defineEmits<{ /** 当前日程发生变化。 */ changed: [] }>()
/** 对话框可见性。 */
const open = ref(false)
/** 表单独立副本，空表示加载中。 */
const data = ref<View>()
/** 连接修订目录，无可用连接时为空。 */
const options = ref<Option[]>([])
/** 多行公开订阅。 */
const feeds = ref('')
/** 可重试的错误提示。 */
const error = ref('')
/** 防止重复保存。 */
const busy = ref(false)
/** 当前对话框的请求控制器。 */
let current: AbortController | undefined
/** 按最新日程打开设置。
 * @returns 完成加载或在弹窗展示原因。
 */
async function edit() {
  current?.abort()
  const { signal } = (current = new AbortController())
  data.value = undefined
  error.value = ''
  open.value = true
  busy.value = false
  try {
    const [daily, profiles] = await Promise.allSettled([
      readDaily(signal),
      memoryRead('memory/settings', OverviewSchema, signal)
    ])
    if (signal.aborted) return
    if (daily.status === 'rejected') throw daily.reason
    data.value = daily.value
    feeds.value = data.value.plan.feeds.join('\n')
    options.value = profiles.status === 'fulfilled' ? profiles.value.connections : []
    if (profiles.status === 'rejected') error.value = '连接目录暂不可用，可使用本地模板。'
  } catch (e) {
    if (!signal.aborted) error.value = e instanceof Error ? e.message : '读取失败'
  }
}
/** 关闭后停止旧的读取，已提交的写入在重开时核对。
 * @param value 对话框开关。
 */
function toggle(value: boolean) {
  open.value = value
  if (!value) current?.abort()
}
/** 提交完整日程。
 * @returns 保存后关闭，失败时保留用户输入。
 */
async function save() {
  if (!data.value || !current || busy.value) return
  const signal = current.signal
  busy.value = true
  error.value = ''
  const plan = {
    ...data.value.plan,
    feeds: feeds.value
      .split('\n')
      .map((v) => v.trim())
      .filter(Boolean)
  }
  if (!plan.connection) plan.model = ''
  try {
    await changeDaily(Action.Configure, signal, '', plan)
    if (!signal.aborted) {
      open.value = false
      emit('changed')
    }
  } catch (e) {
    if (!signal.aborted) error.value = e instanceof Error ? e.message : '日程保存失败'
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
onScopeDispose(() => current?.abort())
</script>
<template>
  <Button variant="ghost" size="sm" aria-label="每日主动消息" title="每日主动消息" @click="edit"
    ><BellRing :size="16"
  /></Button>
  <Dialog :open="open" @update:open="toggle"
    ><DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
      <DialogHeader
        ><DialogTitle>每日主动消息</DialogTitle
        ><DialogDescription
          >在主对话里回访之前的问题，或分享你关注的新进展。仅使用开启后的主对话和你主动关注的话题。</DialogDescription
        ></DialogHeader
      >
      <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
      <form v-if="data" class="grid min-w-0 gap-4 text-sm" @submit.prevent="save">
        <label class="flex items-center justify-between font-medium"
          >每天主动给我发消息<Switch v-model="data.plan.enabled" aria-label="每天主动给我发消息"
        /></label>
        <div class="rounded-lg bg-muted p-3 text-xs leading-5 text-muted-foreground">
          <p>{{ data.last || '示例 · 上次讨论的方案，后来决定用哪一个了？' }}</p>
          <p v-if="data.next">下次计划 · {{ new Date(data.next).toLocaleString() }}</p>
          <p>本机服务运行时送达。休眠后当天补发，关闭不会删除聊天记录。</p>
        </div>
        <fieldset class="grid min-w-0 gap-3" :disabled="busy">
          <label class="flex flex-wrap items-center justify-between gap-2"
            >发送频率<select v-model="data.plan.mode" class="rounded-md border bg-background p-2">
              <option :value="Mode.Daily">每天一条</option>
              <option :value="Mode.Updates">仅有新进展时发</option>
            </select></label
          >
          <div class="grid grid-cols-2 gap-3">
            <label>发送时间<Input v-model="data.plan.at" type="time" required /></label
            ><label
              >时区<Input v-model="data.plan.zone" placeholder="Asia/Shanghai" required
            /></label>
            <label>免打扰开始<Input type="time" v-model="data.plan.from" required /></label
            ><label>免打扰结束<Input type="time" v-model="data.plan.until" required /></label>
          </div>
          <p class="text-xs text-muted-foreground">
            Local 跟随本机时区。起止时间相同表示全天可发。明确说「明天提醒」时按当天日程回访。
          </p>
          <div class="grid grid-cols-2 gap-2">
            <label><input type="checkbox" v-model="data.plan.revisit" /> 历史话题回访</label>
            <label><input type="checkbox" v-model="data.plan.work" /> 工作进展跟进</label>
            <label><input type="checkbox" v-model="data.plan.research" /> 对照话题补充资料</label>
            <label><input type="checkbox" v-model="data.plan.chat" /> 无进展时日常交流</label>
          </div>
          <label class="flex items-center justify-between"
            >允许联网获取关注更新<Switch
              aria-label="允许联网获取关注更新"
              v-model="data.plan.online"
          /></label>
          <label v-if="data.plan.online"
            >公开 RSS / Atom 订阅，每行一个 HTTPS
            地址，最多三个。仅向订阅源请求公开资料，话题在本机比对。
            <textarea
              v-model="feeds"
              class="mt-1 block w-full resize-y rounded-md border bg-background p-2"
              rows="3"
              required
              placeholder="https://example.org/releases.atom"
            />
          </label>
          <label class="grid gap-1"
            >后台表达模型<select
              class="min-w-0 rounded-md border bg-background p-2"
              v-model="data.plan.connection"
            >
              <option value="">仅本地模板</option>
              <option v-for="o in options" :key="o.id" :value="o.id">{{ o.label }}</option>
            </select></label
          >
          <template v-if="data.plan.connection"
            ><Input v-model="data.plan.model" required placeholder="受限 ACP 模型标识" />
            <p class="text-xs text-muted-foreground">
              授权将回访问题和话题摘录发送给该连接，每日最多一次，可能产生费用。
            </p></template
          >
        </fieldset>
        <Button type="submit" :disabled="busy">保存日程</Button>
      </form>
      <Button v-else-if="error" @click="edit">重试</Button>
    </DialogContent></Dialog
  >
</template>
