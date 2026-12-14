<script setup lang="ts">
/** MCP 设置私有帮助区块。添加预览与已保存详情共用目录中的开启步骤和官方文档。无事件、插槽或公开方法。 */
import type { McpCatalogEntry } from './catalog'

defineProps<{
  /** 当前使用官方桌面端地址的目录条目，步骤和文档由目录提供。 */
  entry: McpCatalogEntry
}>()
</script>

<template>
  <section class="grid gap-2" :aria-label="`启用 ${entry.name} 桌面端 MCP`">
    <h3>启用 {{ entry.name }} 桌面端 MCP</h3>
    <ol v-if="entry.desktopSetupSteps?.length" class="settings-caption list-decimal space-y-1 ps-5">
      <li v-for="step in entry.desktopSetupSteps" :key="step">{{ step }}</li>
    </ol>
    <a
      class="w-fit text-primary underline underline-offset-2"
      :href="entry.docs"
      target="_blank"
      rel="noopener noreferrer"
      >查看 {{ entry.name }} 桌面端配置文档</a
    >
  </section>
</template>
