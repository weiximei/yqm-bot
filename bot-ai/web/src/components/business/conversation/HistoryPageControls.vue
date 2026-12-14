<script setup lang="ts">
/** 会话正文的公共分页操作。读写和游标留给调用方，加载时禁用重复请求。
 * @example
 * <HistoryPageControls :older="hasEarlier" :newer="hasNewer" :loading="loading"
 *   @older="loadEarlier" @newer="loadNewer" />
 */
import { Button } from '@/components/ui/button'

defineProps<{
  /** 当前页之前还有已保存的正文。 */ older: boolean
  /** 当前页之后还有已访问或最新的正文。 */ newer: boolean
  /** 某次分页查询正在进行。 */ loading: boolean
}>()
defineEmits<{
  /** 展示前一批较早消息。 */ older: []
  /** 返回一批较新消息。 */ newer: []
}>()
</script>

<template>
  <nav
    v-if="older || newer"
    class="flex flex-wrap items-center gap-2"
    aria-label="历史正文分页"
    :aria-busy="loading"
  >
    <Button v-if="older" variant="outline" size="sm" :disabled="loading" @click="$emit('older')">
      加载更早记录
    </Button>
    <Button v-if="newer" variant="outline" size="sm" :disabled="loading" @click="$emit('newer')">
      返回较新记录
    </Button>
  </nav>
</template>
