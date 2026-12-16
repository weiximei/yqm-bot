<script setup lang="ts">
/** 设置页私有技能版本与使用管理，按详情身份重建。所有写入等服务确认后重新读取，不自动重试。 */
import { ChatResourceOrigin } from '@/services/cli-skills'
import { Input } from '@/components/ui/input'
import { computed, ref, shallowRef, watch, onScopeDispose } from 'vue'
import { readMcpOverview, type McpServer } from '@/services/mcp-servers'
import { Button } from '@/components/ui/button'
import SkillRecipient from '@/components/business/conversation/SkillRecipient.vue'
import {
  BindingMode,
  ReleaseAction,
  Delivery,
  phases,
  SkillFeedback,
  centerRead,
  centerWrite,
  indexSchema,
  versions,
  policies,
  uses,
  skillCatalog,
  skillTarget,
  type DispatchTarget
} from '@/services/skill-center'
/** 文件库详情选定的工作副本。 */
const props = defineProps<{
  /** 已读取的兼容别名。 */ slug: string
  /** 系统项按稳定身份匹配。 */ systemId?: string
}>()
/** 删除弹窗复用同一份已核对的影响提示。 */
const emit = defineEmits<{
  /** 仅公开范围数量与活跃调用数。 */ impact: [text: string]
  /** 复制成功后通知父级重读个人列表。 */ copied: []
}>()
/** 新个人目录别名，后端拒绝重名覆盖。 */ const copySlug = ref(props.slug + '-copy')
/** 当前工作副本对应的发布信息。 */
const item = shallowRef<ReturnType<typeof indexSchema.parse>[number]>()
/** 已发布的清单，最新在前。 */
const history = shallowRef<ReturnType<typeof versions.parse>>([])
/** 当前范围规则集。 */
const bindings = shallowRef<ReturnType<typeof policies.parse>>([])
/** 服务端实际反馈记录。 */
const records = shallowRef<ReturnType<typeof uses.parse>>([])
/** 发布依赖草稿。 */
const requires = ref({ runtime: '', mcp: '', tool: '', file: '' })
/** 配置候选，按 UUID 绑定。 */
const servers = shallowRef<McpServer[]>([])
/** 当前绑定服务，无法精确映射时保留提示。 */
const bound = computed(() =>
  servers.value.find(
    (x) =>
      x.id === requires.value.mcp || 'platform_' + x.id.replaceAll('-', '') === requires.value.mcp
  )
)
/** 绑定目标，空值只编辑个人范围。 */
const recipient = ref<DispatchTarget>()
/** 后端已登记的范围。 */
const scopes = ref(['user'])
/** 选定的作用域。 */
const scope = ref('user')
/** 当前范围内的全部规则及修订。 */
const policy = computed(() => bindings.value.find((x) => x.scope === scope.value))
/** 单一技能的绑定。 */
const rule = computed(() => policy.value?.rules.find((x) => x.skillId === item.value?.skillId))
/** 本次预选的绑定模式。 */
const mode = ref(BindingMode.Available)
/** 空值跟随发布，否则固定此版本。 */
const pin = ref('')
/** 新旧比较的基准版本。 */
const compare = ref('')
/** 当前展示的差异，默认与上次发布比较。 */
const changes = computed(() => {
  const current = item.value
  if (!current) return []
  const previous = history.value.find((v) => v.versionId === compare.value)
  if (!previous) return []
  const next = current.pending ?? current.retained ?? current
  const prior = new Map(previous.files.map((f) => [f.path, f]))
  const rows: string[] = []
  for (const file of next.files) {
    const old = prior.get(file.path)
    if (!old) rows.push('新增 ' + file.path)
    else if (JSON.stringify(file) !== JSON.stringify(old))
      rows.push('修改 ' + file.path + (old.mode !== file.mode ? ' · 执行权限变化' : ''))
    prior.delete(file.path)
  }
  for (const path of prior.keys()) rows.push('移除 ' + path)
  return rows
})
/** 绑定的实际影响范围。 */
const affected = computed(() =>
  bindings.value.filter((p) => p.rules.some((r) => r.skillId === item.value?.skillId))
)
/** 仅统计现有交付记录，主任务尚未发出的步骤会在派发时复核。 */
const impact = computed(
  () =>
    `影响 ${affected.value.length} 个绑定，最近记录中有 ${records.value.filter((x) => x.phase === Delivery.Selected || x.phase === Delivery.Prepared).length} 项正在处理。停用后，未交付的任务将被阻止。`
)
watch(impact, (text) => emit('impact', text), { immediate: true })
/** 当前页面写入互斥。 */
const busy = ref(false)
/** 服务反馈，所有异常显示受控信息。 */
const error = ref('')
/** 最近一次成功提交。 */
const notice = ref('')
/** 组件释放时取消读取。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 页面重读代次。 */
const revision = ref(0)
/** 各范围可用策略。 */
const modes: Record<BindingMode, string> = {
  [BindingMode.Available]: '手动可用',
  [BindingMode.Default]: '默认预选',
  [BindingMode.Recommend]: '仅推荐',
  [BindingMode.Deny]: '禁止使用'
}
watch(
  revision,
  async (_, __, cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    const signal = controller.signal
    error.value = ''
    try {
      const list = await centerRead('', indexSchema, signal)
      const current = list.find((x) =>
        props.systemId
          ? x.skillId === props.systemId
          : x.origin !== ChatResourceOrigin.Builtin && x.slug === props.slug
      )
      if (!current) throw new Error('未找到此技能')
      if (current.invalid) {
        item.value = undefined
        throw new Error('技能包校验失败，请检查目录、文件大小及符号链接后重新打开')
      }
      const [past, rules, invocations, overview] = await Promise.all([
        centerRead('/' + current.skillId + '/versions', versions, signal),
        centerRead('/bindings', policies, signal),
        centerRead('/invocations', uses, signal),
        readMcpOverview(signal)
      ])
      if (signal.aborted) return
      item.value = current
      history.value = past
      bindings.value = rules
      records.value = invocations.filter((u) => u.reference.skillId === current.skillId)
      servers.value = overview.servers
      requires.value = { ...current.requires }
      if (bound.value) requires.value.mcp = bound.value.id
      compare.value =
        current.pending || current.retained ? current.versionId : (past[1]?.versionId ?? '')
    } catch (e) {
      if (!signal.aborted) error.value = e instanceof Error ? e.message : '版本读取失败'
    }
  },
  { immediate: true }
)
watch(recipient, async (target, _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  scopes.value = ['user']
  scope.value = 'user'
  if (!target) return
  try {
    const catalog = await centerRead(
      '/catalog',
      skillCatalog,
      controller.signal,
      skillTarget(target)
    )
    if (controller.signal.aborted) return
    scopes.value = catalog.scopes
    scope.value = catalog.scopes.at(-1) ?? 'user'
  } catch {
    if (!controller.signal.aborted) error.value = '目标已变化，请重新选择'
  }
})
watch([rule, scope], () => {
  mode.value = rule.value?.mode ?? BindingMode.Available
  pin.value = rule.value?.versionId ?? ''
})
/** 同一时间只提交一次明确动作。
 * @param path 本机管理接口相对路径。
 * @param body 已预览的动作。
 * @returns 失败保留草稿并显示错误，成功重读。
 */
async function save(path: string, body: object) {
  if (busy.value) return
  busy.value = true
  notice.value = ''
  error.value = ''
  try {
    await centerWrite(path, body, life.signal)
    if (!life.signal.aborted) {
      if (path.endsWith('/copy')) emit('copied')
      notice.value = '已保存'
      revision.value++
    }
  } catch (e) {
    if (!life.signal.aborted) error.value = e instanceof Error ? e.message : '操作未确认'
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}
/** 提交当前比较过的版本，回滚不覆盖本地文件。
 * @param action 受控动作。
 * @returns 写入结束或没有可操作版本。
 */
async function release(action: ReleaseAction) {
  const x = item.value
  if (!x) return
  await save('/' + x.skillId + '/releases', {
    action,
    expected: x.versionId,
    digest: x.pending?.bundleDigest ?? x.retained?.bundleDigest ?? x.bundleDigest,
    requires: requires.value,
    previous: compare.value
  })
}
/** 对同一范围保留其他技能的规则。
 * @param remove 是否删除本项绑定。
 * @returns 服务确认后刷新。
 */
async function bind(remove: boolean) {
  if (!item.value) return
  const skillId = item.value.skillId
  const rules = policy.value?.rules.filter((r) => r.skillId !== skillId) ?? []
  if (!remove) rules.push({ skillId, mode: mode.value, versionId: pin.value })
  await save('/bindings', {
    target: recipient.value ? skillTarget(recipient.value) : {},
    policy: { scope: scope.value, revision: policy.value?.revision ?? '', rules }
  })
}
</script>
<template>
  <section class="skill-card mb-3 grid gap-2 p-3 text-xs" aria-label="技能中心">
    <div class="skill-split">
      <strong class="skill-row-title">技能中心</strong>
      <span v-if="item" class="text-muted-foreground"
        >{{ item.enabled ? '已启用' : '已停用' }} · {{ item.versionId.slice(0, 8) }} ·
        {{ affected.length }} 个绑定</span
      >
      <Button variant="ghost" :disabled="busy" @click="revision++">刷新版本</Button>
    </div>
    <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
    <p v-else-if="notice" role="status" class="text-primary">{{ notice }}</p>
    <fieldset v-if="item" :disabled="busy" class="grid min-w-0 gap-2">
      <div v-if="systemId" class="grid gap-2">
        <p>
          官方原件只读 · {{ item.enabled ? '已启用' : '已停用' }} ·
          {{ bound?.name ?? (item.requires.mcp ? '所需服务不可用' : '无需服务') }}
          {{ item.requires.tool }}
        </p>
        <p class="break-all text-xs text-muted-foreground">包摘要 {{ item.packageDigest }}</p>
        <pre
          class="max-h-48 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3"
          >{{ item.instructions }}</pre>
        <div class="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            @click="release(item.enabled ? ReleaseAction.Disable : ReleaseAction.Enable)"
            >{{ item.enabled ? '停用技能' : '启用技能' }}</Button
          >
          <Input v-model.trim="copySlug" class="max-w-52" aria-label="个人副本目录" />
          <Button
            :disabled="!copySlug"
            @click="
              save('/' + item.skillId + '/copy', { slug: copySlug, versionId: item.versionId })
            "
            >复制为个人技能</Button
          >
        </div>
        <p class="text-muted-foreground">副本独立维护，工具授权需在 MCP 服务器单独设置。</p>
      </div>
      <details v-else :open="!!item.pending">
        <summary class="cursor-pointer">
          {{ item.pending ? '工作副本已修改，请核对后发布' : '版本与必需依赖' }} ·
          {{ history.length }} 版
        </summary>
        <div class="mt-2 grid gap-2">
          <p class="text-muted-foreground">{{ impact }}</p>
          <div class="break-all text-muted-foreground">当前摘要 {{ item.bundleDigest }}</div>
          <p v-if="item.retained || item.pending" class="break-all text-muted-foreground">
            工作副本摘要 {{ (item.pending ?? item.retained)?.bundleDigest }}
            <span v-if="item.retained">回滚后保留了工作副本。确认发布将重新使用这些文件。</span>
          </p>
          <label
            >比较版本
            <select v-model="compare" class="bg-background">
              <option value="">选择历史版本</option>
              <option v-for="v in history" :key="v.versionId" :value="v.versionId">
                {{ v.versionId.slice(0, 8) }} · {{ v.bundleDigest.slice(0, 12) }}
              </option>
            </select></label
          >
          <ul class="max-h-32 overflow-auto">
            <li v-for="change in changes" :key="change">{{ change }}</li>
          </ul>
          <label class="flex gap-2"
            >MCP 服务<select
              class="min-w-0 bg-background"
              v-model="requires.mcp"
              @change="requires.tool = ''"
            >
              <option value="">无需 MCP</option>
              <option v-if="requires.mcp && !bound" :value="requires.mcp" disabled>
                请重新绑定
              </option>
              <option v-for="s in servers" :key="s.id" :value="s.id">
                {{ s.name }}{{ s.enabled ? '' : '（已停用）' }}
              </option>
            </select></label
          >
          <label v-if="bound" class="flex gap-2"
            >必需工具<select v-model="requires.tool" class="min-w-0 bg-background">
              <option value="">任一已授权工具</option>
              <option v-for="t in bound.check?.tools" :key="t" :value="t">{{ t }}</option>
            </select></label
          >
          <label
            v-for="key in ['runtime', 'file'] as const"
            :key="key"
            class="flex items-center gap-2"
            ><span class="w-20">{{ key === 'runtime' ? '解释器' : '必需文件' }}</span
            ><input
              v-model.trim="requires[key]"
              placeholder="未声明"
              class="min-w-0 flex-1 rounded border border-border bg-background px-2 py-1"
          /></label>
          <p class="text-muted-foreground">
            发布只更新供调用的快照。回滚保留当前工作目录，不会自动执行脚本或安装依赖。
          </p>
          <div class="flex flex-wrap gap-2">
            <Button @click="release(ReleaseAction.Publish)">确认发布</Button
            ><Button
              variant="outline"
              :disabled="!compare || compare === item.versionId"
              @click="release(ReleaseAction.Rollback)"
              >回滚到所选版本</Button
            ><Button
              variant="outline"
              @click="release(item.enabled ? ReleaseAction.Disable : ReleaseAction.Enable)"
              >{{ item.enabled ? '停用技能' : '启用技能' }}</Button
            >
          </div>
        </div>
      </details>
      <details>
        <summary class="cursor-pointer">范围与默认绑定</summary>
        <div class="mt-2 grid gap-2">
          <p v-for="p in affected" :key="p.scope" class="break-all text-muted-foreground">
            {{ p.scope }} ·
            {{
              p.rules
                .filter((r) => r.skillId === item?.skillId)
                .map((r) => modes[r.mode] + ' ' + (r.versionId?.slice(0, 8) ?? '跟随发布'))
                .join('')
            }}
          </p>
          <SkillRecipient v-model="recipient" />
          <select v-model="scope" aria-label="技能范围" class="min-w-0 bg-background">
            <option v-for="s in scopes" :key="s" :value="s">{{ s === 'user' ? '个人' : s }}</option>
          </select>
          <div class="flex flex-wrap gap-2">
            <select v-model="mode" aria-label="绑定策略" class="bg-background">
              <option v-for="(label, id) in modes" :key="id" :value="id">{{ label }}</option>
            </select>
            <select v-model="pin" aria-label="固定技能版本" class="bg-background">
              <option value="">跟随发布</option>
              <option v-for="v in history" :key="v.versionId" :value="v.versionId">
                {{ v.versionId.slice(0, 8) }}
              </option>
            </select>
            <Button @click="bind(false)">保存绑定</Button
            ><Button v-if="rule" variant="outline" @click="bind(true)">解除绑定</Button>
          </div>
        </div>
      </details>
      <details>
        <summary class="cursor-pointer">使用与反馈 · 最近 {{ records.length }} 次</summary>
        <div
          v-for="record in records"
          :key="record.id"
          class="skill-split mt-2 border-t border-border pt-2"
        >
          <span
            >{{ new Date(record.time).toLocaleString() }} ·
            {{ record.reference.versionId.slice(0, 8) }} →
            {{ (record.target.memberId ?? record.target.ownerId).slice(0, 8) }} ·
            {{ phases[record.phase] }}</span
          >
          <div v-if="record.phase === Delivery.Delivered" class="flex gap-2">
            <Button
              v-for="f in [SkillFeedback.Adopted, SkillFeedback.Corrected]"
              :key="f"
              :variant="record.feedback === f ? 'default' : 'outline'"
              @click="save('/invocations/' + record.id + '/feedback', { feedback: f })"
              >{{ f === SkillFeedback.Adopted ? '采纳' : '纠正' }}</Button
            >
          </div>
        </div>
        <p class="mt-2 text-muted-foreground">交付只表示执行端收到输入，暂无独立工具验证结果。</p>
      </details>
    </fieldset>
  </section>
</template>
