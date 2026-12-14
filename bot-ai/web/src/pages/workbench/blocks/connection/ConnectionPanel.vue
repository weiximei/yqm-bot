<script setup lang="ts">
/** 工作台私有连接区块，显示受控连接状态，并上报用户的重试操作。 */
import { Server } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { ConnectionState } from '@/services/health'

/** 页面传入的连接状态，区块不发起网络请求。 */
defineProps<{
  /** 本地服务当前检查结果。 */
  state: ConnectionState
}>()

/** 用户重新检查当前服务；事件无额外载荷。 */
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <section
    aria-labelledby="connection-title"
    class="space-y-4 rounded-lg border bg-card p-5 sm:p-6"
  >
    <h2 id="connection-title" class="flex items-center gap-2 text-sm font-medium">
      <Server aria-hidden="true" class="size-4 text-muted-foreground" />
      本机服务
    </h2>
    <p role="status" aria-live="polite" class="text-sm">
      <span v-if="state === ConnectionState.Checking" class="text-muted-foreground">
        正在检查连接
      </span>
      <span v-else-if="state === ConnectionState.Ready" class="text-success">服务已就绪</span>
      <span v-else class="text-danger">暂时无法连接工作台。请点击「重新检查」重试。</span>
    </p>
    <Button
      type="button"
      variant="outline"
      :disabled="state === ConnectionState.Checking"
      @click="emit('retry')"
    >
      重新检查
    </Button>
  </section>
</template>
