<script setup lang="ts">
/** Bot 输入区私有浮层，提供表情和颜文字搜索、键盘选择及本地最近使用。 */
import { computed, nextTick, ref } from 'vue'
import { ChevronsLeftRight, Search, Smile, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

/** 候选类别决定标签、列数和保存最近使用的分组。 */
enum EmojiKind {
  /** 以系统 Emoji 字体显示的 Unicode 字符。 */ Emoji = 'emoji',
  /** 以普通文本显示的颜文字。 */ Kaomoji = 'kaomoji'
}

/** 候选文本及其可搜索的中英文名称。 */
type EmojiChoice = readonly [value: string, name: string]

/** Figma 面板中的常用表情及检索词。 */
const emoji: readonly EmojiChoice[] = [
  ['😀', '开心 grinning'],
  ['😊', '微笑 smile'],
  ['😁', '大笑 grin'],
  ['🥰', '喜欢 love'],
  ['😍', '爱心眼 heart eyes'],
  ['🥳', '庆祝 party'],
  ['😎', '墨镜 cool'],
  ['🤔', '思考 thinking'],
  ['😅', '汗笑 sweat'],
  ['😂', '笑哭 laugh tears'],
  ['🥺', '委屈 pleading'],
  ['😭', '哭 cry'],
  ['😮', '惊讶 surprised'],
  ['😴', '睡觉 sleep'],
  ['🤯', '震惊 mind blown'],
  ['👍', '点赞 thumbs up'],
  ['👎', '反对 thumbs down'],
  ['👏', '鼓掌 clap'],
  ['🙌', '举手 hands'],
  ['👌', '好的 ok'],
  ['🙏', '感谢 pray thanks'],
  ['💪', '加油 strong'],
  ['🤝', '握手 handshake'],
  ['🎉', '礼花 celebrate'],
  ['🎊', '彩球 confetti'],
  ['❤️', '红心 red heart'],
  ['💜', '紫心 purple heart'],
  ['🔥', '火 fire'],
  ['✨', '闪光 sparkle'],
  ['✅', '完成 check'],
  ['💡', '想法 light bulb'],
  ['🚀', '火箭 rocket'],
  ['📌', '图钉 pin'],
  ['📎', '附件 paperclip'],
  ['📝', '笔记 memo'],
  ['☕', '咖啡 coffee'],
  ['🌟', '星星 star'],
  ['🎯', '目标 target'],
  ['💯', '满分 hundred']
]
/** 常用颜文字保持原始 Unicode 字符，发送时作为正文。 */
const kaomoji: readonly EmojiChoice[] = [
  ['(＾▽＾)', '开心 happy'],
  ['(≧▽≦)', '大笑 laugh'],
  ['(^_^)', '微笑 smile'],
  ['(・_・)', '平静 neutral'],
  ['(｡･ω･｡)✧', '可爱 cute'],
  ['(o^▽^o)', '快乐 joy'],
  ['(╥_╥)', '伤心 sad'],
  ['(T_T)', '哭泣 cry'],
  ['(⊙_⊙)', '惊讶 surprise'],
  ['Σ(°△°|||)', '震惊 shock'],
  ['(￣﹃￣)', '馋 hungry'],
  ['_(:з」∠)_', '躺平 tired']
]

/** 当前输入区禁止编辑时同步禁用入口。 */
defineProps<{
  /** 当前输入处于只读或不可编辑状态。 */ disabled: boolean
}>()
/** 向输入区传递选中的字符或浮层关闭后的焦点恢复意图。 */
const emit = defineEmits<{
  /** 将一个候选插入草稿选区。 */ insert: [value: string]
  /** 浮层关闭后恢复编辑焦点。 */ restoreFocus: []
}>()
/** 浏览器内当前工作台用户的最近使用键。 */
const recentKey = 'yqm-bot.emoji-recent'
/** 浮层开启状态。 */
const open = ref(false)
/** 当前类别，默认显示表情。 */
const kind = ref(EmojiKind.Emoji)
/** 当前筛选关键词，切换类别保留。 */
const search = ref('')
/** 最近实际插入的字符，最多 24 项。 */
const recent = ref<string[]>(readRecent())
/** 当前标签允许插入的字符。 */
const choices = computed(() => (kind.value === EmojiKind.Emoji ? emoji : kaomoji))
/** 搜索匹配字符、中文名与英文名。 */
const filtered = computed(() => {
  const query = search.value.normalize('NFKC').trim().toLowerCase()
  return choices.value.filter(([value, name]) => value.includes(query) || name.includes(query))
})
/** 当前类别的最近使用按插入时间倒序。 */
const recentChoices = computed(() =>
  recent.value.flatMap((value) => choices.value.filter(([item]) => item === value))
)
/** 键盘上下键使用设计中对应的行宽。 */
const columns = computed(() => (kind.value === EmojiKind.Emoji ? 8 : 2))

/** 读取有限候选记录，存储损坏时回退为空。
 * @returns 去除过期值后的本地最近使用。
 */
function readRecent(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(recentKey) ?? '[]')
    if (!Array.isArray(saved)) return []
    const allowed = new Set([...emoji, ...kaomoji].map(([value]) => value))
    return [
      ...new Set(
        saved.filter((value): value is string => typeof value === 'string' && allowed.has(value))
      )
    ].slice(0, 24)
  } catch {
    return []
  }
}

/** 向草稿插入字符后保存使用记录，存储不可用时保留当前窗口记录。
 * @param value 用户选择的候选字符。
 */
function insert(value: string): void {
  emit('insert', value)
  recent.value = [value, ...recent.value.filter((item) => item !== value)].slice(0, 24)
  try {
    localStorage.setItem(recentKey, JSON.stringify(recent.value))
  } catch {
    // 本地存储不可用不影响输入。
  }
}

/** 方向键在同一候选区移动焦点，Enter 由原生按钮处理。
 * @param event 候选区收到的原生按键事件。
 */
function moveCandidate(event: KeyboardEvent): void {
  const offsets: Record<string, number> = {
    ArrowLeft: -1,
    ArrowRight: 1,
    ArrowUp: -columns.value,
    ArrowDown: columns.value
  }
  const offset = offsets[event.key]
  if (event.isComposing || !offset || !(event.currentTarget instanceof HTMLElement)) return
  const buttons = Array.from(event.currentTarget.querySelectorAll('button'))
  const index = buttons.findIndex((button) => button === event.target)
  if (index < 0 || !buttons.length) return
  event.preventDefault()
  buttons[(index + offset + buttons.length) % buttons.length]?.focus()
}

/** 浮层关闭时清理搜索并恢复输入选区。
 * @param event Reka 发出的关闭后焦点事件。
 */
async function closePicker(event: Event): Promise<void> {
  event.preventDefault()
  search.value = ''
  await nextTick()
  emit('restoreFocus')
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label="表情与颜文字"
        :disabled="disabled"
      >
        <Smile :size="16" :stroke-width="1.5" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent
      side="top"
      align="start"
      :side-offset="8"
      aria-label="表情与颜文字面板"
      class="w-80 max-w-[calc(100vw-1rem)] space-y-3 rounded-xl p-3 text-xs"
      @close-auto-focus="closePicker"
    >
      <div class="grid grid-cols-2 gap-1" role="group" aria-label="候选分类">
        <Button
          type="button"
          size="sm"
          :variant="kind === EmojiKind.Emoji ? 'outline' : 'ghost'"
          :aria-pressed="kind === EmojiKind.Emoji"
          @click="kind = EmojiKind.Emoji"
        >
          <Smile :size="16" aria-hidden="true" />表情
        </Button>
        <Button
          type="button"
          size="sm"
          :variant="kind === EmojiKind.Kaomoji ? 'outline' : 'ghost'"
          :aria-pressed="kind === EmojiKind.Kaomoji"
          @click="kind = EmojiKind.Kaomoji"
        >
          <ChevronsLeftRight :size="16" aria-hidden="true" />颜文字
        </Button>
      </div>
      <label
        class="flex h-7 items-center gap-2 rounded-md border border-border px-2 text-muted-foreground focus-within:ring-1 focus-within:ring-ring"
      >
        <Search :size="16" aria-hidden="true" />
        <input
          v-model="search"
          aria-label="搜索表情或关键词"
          placeholder="搜索表情或关键词…"
          class="w-full border-0 bg-transparent text-foreground outline-hidden"
        />
      </label>
      <div class="max-h-[min(58vh,290px)] space-y-3 overflow-y-auto">
        <template v-if="!search.trim() && recentChoices.length">
          <p class="text-[11px] text-muted-foreground">最近使用</p>
          <div
            class="grid items-center justify-items-center"
            :class="columns === 8 ? 'grid-cols-8' : 'grid-cols-2'"
            @keydown="moveCandidate"
          >
            <Button
              v-for="[value, name] in recentChoices"
              :key="value"
              type="button"
              variant="ghost"
              :aria-label="'最近使用 ' + name.split(' ')[0]"
              :class="columns === 8 ? 'size-8 p-0 text-lg' : 'h-8 w-full text-xs'"
              @click="insert(value)"
              >{{ value }}</Button
            >
          </div>
        </template>
        <p v-if="filtered.length && !search.trim()" class="text-[11px] text-muted-foreground">
          {{ kind === EmojiKind.Emoji ? '常用表情' : '常用颜文字' }}
        </p>
        <div
          v-if="filtered.length"
          class="grid items-center justify-items-center"
          :class="columns === 8 ? 'grid-cols-8' : 'grid-cols-2'"
          @keydown="moveCandidate"
        >
          <Button
            v-for="[value, name] in filtered"
            :key="value"
            type="button"
            variant="ghost"
            :aria-label="name.split(' ')[0]"
            :title="name.split(' ')[0]"
            :class="columns === 8 ? 'size-8 p-0 text-lg' : 'h-8 w-full text-xs'"
            @click="insert(value)"
            >{{ value }}</Button
          >
        </div>
        <div
          v-else
          class="grid min-h-44 place-content-center justify-items-center gap-2 text-muted-foreground"
        >
          <Smile :size="24" :stroke-width="1.5" aria-hidden="true" />
          <p>没有找到相关{{ kind === EmojiKind.Emoji ? '表情' : '颜文字' }}</p>
          <Button type="button" size="sm" variant="ghost" @click="search = ''"
            ><X :size="16" aria-hidden="true" />清空搜索</Button
          >
        </div>
      </div>
      <p class="text-[11px] text-muted-foreground">插入光标位置 · 不会直接发送</p>
    </PopoverContent>
  </Popover>
</template>
