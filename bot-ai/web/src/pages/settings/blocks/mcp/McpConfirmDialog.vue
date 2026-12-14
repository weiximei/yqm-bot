<script setup lang="ts">
/** MCP 私有确认弹窗。展示将保存的草稿或将删除的服务器，父级提交并处理错误。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import { McpTransport, type McpDraft, type McpServer } from '@/services/mcp-servers'
import { transportLabels } from './catalog'
import { shortTarget } from './presentation'
import McpIcon from './McpIcon.vue'
import type { McpScopeOption } from './McpServerDetail.vue'

const props = defineProps<{
  /** 导入确认时选中的草稿；删除时为空。 */ drafts: McpDraft[]
  /** 存在时展示删除确认。 */ server?: McpServer
  /** 包含待确认本机启动配置的检查列表。 */ checkTargets: McpServer[]
  /** 是否从服务器列表批量发起。 */ batchCheck: boolean
  /** 已加载的连接选项，用于显示受影响范围。 */ connections: McpScopeOption[]
  /** 已加载的空间选项，用于显示受影响范围。 */ workspaces: McpScopeOption[]
  /** 是否正在提交。 */ busy: boolean
  /** 本机提交失败的提示。 */ error: string
}>()
const emit = defineEmits<{
  /** 关闭弹层。 */ cancel: []
  /** 保存选中项及其统一开关状态。 */ confirm: [enabled: boolean]
  /** 删除已确认的服务器。 */ remove: []
  /** 启动本机程序进行检查。 */ check: []
  /** 关闭后还原发起弹窗的按钮焦点。 */ restoreFocus: [event: Event]
}>()
/** 只有需要启动进程的条目展示命令和参数。 */
const localChecks = computed(() =>
  props.checkTargets.filter(({ transport }) => transport === McpTransport.Stdio)
)
</script>

<template>
  <Dialog :open="true" @update:open="!$event && !busy && emit('cancel')">
    <DialogContent
      class="mcp-modal"
      :show-close-button="false"
      @close-auto-focus="emit('restoreFocus', $event)"
    >
      <div class="mcp-modal-heading">
        <McpIcon :name="localChecks.length ? 'terminal' : server ? 'panelLink' : 'panelCode'" />
        <div>
          <DialogTitle>{{
            localChecks.length
              ? batchCheck
                ? '批量检查 MCP 连接'
                : '检查本地 MCP 连接'
              : server
                ? `删除 ${server.name}？`
                : `确认添加 ${drafts.length} 个服务器`
          }}</DialogTitle>
          <DialogDescription>{{
            localChecks.length
              ? batchCheck
                ? `将检查 ${checkTargets.length} 个服务器。确认后会在这台电脑上运行以下程序。`
                : '确认后会在这台电脑上运行以下程序。'
              : server
                ? '将移除此服务器的配置、已保存凭据和检测结果。'
                : '只提交已勾选、通过校验的配置。'
          }}</DialogDescription>
        </div>
      </div>
      <ul v-if="localChecks.length" class="mcp-modal-card divide-y divide-border">
        <li v-for="target in localChecks" :key="target.id" class="py-2">
          <h3 class="break-all">{{ target.name }}</h3>
          <pre class="settings-caption whitespace-pre-wrap break-all">{{
            [target.command, ...(target.args ?? [])].join('\n')
          }}</pre>
        </li>
      </ul>
      <template v-else-if="server">
        <div class="mcp-modal-card grid gap-2">
          <h3>受影响的范围</h3>
          <p class="settings-caption">
            AI 连接 ·
            {{
              connections
                .filter(({ id }) => !server!.scope.disabledConnections.includes(id))
                .map(({ name }) => name)
                .join('、') || '无已加载的匹配连接'
            }}
          </p>
          <p class="settings-caption">
            工作空间 ·
            {{
              workspaces
                .filter(
                  ({ id }) =>
                    server!.scope.futureWorkspaces !== server!.scope.workspaceIds.includes(id)
                )
                .map(({ name }) => name)
                .join('、') || '无已加载的匹配空间'
            }}{{ server.scope.futureWorkspaces ? ' · 包含以后新增的空间' : '' }}
          </p>
        </div>
      </template>
      <template v-else>
        <ul class="mcp-modal-card divide-y divide-border">
          <li v-for="(draft, index) in drafts" :key="index" class="mcp-split py-2">
            <div class="min-w-0">
              <h3 class="break-all">{{ draft.name }}</h3>
              <p class="settings-caption break-all">
                {{ transportLabels[draft.transport] }} · {{ shortTarget(draft) }}
              </p>
            </div>
            <span class="mcp-badge">{{
              Object.keys(draft.secrets ?? {}).length ? '带认证配置' : '未配置凭据'
            }}</span>
          </li>
        </ul>
        <div class="mcp-modal-card grid gap-2">
          <h3>默认使用范围</h3>
          <p class="settings-caption">AI 连接 · 当前及以后新增的工作空间</p>
        </div>
      </template>
      <p v-if="error" class="text-danger" role="alert">{{ error }}</p>
      <div class="mcp-modal-actions">
        <Button variant="ghost" :disabled="busy" @click="emit('cancel')"
          ><SettingsIcon :name="SettingsActionIcon.Cancel" :size="16" />取消</Button
        >
        <Button v-if="localChecks.length" :disabled="busy" @click="emit('check')">开始检查</Button>
        <Button
          v-else-if="server"
          variant="outline"
          class="mcp-danger"
          :disabled="busy"
          @click="emit('remove')"
          ><McpIcon name="trash" />删除服务器</Button
        >
        <template v-else>
          <Button variant="outline" :disabled="busy" @click="emit('confirm', false)"
            ><SettingsIcon :name="SettingsActionIcon.Save" :size="16" />仅保存</Button
          >
          <Button :disabled="busy" @click="emit('confirm', true)"
            ><SettingsIcon :name="SettingsActionIcon.Check" :size="16" />保存并启用</Button
          >
        </template>
      </div>
    </DialogContent>
  </Dialog>
</template>
