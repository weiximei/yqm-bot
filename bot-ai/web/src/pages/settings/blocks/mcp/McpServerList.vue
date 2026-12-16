<script setup lang="ts">
/** 公共设置的 MCP 私有列表。父级持有请求与选中项，条目以文字展示，管理与启停通过事件上报。 */
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import { McpCheckState, type McpServer } from '@/services/mcp-servers'
import McpIcon from './McpIcon.vue'
import McpCheckBadge from './McpCheckBadge.vue'
import { mcpCatalog, transportLabels } from './catalog'
import { checkTime } from './presentation'

defineProps<{
  /** 已保存服务器，空数组呈现首次添加。 */ servers: McpServer[]
  /** 当前正在处理的保存或检查。 */ busy: boolean
  /** 正在发出手动检查请求的服务器 ID。 */ checkingIds: string[]
}>()
defineEmits<{
  /** 打开添加目录。 */ add: []
  /** 打开指定配置详情。 */ manage: [server: McpServer]
  /** 切换单个服务器的启用状态。 */ toggle: [server: McpServer, enabled: boolean]
}>()
</script>

<template>
  <section v-if="!servers.length" class="settings-card mcp-block mcp-split">
    <div>
      <h3>还没有 MCP 服务器</h3>
      <p class="settings-caption">从精选目录添加，也可以粘贴已有配置。</p>
    </div>
    <Button @click="$emit('add')"
      ><SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />添加服务器</Button
    >
  </section>
  <section v-else class="grid gap-3" aria-label="已添加的服务器">
    <div class="mcp-split">
      <h2 class="mcp-section-title">已添加的服务器</h2>
      <span class="settings-caption">{{ servers.length }} 个服务器</span>
    </div>
    <div class="settings-card overflow-x-auto scrollbar-visible">
      <table class="mcp-table">
        <thead>
          <tr>
            <th scope="col">服务器</th>
            <th scope="col">连接方式</th>
            <th scope="col">最近检查</th>
            <th scope="col">已授权工具</th>
            <th scope="col">启用</th>
            <th scope="col">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="server in servers" :key="server.id">
            <td>
              <button type="button" class="mcp-entry-name" @click="$emit('manage', server)">
                <span class="mcp-row-title">{{ server.name }}</span>
                <span class="settings-caption block">{{
                  mcpCatalog.find(({ id }) => id === server.catalogId)?.description ?? '手动添加'
                }}</span>
              </button>
            </td>
            <td>{{ transportLabels[server.transport] }}</td>
            <td>
              <McpCheckBadge :check="server.check" :checking="checkingIds.includes(server.id)" />
              <div class="settings-caption mt-0.5">
                {{ server.check ? checkTime(server.check.time) : '暂无检测记录' }}
                <template v-if="server.check?.state === McpCheckState.Available">
                  · {{ server.check.tools.length }} 个工具{{
                    server.check.truncated ? '（已截断）' : ''
                  }}</template
                >
              </div>
            </td>
            <td>
              <span v-if="!server.enabled">已停用</span>
              <span
                v-else-if="!server.check?.digests || server.check.state !== McpCheckState.Available"
                >需检查</span
              >
              <span v-else
                >{{
                  server.check.tools.filter(
                    (k) =>
                      server.rules?.[k]?.digest === server.check?.digests?.[k] &&
                      !!server.rules?.[k]
                  ).length
                }}
                项</span
              >
            </td>
            <td>
              <Switch
                :model-value="server.enabled"
                :aria-label="`启用 ${server.name}`"
                :disabled="busy"
                @update:model-value="$emit('toggle', server, $event)"
              />
            </td>
            <td>
              <Button
                variant="outline"
                :aria-label="`管理 ${server.name}`"
                @click="$emit('manage', server)"
              >
                {{ server.check?.state === McpCheckState.NeedsAuth ? '配置认证' : '管理' }}
              </Button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="settings-caption flex items-center gap-2">
      <McpIcon name="shieldCheck" />此处显示上次检测结果。可以批量检查，也可在详情中单独检查。
    </p>
  </section>
</template>
