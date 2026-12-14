<script setup lang="ts">
/** MCP 私有粘贴区。受控文本和选中列表由上层保存，解析、预览和编辑请求通过事件通知。 */
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import McpIcon from './McpIcon.vue'
import { transportLabels } from './catalog'
import { shortTarget } from './presentation'
import type { McpImportItem } from '@/services/mcp-servers'

defineProps<{
  /** 最近解析的项目，解析前为空。 */ items: McpImportItem[]
  /** 本次解析请求正在运行。 */ parsing: boolean
}>()
defineEmits<{
  /** 解析受控文本。 */ parse: []
  /** 编辑指定下标的有效草稿。 */ edit: [index: number]
  /** 打开同名服务器。 */ manage: [id: string]
  /** 确认前预览已勾选项目。 */ preview: []
}>()
/** 外层持有的粘贴文本和选中下标。 */
const text = defineModel<string>('text', { required: true })
/** 解析结果中已选中的行号，失效项禁止选择。 */
const chosen = defineModel<number[]>('chosen', { required: true })

/** 更新受控选中集合，避免修改现有数组。
 * @param index 结果行下标。
 * @param selected 该行当前勾选状态。
 */
function toggle(index: number, selected: boolean | 'indeterminate') {
  chosen.value =
    selected === true ? [...chosen.value, index] : chosen.value.filter((value) => value !== index)
}
</script>

<template>
  <div class="settings-stack">
    <form class="settings-card mcp-block grid gap-2" @submit.prevent="$emit('parse')">
      <div class="mcp-split">
        <label for="mcp-paste">
          <span class="mcp-section-title">粘贴现有配置</span>
          <span class="settings-caption block"
            >支持远程 URL、本地启动命令、mcpServers JSON、claude mcp add 和 codex mcp add。</span
          >
        </label>
        <Button type="submit" :disabled="parsing || !text.trim()"
          ><McpIcon name="tabCode" />{{ parsing ? '解析中…' : '解析配置' }}</Button
        >
      </div>
      <Textarea
        id="mcp-paste"
        v-model="text"
        class="mcp-paste-input resize-y font-mono text-xs"
        :disabled="parsing"
        :maxlength="49152"
        placeholder="https://example.com/mcp"
      />
      <p class="settings-caption">解析只读取配置。检查本地连接时才会启动该程序。</p>
    </form>
    <template v-if="items.length">
      <section class="settings-card mcp-block" aria-label="解析结果">
        <div class="mcp-split">
          <h3>解析结果</h3>
          <span class="settings-caption">已选 {{ chosen.length }} 项</span>
        </div>
        <ul class="mcp-result-list">
          <li v-for="(item, index) in items" :key="index" class="mcp-result">
            <Checkbox
              :model-value="chosen.includes(index)"
              :disabled="!!item.error || !!item.existingId"
              :aria-label="`选择 ${item.draft.name}`"
              @update:model-value="toggle(index, $event)"
            />
            <div class="min-w-0">
              <h3 class="break-all">{{ item.draft.name }}</h3>
              <p class="settings-caption break-all">
                {{
                  item.error ||
                  (item.existingId
                    ? '已有同名服务器，打开已保存配置。'
                    : `${transportLabels[item.draft.transport]} · ${shortTarget(item.draft)}`)
                }}
              </p>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="mcp-badge"
                :data-check="
                  item.error ? 'unavailable' : item.existingId ? 'needs-auth' : 'available'
                "
              >
                {{ item.error ? '校验失败' : item.existingId ? '已存在' : '可添加' }}
              </span>
              <Button
                v-if="item.existingId"
                variant="outline"
                @click="$emit('manage', item.existingId)"
              >
                <McpIcon name="external" />查看原配置
              </Button>
              <Button
                v-else-if="!item.error"
                variant="outline"
                :aria-label="`编辑 ${item.draft.name}`"
                @click="$emit('edit', index)"
              >
                <McpIcon name="settings" />编辑
              </Button>
              <details v-else class="settings-caption">
                <summary class="cursor-pointer"><McpIcon name="importInfo" /> 查看错误</summary>
                <span>{{ item.error }}</span>
              </details>
            </div>
          </li>
        </ul>
      </section>
      <footer class="mcp-split">
        <div>
          <h3>所选服务器可在确认前修改</h3>
          <p class="settings-caption">重复项会保留原配置。</p>
        </div>
        <Button :disabled="!chosen.length" @click="$emit('preview')"
          ><McpIcon name="chevronRight" />预览 {{ chosen.length }} 项</Button
        >
      </footer>
    </template>
  </div>
</template>
