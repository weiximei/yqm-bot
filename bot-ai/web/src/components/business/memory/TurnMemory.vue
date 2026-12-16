<script setup lang="ts">
/** 公共对话中的本轮记忆入口，仅在当前已结算轮次读取，历史轮次按需展开。 */
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import { type InsightSession } from '@/services/insights'
import { useInsights } from './useInsights'
import UsageList from './UsageList.vue'
/** 当前会话与实际任务。 */
const props = defineProps<{
  /** 会话类型。 */ kind: InsightSession
  /** 会话标识。 */ session: string
  /** 原始轮次。 */ turn: string
  /** 本页批量核验的提供数。 */ count: number
}>()
/** 用户显式打开历史时发起查询。 */
const expanded = ref(false)
/** 计数重读时隐藏旧内容但保留展开选择，撤权或切换会话时不再读取原文。 */
const { data, busy, save, error, refresh } = useInsights(() =>
  expanded.value && props.count > 0
    ? {
        path: '/usage',
        query: { sessionId: props.session, sessionKind: props.kind, turnId: props.turn }
      }
    : undefined
)
</script>
<template>
  <div v-if="count && (!data || data.uses.length)" class="grid min-w-0 gap-2">
    <Button
      variant="ghost"
      size="sm"
      class="justify-self-start text-xs text-muted-foreground"
      @click="expanded = !expanded"
      >{{ '本次提供了 ' + (data?.uses.length ?? count) + ' 条项目记忆' }}</Button
    >
    <p v-if="error" class="text-xs">{{ error }} <Button size="sm" @click="refresh">重试</Button></p>
    <UsageList v-if="expanded && data" :uses="data.uses" :busy="busy" @save="save" />
  </div>
</template>
