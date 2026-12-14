<script setup lang="ts">
/** Bot 私有恢复卡，沿用 Desktop 的中断提示和准备草稿动作，父区块负责校验当前草稿。 */
import { Button } from '@/components/ui/button'

defineProps<{
  /** Go 已确认终态，允许从已保存的原任务和公开结果准备草稿。 */ canPrepare: boolean
  /** 正在读取草稿、切换会话或处理本轮回复。 */ busy: boolean
}>()

const emit = defineEmits<{
  /** 从该回复读取后续任务草稿，无载荷。 */ prepare: []
}>()
</script>

<template>
  <section
    aria-label="中断与恢复"
    class="mt-2 grid gap-2 rounded-md border border-border bg-card p-3 text-card-foreground"
  >
    <p class="text-xs text-muted-foreground">
      {{
        canPrepare
          ? '可使用本轮已保存的公开内容准备一条后续消息。'
          : '已保留最近保存的输入与输出。请在原工具核对执行状态。'
      }}
    </p>
    <div v-if="canPrepare" class="flex flex-wrap gap-2">
      <Button type="button" size="sm" variant="outline" :disabled="busy" @click="emit('prepare')">
        准备后续任务
      </Button>
    </div>
  </section>
</template>
