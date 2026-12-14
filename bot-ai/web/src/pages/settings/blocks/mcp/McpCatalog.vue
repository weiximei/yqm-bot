<script setup lang="ts">
/** MCP 私有添加目录。展示完整的内置目录，按名称和分类筛选。预览及详情通过事件交给父级。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { McpTransport, type McpServer } from '@/services/mcp-servers'
import McpIcon, { type McpIconName } from './McpIcon.vue'
import {
  catalogAuthLabels,
  McpCategory,
  mcpCatalog,
  transportLabels,
  type McpCatalogEntry
} from './catalog'

/** 目录分类的标签和可选的筛选图标。 */
const categories: { id: McpCategory; label: string; icon?: McpIconName }[] = [
  { id: McpCategory.All, label: '全部', icon: 'layers' },
  { id: McpCategory.Development, label: '开发', icon: 'tabCode' },
  { id: McpCategory.Design, label: '设计' },
  { id: McpCategory.Tasks, label: '任务', icon: 'filterSliders' },
  { id: McpCategory.Monitoring, label: '监控', icon: 'info' },
  { id: McpCategory.Deployment, label: '部署', icon: 'filterUp' },
  { id: McpCategory.Docs, label: '文档', icon: 'filterFile' }
]
const props = defineProps<{ /** 用于识别已添加条目的已保存服务器。 */ servers: McpServer[] }>()
const emit = defineEmits<{
  /** 打开厂商配置预览。 */ preview: [entry: McpCatalogEntry]
  /** 打开已存在的目录连接详情。 */ manage: [server: McpServer]
}>()
/** 用名称或用途匹配的搜索词，空值表示全部。 */
const search = ref('')
/** 单选分类，初次显示全部。 */
const category = ref(McpCategory.All)
/** 当前搜索与分类下的目录条目，并关联同一目录身份或同名的已保存服务器。 */
const entries = computed(() => {
  const phrase = search.value.trim().toLowerCase()
  return mcpCatalog
    .filter(
      (entry) =>
        (category.value === McpCategory.All || entry.category === category.value) &&
        `${entry.name} ${entry.description}`.toLowerCase().includes(phrase)
    )
    .map((entry) => ({
      entry,
      saved: props.servers.find(
        (server) =>
          server.catalogId === entry.id || server.name.toLowerCase() === entry.name.toLowerCase()
      )
    }))
})

/** 根据保存状态打开详情或配置预览。
 * @param entry 当前目录条目。
 * @param saved 同一条目或同名的已保存服务器。
 */
function open(entry: McpCatalogEntry, saved?: McpServer) {
  if (saved) emit('manage', saved)
  else emit('preview', entry)
}
</script>

<template>
  <section class="grid gap-4" aria-label="精选目录">
    <label class="grid gap-1">
      <span class="settings-caption">搜索</span>
      <span class="mcp-search">
        <McpIcon name="search" />
        <Input v-model="search" type="search" placeholder="搜索 MCP 服务名称…" />
      </span>
    </label>
    <div class="flex flex-wrap gap-1" role="group" aria-label="服务分类">
      <Button
        v-for="item in categories"
        :key="item.id"
        :aria-pressed="category === item.id"
        :variant="category === item.id ? 'secondary' : 'ghost'"
        @click="category = item.id"
      >
        <McpIcon v-if="item.icon" :name="item.icon" />{{ item.label }}
      </Button>
    </div>
    <div v-if="entries.length" class="mcp-catalog-grid">
      <article
        v-for="{ entry, saved } in entries"
        :key="entry.id"
        class="settings-card mcp-catalog-card"
      >
        <div class="mcp-split">
          <div class="min-w-0">
            <h3>{{ entry.name }}</h3>
            <p class="settings-caption">{{ entry.description }}</p>
          </div>
          <span class="mcp-badge">{{
            categories.find((item) => item.id === entry.category)?.label
          }}</span>
        </div>
        <div class="mcp-split">
          <div>
            <p>{{ transportLabels[McpTransport.Http] }}</p>
            <p class="settings-caption">
              {{ saved ? '已添加' : catalogAuthLabels[entry.auth] }}
            </p>
          </div>
          <Button
            variant="outline"
            :aria-label="`${saved ? '详情' : '预览'} ${entry.name}`"
            @click="open(entry, saved)"
          >
            {{ saved ? '详情' : '预览' }}
          </Button>
        </div>
      </article>
    </div>
    <p v-else class="settings-card mcp-block" role="status">没有匹配的 MCP 服务。</p>
    <p class="settings-caption">目录随工作台发布。连接条件以各服务商文档为准。</p>
  </section>
</template>
