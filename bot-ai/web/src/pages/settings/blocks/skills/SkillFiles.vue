<script setup lang="ts">
/** Skill 详情私有文件区。父级协调当前文件读取、取消和错误，文件树只从已验证的目录清单推导。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import BotReplyMarkdown from '@/components/business/bot/BotReplyMarkdown.vue'
import { SkillSource, skillFileUrl, type SkillDetail } from '@/services/skills'
import SkillIcon from './SkillIcon.vue'

/** 当前详情和文件正文。 */
const props = defineProps<{
  /** 已保存目录的元数据。 */ skill: SkillDetail
  /** 当前文件相对路径。 */ current: string
  /** UTF-8 正文，二进制时为空。 */ text?: string
  /** 是否正在读取当前文件。 */ loading: boolean
  /** 读取失败的公开文案，成功时为空。 */ error: string
}>()
/** 点击文件或重试的读取交给父级。 */
const emit = defineEmits<{ /** 请求读取的相对路径。 */ pick: [file: string] }>()
/** 可折叠的用户文件夹集合，缺省展开。 */ const collapsed = ref(new Set<string>())
/** 一条树行推导出的路径、深度和类型。 */
interface FileRow {
  /** 技能根下相对路径。 */ path: string
  /** 显示最后一级文件名。 */ name: string
  /** 根级为零。 */ depth: number
  /** 目录才支持展开。 */ folder: boolean
}
/** 按 Go 列表生成稳定的文件树行。 */
const rows = computed(() => {
  const entries = new Map<string, FileRow>()
  for (const file of props.skill.files) {
    const parts = file.split('/')
    for (const [depth, name] of parts.entries()) {
      const path = parts.slice(0, depth + 1).join('/')
      entries.set(path, { path, name, depth, folder: depth < parts.length - 1 })
      if (collapsed.value.has(path)) break
    }
  }
  return [...entries.values()]
})
/** 当前文件显示名，缺省为空。 */ const name = computed(() => props.current.split('/').at(-1))
/** Markdown 走 Agent 的净化预览，其他 UTF-8 文件用纯文本。 */
const markdown = computed(() => props.current.toLowerCase().endsWith('.md'))

/** 切换目录展开或请求读取普通文件。
 * @param item 用户操作的文件树行。
 */
function select(item: FileRow): void {
  if (!item.folder) emit('pick', item.path)
  else if (collapsed.value.has(item.path)) collapsed.value.delete(item.path)
  else collapsed.value.add(item.path)
}
</script>

<template>
  <div class="skill-card skill-split p-3.5">
    <div class="flex min-w-0 items-center gap-2.5">
      <span class="skill-tile"><SkillIcon name="row-book" /></span>
      <div class="min-w-0">
        <p class="skill-section-title wrap-anywhere">{{ skill.name }}</p>
        <p class="skill-muted mt-1 wrap-anywhere">{{ skill.description }}</p>
      </div>
    </div>
    <span class="skill-badge">{{
      skill.source === SkillSource.Agent ? 'Agent 创建' : '本地导入'
    }}</span>
  </div>
  <div class="skill-detail-grid">
    <nav aria-label="Skill 文件" class="skill-card grid content-start gap-1 p-3">
      <h2 class="skill-section-title">文件</h2>
      <Button
        v-for="item in rows"
        :key="item.path"
        variant="ghost"
        class="skill-file-row"
        :aria-current="current === item.path ? 'true' : undefined"
        :aria-expanded="item.folder ? !collapsed.has(item.path) : undefined"
        :title="item.path"
        :style="{ paddingInlineStart: 8 + item.depth * 9 + 'px' }"
        @click="select(item)"
      >
        <SkillIcon :name="item.folder ? 'folder' : 'file'" /><span class="truncate">{{
          item.name
        }}</span>
      </Button>
    </nav>
    <section class="skill-card min-w-0 p-3.5" aria-label="文件预览">
      <header class="mb-2.5 flex items-center gap-[7px] border-b border-border pb-2.5">
        <SkillIcon name="preview-file" />
        <div class="min-w-0">
          <h2 class="skill-section-title wrap-anywhere">{{ name }}</h2>
          <p class="skill-muted mt-[3px]">{{ markdown ? 'Markdown 预览' : '文件预览' }}</p>
        </div>
      </header>
      <p v-if="loading" role="status" class="skill-muted">正在读取文件…</p>
      <div v-else-if="error" role="alert" class="skill-split text-danger">
        <span>{{ error }}</span
        ><Button variant="outline" @click="emit('pick', current)">重新读取</Button>
      </div>
      <div v-else-if="text !== undefined && markdown" class="skill-markdown-preview">
        <BotReplyMarkdown :text="text" />
      </div>
      <pre v-else-if="text !== undefined" class="whitespace-pre-wrap wrap-anywhere">{{ text }}</pre>
      <div v-else class="skill-split">
        <p class="skill-muted">该文件可下载查看。</p>
        <Button
          as="a"
          :href="skillFileUrl(skill.id, current) + '&download=1'"
          :download="name"
          variant="outline"
          >下载文件</Button
        >
      </div>
    </section>
  </div>
</template>
