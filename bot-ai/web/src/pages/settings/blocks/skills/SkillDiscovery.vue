<script setup lang="ts">
/** 设置私有的项目与 CLI 目录，只读探测实际连接。关闭时中止探测，条目没有执行操作。 */
import { computed, ref, shallowRef, watch } from 'vue'
import {
  aiConnectionKey,
  AiExecutionAccess,
  readAIRuntimeChoices,
  type AIConnectionChoice
} from '@/services/ai-runtime'
import { listWorkspaces, type Workspace } from '@/services/workbench-settings'
import {
  readCLISkills,
  ChatResourceOrigin,
  CliSkillSource,
  type CliSkillCatalog
} from '@/services/cli-skills'
import { Button } from '@/components/ui/button'
/** 点击后才加载可选连接和项目。 */
const open = ref(false)
/** 用户当前选择的真实连接键。 */
const connection = ref('')
/** 只使用已登记的项目 ID。 */
const project = ref('')
/** 当前可用连接。 */
const choices = shallowRef<AIConnectionChoice[]>([])
/** 已登记项目。 */
const projects = shallowRef<Workspace[]>([])
/** 最近一次匹配目标的结果。 */
const catalog = shallowRef<CliSkillCatalog>()
/** 可选来源筛选，默认所有只读条目。 */
const origin = ref<ChatResourceOrigin>()
/** 加载提示与错误。 */
const status = ref('')
/** 查询原生命令名和说明。 */
const search = ref('')
/** 不重复列出平台文件库。 */
const matches = computed(
  () =>
    catalog.value?.skills.filter((entry) => {
      const source = entry.origin ?? ChatResourceOrigin.CLI
      return (
        source !== ChatResourceOrigin.Platform &&
        (!origin.value || source === origin.value) &&
        (entry.name + ' ' + (entry.description ?? ''))
          .toLowerCase()
          .includes(search.value.toLowerCase())
      )
    }) ?? []
)
watch(open, async (show, _, cleanup) => {
  connection.value = ''
  project.value = ''
  choices.value = []
  projects.value = []
  if (!show) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  status.value = '读取连接…'
  try {
    const [all, spaces] = await Promise.all([
      readAIRuntimeChoices(controller.signal, AiExecutionAccess.Configured),
      listWorkspaces(controller.signal)
    ])
    if (controller.signal.aborted) return
    choices.value = all
    projects.value = spaces
    status.value = all.length ? '' : '暂无可用连接'
  } catch {
    if (!controller.signal.aborted) status.value = '连接或项目读取失败'
  }
})
watch([connection, project], async ([key, id], _, cleanup) => {
  catalog.value = undefined
  const current = choices.value.find((x) => aiConnectionKey(x) === key)
  if (!current) {
    status.value = ''
    return
  }
  const controller = new AbortController()
  cleanup(() => controller.abort())
  status.value = '正在探测技能目录…'
  try {
    const data = await readCLISkills(
      { provider: current.provider, connectionId: current.id },
      { workspaceId: id },
      controller.signal
    )
    if (controller.signal.aborted) return
    catalog.value = data
    status.value = data.source === CliSkillSource.Unavailable ? '原生目录不可用' : ''
  } catch {
    if (!controller.signal.aborted) status.value = '目录探测失败，个人技能仍可使用'
  }
})
</script>
<template>
  <div class="mb-2 grid gap-2 text-xs">
    <Button
      class="justify-self-start"
      variant="outline"
      :aria-expanded="open"
      @click="open = !open"
      >{{ open ? '收起外部目录' : '查看项目与 CLI 技能' }}</Button
    >
    <section v-if="open" aria-label="只读技能目录" class="skill-card grid gap-2 p-3">
      <div class="flex flex-wrap gap-2">
        <select v-model="connection" aria-label="技能目录连接" class="max-w-full bg-background">
          <option value="">选择连接</option>
          <option v-for="c in choices" :key="aiConnectionKey(c)" :value="aiConnectionKey(c)">
            {{ c.name || c.provider }}
          </option>
        </select>
        <select v-model="project" aria-label="技能目录项目" class="max-w-full bg-background">
          <option value="">默认工作目录</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <select v-model="origin" aria-label="技能目录来源" class="bg-background">
          <option :value="undefined">所有外部来源</option>
          <option :value="ChatResourceOrigin.Project">项目</option>
          <option :value="ChatResourceOrigin.CLI">CLI</option>
        </select>
        <input
          v-model.trim="search"
          aria-label="筛选外部技能"
          class="rounded border border-border bg-background px-2 py-1"
          placeholder="按名称或说明筛选"
        />
      </div>
      <p class="text-muted-foreground">原生命令由所选 CLI 解析，不锁定平台版本。</p>
      <p v-if="status" role="status">{{ status }}</p>
      <p v-else-if="catalog && !matches.length">没有匹配的外部技能</p>
      <ul class="max-h-56 overflow-y-auto">
        <li
          v-for="entry in matches"
          :key="entry.origin + ':' + entry.insert"
          class="break-words border-t border-border py-2"
        >
          <strong
            >{{ entry.origin === ChatResourceOrigin.Project ? '项目' : 'CLI' }} ·
            {{ entry.insert }}</strong
          >
          {{ entry.description }}
        </li>
      </ul>
    </section>
  </div>
</template>
