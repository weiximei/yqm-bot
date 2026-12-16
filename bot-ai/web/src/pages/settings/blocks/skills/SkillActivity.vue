<script setup lang="ts">
/** 我的 Skills 私有概览，展开才读取待确认工作副本和调用历史。只允许从当前工作副本进入编辑，历史没有按别名跳转的入口。 */
import { computed, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { centerRead, indexSchema, phases, SkillFeedback, uses } from '@/services/skill-center'

/** 待确认项请求打开当前文件库详情。 */
const emit = defineEmits<{ /** 现有目录别名。 */ view: [slug: string] }>()
/** 用户主动展开的读取范围。 */
const open = ref(false)
/** 读取未完成时不展示上一次目录的操作。 */
const loading = ref(false)
/** 失败时可以重新展开。 */
const error = ref('')
/** 当前目录的稳定身份索引，不能将重建条目关联到历史。 */
const items = shallowRef<ReturnType<typeof indexSchema.parse>>([])
/** 最近两百次的本机调用，不含请求原文。 */
const history = shallowRef<ReturnType<typeof uses.parse>>([])
/** 活跃身份用于辅助展示当前别名。 */
const names = computed(
  () => new Map(items.value.filter((x) => x.skillId).map((x) => [x.skillId, x.slug]))
)
/** 外部修改或校验不通过的工作目录。 */
const pending = computed(() => items.value.filter((x) => x.pending || x.invalid))
/** 评分是用户意见，独立于工具状态。 */
const ratings: Record<SkillFeedback, string> = {
  [SkillFeedback.Empty]: '未评价',
  [SkillFeedback.Adopted]: '已采纳',
  [SkillFeedback.Corrected]: '已纠正'
}
watch(open, async (show, _, cleanup) => {
  if (!show) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  loading.value = true
  error.value = ''
  try {
    const [catalog, records] = await Promise.all([
      centerRead('', indexSchema, controller.signal),
      centerRead('/invocations', uses, controller.signal)
    ])
    if (controller.signal.aborted) return
    items.value = catalog
    history.value = records
  } catch {
    if (!controller.signal.aborted) error.value = '读取技能记录失败，请收起后重试'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})
</script>
<template>
  <div class="mb-2 grid min-w-0 gap-2 text-xs">
    <Button
      variant="outline"
      class="justify-self-start"
      :aria-expanded="open"
      @click="open = !open"
      >{{ open ? '收起技能记录' : '待确认与调用记录' }}</Button
    >
    <section v-if="open" aria-label="平台技能记录" class="skill-card grid min-w-0 gap-2 p-3">
      <p v-if="loading" role="status">正在读取技能记录…</p>
      <p v-else-if="error" role="alert">{{ error }}</p>
      <template v-else>
        <h2 class="skill-section-title">待确认 · {{ pending.length }}</h2>
        <div v-for="item in pending" :key="item.slug" class="skill-split">
          <span class="break-all"
            >{{ item.slug }} · {{ item.invalid ? '校验失败' : '文件已修改' }}</span
          >
          <Button variant="outline" size="sm" @click="emit('view', item.slug)">查看工作副本</Button>
        </div>
        <h2 class="skill-section-title">平台技能 · 最近 {{ history.length }} 次调用</h2>
        <ul class="max-h-56 overflow-y-auto">
          <li v-for="u in history" :key="u.id" class="break-all border-t border-border py-2">
            <strong
              >{{ names.get(u.reference.skillId) ?? '原技能不在当前库' }} ·
              {{ u.reference.skillId.slice(0, 8) }} · 版本
              {{ u.reference.versionId.slice(0, 8) }}</strong
            >
            <p class="text-muted-foreground">
              {{ new Date(u.time).toLocaleString() }} · 接收者
              {{ u.target.memberId ?? u.target.ownerId }} · {{ phases[u.phase] }} ·
              {{ ratings[u.feedback] }}
            </p>
          </li>
        </ul>
      </template>
    </section>
  </div>
</template>
