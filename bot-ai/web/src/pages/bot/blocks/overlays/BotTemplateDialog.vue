<script setup lang="ts">
/** Bot 私有模板选择器：搜索、分类和详情在弹窗内管理；使用模板仅回传注册对象，不直接创建 Bot。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { templateCategories } from '../../data'
import { listBotTemplates } from '@/services/bots'
import { BotTemplateCategory, type BotTemplate } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon, { type BotIconName } from '../shared/BotIcon.vue'

/** 模板分类对应 Figma 的 16px 动作图标；枚举新增时必须补齐映射，不回退近似图标。 */
const categoryIcons: Record<BotTemplateCategory, BotIconName> = {
  [BotTemplateCategory.All]: 'action-grid',
  [BotTemplateCategory.Coding]: 'action-code',
  [BotTemplateCategory.Research]: 'action-flask',
  [BotTemplateCategory.Writing]: 'action-pen',
  [BotTemplateCategory.Personal]: 'action-user'
}

/** 受控开关，关闭不创建任何对象。 */
const open = defineModel<boolean>('open', { required: true })
/** 搜索文本，默认空，发送给 Go 进行筛选。 */
const search = ref('')
/** 当前分类，默认全部。 */
const category = ref(BotTemplateCategory.All)
/** 详情选择的稳定身份，默认 PR 评审。 */
const selectedId = ref('review')
/** 当前由 Go 返回的模板列表。 */
const filtered = ref<BotTemplate[]>([])
/** 读取错误，空串表示服务可用。 */
const error = ref('')
watch(
  [open, search, category],
  ([show, query, kind], _, cleanup) => {
    if (!show) return
    const request = new AbortController()
    cleanup(() => request.abort())
    error.value = ''
    listBotTemplates(query, kind, request.signal)
      .then((templates) => {
        if (!request.signal.aborted) filtered.value = templates
      })
      .catch(() => {
        if (!request.signal.aborted) {
          filtered.value = []
          error.value = '无法加载 Bot 模板'
        }
      })
  },
  { immediate: true }
)
/** 详情跟随过滤结果，不显示已隐藏的选择。 */
const selected = computed(
  () => filtered.value.find((template) => template.id === selectedId.value) ?? filtered.value[0]
)
/** 选择后的流程由页面接管。 */
const emit = defineEmits<{
  /** 复制模板进入创建配置。 */ use: [template: BotTemplate]
}>()
watch(open, (value) => {
  if (value) {
    search.value = ''
    category.value = BotTemplateCategory.All
    selectedId.value = 'review'
  }
})
</script>

<template>
  <Dialog v-model:open="open"
    ><DialogContent overlay-class="bot-dialog-overlay" class="bot-portal bot-template-dialog">
      <header class="pr-8">
        <DialogTitle class="text-sm font-medium leading-6">Bot 模板</DialogTitle
        ><DialogDescription class="text-[11px] leading-[18px]"
          >选择一个起点，再调整为你的工作方式。</DialogDescription
        >
      </header>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <div class="bot-template-columns">
        <div class="bot-template-list">
          <div class="relative">
            <span
              class="pointer-events-none absolute top-1/2 left-2.5 z-10 flex -translate-y-1/2 text-muted-foreground"
              ><BotIcon name="search" :size="16" /></span
            ><Input
              v-model="search"
              aria-label="搜索模板"
              placeholder="搜索模板…"
              :maxlength="100"
              class="bot-form-control pl-8"
            />
          </div>
          <div class="flex flex-wrap gap-2" role="group" aria-label="模板分类">
            <Button
              v-for="value in Object.values(BotTemplateCategory)"
              :key="value"
              variant="ghost"
              :aria-pressed="category === value"
              :class="['bot-template-filter', { 'bot-selected': category === value }]"
              @click="category = value"
              ><BotIcon :name="categoryIcons[value]" :size="16" />{{
                templateCategories[value]
              }}</Button
            >
          </div>
          <div class="min-h-0 flex-1 overflow-y-auto">
            <Button
              v-for="template in filtered"
              :key="template.id"
              variant="ghost"
              :aria-label="template.configuration.name + '模板'"
              :aria-pressed="selected?.id === template.id"
              :class="['bot-template-row', { 'bot-selected': selected?.id === template.id }]"
              @click="selectedId = template.id"
              ><BotAvatar :kind="template.configuration.avatar" :size="28" /><span
                class="flex min-w-0 flex-1 flex-col text-left"
                ><span class="text-[13px] font-medium leading-5">{{
                  template.configuration.name
                }}</span
                ><span
                  class="truncate text-[11px] font-normal leading-[18px] text-muted-foreground"
                  >{{ template.description }}</span
                ></span
              ></Button
            >
            <p v-if="!filtered.length" class="py-12 text-center text-[13px] text-muted-foreground">
              没有找到匹配的模板
            </p>
          </div>
        </div>
        <div v-if="selected" class="bot-template-detail">
          <div class="flex items-center gap-4">
            <BotAvatar :kind="selected.configuration.avatar" :size="40" />
            <div class="flex flex-col gap-1">
              <h3 class="text-sm font-medium leading-6">
                {{ selected.configuration.name }}
              </h3>
              <span class="text-[12px] leading-5 text-muted-foreground"
                >{{ templateCategories[selected.category] }} · 内置模板</span
              >
            </div>
          </div>
          <p class="text-xs leading-5">
            {{
              selected.id === 'review'
                ? '检查代码变更，按影响排序列出问题，并给出修改建议。'
                : selected.description
            }}
          </p>
          <Button class="bot-action w-full gap-1" @click="emit('use', selected)"
            ><BotIcon name="action-grid" :size="16" />使用模板</Button
          >
          <div class="border-t" />
          <h3 class="text-xs font-medium leading-5">它会做什么</h3>
          <ul class="text-xs leading-5">
            <li v-for="ability in selected.abilities" :key="ability">{{ ability }}</li>
          </ul>
          <h3 class="text-xs font-medium leading-5">包含内容</h3>
          <div class="rounded-xl bg-surface p-3">
            <p class="flex items-center gap-2 text-[14px] leading-6">
              <BotIcon name="book" />{{
                selected.category === BotTemplateCategory.Coding ? '评审清单' : '任务指令'
              }}
            </p>
            <p class="mt-2 text-[12px] leading-5 text-muted-foreground">
              问题、代码位置与修改建议，<br />以清晰的 Markdown 输出。
            </p>
          </div>
          <p class="text-xs leading-5 text-muted-foreground">创建前可修改名称、头像与指令。</p>
        </div>
      </div>
    </DialogContent></Dialog
  >
</template>

<style>
.bot-template-dialog {
  width: min(880px, calc(100vw - 24px));
  max-width: none;
  height: min(520px, calc(100dvh - 32px));
  padding: 16px;
  gap: 12px;
  border-radius: 12px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.bot-template-columns {
  display: grid;
  grid-template-columns: minmax(0, 464fr) minmax(0, 384fr);
  min-height: 0;
  flex: 1;
}
.bot-template-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
  padding: 12px;
}
.bot-template-dialog .bot-form-control,
.bot-template-dialog .bot-action {
  height: 28px;
}
.bot-template-dialog .bot-action {
  border-radius: 6px;
}
.bot-template-list .bot-form-control {
  padding-inline-start: 32px;
}
.bot-template-filter {
  height: 28px;
  font-size: 12px;
  gap: 4px;
  padding: 0 10px;
  border: 1px solid transparent;
  border-radius: 8px;
  color: var(--muted-foreground);
}
.bot-template-filter.bot-selected {
  color: var(--foreground);
  border-color: var(--border);
  background: var(--muted);
}
.bot-template-row {
  display: flex;
  justify-content: flex-start;
  width: 100%;
  height: auto;
  padding: 4px 10px;
  gap: 8px;
  border-radius: 8px;
  margin-bottom: 4px;
}
.bot-template-row.bot-selected {
  background: var(--hover);
}
.bot-template-detail {
  display: flex;
  flex-direction: column;
  min-height: 0;
  gap: 6px;
  padding: 12px;
  overflow-y: auto;
  background: var(--background);
}
@media (max-width: 640px) {
  .bot-template-dialog {
    height: min(720px, calc(100dvh - 24px));
  }
  .bot-template-columns {
    grid-template-columns: 1fr;
    grid-template-rows: minmax(0, 1fr) minmax(0, 1fr);
  }
}
</style>
