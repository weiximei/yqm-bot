<script setup lang="ts">
/** 设置私有工具授权区。按最新成功检查绑定工具摘要，冲突保留本地编辑，成功由父级更新修订。 */
import { computed, ref, shallowRef, onScopeDispose, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { McpCheckState, saveMcpRules, type McpServer } from '@/services/mcp-servers'
import { impactSchema, mcpRead, type McpRules } from '@/services/mcp-center'
import { centerRead, targetList, TargetKind } from '@/services/skill-center'
import McpRecords from '@/components/business/conversation/McpRecords.vue'
/** 使用已保存版本，不能以未保存的范围草稿授权。 */
const props = defineProps<{
  /** 当前配置。 */ server: McpServer
  /** 其他配置操作正在进行。 */ busy: boolean
}>()
/** 保存后通知父级，冲突可主动重读。 */
const emit = defineEmits<{
  /** 服务端确认的新配置。 */ saved: [server: McpServer]
  /** 请求刷新。 */ refresh: []
}>()
/** 可进一步排除的群聊，按群身份去重。 */
const groups = shallowRef<{ /** 群身份。 */ id: string; /** 公开群名。 */ label: string }[]>([])
/** 已登记的单人执行者。 */
const bots = shallowRef<ReturnType<typeof targetList.parse>>([])
/** 已发布的依赖和活跃使用数。 */
const impact = shallowRef<ReturnType<typeof impactSchema.parse>>()
/** 草稿只保留声明摘要一致的授权。 */
const rules = ref<McpRules>({})
/** 当前写入状态。 */
const saving = ref(false)
/** 读取或提交失败提示。 */
const issue = ref('')
/** 结束本页写入等待。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 必须重新检查的配置不提供授权勾选。 */
const ready = computed(
  () => props.server.check?.state === McpCheckState.Available && !!props.server.check.digests
)
watch(
  () => [props.server.revision, props.server.check?.time],
  async (_, __, cleanup) => {
    const server = props.server
    const ctl = new AbortController()
    cleanup(() => ctl.abort())
    rules.value = Object.fromEntries(
      (server.check?.tools ?? []).map((name) => {
        const digest = server.check?.digests?.[name] ?? ''
        const prior = server.rules?.[name]
        return [
          name,
          prior && prior.digest === digest
            ? { ...prior, bots: [...prior.bots] }
            : { digest, bots: [], groups: [], excludedGroups: [], agent: false, readOnly: false }
        ]
      })
    )
    issue.value = ''
    try {
      const [list, summary] = await Promise.all([
        centerRead('/targets', targetList, ctl.signal),
        mcpRead('/servers/' + server.id + '/impact', impactSchema, ctl.signal)
      ])
      if (ctl.signal.aborted) return
      groups.value = Array.from(
        new Map(
          list
            .filter((x) => x.target.kind === TargetKind.Group)
            .map((x) => [
              x.target.ownerId,
              { id: x.target.ownerId, label: x.label.split(' · ')[0] ?? x.label }
            ])
        ).values()
      )
      bots.value = list.filter((x) => x.target.kind === TargetKind.Bot)
      impact.value = summary
    } catch {
      if (!ctl.signal.aborted) issue.value = '无法读取执行者或变更影响'
    }
  },
  { immediate: true }
)
/** 一次提交当前完整授权，失败不重试。
 * @returns 成功通知页面，失败保留原草稿。
 */
async function save() {
  if (saving.value) return
  saving.value = true
  issue.value = ''
  try {
    const saved = await saveMcpRules(
      props.server,
      Object.fromEntries(Object.entries(rules.value).filter(([, v]) => v.agent || v.bots.length)),
      life.signal
    )
    if (!life.signal.aborted) emit('saved', saved)
  } catch (e) {
    if (!life.signal.aborted) issue.value = e instanceof Error ? e.message : '授权保存失败'
  } finally {
    if (!life.signal.aborted) saving.value = false
  }
}
</script>
<template>
  <section class="settings-card mcp-block grid gap-3">
    <h3>工具授权</h3>
    <p class="settings-caption">
      仅勾选的执行者可以使用对应工具，仍受连接和工作空间限制。群成员沿用本人授权。保存变更会撤销当前许可。
    </p>
    <p v-if="impact" class="settings-caption">
      活动许可 {{ impact.active }} · 依赖版本 {{ impact.dependencies?.length ?? 0 }}
    </p>
    <ul v-if="impact?.dependencies?.length" class="max-h-28 overflow-auto text-xs">
      <li v-for="dep in impact.dependencies" :key="dep">{{ dep }}</li>
    </ul>
    <p v-if="server.check?.truncated">仅展示前 200 个工具。</p>
    <p v-if="!ready" class="settings-caption">请先成功检查服务器。旧清单仅供查看。</p>
    <template v-else>
      <fieldset
        v-for="(rule, name) in rules"
        :key="name"
        class="grid gap-2 rounded-lg border p-3 text-sm"
        :disabled="busy || saving"
      >
        <legend class="break-all px-1 font-medium">工具授权 · {{ name }}</legend>
        <p v-if="server.check?.descriptions?.[name]" class="text-muted-foreground">
          {{ server.check.descriptions[name] }}
        </p>
        <div class="flex flex-wrap gap-3">
          <label class="flex items-center gap-2"
            ><input v-model="rule.agent" type="checkbox" />Agent 对话</label
          >
          <label v-for="bot in bots" :key="bot.target.ownerId" class="flex items-center gap-2"
            ><input v-model="rule.bots" type="checkbox" :value="bot.target.ownerId" />{{
              bot.label
            }}</label
          >
        </div>
        <div v-if="groups.length && rule.bots.length" class="flex flex-wrap gap-3 text-xs">
          <label v-for="g in groups" :key="g.id" class="flex items-center gap-2"
            ><template v-if="server.check?.packageVersion"
              ><input v-model="rule.groups" type="checkbox" :value="g.id" />允许群聊</template
            >
            <template v-else
              ><input
                v-model="rule.excludedGroups"
                type="checkbox"
                :value="g.id"
              />排除群聊</template
            >
            {{ g.label }}</label
          >
        </div>
        <p v-if="server.check?.approval?.includes(name)" class="text-muted-foreground">
          每次使用都需确认
        </p>
        <label v-else class="flex gap-2 text-muted-foreground"
          ><input
            type="checkbox"
            v-model="rule.readOnly"
          />我已核验此工具只读且无外发，免逐次确认</label
        >
      </fieldset>
      <Button
        v-if="Object.keys(rules).length"
        class="justify-self-start"
        :disabled="busy || saving"
        @click="save"
        >保存工具授权</Button
      >
    </template>
    <p v-if="issue" role="alert">
      {{ issue }} <button class="text-primary" @click="emit('refresh')">重读配置</button>
    </p>
    <McpRecords :server="server.id" />
  </section>
</template>
