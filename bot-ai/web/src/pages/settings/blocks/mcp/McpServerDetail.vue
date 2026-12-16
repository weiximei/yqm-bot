<script setup lang="ts">
/** MCP 私有服务器详情。父级控制服务记录与操作，本组件只保留待确认的使用范围。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Switch } from '@/components/ui/switch'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import { McpCheckState, McpTransport, type McpServer, type McpScope } from '@/services/mcp-servers'
import { catalogIcon, checkTime } from './presentation'
import { McpCatalogAuth, mcpCatalog, transportLabels } from './catalog'
import McpCheckBadge from './McpCheckBadge.vue'
import McpDesktopSetup from './McpDesktopSetup.vue'
import McpPolicy from './McpPolicy.vue'
import McpIcon from './McpIcon.vue'

/** 已登记的真实使用范围候选。 */
export interface McpScopeOption {
  /** 本机 API 返回的 ID。 */ id: string
  /** 用户可见的连接名或空间名。 */ name: string
}
const props = defineProps<{
  /** 最新已保存的服务器。 */ server: McpServer
  /** 可配置的命名连接和内置连接。 */ connections: McpScopeOption[]
  /** 本机已登记工作空间。 */ workspaces: McpScopeOption[]
  /** 读取范围候选失败时的可见提示。 */ scopeError: string
  /** 检查是否正在进行。 */ checking: boolean
  /** 保存或检查时禁用冲突操作。 */ busy: boolean
}>()
const emit = defineEmits<{
  /** 授权更新后的服务器。 */ saved: [server: McpServer]
  /** 冲突后重读。 */ refresh: []
  /** 打开配置表单。 */ edit: []
  /** 更新服务器开关。 */ toggle: [enabled: boolean]
  /** 打开删除确认。 */ remove: []
  /** 保存范围草稿。 */ saveScope: [scope: McpScope]
}>()

/** 描述当前设置来源。 */
const catalogEntry = computed(() => mcpCatalog.find(({ id }) => id === props.server.catalogId))
/** 匹配官方端点的桌面端配置，在详情保留服务商开启指引。 */
const desktopEntry = computed(() => {
  const entry = catalogEntry.value
  return entry?.auth === McpCatalogAuth.Desktop && props.server.url === entry.url
    ? entry
    : undefined
})
/** 最近一次实际保存的范围快照。 */
const saved = ref(JSON.stringify(props.server.scope))
/** 用户修改的范围。检查及开关响应包含旧范围时保留编辑。 */
const scope = ref<McpScope>(props.server.scope)
watch(
  () => props.server.scope,
  (value) => {
    const snapshot = JSON.stringify(value)
    if (snapshot === saved.value) return
    scope.value = value
    saved.value = snapshot
  }
)
/** 当前范围是否需要保存。 */
const dirty = computed(() => JSON.stringify(scope.value) !== saved.value)

/** 设置单个连接的勾选状态。
 * @param id 连接 ID。
 * @param selected 是否允许该连接。
 */
function selectConnection(id: string, selected: boolean | 'indeterminate') {
  const disabled = scope.value.disabledConnections.filter((value) => value !== id)
  scope.value = { ...scope.value, disabledConnections: selected ? disabled : [...disabled, id] }
}

/** 在白名单或排除名单规则下设置当前空间。
 * @param id 空间 ID。
 * @param selected 当前空间是否勾选。
 */
function selectWorkspace(id: string, selected: boolean | 'indeterminate') {
  const ids = scope.value.workspaceIds.filter((value) => value !== id)
  scope.value = {
    ...scope.value,
    workspaceIds: selected === !scope.value.futureWorkspaces ? [...ids, id] : ids
  }
}

/** 切换未来空间的默认规则，转换当前明确选择以保持这些空间的勾选状态。
 * @param includeFuture 是否自动选择新登记空间。
 */
function toggleFuture(includeFuture: boolean | 'indeterminate') {
  if (typeof includeFuture !== 'boolean' || scope.value.futureWorkspaces === includeFuture) return
  scope.value = {
    ...scope.value,
    futureWorkspaces: includeFuture,
    workspaceIds: props.workspaces
      .filter(({ id }) => !scope.value.workspaceIds.includes(id))
      .map(({ id }) => id)
  }
}
</script>

<template>
  <div class="settings-stack">
    <section class="settings-card mcp-block grid gap-3">
      <header class="mcp-split">
        <div class="mcp-identity">
          <span class="mcp-icon-tile"><McpIcon :name="catalogIcon(server.catalogId)" /></span>
          <div>
            <h3>连接与认证</h3>
            <p class="settings-caption">
              {{ catalogEntry ? '从内置精选目录添加。' : '手动添加。' }}
            </p>
          </div>
        </div>
        <label class="flex items-center gap-2 settings-caption">
          {{ server.enabled ? '全局已启用' : '全局已停用' }}
          <Switch
            :model-value="server.enabled"
            :disabled="busy"
            @update:model-value="$emit('toggle', $event)"
          />
        </label>
      </header>
      <p v-if="server.transport === McpTransport.Builtin" class="settings-caption">
        系统内置 · v{{ server.check?.packageVersion }} · 随程序升级，无需配置服务地址。{{
          Object.keys(server.rules ?? {}).length ? '已配置工具范围' : '待授权'
        }}
      </p>
      <div v-else class="mcp-detail-grid">
        <div class="min-w-0">
          <span class="settings-caption">{{
            server.transport === McpTransport.Http ? '服务器地址' : '本地启动程序'
          }}</span>
          <p class="break-all">{{ server.url || server.command }}</p>
        </div>
        <div>
          <span class="settings-caption">连接方式</span>
          <p>{{ transportLabels[server.transport] }}</p>
        </div>
        <div>
          <span class="settings-caption">{{
            server.transport === McpTransport.Http ? '认证方式' : '环境变量'
          }}</span>
          <p>
            {{
              server.secretNames.length
                ? `已保存 ${server.secretNames.length} 项`
                : desktopEntry
                  ? '由桌面端提供'
                  : '未配置凭据'
            }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Button variant="outline" :disabled="busy" @click="$emit('edit')"
            ><McpIcon name="settings" />编辑配置</Button
          >
          <Button
            v-if="server.check?.state === McpCheckState.NeedsAuth"
            variant="ghost"
            :disabled="busy"
            @click="$emit('edit')"
            ><McpIcon name="login" />配置认证</Button
          >
        </div>
      </div>
      <McpDesktopSetup v-if="desktopEntry" :entry="desktopEntry" class="mcp-divider" />
    </section>
    <section class="settings-card mcp-block grid gap-2">
      <header class="mcp-split">
        <div>
          <h3>检测与工具</h3>
          <p class="settings-caption">
            {{ server.check ? `最近检查 ${checkTime(server.check.time)}` : '暂无检测记录' }}
          </p>
        </div>
        <McpCheckBadge :check="server.check" :checking="checking" />
      </header>
      <p v-if="server.check?.message" class="settings-caption">{{ server.check.message }}</p>
      <p
        v-if="server.check?.state !== McpCheckState.Available && server.check?.tools.length"
        class="settings-caption"
      >
        上次成功检查发现的工具，仅供查看
      </p>
      <ul v-if="server.check?.tools.length" class="flex flex-wrap gap-1" aria-label="工具列表">
        <li v-for="tool in server.check.tools" :key="tool" class="mcp-badge">
          <McpIcon name="toolCode" />{{ tool }}
        </li>
      </ul>
      <p v-else-if="server.check?.state === McpCheckState.Available" class="settings-caption">
        服务器没有公开工具。
      </p>
    </section>
    <McpPolicy
      :server="server"
      :busy="busy || checking"
      @saved="emit('saved', $event)"
      @refresh="emit('refresh')"
    />
    <section class="settings-card mcp-block grid gap-3">
      <div>
        <h3>使用范围</h3>
        <p class="settings-caption">
          启用后，匹配这里所选 AI 连接和工作空间的聊天可使用此 MCP。本机程序须先完成手动检查。
        </p>
      </div>
      <p v-if="scopeError" class="text-danger" role="alert">{{ scopeError }}</p>
      <div class="mcp-scope-grid">
        <fieldset class="grid content-start gap-1">
          <legend class="mcp-section-title">AI 连接</legend>
          <label v-for="entry in connections" :key="entry.id" class="mcp-check-row">
            <Checkbox
              :model-value="!scope.disabledConnections.includes(entry.id)"
              @update:model-value="selectConnection(entry.id, $event)"
            />{{ entry.name }}
          </label>
          <p class="settings-caption">以后新增的连接默认勾选。</p>
        </fieldset>
        <fieldset class="grid content-start gap-1">
          <legend class="mcp-section-title">工作空间</legend>
          <label v-for="entry in workspaces" :key="entry.id" class="mcp-check-row">
            <Checkbox
              :model-value="scope.futureWorkspaces !== scope.workspaceIds.includes(entry.id)"
              @update:model-value="selectWorkspace(entry.id, $event)"
            />{{ entry.name }}
          </label>
          <label class="mcp-check-row"
            ><Checkbox
              :model-value="scope.futureWorkspaces"
              :disabled="!!scopeError"
              @update:model-value="toggleFuture"
            />以后新增的工作空间</label
          >
          <p class="settings-caption">未绑定空间的对话跟随「以后新增」偏好。</p>
        </fieldset>
      </div>
      <p class="mcp-divider settings-caption flex items-center gap-2">
        <McpIcon name="bot" />当前范围保存在本机服务。
      </p>
    </section>
    <footer class="mcp-split">
      <div v-if="server.transport !== McpTransport.Builtin">
        <p class="mcp-section-title">凭据由本机服务保存</p>
        <p class="settings-caption">修改连接配置后需要重新检查。</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button
          v-if="server.transport !== McpTransport.Builtin"
          variant="outline"
          class="mcp-danger"
          :disabled="busy"
          @click="$emit('remove')"
          ><McpIcon name="trash" />删除服务器</Button
        >
        <Button :disabled="busy || !dirty" @click="$emit('saveScope', scope)"
          ><SettingsIcon :name="SettingsActionIcon.Save" :size="16" />保存使用范围</Button
        >
      </div>
    </footer>
  </div>
</template>
