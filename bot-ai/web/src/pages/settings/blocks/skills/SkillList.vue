<script setup lang="ts">
/** 我的 Skills 私有列表。父级提供已保存记录和加载状态，列表保存当前窗口的搜索词。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SkillSource, type SkillSummary } from '@/services/skills'
import SkillIcon from './SkillIcon.vue'

/** 页面拥有持久化操作，列表只负责筛选及发送选择。 */
const props = defineProps<{
  /** Go 已保存的技能目录，按时间降序。 */ skills: SkillSummary[]
}>()
/** 已保存技能和空态动作。 */
const emit = defineEmits<{
  /** 打开所选技能详情。 */ view: [id: string]
  /** 打开 Agent 创建。 */ create: []
  /** 打开本地文件夹导入。 */ import: []
}>()
/** 名称及描述包含式查询，留空显示全部。 */ const query = ref('')
/** 搜索结果按服务器返回顺序呈现。 */
const filtered = computed(() => {
  const key = query.value.trim().toLocaleLowerCase()
  return props.skills.filter((item) =>
    [item.name, item.description, item.id].some((text) => text.toLocaleLowerCase().includes(key))
  )
})
/** 浏览器本地日期与时间格式。 */
const timeFormat = new Intl.DateTimeFormat('zh-CN', {
  hour: '2-digit',
  minute: '2-digit',
  hour12: false
})
/** 非今天或昨天的普通日期。 */
const dateFormat = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit'
})

/** 按浏览器本地日期显示最近修改时间。
 * @param milliseconds Unix 毫秒。
 * @returns 用户可以辨认的日期或当天时间。
 */
function updated(milliseconds: number): string {
  const date = new Date(milliseconds)
  const now = new Date()
  if (date.toDateString() === now.toDateString()) return '今天 ' + timeFormat.format(date)
  now.setDate(now.getDate() - 1)
  return date.toDateString() === now.toDateString() ? '昨天' : dateFormat.format(date)
}
</script>

<template>
  <section v-if="!skills.length" class="skill-card skill-split p-3">
    <div>
      <h2 class="skill-section-title">还没有个人 Skill</h2>
      <p class="skill-muted mt-1">创建一个新 Skill，或导入已有的本机目录。</p>
    </div>
    <div class="flex gap-2">
      <Button variant="outline" @click="emit('import')"
        ><SkillIcon name="import" />导入 Skill</Button
      >
      <Button @click="emit('create')"><SkillIcon name="create" />创建 Skill</Button>
    </div>
  </section>
  <section v-else class="grid gap-2" aria-labelledby="saved-skills-title">
    <h2 id="saved-skills-title" class="skill-section-title">已保存的 Skills</h2>
    <label class="grid max-w-[306px] gap-1 skill-muted">
      搜索
      <span class="relative text-foreground">
        <SkillIcon name="search" class="absolute start-2.5 top-1/2 -translate-y-1/2" />
        <Input
          v-model="query"
          type="search"
          class="skill-search h-7 ps-[30px]"
          placeholder="按名称或描述搜索…"
        />
      </span>
    </label>
    <div class="skill-card scrollbar-visible overflow-auto">
      <table class="skill-table">
        <thead>
          <tr>
            <th scope="col">名称</th>
            <th scope="col">来源</th>
            <th scope="col">更新时间</th>
            <th scope="col">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in filtered" :key="item.id">
            <td>
              <div class="flex min-w-0 items-center gap-3">
                <span class="skill-tile"><SkillIcon name="row-book" /></span>
                <div class="min-w-0">
                  <p class="skill-row-title">{{ item.name }}</p>
                  <p v-if="item.description" class="skill-muted mt-1 wrap-anywhere">
                    {{ item.description }}
                  </p>
                </div>
              </div>
            </td>
            <td>{{ item.source === SkillSource.Agent ? 'Agent 创建' : '本地导入' }}</td>
            <td>{{ updated(item.updatedAt) }}</td>
            <td>
              <Button
                variant="outline"
                :aria-label="'查看 ' + item.name"
                @click="emit('view', item.id)"
                ><SkillIcon name="view" />查看</Button
              >
            </td>
          </tr>
          <tr v-if="!filtered.length">
            <td colspan="4" class="text-muted-foreground">没有匹配的 Skill。</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
