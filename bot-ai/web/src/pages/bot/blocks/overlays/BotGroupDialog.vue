<script setup lang="ts">
/** Bot 私有群聊创建／编辑表单：可搜索、用原生 Checkbox 语义选择成员，至少两位；提交只回传名称和稳定 ID。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { BotKind, type BotConfiguration, type BotEntry } from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'

/** 父级受控开关，关闭会丢弃未提交编辑。 */
const open = defineModel<boolean>('open', { required: true })
/** 父级提供现有成员，不重复查询或复制成员配置。 */
const props = defineProps<{
  /** main 正在提交，禁止重复保存、输入和关闭。 */ busy?: boolean
  /** 当前窗口列表，群聊不可作为成员。 */ bots: readonly BotEntry[]
  /** Go 返回的最新名称和成员；undefined 表示新建。 */
  initial?: Pick<BotConfiguration, 'name' | 'members'>
  /** 提交时重新核验失败的原因；空串无错误。 */ error: string
}>()
/** 群组名称，最多 40 字，默认与设计一致。 */
const name = ref('产品研究群')
/** 群内搜索，默认空，最多 100 字。 */
const search = ref('')
/** 已选择的稳定成员 ID，创建弹窗时默认现有前两位独立助手。 */
const selected = ref<string[]>([])
/** 成员只显示独立助手，过滤不会清除已选择的成员。 */
const filtered = computed(() =>
  props.bots.filter(
    (bot) => bot.kind === BotKind.Assistant && bot.name.includes(search.value.trim())
  )
)
/** 提交动作不在组件内创建记录。 */
const emit = defineEmits<{
  /** 名称与去重后的成员身份；父级再次核验有效性。 */ create: [name: string, ids: string[]]
}>()
watch(open, (value) => {
  if (value) {
    name.value = props.initial?.name ?? '产品研究群'
    search.value = ''
    selected.value = props.initial
      ? [...props.initial.members]
      : props.bots
          .filter((bot) => bot.kind === BotKind.Assistant)
          .slice(0, 2)
          .map((bot) => bot.id)
  }
})

/** 按真实 Checkbox 更新选择，不通过整行点击触发两次。
 * @param id 当前独立助手身份。
 * @param checked 复选框受控布尔值，indeterminate 不作为选中。
 */
function toggle(id: string, checked: boolean | 'indeterminate'): void {
  selected.value =
    checked === true
      ? [...new Set([...selected.value, id])]
      : selected.value.filter((item) => item !== id)
}
</script>

<template>
  <Dialog v-model:open="open"
    ><DialogContent
      overlay-class="bot-dialog-overlay"
      class="bot-portal bot-group-dialog"
      :show-close-button="!busy"
    >
      <form
        class="flex h-full min-h-0 flex-col gap-3"
        @submit.prevent="!busy && emit('create', name, [...selected])"
        :aria-busy="busy"
      >
        <fieldset :disabled="busy" class="contents">
          <header>
            <DialogTitle class="text-sm font-medium leading-6">{{
              initial ? '编辑群聊' : '添加群组聊天'
            }}</DialogTitle
            ><DialogDescription class="text-[11px] leading-[18px]"
              >选择一起参与对话的 Bot。</DialogDescription
            >
          </header>
          <label class="bot-field gap-1"
            >群组名称<Input
              v-model="name"
              aria-label="群组名称"
              required
              :maxlength="40"
              class="bot-form-control"
          /></label>
          <div class="flex justify-between text-[13px] leading-5">
            <h3>群组成员</h3>
            <span class="text-[12px] text-muted-foreground"
              >已选择 {{ selected.length }} 个 Bot</span
            >
          </div>
          <div class="relative">
            <span
              class="pointer-events-none absolute top-1/2 left-2.5 z-10 flex -translate-y-1/2 text-muted-foreground"
              ><BotIcon name="search" :size="16" /></span
            ><Input
              v-model="search"
              aria-label="搜索群组成员"
              placeholder="搜索 Bot…"
              :maxlength="100"
              class="bot-form-control bot-group-search"
            />
          </div>
          <div class="min-h-0 flex-1 overflow-y-auto">
            <label
              v-for="bot in filtered"
              :key="bot.id"
              :class="['bot-group-member-option', { 'bot-selected': selected.includes(bot.id) }]"
              ><BotAvatar :kind="bot.avatar" :size="28" /><span class="flex min-w-0 flex-1 flex-col"
                ><span class="text-xs leading-[18px]">{{ bot.name }}</span
                ><span class="truncate text-[11px] leading-[18px] text-muted-foreground">{{
                  bot.purpose
                }}</span></span
              ><Checkbox
                :model-value="selected.includes(bot.id)"
                :aria-label="'选择成员 ' + bot.name"
                class="bg-muted"
                @update:model-value="toggle(bot.id, $event)"
            /></label>
            <p v-if="!filtered.length" class="py-8 text-center text-[13px] text-muted-foreground">
              没有匹配的成员
            </p>
          </div>
          <p class="text-[12px] leading-5 text-muted-foreground">请选择 2 至 20 位独立助手。</p>
          <p v-if="error" role="alert" class="text-[12px] leading-5 text-danger">{{ error }}</p>
          <div class="flex justify-end gap-3">
            <Button
              type="button"
              variant="outline"
              class="bot-action gap-1 bg-muted"
              @click="open = false"
              ><BotIcon name="action-cancel" :size="16" />取消</Button
            ><Button
              type="submit"
              :disabled="busy || !name.trim() || selected.length < 2"
              class="bot-action gap-1"
              ><BotIcon :name="initial ? 'action-save' : 'action-users'" :size="16" />{{
                initial ? '保存群聊' : '创建群组'
              }}</Button
            >
          </div>
        </fieldset>
      </form>
    </DialogContent></Dialog
  >
</template>

<style>
.bot-group-dialog {
  width: min(560px, calc(100vw - 24px));
  max-width: none;
  height: min(526px, calc(100dvh - 32px));
  border-radius: 12px;
  display: block;
  padding: 16px;
  overflow-y: auto;
}
.bot-group-dialog .bot-form-control,
.bot-group-dialog .bot-action {
  height: 28px;
}
.bot-group-dialog .bot-group-search {
  padding-inline-start: 32px;
}
.bot-group-member-option {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 44px;
  padding: 4px 10px;
  margin-bottom: 2px;
  border-radius: 8px;
  cursor: pointer;
}
.bot-group-member-option:hover {
  background: var(--hover);
}
.bot-group-member-option.bot-selected {
  background: var(--accent);
}
</style>
